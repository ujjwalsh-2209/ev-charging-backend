package ocpp

import (
	"testing"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
)

func TestMapStatus(t *testing.T) {
	tests := []struct {
		ocpp string
		want string
	}{
		{"Available", chargers.StatusAvailable},
		{"Preparing", chargers.StatusPreparing},
		{"Charging", chargers.StatusCharging},
		{"SuspendedEV", chargers.StatusSuspendedEV},
		{"SuspendedEVSE", chargers.StatusSuspendedEVSE},
		{"Finishing", chargers.StatusFinishing},
		{"Reserved", chargers.StatusReserved},
		{"Unavailable", chargers.StatusUnavailable},
		{"Faulted", chargers.StatusFaulted},
		{"SomethingUnexpected", chargers.StatusUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.ocpp, func(t *testing.T) {
			if got := MapStatus(tc.ocpp); got != tc.want {
				t.Fatalf("MapStatus(%q) = %q, want %q", tc.ocpp, got, tc.want)
			}
		})
	}
}
