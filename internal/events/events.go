package events

import "time"

type Type string

const (
	ChargerOnline          Type = "charger.online"
	ChargerOffline         Type = "charger.offline"
	ConnectorStatusChanged Type = "connector.status_changed"
	MeterValue             Type = "session.meter_value"
	FaultReported          Type = "charger.fault"
)

type Event struct {
	Type              Type
	ChargerExternalID string
	ConnectorNumber   int
	Status            string
	ErrorCode         string
	TransactionID     int64
	EnergyWh          int64
	PowerW            int64
	At                time.Time
}
