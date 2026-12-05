package stations

import "github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"

type Station struct {
	ID           int64              `json:"id"`
	Name         string             `json:"name"`
	Address      string             `json:"address"`
	City         string             `json:"city"`
	State        string             `json:"state"`
	Pincode      string             `json:"pincode"`
	Latitude     float64            `json:"latitude"`
	Longitude    float64            `json:"longitude"`
	OperatorName string             `json:"operator_name"`
	Amenities    []string           `json:"amenities"`
	Chargers     []chargers.Charger `json:"chargers"`
}

type Summary struct {
	ID                  int64   `json:"id"`
	Name                string  `json:"name"`
	Address             string  `json:"address"`
	City                string  `json:"city"`
	State               string  `json:"state"`
	Latitude            float64 `json:"latitude"`
	Longitude           float64 `json:"longitude"`
	OperatorName        string  `json:"operator_name"`
	DistanceKm          float64 `json:"distance_km"`
	TotalConnectors     int     `json:"total_connectors"`
	AvailableConnectors int     `json:"available_connectors"`
}

type SearchParams struct {
	Lat           float64
	Lng           float64
	RadiusKm      float64
	ConnectorType string
	VehicleClass  string
	Limit         int
}
