package pmv

import (
	"strings"
	"testing"
)

func TestParseRupeesAcceptsWellFormedGrouping(t *testing.T) {
	cases := map[string]int64{
		"15000":        15_000_00,
		"15,000":       15_000_00,
		"1,00,000":     1_00_000_00, // Indian grouping
		"100,000":      1_00_000_00, // international grouping
		"10,00,000":    10_00_000_00,
		"1,000,000":    10_00_000_00,
		"Rs 3,500":     3_500_00,
		"₹ 500":        500_00,
		"INR 2,00,000": 2_00_000_00,
		"499.5":        499_50,
		"499.05":       499_05,
		"0":            0,
	}
	for in, want := range cases {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

// Trap 25: stripping every comma turned 1,00,00 into Rs 10,000.
func TestParseRupeesRefusesMisplacedCommasAndDecimalComma(t *testing.T) {
	for _, in := range []string{"1,5", "1,00,00", "80,50", "15000,50", ",500", "1,,000", "12,3456", "1.234", "1.", "-500", "abc", "", "Rs", "1 000"} {
		if got, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) = %d, want a refusal", in, got)
		} else if in != "" && in != "Rs" && !strings.Contains(err.Error(), in) {
			t.Errorf("the refusal of %q does not say what was typed: %v", in, err)
		}
	}
}

func TestParseCountRefusesCommas(t *testing.T) {
	if n, err := ParseCount("120", "x"); err != nil || n != 120 {
		t.Fatalf("120 = %d, %v", n, err)
	}
	for _, in := range []string{"1,5", "1.5", "-3", "", "ten"} {
		if _, err := ParseCount(in, "x"); err == nil {
			t.Errorf("ParseCount(%q) accepted", in)
		}
	}
}

func TestFormatRupeesIndianGrouping(t *testing.T) {
	cases := map[int64]string{
		0:              "Rs 0.00",
		1_00:           "Rs 1.00",
		500_00:         "Rs 500.00",
		15_000_00:      "Rs 15,000.00",
		1_00_000_00:    "Rs 1,00,000.00",
		2_00_000_00:    "Rs 2,00,000.00",
		1_23_45_678_90: "Rs 1,23,45,678.90",
		-500_00:        "-Rs 500.00",
	}
	for in, want := range cases {
		if got := FormatRupees(in); got != want {
			t.Errorf("FormatRupees(%d) = %q, want %q", in, got, want)
		}
	}
}
