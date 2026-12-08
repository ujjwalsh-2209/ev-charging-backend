package ocpp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/lorenzodonini/ocpp-go/ocpp1.6/core"
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/types"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
)

const (
	defaultHeartbeatIntervalSec = 30
	handlerTimeout              = 5 * time.Second
)

type ChargerLifecycle interface {
	ChargerBooted(ctx context.Context, externalID string, at time.Time) error
	Heartbeat(ctx context.Context, externalID string, at time.Time) error
	ConnectorStatus(ctx context.Context, externalID string, connector int, status, errorCode string, at time.Time) error
}

// TransactionHandler is implemented by the sessions service in stage 5.
type TransactionHandler interface {
	Authorize(ctx context.Context, chargerExt, idTag string) (bool, error)
	StartTransaction(ctx context.Context, chargerExt string, connector int, idTag string, meterStartWh int64, at time.Time) (int, bool, error)
	StopTransaction(ctx context.Context, chargerExt string, txID int, meterStopWh int64, reason string, at time.Time) error
}

type coreHandler struct {
	chargers   ChargerLifecycle
	bus        *events.Bus
	txHandler  TransactionHandler
	logFn      func(chargerExt, direction, action string, payload any)
	fallbackTx atomic.Int64
}

func (h *coreHandler) OnBootNotification(cpID string, req *core.BootNotificationRequest) (*core.BootNotificationConfirmation, error) {
	h.logFn(cpID, "in", core.BootNotificationFeatureName, req)

	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()

	now := time.Now().UTC()
	if err := h.chargers.ChargerBooted(ctx, cpID, now); err != nil {
		if errors.Is(err, chargers.ErrChargerNotFound) {
			slog.Warn("boot rejected for unknown charger", "charger_id", cpID)
			return core.NewBootNotificationConfirmation(types.NewDateTime(now), defaultHeartbeatIntervalSec, core.RegistrationStatusRejected), nil
		}
		slog.Error("boot notification failed", "charger_id", cpID, "error", err)
		return nil, err
	}
	return core.NewBootNotificationConfirmation(types.NewDateTime(now), defaultHeartbeatIntervalSec, core.RegistrationStatusAccepted), nil
}

func (h *coreHandler) OnHeartbeat(cpID string, req *core.HeartbeatRequest) (*core.HeartbeatConfirmation, error) {
	h.logFn(cpID, "in", core.HeartbeatFeatureName, req)

	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()

	now := time.Now().UTC()
	if err := h.chargers.Heartbeat(ctx, cpID, now); err != nil {
		slog.Error("heartbeat update failed", "charger_id", cpID, "error", err)
	}
	return core.NewHeartbeatConfirmation(types.NewDateTime(now)), nil
}

func (h *coreHandler) OnStatusNotification(cpID string, req *core.StatusNotificationRequest) (*core.StatusNotificationConfirmation, error) {
	h.logFn(cpID, "in", core.StatusNotificationFeatureName, req)

	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()

	at := time.Now().UTC()
	if req.Timestamp != nil && !req.Timestamp.IsZero() {
		at = req.Timestamp.Time.UTC()
	}

	mapped := MapStatus(string(req.Status))
	if err := h.chargers.ConnectorStatus(ctx, cpID, req.ConnectorId, mapped, string(req.ErrorCode), at); err != nil {
		if errors.Is(err, chargers.ErrChargerNotFound) || errors.Is(err, chargers.ErrConnectorNotFound) {
			slog.Warn("status notification for unknown target", "charger_id", cpID, "connector", req.ConnectorId, "status", mapped)
			return core.NewStatusNotificationConfirmation(), nil
		}
		slog.Error("status notification failed", "charger_id", cpID, "connector", req.ConnectorId, "error", err)
		return nil, err
	}
	return core.NewStatusNotificationConfirmation(), nil
}

