package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	ocpp16 "github.com/lorenzodonini/ocpp-go/ocpp1.6"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/core"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/types"
	"github.com/lorenzodonini/ocpp-go/ws"
)

type simConfig struct {
	gatewayURL   string
	secret       string
	ids          []string
	connectors   int
	speed        float64
	maxPowerW    float64
	autoStart    bool
	silent       bool
	outOfOrder   bool
	faultProb    float64
	dropInterval time.Duration
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	_ = godotenv.Load()

	var (
		urlFlag      = flag.String("url", "ws://localhost:8887", "OCPP gateway WebSocket base URL")
		idsFlag      = flag.String("ids", "DEL-CP-001,DEL-CP-002", "comma-separated charger external IDs")
		secretFlag   = flag.String("secret", os.Getenv("OCPP_SHARED_SECRET"), "OCPP basic auth secret")
		connFlag     = flag.Int("connectors", 2, "number of connectors per charger")
		speedFlag    = flag.Float64("speed", 20, "simulation time multiplier")
		maxPowerFlag = flag.Float64("max-power-w", 60000, "maximum charger power in watts")
		autoStart    = flag.Bool("auto-start", false, "automatically start/stop demo charging cycles")
		silent       = flag.Bool("silent", false, "suppress heartbeats after boot to test offline detection")
		outOfOrder   = flag.Bool("out-of-order", false, "periodically send stale-timestamp StatusNotification")
		faultProb    = flag.Float64("fault-prob", 0.02, "probability of transient connector fault per cycle")
		dropEvery    = flag.Duration("drop-every", 0, "if >0, drop and reconnect connection on this interval")
	)
	flag.Parse()

	var ids []string
	for _, raw := range strings.Split(*idsFlag, ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			ids = append(ids, trimmed)
		}
	}
	if len(ids) == 0 {
		slog.Error("no charger IDs provided")
		os.Exit(1)
	}
	if *speedFlag <= 0 {
		*speedFlag = 1
	}

	cfg := simConfig{
		gatewayURL:   strings.TrimRight(*urlFlag, "/"),
		secret:       *secretFlag,
		ids:          ids,
		connectors:   *connFlag,
		speed:        *speedFlag,
		maxPowerW:    *maxPowerFlag,
		autoStart:    *autoStart,
		silent:       *silent,
		outOfOrder:   *outOfOrder,
		faultProb:    *faultProb,
		dropInterval: *dropEvery,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	for _, id := range cfg.ids {
		wg.Add(1)
		go func(cpID string) {
			defer wg.Done()
			runCharger(ctx, cpID, cfg)
		}(id)
	}

	<-ctx.Done()
	slog.Info("shutting down simulator")
	wg.Wait()
}

type connectorState struct {
	status        core.ChargePointStatus
	transactionID int
	idTag         string
	meterWh       float64
	startedAt     time.Time
	remoteStartCh chan remoteStartCmd
	remoteStopCh  chan struct{}
}

type remoteStartCmd struct {
	idTag string
}

type cpHandler struct {
	mu         sync.Mutex
	cpID       string
	connectors map[int]*connectorState
}

func newCPHandler(cpID string, count int) *cpHandler {
	conns := make(map[int]*connectorState, count)
	for i := 1; i <= count; i++ {
		conns[i] = &connectorState{
			status:        core.ChargePointStatusAvailable,
			remoteStartCh: make(chan remoteStartCmd, 1),
			remoteStopCh:  make(chan struct{}, 1),
		}
	}
	return &cpHandler{cpID: cpID, connectors: conns}
}

func (h *cpHandler) OnRemoteStartTransaction(req *core.RemoteStartTransactionRequest) (*core.RemoteStartTransactionConfirmation, error) {
	connID := 1
	if req.ConnectorId != nil {
		connID = *req.ConnectorId
	}
	h.mu.Lock()
	cs, ok := h.connectors[connID]
	canStart := ok && (cs.status == core.ChargePointStatusAvailable || cs.status == core.ChargePointStatusPreparing)
	h.mu.Unlock()

	if !canStart {
		return core.NewRemoteStartTransactionConfirmation(types.RemoteStartStopStatusRejected), nil
	}
	select {
	case cs.remoteStartCh <- remoteStartCmd{idTag: req.IdTag}:
	default:
	}
	return core.NewRemoteStartTransactionConfirmation(types.RemoteStartStopStatusAccepted), nil
}

