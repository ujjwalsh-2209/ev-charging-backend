package sessions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/billing"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/invoices"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/metrics"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/provider"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

const (
	defaultHoldPaise = 20000 // Rs 200
	commandTimeout   = 10 * time.Second
	autoStopPercent  = 95
)

// Wallet is the only thing sessions need from the money side. Stage 5 uses a
// no-op wallet; stage 6 swaps in the real ledger implementation.
type Wallet interface {
	Hold(ctx context.Context, tx pgx.Tx, userID, sessionID, amountPaise int64) error
	Capture(ctx context.Context, tx pgx.Tx, userID, sessionID, holdPaise, finalPaise int64) error
	Release(ctx context.Context, tx pgx.Tx, userID, sessionID, holdPaise int64) error
}

type TariffSource interface {
	Find(ctx context.Context, chargerID, stationID int64) (billing.Tariff, error)
}

type NoopWallet struct{}

func (NoopWallet) Hold(context.Context, pgx.Tx, int64, int64, int64) error { return nil }
func (NoopWallet) Capture(context.Context, pgx.Tx, int64, int64, int64, int64) error {
	return nil
}
func (NoopWallet) Release(context.Context, pgx.Tx, int64, int64, int64) error { return nil }

type ServiceConfig struct {
	Pool      *pgxpool.Pool
	Repo      *Repository
	Wallet    Wallet
	Tariffs   TariffSource
	Provider  provider.ChargerProvider
	Hub       Hub
	HoldPaise int64
}

type Service struct {
	pool      *pgxpool.Pool
	repo      *Repository
	wallet    Wallet
	tariffs   TariffSource
	provider  provider.ChargerProvider
	hub       Hub
	holdPaise int64
}

func NewService(cfg ServiceConfig) *Service {
	if cfg.Repo == nil {
		cfg.Repo = NewRepository(cfg.Pool)
	}
	if cfg.Wallet == nil {
		cfg.Wallet = NoopWallet{}
	}
	if cfg.HoldPaise <= 0 {
		cfg.HoldPaise = defaultHoldPaise
	}
	return &Service{
		pool:      cfg.Pool,
		repo:      cfg.Repo,
		wallet:    cfg.Wallet,
		tariffs:   cfg.Tariffs,
		provider:  cfg.Provider,
		hub:       cfg.Hub,
		holdPaise: cfg.HoldPaise,
	}
}

func newIDTag() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate id tag: %w", err)
	}
	return "S-" + strings.ToUpper(hex.EncodeToString(b)), nil
}

// detachedWithTimeout keeps side effects (charger commands and failure cleanup)
// running even when the client disconnects and cancels the request context.
func detachedWithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), commandTimeout)
}

