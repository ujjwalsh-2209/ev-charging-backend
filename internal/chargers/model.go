package chargers

const (
	ChargerStatusOnline  = "online"
	ChargerStatusOffline = "offline"
)

const (
	StatusAvailable     = "available"
	StatusPreparing     = "preparing"
	StatusCharging      = "charging"
	StatusSuspendedEV   = "suspended_ev"
	StatusSuspendedEVSE = "suspended_evse"
	StatusFinishing     = "finishing"
	StatusReserved      = "reserved"
	StatusUnavailable   = "unavailable"
	StatusFaulted       = "faulted"
)

type Connector struct {
	ID           int64   `json:"id"`
	Number       int     `json:"number"`
	Type         string  `json:"type"`
	PowerKW      float64 `json:"power_kw"`
	VehicleClass string  `json:"vehicle_class"`
	Status       string  `json:"status"`
}

type Charger struct {
	ID         int64       `json:"id"`
	ExternalID string      `json:"external_id"`
	MaxPowerKW float64     `json:"max_power_kw"`
	Status     string      `json:"status"`
	Connectors []Connector `json:"connectors"`
}
