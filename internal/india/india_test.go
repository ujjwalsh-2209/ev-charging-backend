package india

import (
	"testing"
	"time"
)

func TestNormalizeState(t *testing.T) {
	for input, wantCode := range map[string]string{
		"Delhi": "07", "NCT of Delhi": "07", " maharashtra ": "27",
		"Andhra Pradesh": "37", "07": "07", "orissa": "21",
	} {
		t.Run(input, func(t *testing.T) {
			name, code, ok := NormalizeState(input)
			if !ok || name == "" || code != wantCode {
				t.Fatalf("NormalizeState(%q) = %q, %q, %v", input, name, code, ok)
			}
		})
	}
	if _, _, ok := NormalizeState("Atlantis"); ok {
		t.Fatal("expected unknown state to be rejected")
	}
	name, code, ok := NormalizeState("Maharashtra")
	if !ok || name != "Maharashtra" || code != "27" {
		t.Fatalf("Maharashtra = %q %q %v", name, code, ok)
	}
	_, code, _ = NormalizeState("Andhra Pradesh")
	if code != "37" {
		t.Fatalf("Andhra Pradesh code = %s, want current code 37", code)
	}
}

func TestNormalizePhone(t *testing.T) {
	for _, input := range []string{"9876543210", "+91 98765 43210", "919876543210", "09876543210"} {
		got, err := NormalizePhone(input)
		if err != nil || got != "+919876543210" {
			t.Fatalf("NormalizePhone(%q) = %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"12345", "+1 202 555 0100", "5876543210", "+91-abc"} {
		if _, err := NormalizePhone(input); err == nil {
			t.Fatalf("expected %q to be rejected", input)
		}
	}
}

func TestValidatePINCode(t *testing.T) {
	if got, err := ValidatePINCode("110001"); err != nil || got != "110001" {
		t.Fatalf("valid PIN = %q, %v", got, err)
	}
	for _, input := range []string{"012345", "12345", "11001A"} {
		if _, err := ValidatePINCode(input); err == nil {
			t.Fatalf("expected %q to be rejected", input)
		}
	}
}

func TestTaxBreakdown(t *testing.T) {
	seller := Seller{Name: "DemoCharge India", State: "Delhi"}
	intra := TaxBreakdown(19, seller, "Delhi")
	if intra.TaxType != "INTRA_STATE" || intra.CGSTPaise != 9 || intra.SGSTPaise != 10 || intra.IGSTPaise != 0 {
		t.Fatalf("unexpected intra-state split: %+v", intra)
	}
	if intra.CGSTPaise+intra.SGSTPaise != 19 {
		t.Fatal("CGST + SGST must equal total GST")
	}
	inter := TaxBreakdown(18, seller, "Maharashtra")
	if inter.TaxType != "INTER_STATE" || inter.IGSTPaise != 18 || inter.CGSTPaise != 0 || inter.SGSTPaise != 0 {
		t.Fatalf("unexpected inter-state split: %+v", inter)
	}
	if inter.PlaceOfSupplyCode != "27" {
		t.Fatalf("place of supply = %+v", inter)
	}
	fallback := TaxBreakdown(18, seller, "")
	if fallback.PlaceOfSupply != "Delhi" {
		t.Fatalf("fallback place of supply = %s", fallback.PlaceOfSupply)
	}
}

func TestFormatting(t *testing.T) {
	for paise, want := range map[int64]string{
		99: "₹0.99", 119: "₹1.19", 100000: "₹1,000.00", 12345678: "₹1,23,456.78", 123456789: "₹12,34,567.89",
	} {
		if got := FormatINR(paise); got != want {
			t.Fatalf("FormatINR(%d) = %q, want %q", paise, got, want)
		}
	}
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if got := FormatIST(at); got != "09-12-2026 17:30 IST" {
		t.Fatalf("FormatIST = %q", got)
	}
}
