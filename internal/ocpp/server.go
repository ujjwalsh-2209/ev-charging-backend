package ocpp

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	ocpp16 "github.com/lorenzodonini/ocpp-go/ocpp1.6"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/core"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/types"
	"github.com/lorenzodonini/ocpp-go/ws"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/provider"
)

const (
	logQueueSize   = 512
	commandTimeout = 10 * time.Second
)

type MessageLogger interface {
	Insert(ctx context.Context, chargerExt, direction, action string, payload []byte) error
}

type logEntry struct {
	chargerExt string
	direction  string
	action     string
	payload    []byte
}

type Server struct {
	cs           ocpp16.CentralSystem
	wsServer     ws.WsServer
	registry     *Registry
	msgLog       MessageLogger
	sharedSecret string
	port         int
	logCh        chan logEntry
	logDone      chan struct{}
	handler      *coreHandler
}

type ServerConfig struct {
	Chargers     ChargerLifecycle
	Bus          *events.Bus
	Registry     *Registry
	MessageLog   MessageLogger
	SharedSecret string
	Port         int
	TxHandler    TransactionHandler
}

func NewServer(cfg ServerConfig) *Server {
	wsSrv := ws.NewServer()
	cs := ocpp16.NewCentralSystem(nil, wsSrv)

	s := &Server{
		cs:           cs,
		wsServer:     wsSrv,
		registry:     cfg.Registry,
		msgLog:       cfg.MessageLog,
		sharedSecret: cfg.SharedSecret,
		port:         cfg.Port,
		logCh:        make(chan logEntry, logQueueSize),
		logDone:      make(chan struct{}),
	}

	if s.sharedSecret != "" {
		secret := []byte(s.sharedSecret)
		wsSrv.SetBasicAuthHandler(func(username, password string) bool {
			return username != "" && subtle.ConstantTimeCompare([]byte(password), secret) == 1
		})
	}

	// Reject empty charger IDs or duplicate active connections during the WebSocket upgrade.
	cs.SetNewChargingStationValidationHandler(func(id string, _ *http.Request) bool {
		if id == "" {
			return false
		}
		if s.registry.Has(id) {
			slog.Warn("rejecting duplicate charger connection", "charger_id", id)
			return false
		}
		return true
	})

	cs.SetNewChargePointHandler(func(cp ocpp16.ChargePointConnection) {
		s.registry.Add(cp.ID())
		slog.Info("charger connected", "charger_id", cp.ID(), "remote_addr", cp.RemoteAddr().String())
	})

	cs.SetChargePointDisconnectedHandler(func(cp ocpp16.ChargePointConnection) {
		s.registry.Remove(cp.ID())
		slog.Info("charger disconnected", "charger_id", cp.ID())
	})

	handler := &coreHandler{
		chargers:  cfg.Chargers,
		bus:       cfg.Bus,
		txHandler: cfg.TxHandler,
		logFn:     s.enqueueLog,
	}
	s.handler = handler
	cs.SetCoreHandler(handler)

	return s
}

// SetTransactionHandler wires the sessions service after the OCPP server is
// created (sessions needs the server as its provider, so construction is circular).
func (s *Server) SetTransactionHandler(h TransactionHandler) {
	s.handler.txHandler = h
}

func (s *Server) Name() string {
	return "own_ocpp"
}

func (s *Server) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	if s.msgLog != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.drainLogs()
		}()
	}

	errCh := s.wsServer.Errors()
	go func() {
		for err := range errCh {
			if err != nil {
				slog.Warn("ocpp websocket error", "error", err)
			}
		}
	}()

	startDone := make(chan struct{})
	go func() {
		defer close(startDone)
		slog.Info("ocpp gateway listening", "port", s.port)
		s.cs.Start(s.port, "/{id}")
	}()

	select {
	case <-ctx.Done():
		slog.Info("stopping ocpp gateway")
		close(s.logDone)
		// The library's Stop waits for WebSocket handlers. Do not let a stuck
		// handler consume the whole process shutdown budget.
		go s.cs.Stop()
		select {
		case <-startDone:
		case <-time.After(5 * time.Second):
			slog.Warn("ocpp gateway stop timed out")
		}
	case <-startDone:
		close(s.logDone)
	}

	wg.Wait()
	return nil
}

func (s *Server) StartSession(ctx context.Context, req provider.StartRequest) error {
	if !s.registry.Has(req.ChargerExternalID) {
		return fmt.Errorf("charger %s not connected", req.ChargerExternalID)
	}

	type result struct {
		status types.RemoteStartStopStatus
		err    error
	}
	resCh := make(chan result, 1)

	err := s.cs.RemoteStartTransaction(
		req.ChargerExternalID,
		func(conf *core.RemoteStartTransactionConfirmation, err error) {
			if err != nil {
				resCh <- result{err: err}
				return
			}
			resCh <- result{status: conf.Status}
		},
		req.IDTag,
		func(r *core.RemoteStartTransactionRequest) {
			conn := req.ConnectorNumber
			r.ConnectorId = &conn
		},
	)
	if err != nil {
		return fmt.Errorf("send RemoteStartTransaction: %w", err)
	}
	s.enqueueLog(req.ChargerExternalID, "out", core.RemoteStartTransactionFeatureName, req)

	waitCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	select {
	case <-waitCtx.Done():
		return waitCtx.Err()
	case res := <-resCh:
		if res.err != nil {
			return res.err
		}
		if res.status != types.RemoteStartStopStatusAccepted {
			return errors.New("charger rejected RemoteStartTransaction")
		}
		return nil
	}
}

func (s *Server) StopSession(ctx context.Context, req provider.StopRequest) error {
	if !s.registry.Has(req.ChargerExternalID) {
		return fmt.Errorf("charger %s not connected", req.ChargerExternalID)
	}

	type result struct {
		status types.RemoteStartStopStatus
		err    error
	}
	resCh := make(chan result, 1)

	err := s.cs.RemoteStopTransaction(
		req.ChargerExternalID,
		func(conf *core.RemoteStopTransactionConfirmation, err error) {
			if err != nil {
				resCh <- result{err: err}
				return
			}
			resCh <- result{status: conf.Status}
		},
		int(req.TransactionID),
	)
	if err != nil {
		return fmt.Errorf("send RemoteStopTransaction: %w", err)
	}
	s.enqueueLog(req.ChargerExternalID, "out", core.RemoteStopTransactionFeatureName, req)

	waitCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	select {
	case <-waitCtx.Done():
		return waitCtx.Err()
	case res := <-resCh:
		if res.err != nil {
			return res.err
		}
		if res.status != types.RemoteStartStopStatusAccepted {
			return errors.New("charger rejected RemoteStopTransaction")
		}
		return nil
	}
}

func (s *Server) enqueueLog(chargerExt, direction, action string, payload any) {
	if s.msgLog == nil {
		return
	}
	entry := logEntry{
		chargerExt: chargerExt,
		direction:  direction,
		action:     action,
		payload:    marshalPayload(payload),
	}
	select {
	case <-s.logDone:
		return // shutting down
	case s.logCh <- entry:
	default:
		slog.Warn("ocpp message log queue full, dropping entry", "charger_id", chargerExt, "action", action)
	}
}

func (s *Server) drainLogs() {
	for {
		select {
		case <-s.logDone:
			return
		case entry := <-s.logCh:
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if err := s.msgLog.Insert(ctx, entry.chargerExt, entry.direction, entry.action, entry.payload); err != nil {
				slog.Warn("persist ocpp message failed", "charger_id", entry.chargerExt, "action", entry.action, "error", err)
			}
			cancel()
		}
	}
}