// Start creates a session, holds money (stage 6), and asks the charger to start.
// It is idempotent per (user, Idempotency-Key).
func (s *Service) Start(ctx context.Context, userID, connectorID int64, idempotencyKey string) (*Session, error) {
	if idempotencyKey == "" {
		return nil, ErrIdempotencyKeyRequired
	}

	// Fast path for normal retries.
	if existing, err := s.repo.GetByUserAndKey(ctx, userID, idempotencyKey); err == nil {
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	conn, err := s.repo.GetConnector(ctx, connectorID)
	if err != nil {
		return nil, err
	}
	if conn.ChargerStatus != chargers.ChargerStatusOnline ||
		(conn.ConnectorStatus != chargers.StatusAvailable && conn.ConnectorStatus != chargers.StatusPreparing) {
		return nil, ErrConnectorUnavailable
	}

	tariff, err := s.tariffs.Find(ctx, conn.ChargerID, conn.StationID)
	if err != nil {
		return nil, fmt.Errorf("find tariff: %w", err)
	}

	idTag, err := newIDTag()
	if err != nil {
		return nil, err
	}

	var (
		session  *Session
		existing *Session
	)
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		txRepo := NewRepository(tx)

		// A concurrent request with the same key may have committed while we
		// waited, so check again inside the transaction.
		if got, err := txRepo.GetByUserAndKey(ctx, userID, idempotencyKey); err == nil {
			existing = got
			return nil
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}

		locked, err := txRepo.LockConnector(ctx, connectorID)
		if err != nil {
			return err
		}
		if locked.ChargerStatus != chargers.ChargerStatusOnline ||
			(locked.ConnectorStatus != chargers.StatusAvailable && locked.ConnectorStatus != chargers.StatusPreparing) {
			return ErrConnectorUnavailable
		}

		session, err = txRepo.Insert(ctx, CreateParams{
			UserID:          userID,
			ConnectorID:     connectorID,
			IDTag:           idTag,
			IdempotencyKey:  idempotencyKey,
			Tariff:          tariff,
			HoldAmountPaise: s.holdPaise,
		})
		if err != nil {
			return err
		}
		if err := s.wallet.Hold(ctx, tx, userID, session.ID, s.holdPaise); err != nil {
			if errors.Is(err, wallet.ErrInsufficientBalance) {
				return ErrInsufficientBalance
			}
			return err
		}
		return nil
	})
	if err != nil {
		// A concurrent request with the same key can surface as either unique
		// violation (it won the race), so resolve both by looking the session up.
		if errors.Is(err, errDuplicateIdempotency) || errors.Is(err, ErrConnectorBusy) {
			if got, lookupErr := s.repo.GetByUserAndKey(ctx, userID, idempotencyKey); lookupErr == nil {
				return got, nil
			}
		}
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	if err := s.repo.Transition(ctx, session.ID, StatusPending, StatusStarting); err != nil {
		cleanupCtx, cancel := detachedWithTimeout(ctx)
		defer cancel()
		_ = s.failStart(cleanupCtx, session, "could not move session to starting")
		metrics.SessionsFailed.Inc()
		return nil, err
	}
	session.Status = StatusStarting

	startCtx, cancel := detachedWithTimeout(ctx)
	defer cancel()
	if err := s.provider.StartSession(startCtx, provider.StartRequest{
		ChargerExternalID: conn.ChargerExternalID,
		ConnectorNumber:   conn.ConnectorNumber,
		IDTag:             idTag,
	}); err != nil {
		// Cleanup must run even if the client has gone away.
		cleanupCtx, cleanupCancel := detachedWithTimeout(ctx)
		defer cleanupCancel()
		_ = s.failStart(cleanupCtx, session, "charger rejected start")
		metrics.SessionsFailed.Inc()
		return nil, fmt.Errorf("%w: %v", ErrProviderFailed, err)
	}
	metrics.SessionsStarted.Inc()
	return session, nil
}

func (s *Service) failStart(ctx context.Context, session *Session, reason string) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		txRepo := NewRepository(tx)
		_ = txRepo.Fail(ctx, session.ID, reason)
		return s.wallet.Release(ctx, tx, session.UserID, session.ID, session.HoldAmountPaise)
	})
}

// FailStuckStart closes a session that never became active (the charger did not
// answer StartTransaction) and releases its hold. It is safe to call twice.
func (s *Service) FailStuckStart(ctx context.Context, sessionID int64) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		txRepo := NewRepository(tx)
		session, err := txRepo.GetByIDForUpdate(ctx, sessionID)
		if err != nil {
			return err
		}
		if session.Status != StatusPending && session.Status != StatusStarting {
			return nil
		}
		if err := txRepo.Fail(ctx, sessionID, "stuck_start"); err != nil {
			return err
		}
		if err := s.wallet.Release(ctx, tx, session.UserID, sessionID, session.HoldAmountPaise); err != nil {
			return err
		}
		return nil
	})
}

// ForceClose closes a live session whose charger stopped reporting. It uses the
// last meter reading and reuses the normal completion path, so billing, capture
// and the invoice are identical to a charger-initiated stop.
func (s *Service) ForceClose(ctx context.Context, sessionID int64, reason string) error {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return err
	}
	if !session.Status.IsLive() {
		return nil
	}
	meterStop := int64(0)
	if session.StartMeterWh != nil {
		meterStop = *session.StartMeterWh
	}
	readings, err := s.repo.ListMeterValues(ctx, sessionID)
	if err != nil {
		return err
	}
	if len(readings) > 0 {
		meterStop = readings[len(readings)-1].EnergyWh
	}
	if err := s.StopTransaction(ctx, session.ChargerExternalID, int(sessionID), meterStop, reason, time.Now().UTC()); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}

