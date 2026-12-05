package stations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

var ErrNotFound = errors.New("station not found")

type Repository struct {
	db database.DBTX
}

func NewRepository(db database.DBTX) *Repository {
	return &Repository{db: db}
}

const searchSQL = `
SELECT t.id, t.name, t.address, t.city, t.state, t.latitude, t.longitude, t.operator_name,
       t.distance_km, COALESCE(c.total, 0), COALESCE(c.available, 0)
FROM (
    SELECT s.id, s.name, s.address, s.city, s.state, s.latitude, s.longitude, s.operator_name,
           6371 * acos(LEAST(1,
               cos(radians($1::float8)) * cos(radians(s.latitude)) * cos(radians(s.longitude) - radians($2::float8))
             + sin(radians($1::float8)) * sin(radians(s.latitude)))) AS distance_km
    FROM stations s
    WHERE s.is_active
      AND s.latitude  BETWEEN $3::float8 AND $4::float8
      AND s.longitude BETWEEN $5::float8 AND $6::float8
) t
LEFT JOIN LATERAL (
    SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE co.status = 'available') AS available
    FROM chargers ch
    JOIN connectors co ON co.charger_id = ch.id
    WHERE ch.station_id = t.id
      AND ($7::text = '' OR co.connector_type = $7::text)
      AND ($8::text = '' OR co.vehicle_class = $8::text)
) c ON TRUE
WHERE t.distance_km <= $9::float8
  AND (($7::text = '' AND $8::text = '') OR COALESCE(c.total, 0) > 0)
ORDER BY t.distance_km
LIMIT $10`

func (r *Repository) Search(ctx context.Context, p SearchParams, box BoundingBox) ([]Summary, error) {
	rows, err := r.db.Query(ctx, searchSQL,
		p.Lat, p.Lng,
		box.MinLat, box.MaxLat, box.MinLng, box.MaxLng,
		p.ConnectorType, p.VehicleClass,
		p.RadiusKm, p.Limit,
	)
	if err != nil {
		return nil, fmt.Errorf("search stations: %w", err)
	}
	defer rows.Close()

	out := []Summary{}
	for rows.Next() {
		var s Summary
		if err := rows.Scan(
			&s.ID, &s.Name, &s.Address, &s.City, &s.State,
			&s.Latitude, &s.Longitude, &s.OperatorName,
			&s.DistanceKm, &s.TotalConnectors, &s.AvailableConnectors,
		); err != nil {
			return nil, fmt.Errorf("scan station: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*Station, error) {
	s := Station{
		Amenities: []string{},
		Chargers:  []chargers.Charger{},
	}
	err := r.db.QueryRow(ctx, `
		SELECT id, name, address, city, state, pincode, latitude, longitude, operator_name, amenities
		FROM stations
		WHERE id = $1 AND is_active`, id).
		Scan(&s.ID, &s.Name, &s.Address, &s.City, &s.State, &s.Pincode, &s.Latitude, &s.Longitude, &s.OperatorName, &s.Amenities)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get station: %w", err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT ch.id, ch.external_id, ch.max_power_kw::float8, ch.status,
		       co.id, co.connector_number, co.connector_type, co.power_kw::float8, co.vehicle_class, co.status
		FROM chargers ch
		JOIN connectors co ON co.charger_id = ch.id
		WHERE ch.station_id = $1
		ORDER BY ch.id, co.connector_number`, id)
	if err != nil {
		return nil, fmt.Errorf("get station chargers: %w", err)
	}
	defer rows.Close()

	byID := map[int64]int{}
	for rows.Next() {
		var ch chargers.Charger
		var co chargers.Connector
		if err := rows.Scan(
			&ch.ID, &ch.ExternalID, &ch.MaxPowerKW, &ch.Status,
			&co.ID, &co.Number, &co.Type, &co.PowerKW, &co.VehicleClass, &co.Status,
		); err != nil {
			return nil, fmt.Errorf("scan charger: %w", err)
		}
		pos, seen := byID[ch.ID]
		if !seen {
			ch.Connectors = []chargers.Connector{}
			s.Chargers = append(s.Chargers, ch)
			pos = len(s.Chargers) - 1
			byID[ch.ID] = pos
		}
		s.Chargers[pos].Connectors = append(s.Chargers[pos].Connectors, co)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate station chargers: %w", err)
	}
	return &s, nil
}
