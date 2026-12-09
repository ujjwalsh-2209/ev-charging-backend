//go:build integration

// Package testutil provides a real Postgres pool for integration tests.
package testutil

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool connects to TEST_DATABASE_URL and truncates every table. Tests are
// expected to run serially (go test runs package tests one at a time by default
// for this suite) or to tolerate a clean database.
func NewPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; run make test-integration")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	_, err = pool.Exec(context.Background(), `
		TRUNCATE users, providers, stations, chargers, connectors, tariffs, tariff_rules,
		         sessions, meter_values, invoices, payments, wallets, wallet_ledger,
		         webhook_events, connector_status_history, ocpp_messages
		RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return pool
}

func CreateUser(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `
		INSERT INTO users (name, email, password_hash)
		VALUES ('Test User', $1, 'x')
		RETURNING id`, fmt.Sprintf("user-%d@example.com", nextID(t))).Scan(&id)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return id
}

func CreateConnector(t *testing.T, pool *pgxpool.Pool) (connectorID, stationID int64) {
	t.Helper()
	ctx := context.Background()
	suffix := nextID(t)

	var providerID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO providers (name, type) VALUES ($1, 'simulator') RETURNING id`,
		fmt.Sprintf("provider-%d", suffix)).Scan(&providerID); err != nil {
		t.Fatalf("create provider: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO stations (name, address, city, state, latitude, longitude, operator_name)
		VALUES ($1, 'Test address', 'Delhi', 'Delhi', 28.6, 77.2, 'Test')
		RETURNING id`, fmt.Sprintf("Station %d", suffix)).Scan(&stationID); err != nil {
		t.Fatalf("create station: %v", err)
	}

	var chargerID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO chargers (station_id, provider_id, external_id, max_power_kw, status, last_heartbeat_at)
		VALUES ($1, $2, $3, 60, 'online', now()) RETURNING id`,
		stationID, providerID, fmt.Sprintf("TEST-CP-%d", suffix)).Scan(&chargerID); err != nil {
		t.Fatalf("create charger: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO connectors (charger_id, connector_number, connector_type, power_kw, status, last_status_at)
		VALUES ($1, 1, 'CCS2', 60, 'available', now()) RETURNING id`,
		chargerID).Scan(&connectorID); err != nil {
		t.Fatalf("create connector: %v", err)
	}
	return connectorID, stationID
}

var counter int

func nextID(t *testing.T) int {
	counter++
	return counter + int(os.Getpid())*1000
}

func CreatePayment(t *testing.T, pool *pgxpool.Pool, userID int64, key string, amount int64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO payments (user_id, gateway, idempotency_key, amount_paise, status)
		VALUES ($1, 'mock', $2, $3, 'succeeded') RETURNING id`,
		userID, key, amount).Scan(&id); err != nil {
		t.Fatalf("create payment: %v", err)
	}
	return id
}

func CreateSession(t *testing.T, pool *pgxpool.Pool, userID, connectorID int64, key string, hold int64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO sessions (user_id, connector_id, status, id_tag, idempotency_key, tariff_snapshot, hold_amount_paise)
		VALUES ($1, $2, 'completed', $3, $4,
		        '{"default_price_per_kwh_paise":1800,"rules":[],"service_fee_paise":0,"idle_fee_per_min_paise":0,"idle_grace_min":0,"gst_percent":18}'::jsonb,
		        $5)
		RETURNING id`,
		userID, connectorID, "TAG-"+key, key, hold).Scan(&id); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return id
}