func (s *Service) Get(ctx context.Context, userID, sessionID int64) (*Session, error) {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.UserID != userID {
		// Do not reveal that another user's session exists.
		return nil, ErrNotFound
	}

	if session.Status.IsLive() {
		readings, err := s.readings(ctx, s.repo, session)
		if err != nil {
			return nil, err
		}
		bill := billing.Calculate(billing.Input{Tariff: session.Tariff, Readings: readings})
		session.EnergyWh = bill.EnergyWh
		session.CurrentCostPaise = bill.TotalPaise
	} else {
		session.CurrentCostPaise = session.AmountPaise
	}
	return session, nil
}

func (s *Service) List(ctx context.Context, userID int64, limit int) ([]Session, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.ListByUser(ctx, userID, limit)
}

// Stop asks the charger to stop an active session. The final bill is produced
// when the charger sends StopTransaction.
func (s *Service) Stop(ctx context.Context, userID, sessionID int64) (*Session, error) {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.UserID != userID {
		return nil, ErrNotFound
	}
	if session.Status != StatusActive {
		return nil, ErrInvalidState
	}
	if err := s.repo.Transition(ctx, session.ID, StatusActive, StatusStopping); err != nil {
		return nil, err
	}
	session.Status = StatusStopping

	stopCtx, cancel := detachedWithTimeout(ctx)
	defer cancel()
	if err := s.provider.StopSession(stopCtx, provider.StopRequest{
		ChargerExternalID: session.ChargerExternalID,
		TransactionID:     session.ID,
	}); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProviderFailed, err)
	}
	return session, nil
}

// Authorize is called by the OCPP gateway before/with StartTransaction.
func (s *Service) Authorize(ctx context.Context, chargerExternalID, idTag string) (bool, error) {
	session, err := s.repo.GetByIDTag(ctx, idTag)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if session.ChargerExternalID != chargerExternalID {
		return false, nil
	}
	return session.Status == StatusPending || session.Status == StatusStarting || session.Status == StatusActive, nil
}

// StartTransaction is the charger confirming that energy is flowing. The OCPP
// transaction id we hand back is simply the session id.
func (s *Service) StartTransaction(ctx context.Context, chargerExternalID string, connector int, idTag string, meterStartWh int64, at time.Time) (int, bool, error) {
	session, err := s.repo.GetByIDTag(ctx, idTag)
	if errors.Is(err, ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if session.ChargerExternalID != chargerExternalID || session.ConnectorNumber != connector {
		return 0, false, nil
	}
	if session.Status == StatusActive && session.StartMeterWh != nil {
		return int(session.ID), true, nil // duplicate message from a retrying charger
	}
	if session.Status != StatusPending && session.Status != StatusStarting {
		return 0, false, nil
	}

	updated, err := s.repo.MarkActive(ctx, session.ID, meterStartWh, at)
	if err != nil {
		return 0, false, err
	}
	if updated == 0 {
		// Another goroutine completed the same transition; reload to check.
		current, err := s.repo.GetByID(ctx, session.ID)
		if err != nil {
			return 0, false, err
		}
		if current.Status != StatusActive {
			return 0, false, nil
		}
	}
	return int(session.ID), true, nil
}

// RecordMeterValue stores one reading, recomputes the running bill, and asks the
// charger to stop if the held amount would be exceeded.
func (s *Service) RecordMeterValue(ctx context.Context, sessionID int64, at time.Time, energyWh, powerW int64) error {
	if sessionID <= 0 {
		return nil
	}
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return err
	}
	if !session.Status.IsLive() {
		return nil
	}
	if err := s.repo.InsertMeterValue(ctx, sessionID, at, energyWh, powerW); err != nil {
		return err
	}

	readings, err := s.readings(ctx, s.repo, session)
	if err != nil {
		return err
	}
	bill := billing.Calculate(billing.Input{Tariff: session.Tariff, Readings: readings})
	if s.hub != nil {
		s.hub.Publish(sessionID, Update{
			SessionID: sessionID,
			Status:    session.Status,
			EnergyWh:  bill.EnergyWh,
			PowerW:    powerW,
			CostPaise: bill.TotalPaise,
			At:        at,
		})
	}

	if session.Status == StatusActive && session.HoldAmountPaise > 0 &&
		bill.TotalPaise >= session.HoldAmountPaise*autoStopPercent/100 {
		if _, err := s.Stop(ctx, session.UserID, session.ID); err != nil && !errors.Is(err, ErrInvalidState) {
			slog.Warn("auto-stop failed", "session_id", session.ID, "error", err)
		}
	}
	return nil
}