func (h *cpHandler) OnRemoteStopTransaction(req *core.RemoteStopTransactionRequest) (*core.RemoteStopTransactionConfirmation, error) {
	h.mu.Lock()
	var target *connectorState
	for _, cs := range h.connectors {
		if cs.transactionID == req.TransactionId && cs.status == core.ChargePointStatusCharging {
			target = cs
			break
		}
	}
	h.mu.Unlock()

	if target == nil {
		return core.NewRemoteStopTransactionConfirmation(types.RemoteStartStopStatusRejected), nil
	}
	select {
	case target.remoteStopCh <- struct{}{}:
	default:
	}
	return core.NewRemoteStopTransactionConfirmation(types.RemoteStartStopStatusAccepted), nil
}

func (h *cpHandler) OnChangeAvailability(req *core.ChangeAvailabilityRequest) (*core.ChangeAvailabilityConfirmation, error) {
	return core.NewChangeAvailabilityConfirmation(core.AvailabilityStatusAccepted), nil
}

func (h *cpHandler) OnChangeConfiguration(req *core.ChangeConfigurationRequest) (*core.ChangeConfigurationConfirmation, error) {
	return core.NewChangeConfigurationConfirmation(core.ConfigurationStatusAccepted), nil
}

func (h *cpHandler) OnClearCache(_ *core.ClearCacheRequest) (*core.ClearCacheConfirmation, error) {
	return core.NewClearCacheConfirmation(core.ClearCacheStatusAccepted), nil
}

func (h *cpHandler) OnDataTransfer(_ *core.DataTransferRequest) (*core.DataTransferConfirmation, error) {
	return core.NewDataTransferConfirmation(core.DataTransferStatusAccepted), nil
}

func (h *cpHandler) OnGetConfiguration(_ *core.GetConfigurationRequest) (*core.GetConfigurationConfirmation, error) {
	return core.NewGetConfigurationConfirmation([]core.ConfigurationKey{}), nil
}

func (h *cpHandler) OnReset(_ *core.ResetRequest) (*core.ResetConfirmation, error) {
	return core.NewResetConfirmation(core.ResetStatusAccepted), nil
}

func (h *cpHandler) OnUnlockConnector(_ *core.UnlockConnectorRequest) (*core.UnlockConnectorConfirmation, error) {
	return core.NewUnlockConnectorConfirmation(core.UnlockStatusUnlocked), nil
}

