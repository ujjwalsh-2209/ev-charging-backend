package ocpp

import "github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"

func MapStatus(ocppStatus string) string {
	switch ocppStatus {
	case "Available":
		return chargers.StatusAvailable
	case "Preparing":
		return chargers.StatusPreparing
	case "Charging":
		return chargers.StatusCharging
	case "SuspendedEV":
		return chargers.StatusSuspendedEV
	case "SuspendedEVSE":
		return chargers.StatusSuspendedEVSE
	case "Finishing":
		return chargers.StatusFinishing
	case "Reserved":
		return chargers.StatusReserved
	case "Faulted":
		return chargers.StatusFaulted
	default:
		return chargers.StatusUnavailable
	}
}