// StopTransaction finishes a session: compute the final bill, capture or release
// the hold, write the invoice, all in a single transaction.
func (s *Service) StopTransaction(ctx context.Context, chargerExternalID string, transactionID int, meterStopWh int64, reason string, at time.Time) error {
	var final *Session
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		txRepo := NewRepository(tx)

		session, err := txRepo.GetByIDForUpdate(ctx, int64(transactionID))
		if err != nil {
			return err
		}
		if session.ChargerExternalID != chargerExternalID {
			return ErrNotFound
		}
		if session.Status == StatusCompleted || session.Status == StatusFailed {
			return nil // duplicate StopTransaction
		}
		if !session.Status.IsLive() {
			return nil
		}

		stored, err := txRepo.ListMeterValues(ctx, session.ID)
		if err != nil {
			return err
		}
		readings := appendFinalReading(buildReadings(session, stored), at, meterStopWh)
		bill := billing.Calculate(billing.Input{Tariff: session.Tariff, Readings: readings})
		if session.HoldAmountPaise > 0 {
			bill = billing.Settle(bill, session.HoldAmountPaise)
		}

		amount := bill.TotalPaise
		if amount > 0 {
			if err := s.wallet.Capture(ctx, tx, session.UserID, session.ID, session.HoldAmountPaise, amount); err != nil {
				return err
			}
		} else {
			if err := s.wallet.Release(ctx, tx, session.UserID, session.ID, session.HoldAmountPaise); err != nil {
				return err
			}
		}

		if err := txRepo.Complete(ctx, session.ID, meterStopWh, bill.EnergyWh, amount, reason, at); err != nil {
			return err
		}

		if _, err := invoices.NewRepository(tx).Create(ctx, invoices.CreateParams{
			SessionID:     session.ID,
			UserID:        session.UserID,
			SubtotalPaise: bill.SubtotalPaise,
			TaxPaise:      bill.TaxPaise,
			TotalPaise:    bill.TotalPaise,
			LineItems:     bill.Lines,
			At:            at,
		}); err != nil {
			return err
		}

		session.Status = StatusCompleted
		session.StopMeterWh = &meterStopWh
		session.EnergyWh = bill.EnergyWh
		session.AmountPaise = amount
		session.EndedAt = &at
		session.StopReason = reason
		final = session
		return nil
	})
	if err != nil {
		return err
	}
	if final != nil {
		metrics.SessionsCompleted.Inc()
	}
	if final != nil && s.hub != nil {
		s.hub.Publish(final.ID, Update{
			SessionID: final.ID,
			Status:    final.Status,
			EnergyWh:  final.EnergyWh,
			CostPaise: final.AmountPaise,
			At:        at,
		})
	}
	return nil
}

func (s *Service) readings(ctx context.Context, repo *Repository, session *Session) ([]billing.Reading, error) {
	stored, err := repo.ListMeterValues(ctx, session.ID)
	if err != nil {
		return nil, err
	}
	return buildReadings(session, stored), nil
}

func buildReadings(session *Session, stored []billing.Reading) []billing.Reading {
	readings := make([]billing.Reading, 0, len(stored)+1)
	if session.StartMeterWh != nil {
		startedAt := session.CreatedAt
		if session.StartedAt != nil {
			startedAt = *session.StartedAt
		}
		readings = append(readings, billing.Reading{At: startedAt, EnergyWh: *session.StartMeterWh})
	}
	return append(readings, stored...)
}

func appendFinalReading(readings []billing.Reading, at time.Time, finalWh int64) []billing.Reading {
	if len(readings) == 0 {
		return []billing.Reading{{At: at, EnergyWh: finalWh}}
	}
	last := readings[len(readings)-1]
	if finalWh <= last.EnergyWh {
		return readings
	}
	if !at.After(last.At) {
		at = last.At
	}
	return append(readings, billing.Reading{At: at, EnergyWh: finalWh})
}
