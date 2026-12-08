package tariffs

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/billing"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

var ErrNotFound = errors.New("applicable tariff not found")

type Repository struct {
	db database.DBTX
}

func NewRepository(db database.DBTX) *Repository {
	return &Repository{db: db}
}

// Find loads the most specific active tariff for a charger: charger scope first,
// then station, then global.
func (r *Repository) Find(ctx context.Context, chargerID, stationID int64) (billing.Tariff, error) {
	var (
		id     int64
		tariff billing.Tariff
	)

	err := r.db.QueryRow(ctx, `
		SELECT id, default_price_per_kwh_paise, service_fee_paise,
		       idle_fee_per_min_paise, idle_grace_min, gst_percent
		FROM tariffs
		WHERE ((scope = 'charger' AND scope_id = $1) OR (scope = 'station' AND scope_id = $2) OR scope = 'global')
		  AND valid_from <= now()
		  AND (valid_to IS NULL OR valid_to > now())
		ORDER BY CASE scope WHEN 'charger' THEN 1 WHEN 'station' THEN 2 ELSE 3 END,
		         valid_from DESC
		LIMIT 1`,
		chargerID, stationID,
	).Scan(
		&id,
		&tariff.DefaultPricePerKWhPaise,
		&tariff.ServiceFeePaise,
		&tariff.IdleFeePerMinPaise,
		&tariff.IdleGraceMin,
		&tariff.GSTPercent,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return billing.Tariff{}, ErrNotFound
	}
	if err != nil {
		return billing.Tariff{}, fmt.Errorf("find tariff: %w", err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT start_minute, end_minute, price_per_kwh_paise
		FROM tariff_rules
		WHERE tariff_id = $1
		ORDER BY start_minute`, id)
	if err != nil {
		return billing.Tariff{}, fmt.Errorf("find tariff rules: %w", err)
	}
	defer rows.Close()

	tariff.Rules = []billing.Rule{}
	for rows.Next() {
		var rule billing.Rule
		if err := rows.Scan(&rule.StartMinute, &rule.EndMinute, &rule.PricePerKWhPaise); err != nil {
			return billing.Tariff{}, fmt.Errorf("scan tariff rule: %w", err)
		}
		tariff.Rules = append(tariff.Rules, rule)
	}
	if err := rows.Err(); err != nil {
		return billing.Tariff{}, fmt.Errorf("iterate tariff rules: %w", err)
	}
	return tariff, nil
}
