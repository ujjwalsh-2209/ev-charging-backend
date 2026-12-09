package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/jobs"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/payments"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/sessions"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/tariffs"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker failed", "error", err)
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

	chargerSvc := chargers.NewService(chargers.NewRepository(pool), nil)
	walletSvc := wallet.NewService(pool)
	paymentSvc := payments.NewService(pool, payments.NewMockGateway(cfg.MockWebhookSecret), walletSvc)
	sessionSvc := sessions.NewService(sessions.ServiceConfig{
		Pool:      pool,
		Wallet:    walletSvc,
		Tariffs:   tariffs.NewRepository(pool),
		HoldPaise: cfg.SessionHoldPaise,
	})

	slog.Info("worker starting")
	jobs.RunAll(ctx, pool, jobs.DefaultJobs(cfg, pool, chargerSvc, sessions.NewRepository(pool), sessionSvc, walletSvc, paymentSvc))
	return nil
}