func runCharger(ctx context.Context, cpID string, cfg simConfig) {
	handler := newCPHandler(cpID, cfg.connectors)
	targetURL := cfg.gatewayURL

	for {
		if ctx.Err() != nil {
			return
		}

		wsClient := ws.NewClient()
		if cfg.secret != "" {
			wsClient.SetBasicAuth(cpID, cfg.secret)
		}
		cp := ocpp16.NewChargePoint(cpID, nil, wsClient)
		cp.SetCoreHandler(handler)

		if err := cp.Start(targetURL); err != nil {
			slog.Warn("connect failed, retrying", "charger_id", cpID, "error", err)
			if !sleepCtx(ctx, 3*time.Second) {
				return
			}
			continue
		}

		bootConf, err := cp.BootNotification("SimEVSE-60", "DemoCharge")
		if err != nil {
			slog.Warn("boot notification failed", "charger_id", cpID, "error", err)
			cp.Stop()
			if !sleepCtx(ctx, 3*time.Second) {
				return
			}
			continue
		}
		if bootConf.Status != core.RegistrationStatusAccepted {
			slog.Error("boot rejected by gateway", "charger_id", cpID, "status", bootConf.Status)
			cp.Stop()
			if !sleepCtx(ctx, 10*time.Second) {
				return
			}
			continue
		}
		slog.Info("charger booted", "charger_id", cpID, "heartbeat_interval_s", bootConf.Interval)

		hbInterval := time.Duration(bootConf.Interval) * time.Second
		if hbInterval <= 0 {
			hbInterval = 30 * time.Second
		}

		sessionCtx, sessionCancel := context.WithCancel(ctx)
		var connWG sync.WaitGroup

		if !cfg.silent {
			connWG.Add(1)
			go func() {
				defer connWG.Done()
				t := time.NewTicker(hbInterval)
				defer t.Stop()
				for {
					select {
					case <-sessionCtx.Done():
						return
					case <-t.C:
						if _, err := cp.Heartbeat(); err != nil {
							slog.Warn("heartbeat failed", "charger_id", cpID, "error", err)
						}
					}
				}
			}()
		}

		_, _ = cp.StatusNotification(0, core.NoError, core.ChargePointStatusAvailable)
		for i := 1; i <= cfg.connectors; i++ {
			id := i
			connWG.Add(1)
			go func() {
				defer connWG.Done()
				runConnectorLoop(sessionCtx, cp, handler, id, cfg)
			}()
		}

		if cfg.dropInterval > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(cfg.dropInterval):
				slog.Info("simulating connection drop", "charger_id", cpID)
			}
		} else {
			<-ctx.Done()
		}

		sessionCancel()
		connWG.Wait()
		cp.Stop()

		if ctx.Err() != nil {
			return
		}
		if !sleepCtx(ctx, 2*time.Second) {
			return
		}
	}
}

