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
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/payments"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/redisx"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/server"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/sessions"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/tariffs"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

const (
	offlineCheckInterval = 30 * time.Second
	chargerStaleAfter    = 90 * time.Second
	reaperInterval       = 30 * time.Second
	ledgerCheckInterval  = time.Hour
	cleanupInterval      = 24 * time.Hour
	ocppLogRetention     = 7 * 24 * time.Hour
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

	rdb, err := redisx.Connect(ctx, cfg.RedisAddr)
	if err != nil {
		return err
	}
	if rdb != nil {
		defer rdb.Close()
	}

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

	localHub := sessions.NewMemoryHub()
	var hub sessions.Hub = localHub
	if rdb != nil {
		hub = sessions.NewRedisHub(localHub, rdb)
	}

	walletSvc := wallet.NewService(pool)
	paymentGateway := payments.NewMockGateway(cfg.MockWebhookSecret)
	paymentSvc := payments.NewService(pool, paymentGateway, walletSvc)

	sessionSvc := sessions.NewService(sessions.ServiceConfig{
		Pool:      pool,
		Wallet:    walletSvc,
		Tariffs:   tariffs.NewRepository(pool),
		Provider:  ocppSrv,
		Hub:       hub,
		HoldPaise: cfg.SessionHoldPaise,
	})
	ocppSrv.SetTransactionHandler(sessionSvc)

	sessionHandler := sessions.NewHandler(sessionSvc)
	sessionHandler.SetHub(localHub)

	router := server.NewRouter(server.Deps{
		Config:   cfg,
		DB:       pool,
		Redis:    rdb,
		Chargers: chargerSvc,
		Sessions: sessionHandler,
		Invoices: invoices.NewHandler(invoices.NewService(invoices.NewRepository(pool))),
		Wallet:   wallet.NewHandler(walletSvc),
		Payments: payments.NewHandler(paymentSvc),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // SSE connections stay open
		IdleTimeout:       2 * time.Minute,
	}

	errCh := make(chan error, 4)
	var wg sync.WaitGroup

	start := func(name string, fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				errCh <- err
			}
		}()
	}

	start("http", func() error {
		slog.Info("http server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	start("ocpp", func() error {
		slog.Info("ocpp gateway starting", "port", cfg.OCPPPort)
		return ocppSrv.Run(ctx)
	})

	if redisHub, ok := hub.(*sessions.RedisHub); ok {
		start("redis-hub", func() error {
			redisHub.Run(ctx)
			return nil
		})
	}

	meterEvents := bus.Subscribe(256)
	start("meter-consumer", func() error {
		sessionSvc.RunConsumer(ctx, meterEvents)
		return nil
	})

	if cfg.RunJobsInAPI {
		start("jobs", func() error {
			jobs.RunAll(ctx, pool, jobs.DefaultJobs(cfg, pool, chargerSvc, sessions.NewRepository(pool), sessionSvc, walletSvc, paymentSvc))
			return nil
		})
	}

	var runErr error
	select {
	case runErr = <-errCh:
		stop()
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = err
	}

	// A dependency must not be able to hold process shutdown open forever. In
	// particular, the OCPP library's Stop waits for WebSocket handlers, so bound
	// the final wait by the same deadline as the HTTP server.
	waitDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
	case <-shutdownCtx.Done():
		slog.Warn("shutdown deadline reached while waiting for background tasks")
	}
	return runErr
}
