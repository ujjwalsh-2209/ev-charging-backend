// Package billing contains pure cost calculations. It has no database or HTTP
// dependencies, which makes it easy to test exhaustively.
package billing

import (
	"fmt"
	"time"
)

// India has no daylight saving, so a fixed offset is exact and avoids needing
// the timezone database in containers.
var ist = time.FixedZone("IST", 5*3600+30*60)

type Rule struct {
	StartMinute      int   `json:"start_minute"` // minutes after midnight IST, inclusive
	EndMinute        int   `json:"end_minute"`   // exclusive; may be smaller than StartMinute for overnight windows
	PricePerKWhPaise int64 `json:"price_per_kwh_paise"`
}

type Tariff struct {
	DefaultPricePerKWhPaise int64  `json:"default_price_per_kwh_paise"`
	Rules                   []Rule `json:"rules"`
	ServiceFeePaise         int64  `json:"service_fee_paise"`
	IdleFeePerMinPaise      int64  `json:"idle_fee_per_min_paise"`
	IdleGraceMin            int    `json:"idle_grace_min"`
	GSTPercent              int64  `json:"gst_percent"`
}

type Reading struct {
	At       time.Time
	EnergyWh int64 // cumulative meter value
}

type Line struct {
	Description string `json:"description"`
	AmountPaise int64  `json:"amount_paise"`
}

type Bill struct {
	Lines         []Line `json:"lines"`
	EnergyWh      int64  `json:"energy_wh"`
	SubtotalPaise int64  `json:"subtotal_paise"`
	TaxPaise      int64  `json:"tax_paise"`
	TotalPaise    int64  `json:"total_paise"`
}

type Input struct {
	Tariff      Tariff
	Readings    []Reading // ordered by time; the first is usually the meter at session start
	IdleMinutes int       // minutes still plugged in after charging stopped
}

func priceAt(t Tariff, at time.Time) int64 {
	local := at.In(ist)
	minute := local.Hour()*60 + local.Minute()
	for _, r := range t.Rules {
		inside := false
		if r.StartMinute <= r.EndMinute {
			inside = minute >= r.StartMinute && minute < r.EndMinute
		} else { // overnight window such as 22:00 to 06:00
			inside = minute >= r.StartMinute || minute < r.EndMinute
		}
		if inside {
			return r.PricePerKWhPaise
		}
	}
	return t.DefaultPricePerKWhPaise
}

// EnergyCharge prices every interval between two readings at the rate in force
// when the interval began. It sums in paise*Wh and rounds once at the end, so
// there is no per-interval rounding drift.
func EnergyCharge(t Tariff, readings []Reading) (paise, wh int64) {
	var paiseWh int64
	for i := 1; i < len(readings); i++ {
		delta := readings[i].EnergyWh - readings[i-1].EnergyWh
		if delta <= 0 { // duplicate or meter reset: ignore
			continue
		}
		paiseWh += delta * priceAt(t, readings[i-1].At)
		wh += delta
	}
	return (paiseWh + 500) / 1000, wh // round half up from paise*Wh to paise
}

func Calculate(in Input) Bill {
	energyPaise, wh := EnergyCharge(in.Tariff, in.Readings)
	lines := []Line{{Description: "Energy charge", AmountPaise: energyPaise}}
	subtotal := energyPaise

	if in.Tariff.ServiceFeePaise > 0 {
		lines = append(lines, Line{Description: "Service fee", AmountPaise: in.Tariff.ServiceFeePaise})
		subtotal += in.Tariff.ServiceFeePaise
	}
	if idle := in.IdleMinutes - in.Tariff.IdleGraceMin; idle > 0 && in.Tariff.IdleFeePerMinPaise > 0 {
		fee := int64(idle) * in.Tariff.IdleFeePerMinPaise
		lines = append(lines, Line{Description: "Idle fee", AmountPaise: fee})
		subtotal += fee
	}

	tax := (subtotal*in.Tariff.GSTPercent + 50) / 100 // round half up
	lines = append(lines, Line{Description: fmt.Sprintf("GST @ %d%%", in.Tariff.GSTPercent), AmountPaise: tax})

	return Bill{
		Lines:         lines,
		EnergyWh:      wh,
		SubtotalPaise: subtotal,
		TaxPaise:      tax,
		TotalPaise:    subtotal + tax,
	}
}

// Settle caps a bill at the amount actually collected. When the final meter
// reading overshoots the pre-authorised hold, the customer is charged the hold
// and the invoice must show that same amount. Lines are scaled proportionally
// and the remainder is assigned to the first line, so the invoice total always
// equals the sum of its lines.
func Settle(b Bill, capPaise int64) Bill {
	if capPaise <= 0 || b.TotalPaise <= 0 || capPaise >= b.TotalPaise {
		return b
	}
	scaled := make([]Line, len(b.Lines))
	var sum int64
	for i, line := range b.Lines {
		amount := line.AmountPaise * capPaise / b.TotalPaise
		scaled[i] = Line{Description: line.Description, AmountPaise: amount}
		sum += amount
	}
	if len(scaled) > 0 {
		scaled[0].AmountPaise += capPaise - sum
	}

	subtotal := int64(0)
	tax := int64(0)
	for i, line := range scaled {
		if i == len(scaled)-1 { // GST is always the last line
			tax = line.AmountPaise
			continue
		}
		subtotal += line.AmountPaise
	}
	return Bill{
		Lines:         scaled,
		EnergyWh:      b.EnergyWh,
		SubtotalPaise: subtotal,
		TaxPaise:      tax,
		TotalPaise:    capPaise,
	}
}