func (h *coreHandler) OnAuthorize(cpID string, req *core.AuthorizeRequest) (*core.AuthorizeConfirmation, error) {
	h.logFn(cpID, "in", core.AuthorizeFeatureName, req)

	if h.txHandler == nil {
		status := types.AuthorizationStatusInvalid
		if req.IdTag != "" {
			status = types.AuthorizationStatusAccepted
		}
		return core.NewAuthorizationConfirmation(types.NewIdTagInfo(status)), nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()

	ok, err := h.txHandler.Authorize(ctx, cpID, req.IdTag)
	if err != nil {
		slog.Error("authorize failed", "charger_id", cpID, "error", err)
		return nil, err
	}
	status := types.AuthorizationStatusInvalid
	if ok {
		status = types.AuthorizationStatusAccepted
	}
	return core.NewAuthorizationConfirmation(types.NewIdTagInfo(status)), nil
}

func (h *coreHandler) OnStartTransaction(cpID string, req *core.StartTransactionRequest) (*core.StartTransactionConfirmation, error) {
	h.logFn(cpID, "in", core.StartTransactionFeatureName, req)

	at := time.Now().UTC()
	if req.Timestamp != nil && !req.Timestamp.IsZero() {
		at = req.Timestamp.Time.UTC()
	}

	if h.txHandler == nil {
		txID := int(h.fallbackTx.Add(1))
		return core.NewStartTransactionConfirmation(types.NewIdTagInfo(types.AuthorizationStatusAccepted), txID), nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()

	txID, ok, err := h.txHandler.StartTransaction(ctx, cpID, req.ConnectorId, req.IdTag, int64(req.MeterStart), at)
	if err != nil {
		slog.Error("start transaction failed", "charger_id", cpID, "connector", req.ConnectorId, "error", err)
		return nil, err
	}
	status := types.AuthorizationStatusInvalid
	if ok {
		status = types.AuthorizationStatusAccepted
	}
	return core.NewStartTransactionConfirmation(types.NewIdTagInfo(status), txID), nil
}

func (h *coreHandler) OnStopTransaction(cpID string, req *core.StopTransactionRequest) (*core.StopTransactionConfirmation, error) {
	h.logFn(cpID, "in", core.StopTransactionFeatureName, req)

	if h.txHandler == nil {
		return core.NewStopTransactionConfirmation(), nil
	}

	at := time.Now().UTC()
	if req.Timestamp != nil && !req.Timestamp.IsZero() {
		at = req.Timestamp.Time.UTC()
	}

	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()

	if err := h.txHandler.StopTransaction(ctx, cpID, req.TransactionId, int64(req.MeterStop), string(req.Reason), at); err != nil {
		slog.Error("stop transaction failed", "charger_id", cpID, "tx_id", req.TransactionId, "error", err)
		return nil, err
	}
	return core.NewStopTransactionConfirmation(), nil
}

func (h *coreHandler) OnMeterValues(cpID string, req *core.MeterValuesRequest) (*core.MeterValuesConfirmation, error) {
	h.logFn(cpID, "in", core.MeterValuesFeatureName, req)

	if h.bus != nil {
		var txID int64
		if req.TransactionId != nil {
			txID = int64(*req.TransactionId)
		}
		for _, mv := range req.MeterValue {
			at := time.Now().UTC()
			if mv.Timestamp != nil && !mv.Timestamp.IsZero() {
				at = mv.Timestamp.Time.UTC()
			}
			energyWh, powerW := extractMeterSample(mv.SampledValue)
			h.bus.Publish(events.Event{
				Type:              events.MeterValue,
				ChargerExternalID: cpID,
				ConnectorNumber:   req.ConnectorId,
				TransactionID:     txID,
				EnergyWh:          energyWh,
				PowerW:            powerW,
				At:                at,
			})
		}
	}
	return core.NewMeterValuesConfirmation(), nil
}

func (h *coreHandler) OnDataTransfer(cpID string, req *core.DataTransferRequest) (*core.DataTransferConfirmation, error) {
	h.logFn(cpID, "in", core.DataTransferFeatureName, req)
	return core.NewDataTransferConfirmation(core.DataTransferStatusAccepted), nil
}

func extractMeterSample(samples []types.SampledValue) (energyWh, powerW int64) {
	for _, sv := range samples {
		val, err := strconv.ParseFloat(sv.Value, 64)
		if err != nil {
			continue
		}
		switch sv.Measurand {
		case "", types.MeasurandEnergyActiveImportRegister, types.MeasurandEnergyActiveImportInterval:
			if sv.Unit == types.UnitOfMeasureKWh {
				val *= 1000
			}
			energyWh = int64(math.Round(val))
		case types.MeasurandPowerActiveImport:
			if sv.Unit == types.UnitOfMeasureKW {
				val *= 1000
			}
			powerW = int64(math.Round(val))
		}
	}
	return energyWh, powerW
}

func marshalPayload(v any) []byte {
	if v == nil {
		return []byte("{}")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}