func runConnectorLoop(ctx context.Context, cp ocpp16.ChargePoint, h *cpHandler, connID int, cfg simConfig) {
	rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(connID)*97))
	sendStatus := func(status core.ChargePointStatus, errCode core.ChargePointErrorCode, ts time.Time) {
		h.mu.Lock()
		h.connectors[connID].status = status
		h.mu.Unlock()
		_, err := cp.StatusNotification(connID, errCode, status, func(r *core.StatusNotificationRequest) {
			r.Timestamp = types.NewDateTime(ts)
		})
		if err != nil {
			slog.Warn("status notification failed", "charger_id", h.cpID, "connector", connID, "status", status, "error", err)
		}
	}

	sendStatus(core.ChargePointStatusAvailable, core.NoError, time.Now().UTC())

	for {
		if ctx.Err() != nil {
			return
		}

		if cfg.faultProb > 0 && rng.Float64() < cfg.faultProb {
			sendStatus(core.ChargePointStatusFaulted, core.GroundFailure, time.Now().UTC())
			if !sleepCtx(ctx, scaledDuration(10*time.Second, cfg.speed)) {
				return
			}
			sendStatus(core.ChargePointStatusAvailable, core.NoError, time.Now().UTC())
		}

		// Wait in Available or until RemoteStart arrives.
		h.mu.Lock()
		cs := h.connectors[connID]
		h.mu.Unlock()

		var startCmd *remoteStartCmd
		waitAvail := scaledDuration(time.Duration(10+rng.Intn(20))*time.Second, cfg.speed)
		select {
		case <-ctx.Done():
			return
		case cmd := <-cs.remoteStartCh:
			startCmd = &cmd
		case <-time.After(waitAvail):
		}

		if startCmd == nil {
			sendStatus(core.ChargePointStatusPreparing, core.NoError, time.Now().UTC())
			if cfg.outOfOrder {
				// Send an older timestamp to verify server monotonic status guard.
				_, _ = cp.StatusNotification(connID, core.NoError, core.ChargePointStatusAvailable, func(r *core.StatusNotificationRequest) {
					r.Timestamp = types.NewDateTime(time.Now().UTC().Add(-2 * time.Minute))
				})
			}

			waitPrep := scaledDuration(time.Duration(10+rng.Intn(20))*time.Second, cfg.speed)
			select {
			case <-ctx.Done():
				return
			case cmd := <-cs.remoteStartCh:
				startCmd = &cmd
			case <-time.After(waitPrep):
				if cfg.autoStart {
					startCmd = &remoteStartCmd{idTag: fmt.Sprintf("SIM-%s-%d", h.cpID, connID)}
				} else {
					sendStatus(core.ChargePointStatusAvailable, core.NoError, time.Now().UTC())
					continue
				}
			}
		}

		// Run charging transaction.
		startMeter := int(cs.meterWh)
		startConf, err := cp.StartTransaction(connID, startCmd.idTag, startMeter, types.NewDateTime(time.Now().UTC()))
		if err != nil || startConf.IdTagInfo.Status != types.AuthorizationStatusAccepted {
			slog.Warn("StartTransaction rejected", "charger_id", h.cpID, "connector", connID, "error", err)
			sendStatus(core.ChargePointStatusAvailable, core.NoError, time.Now().UTC())
			continue
		}

		txID := startConf.TransactionId
		h.mu.Lock()
		cs.transactionID = txID
		cs.idTag = startCmd.idTag
		cs.startedAt = time.Now().UTC()
		h.mu.Unlock()

		sendStatus(core.ChargePointStatusCharging, core.NoError, time.Now().UTC())

		sampleEvery := scaledDuration(10*time.Second, cfg.speed)
		if sampleEvery < 200*time.Millisecond {
			sampleEvery = 200 * time.Millisecond
		}
		maxChargeTime := scaledDuration(180*time.Second, cfg.speed)
		chargeTimer := time.NewTimer(maxChargeTime)
		meterTicker := time.NewTicker(sampleEvery)
		lastTick := time.Now()
		stopReason := core.ReasonLocal

	chargeLoop:
		for {
			select {
			case <-ctx.Done():
				chargeTimer.Stop()
				meterTicker.Stop()
				return
			case <-cs.remoteStopCh:
				stopReason = core.ReasonRemote
				break chargeLoop
			case <-chargeTimer.C:
				stopReason = core.ReasonEVDisconnected
				break chargeLoop
			case now := <-meterTicker.C:
				dtScaled := now.Sub(lastTick).Seconds() * cfg.speed
				elapsedScaled := now.Sub(cs.startedAt).Seconds() * cfg.speed
				lastTick = now

				pW := powerAt(cfg.maxPowerW, elapsedScaled)
				cs.meterWh += pW * dtScaled / 3600.0

				mv := types.MeterValue{
					Timestamp: types.NewDateTime(now.UTC()),
					SampledValue: []types.SampledValue{
						{
							Value:     fmt.Sprintf("%d", int(cs.meterWh)),
							Unit:      types.UnitOfMeasureWh,
							Measurand: types.MeasurandEnergyActiveImportRegister,
							Context:   types.ReadingContextSamplePeriodic,
							Location:  types.LocationOutlet,
						},
						{
							Value:     fmt.Sprintf("%.0f", pW),
							Unit:      types.UnitOfMeasureW,
							Measurand: types.MeasurandPowerActiveImport,
							Context:   types.ReadingContextSamplePeriodic,
							Location:  types.LocationOutlet,
						},
					},
				}
				if _, err := cp.MeterValues(connID, []types.MeterValue{mv}, func(r *core.MeterValuesRequest) {
					r.TransactionId = &txID
				}); err != nil {
					slog.Warn("MeterValues failed", "charger_id", h.cpID, "connector", connID, "error", err)
				}
			}
		}
		chargeTimer.Stop()
		meterTicker.Stop()

		sendStatus(core.ChargePointStatusFinishing, core.NoError, time.Now().UTC())
		_, _ = cp.StopTransaction(int(cs.meterWh), types.NewDateTime(time.Now().UTC()), txID, func(r *core.StopTransactionRequest) {
			r.Reason = stopReason
		})

		h.mu.Lock()
		cs.transactionID = 0
		cs.idTag = ""
		h.mu.Unlock()

		_ = sleepCtx(ctx, scaledDuration(5*time.Second, cfg.speed))
		sendStatus(core.ChargePointStatusAvailable, core.NoError, time.Now().UTC())
	}
}

func scaledDuration(d time.Duration, speed float64) time.Duration {
	res := time.Duration(float64(d) / speed)
	if res < 100*time.Millisecond {
		return 100 * time.Millisecond
	}
	return res
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
