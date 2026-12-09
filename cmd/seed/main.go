package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

type seedFile struct {
	Provider struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"provider"`
	Stations []seedStation `json:"stations"`
}

type seedStation struct {
	Name         string        `json:"name"`
	Address      string        `json:"address"`
	City         string        `json:"city"`
	State        string        `json:"state"`
	Pincode      string        `json:"pincode"`
	Latitude     float64       `json:"latitude"`
	Longitude    float64       `json:"longitude"`
	OperatorName string        `json:"operator_name"`
	Amenities    []string      `json:"amenities"`
	Chargers     []seedCharger `json:"chargers"`
}

type seedCharger struct {
	ExternalID string          `json:"external_id"`
	MaxPowerKW float64         `json:"max_power_kw"`
	Connectors []seedConnector `json:"connectors"`
}

type seedConnector struct {
	Number       int     `json:"number"`
	Type         string  `json:"type"`
	PowerKW      float64 `json:"power_kw"`
	VehicleClass string  `json:"vehicle_class"`
}

func main() {
	if err := run(); err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	path := flag.String("file", "seed/stations.json", "path to the seed file")
	flag.Parse()

	data, err := os.ReadFile(*path)
	if err != nil {
		return fmt.Errorf("read seed file: %w", err)
	}
	var sf seedFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return fmt.Errorf("parse seed file: %w", err)
	}
	if sf.Provider.Name == "" || sf.Provider.Type == "" {
		return fmt.Errorf("seed file missing provider name or type")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()

	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var providerID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO providers (name, type) VALUES ($1, $2)
			ON CONFLICT (name) DO UPDATE SET type = EXCLUDED.type
			RETURNING id`, sf.Provider.Name, sf.Provider.Type,
		).Scan(&providerID); err != nil {
			return fmt.Errorf("upsert provider: %w", err)
		}

		for _, st := range sf.Stations {
			amenities := st.Amenities
			if amenities == nil {
				amenities = []string{}
			}
			var stationID int64
			if err := tx.QueryRow(ctx, `
				INSERT INTO stations (name, address, city, state, pincode, latitude, longitude, operator_name, amenities)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (name, city) DO UPDATE SET
				    address = EXCLUDED.address,
				    state = EXCLUDED.state,
				    pincode = EXCLUDED.pincode,
				    latitude = EXCLUDED.latitude,
				    longitude = EXCLUDED.longitude,
				    operator_name = EXCLUDED.operator_name,
				    amenities = EXCLUDED.amenities,
				    updated_at = now()
				RETURNING id`,
				st.Name, st.Address, st.City, st.State, st.Pincode,
				st.Latitude, st.Longitude, st.OperatorName, amenities,
			).Scan(&stationID); err != nil {
				return fmt.Errorf("upsert station %q: %w", st.Name, err)
			}

			for _, ch := range st.Chargers {
				var chargerID int64
				if err := tx.QueryRow(ctx, `
					INSERT INTO chargers (station_id, provider_id, external_id, max_power_kw, status, last_heartbeat_at)
					VALUES ($1, $2, $3, $4, 'offline', NULL)
					ON CONFLICT (provider_id, external_id) DO UPDATE SET
					    station_id = EXCLUDED.station_id,
					    max_power_kw = EXCLUDED.max_power_kw,
					    updated_at = now()
					RETURNING id`,
					stationID, providerID, ch.ExternalID, ch.MaxPowerKW,
				).Scan(&chargerID); err != nil {
					return fmt.Errorf("upsert charger %q: %w", ch.ExternalID, err)
				}

				for _, co := range ch.Connectors {
					vc := co.VehicleClass
					if vc == "" {
						vc = "car"
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO connectors (charger_id, connector_number, connector_type, power_kw, vehicle_class, status, last_status_at)
						VALUES ($1, $2, $3, $4, $5, 'unavailable', NULL)
						ON CONFLICT (charger_id, connector_number) DO UPDATE SET
						    connector_type = EXCLUDED.connector_type,
						    power_kw = EXCLUDED.power_kw,
						    vehicle_class = EXCLUDED.vehicle_class`,
						chargerID, co.Number, co.Type, co.PowerKW, vc,
					); err != nil {
						return fmt.Errorf("upsert connector %s/%d: %w", ch.ExternalID, co.Number, err)
					}
				}
			}
		}

		if err := seedDefaultTariff(ctx, tx); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	slog.Info("seed complete", "stations", len(sf.Stations))
	return nil
}

const defaultTariffName = "Default demo tariff"

// seedDefaultTariff makes the demo runnable without manual SQL. The name is
// unique, so running the seed again updates the same tariff and replaces its rules.
func seedDefaultTariff(ctx context.Context, tx pgx.Tx) error {
	var tariffID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO tariffs (name, scope, default_price_per_kwh_paise, service_fee_paise,
		                     idle_fee_per_min_paise, idle_grace_min, gst_percent)
		VALUES ($1, 'global', 1800, 0, 0, 0, 18)
		ON CONFLICT (name) DO UPDATE SET
		    scope = 'global',
		    default_price_per_kwh_paise = EXCLUDED.default_price_per_kwh_paise,
		    service_fee_paise = EXCLUDED.service_fee_paise,
		    idle_fee_per_min_paise = EXCLUDED.idle_fee_per_min_paise,
		    idle_grace_min = EXCLUDED.idle_grace_min,
		    gst_percent = EXCLUDED.gst_percent
		RETURNING id`, defaultTariffName,
	).Scan(&tariffID); err != nil {
		return fmt.Errorf("upsert default tariff: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM tariff_rules WHERE tariff_id = $1`, tariffID); err != nil {
		return fmt.Errorf("clear tariff rules: %w", err)
	}
	// 22:00 to 06:00 IST is cheaper (Rs 14/kWh instead of Rs 18/kWh).
	if _, err := tx.Exec(ctx, `
		INSERT INTO tariff_rules (tariff_id, start_minute, end_minute, price_per_kwh_paise)
		VALUES ($1, $2, $3, $4)`,
		tariffID, 22*60, 6*60, 1400,
	); err != nil {
		return fmt.Errorf("insert night tariff rule: %w", err)
	}
	return nil
}
