package pmv

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Kind is what happened to an artisan on the way through the scheme.
type Kind string

const (
	KRegistered      Kind = "registered"
	KVerifyGP        Kind = "verify-gp"
	KVerifyDIC       Kind = "verify-dic"
	KVerifyScreening Kind = "verify-screening"
	KCertificate     Kind = "certificate"
	KSkillVerified   Kind = "skill-verified"
	KBasicTraining   Kind = "basic-training"
	KToolkitIssued   Kind = "toolkit-issued"
	KToolkitRedeemed Kind = "toolkit-redeemed"
	KLoan1           Kind = "loan1-disbursed"
	KLoan1Status     Kind = "loan1-status"
	KAdvTraining     Kind = "advanced-training"
	KLoan2           Kind = "loan2-disbursed"
	KDigitalMonth    Kind = "digital-month"
)

// KindInfo says what a kind is called and which fields it carries.
type KindInfo struct {
	Kind     Kind   `json:"kind"`
	Label    string `json:"label"`
	Outcomes string `json:"outcomes"` // comma list of allowed outcomes, or ""
	Days     bool   `json:"days"`
	Amount   string `json:"amount"` // what the amount is, or "" when none
	Month    bool   `json:"month"`
}

// Kinds in pipeline order.
func Kinds() []KindInfo {
	return []KindInfo{
		{KRegistered, "Registered at the CSC (biometric Aadhaar authentication)", "", false, "", false},
		{KVerifyGP, "Verification 1: Gram Panchayat / Urban Local Body", "passed,rejected", false, "", false},
		{KVerifyDIC, "Verification 2: District Implementation Committee", "passed,rejected", false, "", false},
		{KVerifyScreening, "Verification 3: Screening Committee approval", "passed,rejected", false, "", false},
		{KCertificate, "PM Vishwakarma certificate and ID card issued", "", false, "", false},
		{KSkillVerified, "Skill verification done", "", false, "", false},
		{KBasicTraining, "Basic training completed", "", true, "Stipend received", false},
		{KToolkitIssued, "Toolkit e-voucher issued", "", false, "Voucher value", false},
		{KToolkitRedeemed, "Toolkit e-voucher redeemed", "", false, "Value redeemed", false},
		{KLoan1, "First loan tranche disbursed", "", false, "Amount disbursed", false},
		{KLoan1Status, "First loan account status", "standard,repaid,overdue", false, "", false},
		{KAdvTraining, "Advanced training completed (optional)", "", true, "Stipend received", false},
		{KLoan2, "Second loan tranche disbursed", "", false, "Amount disbursed", false},
		{KDigitalMonth, "Digital transactions in a month", "", false, "Incentive credited", true},
	}
}

func kindInfo(k Kind) (KindInfo, bool) {
	for _, info := range Kinds() {
		if info.Kind == k {
			return info, true
		}
	}
	return KindInfo{}, false
}

