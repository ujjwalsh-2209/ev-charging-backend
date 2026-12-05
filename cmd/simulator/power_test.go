package main

import (
	"math"
	"testing"
)

func TestPowerAt(t *testing.T) {
	const maxW = 60000.0

	tests := []struct {
		name string
		t    float64
		want float64
		tol  float64
	}{
		{"start", 0, 0, 0.01},
		{"mid ramp", 15, 30000, 0.01},
		{"plateau start", 30, 60000, 0.01},
		{"mid plateau", 300, 60000, 0.01},
		{"taper start", 600, 60000, 0.01},
		{"deep taper floor", 5000, 6000, 0.01},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := powerAt(maxW, tc.t)
			if math.Abs(got-tc.want) > tc.tol {
				t.Fatalf("powerAt(%v, %v) = %v, want %v", maxW, tc.t, got, tc.want)
			}
		})
	}
}
