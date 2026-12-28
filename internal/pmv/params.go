package pmv

import "fmt"

// Every figure the tool calculates with lives here and nowhere else. Each one
// is the operator's to change under "Scheme figures", because a scheme can be
// revised by a ministry order the tool will never hear about. The sources and
// the date they were read are shown beside each figure in the interface.

const (
	portalURL    = "https://pmvishwakarma.gov.in/"
	pibURL       = "https://static.pib.gov.in/WriteReadData/specificdocs/documents/2025/sep/doc2025916638501.pdf"
	indianBank   = "https://indianbank.bank.in/en/ind-pm-vishwakarma"
	sidbiFAQ     = "https://www.sidbi.in/blog/how-to-apply-for-pm-vishwakarma-scheme"
	checkedOn    = "2026-12-29"
	basisPortal  = "official"
	basisBank    = "bank-stated"
	basisOwnRule = "this tool's convention"
)

// Params are the figures in force for this register.
type Params struct {
	StipendPerDayPaise int64 `json:"stipendPerDayPaise"`
	ToolkitMaxPaise    int64 `json:"toolkitMaxPaise"`
	Loan1MaxPaise      int64 `json:"loan1MaxPaise"`
	Loan2MaxPaise      int64 `json:"loan2MaxPaise"`
	DigitalPerTxnPaise int64 `json:"digitalPerTxnPaise"`
	DigitalMonthlyCap  int   `json:"digitalMonthlyCap"`
	MinAgeYears        int   `json:"minAgeYears"`
	PriorLoanYears     int   `json:"priorLoanYears"`
	Loan2GapMonths     int   `json:"loan2GapMonths"`
	StallDays          int   `json:"stallDays"`
}

// DefaultParams are the figures as published on the dates in Figures.
func DefaultParams() Params {
	return Params{
		StipendPerDayPaise: 500_00,
		ToolkitMaxPaise:    15_000_00,
		Loan1MaxPaise:      1_00_000_00,
		Loan2MaxPaise:      2_00_000_00,
		DigitalPerTxnPaise: 1_00,
		DigitalMonthlyCap:  100,
		MinAgeYears:        18,
		PriorLoanYears:     5,
		Loan2GapMonths:     6,
		StallDays:          60,
	}
}

// Validate refuses figures that would make every answer meaningless.
func (p Params) Validate() error {
	money := map[string]int64{
		"stipend per day": p.StipendPerDayPaise, "toolkit grant": p.ToolkitMaxPaise,
		"first loan": p.Loan1MaxPaise, "second loan": p.Loan2MaxPaise, "digital incentive per transaction": p.DigitalPerTxnPaise,
	}
	for name, v := range money {
		if v <= 0 || v > 1_00_00_000_00 {
			return fmt.Errorf("the %s must be more than nought and under Rs 1 crore", name)
		}
	}
	ints := []struct {
		name   string
		v, max int
	}{
		{"digital transactions counted per month", p.DigitalMonthlyCap, 100000},
		{"minimum age", p.MinAgeYears, 100},
		{"prior-loan look-back in years", p.PriorLoanYears, 50},
		{"months between first and second loan", p.Loan2GapMonths, 120},
		{"days before a stage counts as stalled", p.StallDays, 3650},
	}
	for _, c := range ints {
		if c.v < 0 || c.v > c.max || (c.v == 0 && c.name != "months between first and second loan") {
			return fmt.Errorf("the %s must be between 1 and %d", c.name, c.max)
		}
	}
	return nil
}

// Figure describes one parameter for the interface: what it is, where it came
// from, and how sure that source is.
type Figure struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Unit    string `json:"unit"` // "paise", "count", "years", "months", "days"
	Basis   string `json:"basis"`
	Source  string `json:"source"`
	Checked string `json:"checked"`
	Note    string `json:"note"`
}

// Figures lists every parameter with its source, in display order.
func Figures() []Figure {
	return []Figure{
		{"stipendPerDayPaise", "Training stipend per day", "paise", basisPortal, portalURL, checkedOn, "Paid for days of basic (5–7 days) and advanced (15 days) training."},
		{"toolkitMaxPaise", "Toolkit incentive (e-voucher), up to", "paise", basisPortal, portalURL, checkedOn, "Given as an e-voucher; the PIB backgrounder of 16 Sep 2025 says the same."},
		{"loan1MaxPaise", "First loan tranche, up to (18 months, 5%)", "paise", basisPortal, portalURL, checkedOn, "Collateral-free; condition: basic training completed (PIB, 16 Sep 2025)."},
		{"loan2MaxPaise", "Second loan tranche, up to (30 months, 5%)", "paise", basisPortal, portalURL, checkedOn, "Conditions on the Second loan panel, from PIB 16 Sep 2025 and bank pages."},
		{"digitalPerTxnPaise", "Digital incentive per transaction", "paise", basisPortal, portalURL, checkedOn, "Credited to the beneficiary's account."},
		{"digitalMonthlyCap", "Digital transactions that earn the incentive, per month", "count", basisPortal, portalURL, checkedOn, "\"Re 1 per transaction for maximum up to 100 transactions (monthly)\"."},
		{"minAgeYears", "Minimum age on the date of registration", "years", basisPortal, portalURL, checkedOn, ""},
		{"priorLoanYears", "No loan under a similar Central/State credit scheme in the past", "years", basisPortal, portalURL, checkedOn, "PMEGP, PM SVANidhi, Mudra are the portal's examples."},
		{"loan2GapMonths", "Months after the first disbursement before the second tranche", "months", basisBank, indianBank, checkedOn, "Stated on Indian Bank's product page, not on the portal. Set 0 if your bank does not apply it."},
		{"stallDays", "Days waiting at one stage before the tool calls it stalled", "days", basisOwnRule, "", checkedOn, "No official timeline exists for any stage. This is only a prompt to follow up."},
	}
}
