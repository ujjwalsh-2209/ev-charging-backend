package chargers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

var (
	ErrChargerNotFound   = errors.New("charger not found")
	ErrConnectorNotFound = errors.New("connector not found")
)

type OfflineCharger struct {
	ID         int64
	ExternalID string
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) MarkOnline(ctx context.Context, externalID string, at time.Time) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		UPDATE chargers
		SET status = $2, last_heartbeat_at = $3, updated_at = now()
		WHERE external_id = $1
		RETURNING id`,
		externalID, ChargerStatusOnline, at,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrChargerNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("mark charger online: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateHeartbeat(ctx context.Context, externalID string, at time.Time) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		UPDATE chargers
		SET status = $2, last_heartbeat_at = $3, updated_at = now()
		WHERE external_id = $1
		RETURNING id`,
		externalID, ChargerStatusOnline, at,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrChargerNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("update heartbeat: %w", err)
	}
	return id, nil
}

// UpdateConnectorStatus applies status if at is not older than last_status_at.
// Returns updated=false without error when a stale out-of-order message arrives.
func (r *Repository) UpdateConnectorStatus(ctx context.Context, externalID string, connectorNumber int, status, errorCode string, at time.Time) (bool, error) {
	var updated bool
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if connectorNumber == 0 {
			// OCPP connectorId=0 refers to the charge point controller itself.
			var chargerID int64
			err := tx.QueryRow(ctx, `SELECT id FROM chargers WHERE external_id = $1`, externalID).Scan(&chargerID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrChargerNotFound
			}
			return err
		}

		var connectorID int64
		var lastAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT co.id, co.last_status_at
			FROM connectors co
			JOIN chargers ch ON ch.id = co.charger_id
			WHERE ch.external_id = $1 AND co.connector_number = $2
			FOR UPDATE OF co`,
			externalID, connectorNumber,
		).Scan(&connectorID, &lastAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConnectorNotFound
		}
		if err != nil {
			return fmt.Errorf("lock connector: %w", err)
		}

		if lastAt != nil && at.Before(*lastAt) {
			return nil
		}

		if _, err := tx.Exec(ctx, `
			UPDATE connectors
			SET status = $2, last_status_at = $3
			WHERE id = $1`,
			connectorID, status, at,
		); err != nil {
			return fmt.Errorf("update connector status: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO connector_status_history (connector_id, status, error_code, recorded_at)
			VALUES ($1, $2, $3, $4)`,
			connectorID, status, errorCode, at,
		); err != nil {
			return fmt.Errorf("insert status history: %w", err)
		}

		updated = true
		return nil
	})
	return updated, err
}

func (r *Repository) MarkStaleOffline(ctx context.Context, olderThan time.Time) ([]OfflineCharger, error) {
	var offline []OfflineCharger
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE chargers
			SET status = $1, updated_at = now()
			WHERE status = $2
			  AND (last_heartbeat_at IS NULL OR last_heartbeat_at < $3)
			RETURNING id, external_id`,
			ChargerStatusOffline, ChargerStatusOnline, olderThan,
		)
		if err != nil {
			return fmt.Errorf("mark stale chargers offline: %w", err)
		}
		defer rows.Close()

		var ids []int64
		for rows.Next() {
			var c OfflineCharger
			if err := rows.Scan(&c.ID, &c.ExternalID); err != nil {
				return fmt.Errorf("scan offline charger: %w", err)
			}
			offline = append(offline, c)
			ids = append(ids, c.ID)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}

		if _, err := tx.Exec(ctx, `
			UPDATE connectors
			SET status = $2, last_status_at = now()
			WHERE charger_id = ANY($1)
			  AND status NOT IN ($3, $4, $5, $6)`,
			ids, StatusUnavailable,
			StatusCharging, StatusSuspendedEV, StatusSuspendedEVSE, StatusFinishing,
		); err != nil {
			return fmt.Errorf("mark idle connectors unavailable: %w", err)
		}
		return nil
	})
	return offline, err
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*Charger, error) {
	ch := Charger{Connectors: []Connector{}}
	err := r.pool.QueryRow(ctx, `
		SELECT id, external_id, max_power_kw::float8, status
		FROM chargers
		WHERE id = $1`, id,
	).Scan(&ch.ID, &ch.ExternalID, &ch.MaxPowerKW, &ch.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrChargerNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get charger: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, connector_number, connector_type, power_kw::float8, vehicle_class, status
		FROM connectors
		WHERE charger_id = $1
		ORDER BY connector_number`, id)
	if err != nil {
		return nil, fmt.Errorf("get connectors: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var co Connector
		if err := rows.Scan(&co.ID, &co.Number, &co.Type, &co.PowerKW, &co.VehicleClass, &co.Status); err != nil {
			return nil, fmt.Errorf("scan connector: %w", err)
		}
		ch.Connectors = append(ch.Connectors, co)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate connectors: %w", err)
	}
	return &ch, nil
}
