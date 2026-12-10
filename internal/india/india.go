// Package india contains India-specific validation and presentation helpers.
// It implements project conventions, not a legal determination of tax liability.
package india

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const Currency = "INR"

var IST = time.FixedZone("IST", 5*60*60+30*60)

type state struct {
	Name string
	Code string
}

// GST state/union-territory codes. Legacy names are accepted as aliases where
// useful for user input; the canonical list reflects the current union
// territories as well as the legacy Daman & Diu code still seen in old records.
var states = map[string]state{
	"01": {"Jammu and Kashmir", "01"},
	"02": {"Himachal Pradesh", "02"},
	"03": {"Punjab", "03"},
	"04": {"Chandigarh", "04"},
	"05": {"Uttarakhand", "05"},
	"06": {"Haryana", "06"},
	"07": {"Delhi", "07"},
	"08": {"Rajasthan", "08"},
	"09": {"Uttar Pradesh", "09"},
	"10": {"Bihar", "10"},
	"11": {"Sikkim", "11"},
	"12": {"Arunachal Pradesh", "12"},
	"13": {"Nagaland", "13"},
	"14": {"Manipur", "14"},
	"15": {"Mizoram", "15"},
	"16": {"Tripura", "16"},
	"17": {"Meghalaya", "17"},
	"18": {"Assam", "18"},
	"19": {"West Bengal", "19"},
	"20": {"Jharkhand", "20"},
	"21": {"Odisha", "21"},
	"22": {"Chhattisgarh", "22"},
	"23": {"Madhya Pradesh", "23"},
	"24": {"Gujarat", "24"},
	"25": {"Daman and Diu", "25"},
	"26": {"Dadra and Nagar Haveli and Daman and Diu", "26"},
	"27": {"Maharashtra", "27"},
	"28": {"Andhra Pradesh", "28"},
	"29": {"Karnataka", "29"},
	"30": {"Goa", "30"},
	"31": {"Lakshadweep", "31"},
	"32": {"Kerala", "32"},
	"33": {"Tamil Nadu", "33"},
	"34": {"Puducherry", "34"},
	"35": {"Andaman and Nicobar Islands", "35"},
	"36": {"Telangana", "36"},
	"37": {"Andhra Pradesh", "37"},
	"38": {"Ladakh", "38"},
}

var stateAliases = map[string]string{
	"nct of delhi": "07", "delhi nct": "07", "new delhi": "07",
	"andhra pradesh": "37", "orissa": "21", "pondicherry": "34", "andaman and nicobar": "35",
	"jammu & kashmir": "01", "dadra and nagar haveli": "26",
	"daman and diu": "26", "dadra and nagar haveli and daman and diu": "26",
}

func normalizedWords(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// NormalizeState returns the canonical Indian state/UT name and GST code.
func NormalizeState(input string) (name, code string, ok bool) {
	key := normalizedWords(input)
	if key == "" {
		return "", "", false
	}
	if alias, exists := stateAliases[key]; exists {
		key = alias
	}
	if code, exists := states[key]; exists {
		return code.Name, code.Code, true
	}
	for _, candidate := range states {
		if normalizedWords(candidate.Name) == key {
			return candidate.Name, candidate.Code, true
		}
	}
	return "", "", false
}

var phoneAllowed = regexp.MustCompile(`^[+0-9 ()-]+$`)

// NormalizePhone accepts common Indian mobile formats and returns +91 followed
// by ten digits. Empty input is allowed because the profile field is optional.
func NormalizePhone(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", nil
	}
	if !phoneAllowed.MatchString(input) {
		return "", fmt.Errorf("phone must be a valid Indian mobile number")
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, input)
	switch {
	case strings.HasPrefix(digits, "0091") && len(digits) == 14:
		digits = digits[4:]
	case strings.HasPrefix(digits, "91") && len(digits) == 12:
		digits = digits[2:]
	case strings.HasPrefix(digits, "0") && len(digits) == 11:
		digits = digits[1:]
	}
	if len(digits) != 10 || digits[0] < '6' || digits[0] > '9' {
		return "", fmt.Errorf("phone must be a valid Indian mobile number")
	}
	return "+91" + digits, nil
}

