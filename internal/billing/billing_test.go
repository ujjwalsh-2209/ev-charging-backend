package billing

import (
	"testing"
	"time"
)

func at(hour, minute int) time.Time {
	return time.Date(2026, time.January, 15, hour, minute, 0, 0, ist)
}

func tariff(defaultPaise int64) Tariff {
	return Tariff{
		DefaultPricePerKWhPaise: defaultPaise,
		GSTPercent:              18,
	}
}

func TestCalculate(t *testing.T) {
	night := tariff(2000)
	night.Rules = []Rule{{StartMinute: 22 * 60, EndMinute: 6 * 60, PricePerKWhPaise: 1400}}

	serviceIdle := tariff(2000)
	serviceIdle.ServiceFeePaise = 1000
	serviceIdle.IdleFeePerMinPaise = 100
	serviceIdle.IdleGraceMin = 10

	tests := []struct {
		name       string
		in         Input
		wantWh     int64
		wantEnergy int64
		wantSub    int64
		wantTax    int64
		wantTotal  int64
	}{
		{
			name: "flat rate",
			in: Input{
				Tariff:   tariff(2000),
				Readings: []Reading{{at(10, 0), 0}, {at(11, 0), 20000}},
			},
			wantWh: 20000, wantEnergy: 40000, wantSub: 40000, wantTax: 7200, wantTotal: 47200,
		},
		{
			name: "night rate",
			in: Input{
				Tariff:   night,
				Readings: []Reading{{at(23, 0), 0}, {at(23, 30), 10000}},
			},
			wantWh: 10000, wantEnergy: 14000, wantSub: 14000, wantTax: 2520, wantTotal: 16520,
		},
		{
			name: "crossing the night boundary",
			in: Input{
				Tariff:   night,
				Readings: []Reading{{at(21, 59), 0}, {at(22, 1), 1000}, {at(22, 30), 2000}},
			},
			wantWh: 2000, wantEnergy: 3400, wantSub: 3400, wantTax: 612, wantTotal: 4012,
		},
		{
			name: "duplicate reading",
			in: Input{
				Tariff:   tariff(2000),
				Readings: []Reading{{at(10, 0), 0}, {at(10, 1), 5000}, {at(10, 1), 5000}},
			},
			wantWh: 5000, wantEnergy: 10000, wantSub: 10000, wantTax: 1800, wantTotal: 11800,
		},
		{
			name: "meter reset is ignored",
			in: Input{
				Tariff:   tariff(2000),
				Readings: []Reading{{at(10, 0), 0}, {at(10, 1), 5000}, {at(10, 2), 4000}},
			},
			wantWh: 5000, wantEnergy: 10000, wantSub: 10000, wantTax: 1800, wantTotal: 11800,
		},
		{
			name: "rounding happens once",
			in: Input{
				Tariff:   tariff(1500),
				Readings: []Reading{{at(10, 0), 0}, {at(10, 1), 1}},
			},
			wantWh: 1, wantEnergy: 2, wantSub: 2, wantTax: 0, wantTotal: 2,
		},
		{
			name: "service fee and idle fee",
			in: Input{
				Tariff:      serviceIdle,
				Readings:    []Reading{{at(10, 0), 0}},
				IdleMinutes: 15,
			},
			wantWh: 0, wantEnergy: 0, wantSub: 1500, wantTax: 270, wantTotal: 1770,
		},
		{
			name: "zero energy",
			in: Input{
				Tariff:   tariff(2000),
				Readings: []Reading{{at(10, 0), 0}},
			},
			wantWh: 0, wantEnergy: 0, wantSub: 0, wantTax: 0, wantTotal: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Calculate(tc.in)
			if got.EnergyWh != tc.wantWh {
				t.Errorf("EnergyWh = %d, want %d", got.EnergyWh, tc.wantWh)
			}
			if got.SubtotalPaise != tc.wantSub {
				t.Errorf("SubtotalPaise = %d, want %d", got.SubtotalPaise, tc.wantSub)
			}
			if got.TaxPaise != tc.wantTax {
				t.Errorf("TaxPaise = %d, want %d", got.TaxPaise, tc.wantTax)
			}
			if got.TotalPaise != tc.wantTotal {
				t.Errorf("TotalPaise = %d, want %d", got.TotalPaise, tc.wantTotal)
			}
			if len(got.Lines) == 0 || got.Lines[0].AmountPaise != tc.wantEnergy {
				t.Errorf("energy line = %+v, want %d", got.Lines, tc.wantEnergy)
			}
		})
	}
}

func TestPriceAtOvernightBoundary(t *testing.T) {
	tf := tariff(2000)
	tf.Rules = []Rule{{StartMinute: 22 * 60, EndMinute: 6 * 60, PricePerKWhPaise: 1400}}

	tests := []struct {
		name string
		at   time.Time
		want int64
	}{
		{"just before night", at(21, 59), 2000},
		{"night start", at(22, 0), 1400},
		{"middle of night", at(2, 0), 1400},
		{"just before morning", at(5, 59), 1400},
		{"morning start", at(6, 0), 2000},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := priceAt(tf, tc.at); got != tc.want {
				t.Fatalf("priceAt(%v) = %d, want %d", tc.at, got, tc.want)
			}
		})
	}
}

func TestSettleCapsTotalAndKeepsLinesConsistent(t *testing.T) {
	b := Bill{
		Lines: []Line{
			{Description: "Energy charge", AmountPaise: 1000},
			{Description: "Service fee", AmountPaise: 200},
			{Description: "GST @ 18%", AmountPaise: 216},
		},
		EnergyWh:      5000,
		SubtotalPaise: 1200,
		TaxPaise:      216,
		TotalPaise:    1416,
	}

	got := Settle(b, 1000)
	if got.TotalPaise != 1000 {
		t.Fatalf("TotalPaise = %d, want 1000", got.TotalPaise)
	}
	var sum int64
	for _, line := range got.Lines {
		sum += line.AmountPaise
	}
	if sum != got.TotalPaise {
		t.Fatalf("lines sum to %d, total is %d", sum, got.TotalPaise)
	}
	if got.SubtotalPaise+got.TaxPaise != got.TotalPaise {
		t.Fatalf("subtotal %d + tax %d != total %d", got.SubtotalPaise, got.TaxPaise, got.TotalPaise)
	}
	if got.EnergyWh != 5000 {
		t.Fatalf("EnergyWh = %d, want 5000", got.EnergyWh)
	}
}

func TestSettleDoesNotChangeBillUnderCap(t *testing.T) {
	b := Bill{Lines: []Line{{Description: "Energy charge", AmountPaise: 500}}, TotalPaise: 500}
	got := Settle(b, 1000)
	if got.TotalPaise != 500 || got.Lines[0].AmountPaise != 500 {
		t.Fatalf("Settle changed a bill below the cap: %+v", got)
	}
}
