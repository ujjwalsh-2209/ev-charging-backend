package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/billing"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

var errDuplicateIdempotency = errors.New("duplicate idempotency key")

type Repository struct {
	db database.DBTX
}

func NewRepository(db database.DBTX) *Repository {
	return &Repository{db: db}
}

type rowScanner interface {
	Scan(dest ...any) error
}

const sessionSelect = `
	SELECT s.id, s.user_id, s.connector_id, s.status, s.id_tag,
	       s.start_meter_wh, s.stop_meter_wh, s.energy_wh,
	       s.tariff_snapshot, s.hold_amount_paise, s.amount_paise,
	       s.started_at, s.ended_at, s.stop_reason, s.failure_reason, s.created_at,
	       ch.external_id, co.connector_number
	FROM sessions s
	JOIN connectors co ON co.id = s.connector_id
	JOIN chargers ch ON ch.id = co.charger_id`

func scanSession(row rowScanner) (*Session, error) {
	var (
		s        Session
		snapshot []byte
	)
	if err := row.Scan(
		&s.ID, &s.UserID, &s.ConnectorID, &s.Status, &s.IDTag,
		&s.StartMeterWh, &s.StopMeterWh, &s.EnergyWh,
		&snapshot, &s.HoldAmountPaise, &s.AmountPaise,
		&s.StartedAt, &s.EndedAt, &s.StopReason, &s.FailureReason, &s.CreatedAt,
		&s.ChargerExternalID, &s.ConnectorNumber,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(snapshot, &s.Tariff); err != nil {
		return nil, fmt.Errorf("decode tariff snapshot: %w", err)
	}
	return &s, nil
}

func (r *Repository) GetConnector(ctx context.Context, connectorID int64) (*ConnectorInfo, error) {
	var info ConnectorInfo
	err := r.db.QueryRow(ctx, `
		SELECT ch.id, ch.status, ch.external_id, ch.station_id, co.connector_number, co.status
		FROM connectors co
		JOIN chargers ch ON ch.id = co.charger_id
		WHERE co.id = $1`, connectorID,
	).Scan(&info.ChargerID, &info.ChargerStatus, &info.ChargerExternalID, &info.StationID, &info.ConnectorNumber, &info.ConnectorStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConnectorNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get connector: %w", err)
	}
	return &info, nil
}

// LockConnector locks the connector row for the duration of a transaction so
// two users cannot both pass the "is it free?" check.
func (r *Repository) LockConnector(ctx context.Context, connectorID int64) (*ConnectorInfo, error) {
	var info ConnectorInfo
	err := r.db.QueryRow(ctx, `
		SELECT ch.id, ch.status, ch.external_id, ch.station_id, co.connector_number, co.status
		FROM connectors co
		JOIN chargers ch ON ch.id = co.charger_id
		WHERE co.id = $1
		FOR UPDATE OF co`, connectorID,
	).Scan(&info.ChargerID, &info.ChargerStatus, &info.ChargerExternalID, &info.StationID, &info.ConnectorNumber, &info.ConnectorStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConnectorNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock connector: %w", err)
	}
	return &info, nil
}

func (r *Repository) Insert(ctx context.Context, p CreateParams) (*Session, error) {
	snapshot, err := json.Marshal(p.Tariff)
	if err != nil {
		return nil, fmt.Errorf("encode tariff snapshot: %w", err)
	}

	s := Session{
		UserID:          p.UserID,
		ConnectorID:     p.ConnectorID,
		Status:          StatusPending,
		IDTag:           p.IDTag,
		Tariff:          p.Tariff,
		HoldAmountPaise: p.HoldAmountPaise,
	}
	err = r.db.QueryRow(ctx, `
		INSERT INTO sessions (user_id, connector_id, status, id_tag, idempotency_key, tariff_snapshot, hold_amount_paise)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
		RETURNING id, created_at`,
		p.UserID, p.ConnectorID, StatusPending, p.IDTag, p.IdempotencyKey, string(snapshot), p.HoldAmountPaise,
	).Scan(&s.ID, &s.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch {
			case pgErr.ConstraintName == "uniq_active_session_per_connector":
				return nil, ErrConnectorBusy
			case strings.Contains(pgErr.ConstraintName, "idempotency"):
				return nil, errDuplicateIdempotency
			}
		}
		return nil, fmt.Errorf("insert session: %w", err)
	}
	return &s, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*Session, error) {
	s, err := scanSession(r.db.QueryRow(ctx, sessionSelect+` WHERE s.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	return s, nil
}

func (r *Repository) GetByIDForUpdate(ctx context.Context, id int64) (*Session, error) {
	s, err := scanSession(r.db.QueryRow(ctx, sessionSelect+` WHERE s.id = $1 FOR UPDATE OF s`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session for update: %w", err)
	}
	return s, nil
}

func (r *Repository) GetByIDTag(ctx context.Context, idTag string) (*Session, error) {
	s, err := scanSession(r.db.QueryRow(ctx, sessionSelect+` WHERE s.id_tag = $1`, idTag))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session by id tag: %w", err)
	}
	return s, nil
}

func (r *Repository) GetByUserAndKey(ctx context.Context, userID int64, key string) (*Session, error) {
	s, err := scanSession(r.db.QueryRow(ctx, sessionSelect+` WHERE s.user_id = $1 AND s.idempotency_key = $2`, userID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session by idempotency key: %w", err)
	}
	return s, nil
}

func (r *Repository) ListByUser(ctx context.Context, userID int64, limit int) ([]Session, error) {
	rows, err := r.db.Query(ctx, sessionSelect+`
		WHERE s.user_id = $1
		ORDER BY s.created_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	out := []Session{}
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *Repository) Transition(ctx context.Context, id int64, from, to Status) error {
	if !CanTransition(from, to) {
		return ErrInvalidState
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE sessions
		SET status = $3, updated_at = now()
		WHERE id = $1 AND status = $2`, id, from, to)
	if err != nil {
		return fmt.Errorf("transition session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

// MarkActive is a compare-and-set: it succeeds only while the session is still
// pending or starting, so a duplicate StartTransaction cannot move it twice.
func (r *Repository) MarkActive(ctx context.Context, id, meterStart int64, at time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE sessions
		SET status = $2, start_meter_wh = $3, started_at = $4, updated_at = now()
		WHERE id = $1 AND status IN ($5, $6)`,
		id, StatusActive, meterStart, at, StatusPending, StatusStarting)
	if err != nil {
		return 0, fmt.Errorf("mark session active: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) InsertMeterValue(ctx context.Context, sessionID int64, at time.Time, energyWh, powerW int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO meter_values (session_id, recorded_at, energy_wh, power_w)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (session_id, recorded_at) DO NOTHING`,
		sessionID, at, energyWh, powerW)
	if err != nil {
		return fmt.Errorf("insert meter value: %w", err)
	}
	return nil
}

func (r *Repository) ListMeterValues(ctx context.Context, sessionID int64) ([]billing.Reading, error) {
	rows, err := r.db.Query(ctx, `
		SELECT recorded_at, energy_wh
		FROM meter_values
		WHERE session_id = $1
		ORDER BY recorded_at`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list meter values: %w", err)
	}
	defer rows.Close()

	out := []billing.Reading{}
	for rows.Next() {
		var reading billing.Reading
		if err := rows.Scan(&reading.At, &reading.EnergyWh); err != nil {
			return nil, fmt.Errorf("scan meter value: %w", err)
		}
		out = append(out, reading)
	}
	return out, rows.Err()
}

func (r *Repository) Complete(ctx context.Context, id, stopMeter, energy, amount int64, reason string, at time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sessions
		SET status = $2, stop_meter_wh = $3, energy_wh = $4, amount_paise = $5,
		    stop_reason = $6, ended_at = $7, updated_at = now()
		WHERE id = $1`,
		id, StatusCompleted, stopMeter, energy, amount, reason, at)
	if err != nil {
		return fmt.Errorf("complete session: %w", err)
	}
	return nil
}

func (r *Repository) Fail(ctx context.Context, id int64, reason string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE sessions
		SET status = $2, failure_reason = $3, ended_at = now(), updated_at = now()
		WHERE id = $1 AND status IN ($4, $5, $6, $7)`,
		id, StatusFailed, reason, StatusPending, StatusStarting, StatusActive, StatusStopping)
	if err != nil {
		return fmt.Errorf("fail session: %w", err)
	}
	return nil
}

// ListStuckStarts returns sessions that have been waiting for the charger to
// confirm StartTransaction for too long.
func (r *Repository) ListStuckStarts(ctx context.Context, olderThan time.Time) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id FROM sessions
		WHERE status IN ($1, $2) AND created_at < $3
		ORDER BY id
		LIMIT 200`, StatusPending, StatusStarting, olderThan)
	if err != nil {
		return nil, fmt.Errorf("list stuck starts: %w", err)
	}
	defer rows.Close()
	return scanIDs(rows)
}

// ListSilentSessions returns live sessions with no meter value for too long.
func (r *Repository) ListSilentSessions(ctx context.Context, silentBefore time.Time) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id FROM sessions s
		WHERE s.status IN ($1, $2)
		  AND COALESCE((SELECT max(recorded_at) FROM meter_values m WHERE m.session_id = s.id),
		               s.started_at, s.created_at) < $3
		ORDER BY s.id
		LIMIT 200`, StatusActive, StatusStopping, silentBefore)
	if err != nil {
		return nil, fmt.Errorf("list silent sessions: %w", err)
	}
	defer rows.Close()
	return scanIDs(rows)
}

func scanIDs(rows pgx.Rows) ([]int64, error) {
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
