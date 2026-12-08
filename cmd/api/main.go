package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/invoices"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/jobs"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/ocpp"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/server"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/sessions"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/tariffs"
)

const (
	offlineCheckInterval = 30 * time.Second
	chargerStaleAfter    = 90 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()

	bus := events.NewBus()
	chargerSvc := chargers.NewService(chargers.NewRepository(pool), bus)
	registry := ocpp.NewRegistry()
	ocppSrv := ocpp.NewServer(ocpp.ServerConfig{
		Chargers:     chargerSvc,
		Bus:          bus,
		Registry:     registry,
		MessageLog:   ocpp.NewMessageRepository(pool),
		SharedSecret: cfg.OCPPSharedSecret,
		Port:         cfg.OCPPPort,
	})

	sessionSvc := sessions.NewService(sessions.ServiceConfig{
		Pool:      pool,
		Wallet:    sessions.NoopWallet{},
		Tariffs:   tariffs.NewRepository(pool),
		Provider:  ocppSrv,
		HoldPaise: cfg.SessionHoldPaise,
	})
	ocppSrv.SetTransactionHandler(sessionSvc)

	sessionHandler := sessions.NewHandler(sessionSvc)
	invoiceHandler := invoices.NewHandler(invoices.NewService(invoices.NewRepository(pool)))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.NewRouter(cfg, pool, chargerSvc, sessionHandler, invoiceHandler),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 2)
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		slog.Info("http server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := ocppSrv.Run(ctx); err != nil {
			errCh <- err
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		jobs.RunOfflineDetector(ctx, chargerSvc, offlineCheckInterval, chargerStaleAfter)
	}()

	meterEvents := bus.Subscribe(256)
	wg.Add(1)
	go func() {
		defer wg.Done()
		sessionSvc.RunConsumer(ctx, meterEvents)
	}()

	var runErr error
	select {
	case runErr = <-errCh:
		stop()
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = err
	}

	wg.Wait()
	return runErr
}