// ValidatePINCode validates a six-digit Indian postal index number. Empty input
// is allowed because the profile field is optional.
func ValidatePINCode(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", nil
	}
	if len(input) != 6 || input[0] < '1' || input[0] > '9' {
		return "", fmt.Errorf("pincode must be a six-digit Indian PIN code")
	}
	for _, r := range input {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("pincode must be a six-digit Indian PIN code")
		}
	}
	return input, nil
}

// Seller is the invoice issuer configuration. GSTIN and SAC are optional for a
// personal demo and are omitted from JSON when not configured.
type Seller struct {
	Name   string
	GSTIN  string
	State  string
	SACCode string
}

func DefaultSeller() Seller {
	return Seller{Name: "DemoCharge India", State: "Delhi"}
}

// TaxDetails is stored with each invoice so later profile/config changes do not
// rewrite historical tax presentation.
type TaxDetails struct {
	SellerName         string `json:"seller_name,omitempty"`
	SellerGSTIN        string `json:"seller_gstin,omitempty"`
	SellerState        string `json:"seller_state"`
	PlaceOfSupply     string `json:"place_of_supply"`
	PlaceOfSupplyCode string `json:"place_of_supply_code"`
	TaxType            string `json:"tax_type"`
	CGSTPaise          int64  `json:"cgst_paise"`
	SGSTPaise          int64  `json:"sgst_paise"`
	IGSTPaise          int64  `json:"igst_paise"`
	SACCode            string `json:"sac_code,omitempty"`
}

// TaxBreakdown splits GST for the demo's B2C place-of-supply convention: the
// customer's state is used when present, otherwise the seller state is used.
// A real business must confirm its actual place-of-supply rules with a CA.
func TaxBreakdown(taxPaise int64, seller Seller, buyerState string) TaxDetails {
	if seller.Name == "" {
		seller.Name = DefaultSeller().Name
	}
	sellerName, sellerCode, ok := NormalizeState(seller.State)
	if !ok {
		sellerName, sellerCode, _ = NormalizeState(DefaultSeller().State)
	}
	place, placeCode, ok := NormalizeState(buyerState)
	if !ok {
		place, placeCode = sellerName, sellerCode
	}
	d := TaxDetails{
		SellerName:         seller.Name,
		SellerGSTIN:        seller.GSTIN,
		SellerState:        sellerName,
		PlaceOfSupply:     place,
		PlaceOfSupplyCode: placeCode,
		SACCode:            seller.SACCode,
	}
	if sellerCode == placeCode {
		d.TaxType = "INTRA_STATE"
		d.CGSTPaise = taxPaise / 2
		d.SGSTPaise = taxPaise - d.CGSTPaise
	} else {
		d.TaxType = "INTER_STATE"
		d.IGSTPaise = taxPaise
	}
	return d
}

// FormatINR formats paise using Indian digit grouping (lakh/crore), not Western
// thousand grouping. Example: 12345678 -> "₹1,23,456.78".
func FormatINR(paise int64) string {
	sign := ""
	if paise < 0 {
		sign = "-"
		paise = -paise
	}
	rupees := paise / 100
	digits := fmt.Sprintf("%d", rupees)
	if len(digits) > 3 {
		head := digits[:len(digits)-3]
		tail := digits[len(digits)-3:]
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		groups = append([]string{head}, groups...)
		digits = strings.Join(groups, ",") + "," + tail
	}
	return fmt.Sprintf("%s₹%s.%02d", sign, digits, paise%100)
}

// FormatIST returns an Indian display timestamp while APIs continue to emit the
// canonical RFC3339 issued_at field as well.
func FormatIST(t time.Time) string {
	return t.In(IST).Format("02-01-2006 15:04 IST")
}