// Event is one entry in the append-only log. There is no edit and no delete:
// a mistake is put right by a new entry that names the one it supersedes, and
// both stay on the record. On is the day the user says it happened; Recorded
// is when it was typed in, set by the tool.
type Event struct {
	Seq         int    `json:"seq"`
	Artisan     string `json:"artisan"`
	Kind        Kind   `json:"kind"`
	On          Date   `json:"on"`
	Recorded    string `json:"recorded"`
	Outcome     string `json:"outcome,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Days        int    `json:"days,omitempty"`
	AmountPaise int64  `json:"amountPaise"`
	HasAmount   bool   `json:"hasAmount"`
	Month       string `json:"month,omitempty"`
	Count       int    `json:"count,omitempty"`
	// Figures in force when the entry was made. An expected stipend or
	// incentive is always worked out from these, so changing a scheme figure
	// later cannot rewrite what an old entry was owed.
	RatePaise int64  `json:"ratePaise,omitempty"`
	Cap       int    `json:"cap,omitempty"`
	Ref       string `json:"ref,omitempty"`
	Note      string `json:"note,omitempty"`
	// Supersedes is the Seq of the entry this one corrects. Void means the
	// correction withdraws that entry without putting anything in its place.
	Supersedes int  `json:"supersedes,omitempty"`
	Void       bool `json:"void,omitempty"`
}

// EventInput is what the form sends: amounts and counts as typed, so the
// strict parsers see exactly what the person wrote.
type EventInput struct {
	Artisan    string `json:"artisan"`
	Kind       Kind   `json:"kind"`
	On         string `json:"on"`
	Outcome    string `json:"outcome"`
	Reason     string `json:"reason"`
	Days       string `json:"days"`
	Amount     string `json:"amount"`
	Month      string `json:"month"`
	Count      string `json:"count"`
	Ref        string `json:"ref"`
	Note       string `json:"note"`
	Supersedes int    `json:"supersedes"`
	Void       bool   `json:"void"`
}

// buildEvent validates an input against the kind's shape and the figures in
// force, and returns the entry to append. today stops a future date.
func buildEvent(in EventInput, params Params, today Date) (Event, error) {
	info, ok := kindInfo(in.Kind)
	if !ok {
		return Event{}, fmt.Errorf("%q is not a stage this tool records", in.Kind)
	}
	ev := Event{Artisan: in.Artisan, Kind: in.Kind, Reason: trimTo(in.Reason, 300), Ref: trimTo(in.Ref, 80), Note: trimTo(in.Note, 300),
		Supersedes: in.Supersedes, Void: in.Void}
	if in.Void {
		if in.Supersedes == 0 {
			return Event{}, fmt.Errorf("a withdrawal must name the entry it withdraws")
		}
		if strings.TrimSpace(ev.Reason) == "" {
			return Event{}, fmt.Errorf("say why the entry is being withdrawn")
		}
		ev.On = today
		return ev, nil
	}

	on, err := ParseDate(in.On)
	if err != nil {
		return Event{}, err
	}
	if info.Month {
		m, err := time.Parse("2006-01", strings.TrimSpace(in.Month))
		if err != nil {
			return Event{}, fmt.Errorf("%q is not a month in YYYY-MM form", in.Month)
		}
		ev.Month = m.Format("2006-01")
		first := Date{Year: m.Year(), Month: m.Month(), Day: 1}
		if first.After(today) {
			return Event{}, fmt.Errorf("%s has not started yet", ev.Month)
		}
		if on.Zero() { // the month itself dates the entry: its last day, or today in the month still running
			on = Date{Year: m.Year(), Month: m.Month(), Day: DaysInMonth(m.Year(), m.Month())}
			if on.After(today) {
				on = today
			}
		}
		if ev.Count, err = ParseCount(in.Count, "digital transactions"); err != nil {
			return Event{}, err
		}
		ev.RatePaise, ev.Cap = params.DigitalPerTxnPaise, params.DigitalMonthlyCap
	}
	if on.Zero() {
		return Event{}, fmt.Errorf("give the date it happened")
	}
	if on.After(today) {
		return Event{}, fmt.Errorf("%s is after today (%s): record it once it has happened", on, today)
	}
	ev.On = on

	if info.Outcomes != "" {
		allowed := strings.Split(info.Outcomes, ",")
		found := false
		for _, a := range allowed {
			if in.Outcome == a {
				found = true
			}
		}
		if !found {
			return Event{}, fmt.Errorf("choose one of: %s", strings.Join(allowed, ", "))
		}
		ev.Outcome = in.Outcome
		if in.Outcome == "rejected" && strings.TrimSpace(in.Reason) == "" {
			return Event{}, fmt.Errorf("record the reason given for the rejection, even if it is \"none given\"")
		}
	}
	if info.Days {
		if ev.Days, err = ParseCount(in.Days, "training days"); err != nil {
			return Event{}, err
		}
		if ev.Days < 1 || ev.Days > 60 {
			return Event{}, fmt.Errorf("%d training days is outside 1 to 60", ev.Days)
		}
		ev.RatePaise = params.StipendPerDayPaise
	}
	if info.Amount != "" && strings.TrimSpace(in.Amount) != "" {
		if ev.AmountPaise, err = ParseRupees(in.Amount); err != nil {
			return Event{}, err
		}
		ev.HasAmount = true
		limit := map[Kind]int64{KToolkitIssued: params.ToolkitMaxPaise, KToolkitRedeemed: params.ToolkitMaxPaise,
			KLoan1: params.Loan1MaxPaise, KLoan2: params.Loan2MaxPaise}[ev.Kind]
		if limit > 0 && ev.AmountPaise > limit {
			return Event{}, fmt.Errorf("%s is more than the scheme's %s for this stage: check the figure, or the scheme figures if they have changed",
				FormatRupees(ev.AmountPaise), FormatRupees(limit))
		}
	}
	if (ev.Kind == KLoan1 || ev.Kind == KLoan2) && (!ev.HasAmount || ev.AmountPaise == 0) {
		return Event{}, fmt.Errorf("give the amount disbursed, more than nought")
	}
	return ev, nil
}

func trimTo(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}

// Effective replays an artisan's log: every entry that has been superseded or
// withdrawn is dropped, and what is left is ordered by the day it happened,
// then by when it was recorded. A correction typed in late gives exactly the
// state the right entry typed in on time would have.
func Effective(events []Event) []Event {
	superseded := map[int]bool{}
	for _, e := range events {
		if e.Supersedes != 0 {
			superseded[e.Supersedes] = true
		}
	}
	var out []Event
	for _, e := range events {
		if superseded[e.Seq] || e.Void {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].On.Equal(out[j].On) {
			return out[i].On.Before(out[j].On)
		}
		return out[i].Seq < out[j].Seq
	})
	return out
}

// latest is the last effective entry of a kind, by the day it happened.
func latest(effective []Event, k Kind) (Event, bool) {
	var found Event
	ok := false
	for _, e := range effective {
		if e.Kind == k {
			found, ok = e, true
		}
	}
	return found, ok
}
