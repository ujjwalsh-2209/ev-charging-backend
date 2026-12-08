package invoices

import "testing"

func TestFormatNumber(t *testing.T) {
	if got := formatNumber(2026, 123); got != "EV-2026-000123" {
		t.Fatalf("formatNumber = %q, want EV-2026-000123", got)
	}
}
