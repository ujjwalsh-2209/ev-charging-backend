package ocpp

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	ocpp16 "github.com/lorenzodonini/ocpp-go/ocpp1.6"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/core"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/types"
	"github.com/lorenzodonini/ocpp-go/ws"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
)

type stubLifecycle struct {
	mu       sync.Mutex
	known    map[string]bool
	booted   []string
	statuses []string
}

func (s *stubLifecycle) ChargerBooted(_ context.Context, externalID string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.known[externalID] {
		return chargers.ErrChargerNotFound
	}
	s.booted = append(s.booted, externalID)
	return nil
}

func (s *stubLifecycle) Heartbeat(_ context.Context, externalID string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.known[externalID] {
		return chargers.ErrChargerNotFound
	}
	return nil
}

func (s *stubLifecycle) ConnectorStatus(_ context.Context, externalID string, _ int, status, _ string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.known[externalID] {
		return chargers.ErrChargerNotFound
	}
	s.statuses = append(s.statuses, status)
	return nil
}

type stubMsgLogger struct {
	mu      sync.Mutex
	entries []string
}

func (l *stubMsgLogger) Insert(_ context.Context, chargerExt, _, action string, _ []byte) error {
	l.mu.Lock()
	l.entries = append(l.entries, chargerExt+":"+action)
	l.mu.Unlock()
	return nil
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestServerBootStatusAndAuth(t *testing.T) {
	port := freePort(t)
	bus := events.NewBus()
	sub := bus.Subscribe(16)
	defer bus.Unsubscribe(sub)

	reg := NewRegistry()
	lifecycle := &stubLifecycle{known: map[string]bool{"DEL-CP-001": true}}
	msgLog := &stubMsgLogger{}

	srv := NewServer(ServerConfig{
		Chargers:     lifecycle,
		Bus:          bus,
		Registry:     reg,
		MessageLog:   msgLog,
		SharedSecret: "test-secret",
		Port:         port,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()

	// Wait until TCP listener is accepting connections.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	baseURL := fmt.Sprintf("ws://127.0.0.1:%d", port)

	// Wrong secret must fail handshake.
	badClient := ws.NewClient()
	badClient.SetBasicAuth("DEL-CP-001", "wrong-secret")
	badCP := ocpp16.NewChargePoint("DEL-CP-001", nil, badClient)
	if err := badCP.Start(baseURL); err == nil {
		badCP.Stop()
		t.Fatal("expected basic auth failure for wrong secret")
	}

	// Valid secret connects and boots.
	goodClient := ws.NewClient()
	goodClient.SetBasicAuth("DEL-CP-001", "test-secret")
	cp := ocpp16.NewChargePoint("DEL-CP-001", nil, goodClient)
	if err := cp.Start(baseURL); err != nil {
		t.Fatalf("charge point start failed: %v", err)
	}
	defer cp.Stop()

	bootConf, err := cp.BootNotification("SimModel", "SimVendor")
	if err != nil {
		t.Fatalf("BootNotification failed: %v", err)
	}
	if bootConf.Status != core.RegistrationStatusAccepted {
		t.Fatalf("boot status = %s, want Accepted", bootConf.Status)
	}
	if !reg.Has("DEL-CP-001") {
		t.Fatal("expected DEL-CP-001 to be registered")
	}

	// Duplicate connection with the same ID must be rejected.
	dupClient := ws.NewClient()
	dupClient.SetBasicAuth("DEL-CP-001", "test-secret")
	dupCP := ocpp16.NewChargePoint("DEL-CP-001", nil, dupClient)
	if err := dupCP.Start(baseURL); err == nil {
		dupCP.Stop()
		t.Fatal("expected duplicate charger ID connection to be rejected")
	}

	if _, err := cp.StatusNotification(1, core.NoError, core.ChargePointStatusPreparing); err != nil {
		t.Fatalf("StatusNotification failed: %v", err)
	}

	mv := types.MeterValue{
		Timestamp: types.NewDateTime(time.Now().UTC()),
		SampledValue: []types.SampledValue{
			{Value: "1.5", Unit: types.UnitOfMeasureKWh, Measurand: types.MeasurandEnergyActiveImportRegister},
			{Value: "22", Unit: types.UnitOfMeasureKW, Measurand: types.MeasurandPowerActiveImport},
		},
	}
	if _, err := cp.MeterValues(1, []types.MeterValue{mv}); err != nil {
		t.Fatalf("MeterValues failed: %v", err)
	}

	ev := <-sub
	if ev.Type != events.MeterValue || ev.EnergyWh != 1500 || ev.PowerW != 22000 {
		t.Fatalf("unexpected meter event: %+v", ev)
	}

	// Unknown charger gets BootNotification Rejected.
	unkClient := ws.NewClient()
	unkClient.SetBasicAuth("UNKNOWN-CP", "test-secret")
	unkCP := ocpp16.NewChargePoint("UNKNOWN-CP", nil, unkClient)
	if err := unkCP.Start(baseURL); err != nil {
		t.Fatalf("unknown CP connect failed: %v", err)
	}
	defer unkCP.Stop()
	unkBoot, err := unkCP.BootNotification("M", "V")
	if err != nil {
		t.Fatalf("unknown CP boot failed: %v", err)
	}
	if unkBoot.Status != core.RegistrationStatusRejected {
		t.Fatalf("unknown boot status = %s, want Rejected", unkBoot.Status)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("server run returned error: %v", err)
	}
}
