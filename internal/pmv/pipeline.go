package pmv

import (
	"fmt"
	"sort"
	"strings"
)

// Step states.
const (
	StateDone     = "done"
	StateNext     = "next"
	StateWaiting  = "waiting"
	StateStalled  = "stalled"
	StateRejected = "rejected"
	StateLater    = "later"
	StateOptional = "optional"
	StateBlocked  = "blocked"
)

// Step is one stage of the scheme for one artisan.
type Step struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	State  string `json:"state"`
	On     Date   `json:"on"`
	Detail string `json:"detail"`
}

// Condition is one gate on the second loan tranche, met or not, with where it
// comes from.
type Condition struct {
	Label  string `json:"label"`
	Met    bool   `json:"met"`
	Detail string `json:"detail"`
	Source string `json:"source"`
}

// MoneyLine compares what the scheme's stated figure gives with what was
// recorded as received. A difference is a question to ask, not a sum owed:
// the tool cannot see the payment rules applied to a particular case.
type MoneyLine struct {
	Label     string `json:"label"`
	Seq       int    `json:"seq"`
	Expected  string `json:"expected"`
	Received  string `json:"received"`
	Gap       string `json:"gap"`
	GapPaise  int64  `json:"gapPaise"`
	Recorded  bool   `json:"recorded"`
	Reasoning string `json:"reasoning"`
}

// DigitalMonth is one month's incentive: transactions counted, how many earn,
// what that comes to at the figures in force when it was recorded.
type DigitalMonth struct {
	Seq          int    `json:"seq"`
	Month        string `json:"month"`
	Count        int    `json:"count"`
	Counted      int    `json:"counted"`
	OverCap      int    `json:"overCap"`
	Cap          int    `json:"cap"`
	Expected     string `json:"expected"`
	Credited     string `json:"credited"`
	GapPaise     int64  `json:"gapPaise"`
	CreditedNone bool   `json:"creditedNone"`
}

// Pipeline is everything the artisan file shows: where they are, what to do
// next, what is missing, and the money.
type Pipeline struct {
	Steps       []Step         `json:"steps"`
	Next        string         `json:"next"`
	NextKind    string         `json:"nextKind"` // "act", "wait", "stalled", "stop", "done"
	Stage       string         `json:"stage"`
	Missing     []string       `json:"missing"`
	Loan2       []Condition    `json:"loan2"`
	Loan2Open   bool           `json:"loan2Open"`
	Money       []MoneyLine    `json:"money"`
	Digital     []DigitalMonth `json:"digital"`
	DigitalSum  string         `json:"digitalSum"`
	Warnings    []string       `json:"warnings"`
	WaitingDays int            `json:"waitingDays"`
}

// chain is the order the stages must come in. Each stage waits on the one
// before it.
var chain = []struct {
	kind  Kind
	label string
}{
	{KRegistered, "Registered at the CSC"},
	{KVerifyGP, "Verification 1: Gram Panchayat / ULB"},
	{KVerifyDIC, "Verification 2: District Implementation Committee"},
	{KVerifyScreening, "Verification 3: Screening Committee"},
	{KCertificate, "Certificate and ID card"},
	{KSkillVerified, "Skill verification"},
	{KBasicTraining, "Basic training (5–7 days)"},
	{KToolkitIssued, "Toolkit e-voucher issued"},
	{KToolkitRedeemed, "Toolkit e-voucher redeemed"},
}

var waitText = map[Kind]string{
	KVerifyGP:        "waiting for the Gram Panchayat / ULB verification",
	KVerifyDIC:       "waiting for the District Implementation Committee",
	KVerifyScreening: "waiting for Screening Committee approval",
	KCertificate:     "waiting for the certificate and ID card",
	KSkillVerified:   "waiting to be called for skill verification",
	KBasicTraining:   "waiting for a basic training batch",
	KToolkitIssued:   "waiting for the toolkit e-voucher on the registered mobile",
}

var actText = map[Kind]string{
	KRegistered:      "Take the artisan to a CSC for biometric enrolment. Ask first that registration is still open.",
	KToolkitRedeemed: "Redeem the toolkit e-voucher for tools of the trade before it lapses. Ask the CSC or DPMU for the voucher's validity.",
}

// BuildPipeline works out an artisan's stage, next action and money from
// their profile, eligibility, and log, as of today.
func BuildPipeline(p Profile, elig Eligibility, events []Event, params Params, today Date) Pipeline {
	eff := Effective(events)
	pl := Pipeline{Missing: MissingDocuments(p)}
	pl.Warnings = orderWarnings(eff, params)

	// Pre-enrolment
	pre := Step{Key: "precheck", Label: "Eligibility pre-check"}
	docs := Step{Key: "documents", Label: "Documents for the CSC"}
	_, registered := latest(eff, KRegistered)
	switch elig.Verdict {
	case VerdictExcluded:
		pre.State, pre.Detail = StateRejected, elig.Headline
	case VerdictIncomplete:
		pre.State, pre.Detail = StateNext, elig.Headline
	default:
		pre.State, pre.Detail = StateDone, elig.Headline
	}
	if len(pl.Missing) == 0 {
		docs.State, docs.Detail = StateDone, "All four ready."
	} else {
		docs.State, docs.Detail = StateNext, "Missing: "+strings.Join(pl.Missing, "; ")+"."
	}
	if registered { // the CSC enrolled them, so the pre-check is history now
		if pre.State != StateRejected {
			pre.State = StateDone
		}
		if docs.State == StateNext {
			docs.State, docs.Detail = StateDone, "Enrolled at the CSC, so the documents were presented then. Not ticked here: "+strings.Join(pl.Missing, "; ")+"."
		}
	}
	pl.Steps = append(pl.Steps, pre, docs)

	if !registered {
		switch {
		case elig.Verdict == VerdictExcluded:
			pl.Next, pl.NextKind = "Do not enrol on these answers. "+elig.Headline+" If an answer is wrong, correct the profile.", "stop"
		case elig.Verdict == VerdictIncomplete:
			pl.Next, pl.NextKind = "Finish the eligibility questions. "+elig.Headline, "act"
		case len(pl.Missing) > 0:
			pl.Next, pl.NextKind = "Collect before going to the CSC: "+strings.Join(pl.Missing, "; ")+".", "act"
		case elig.Verdict == VerdictCheck:
			pl.Next, pl.NextKind = "Ask at the CSC first. "+elig.Headline, "act"
		default:
			pl.Next, pl.NextKind = actText[KRegistered], "act"
		}
		pl.Stage = "Not yet enrolled"
	}

	// The enrolment-to-toolkit chain
	prevDone := registered
	var prevOn Date
	open := true // no stage has been found unfinished yet
	for _, link := range chain {
		step := Step{Key: string(link.kind), Label: link.label}
		ev, has := latest(eff, link.kind)
		switch {
		case has && ev.Outcome == "rejected":
			step.State, step.On = StateRejected, ev.On
			step.Detail = "Rejected on " + ev.On.String() + ": " + ev.Reason
			if open {
				pl.Next, pl.NextKind = fmt.Sprintf("Stopped: %s rejected the application on %s (%s). Ask the CSC or the district office (DPMU) how to have it re-examined.", link.label, ev.On, ev.Reason), "stalled"
				pl.Stage = link.label + " — rejected"
				open = false
			}
			prevDone = false
		case has:
			step.State, step.On = StateDone, ev.On
			step.Detail = describe(ev)
			prevDone, prevOn = true, ev.On
		case !open || !prevDone:
			step.State = StateLater
			prevDone = false
		default: // the first unfinished stage
			open = false
			prevDone = false
			pl.Stage = link.label
			if text, isWait := waitText[link.kind]; isWait {
				waited := DaysBetween(prevOn, today)
				pl.WaitingDays = waited
				step.Detail = fmt.Sprintf("%s since %s (%d days).", capitalise(text), prevOn, waited)
				if waited > params.StallDays {
					step.State = StateStalled
					pl.Next, pl.NextKind = fmt.Sprintf("Follow up: %s for %d days, more than the %d this register treats as normal. Ask the CSC or the district office (DPMU) where the application is held up.", text, waited, params.StallDays), "stalled"
				} else {
					step.State = StateWaiting
					pl.Next, pl.NextKind = fmt.Sprintf("Nothing to do yet: %s since %s (%d days).", text, prevOn, waited), "wait"
				}
			} else {
				step.State = StateNext
				pl.Next, pl.NextKind = actText[link.kind], "act"
			}
		}
		pl.Steps = append(pl.Steps, step)
	}

	// Credit, digital and advanced training are taken up by choice.
	pl.Steps = append(pl.Steps, creditSteps(eff, params, today, &pl)...)
	if open && registered {
		pl.Stage = "Toolkit redeemed"
		_, hasLoan2 := latest(eff, KLoan2)
		switch {
		case pl.Loan2Open && !hasLoan2:
			pl.Next, pl.NextKind = "Every condition for the second loan tranche is met on the record. If the artisan wants it, apply at the bank, which decides.", "act"
		case pl.Next == "":
			pl.Next, pl.NextKind = "Every stage up to the toolkit is done. Credit and the digital incentive are optional: see below.", "done"
		}
	}

	pl.Money = moneyLines(eff, params)
	pl.Digital, pl.DigitalSum = digitalMonths(eff)
	return pl
}

func creditSteps(eff []Event, params Params, today Date, pl *Pipeline) []Step {
	basic, trained := latest(eff, KBasicTraining)
	loan1, hasLoan1 := latest(eff, KLoan1)
	loan2, hasLoan2 := latest(eff, KLoan2)
	adv, hasAdv := latest(eff, KAdvTraining)

	s1 := Step{Key: string(KLoan1), Label: "First loan tranche (optional)"}
	switch {
	case hasLoan1:
		s1.State, s1.On, s1.Detail = StateDone, loan1.On, describe(loan1)
	case trained:
		s1.State, s1.Detail = StateOptional, "Open to apply: basic training completed on "+basic.On.String()+". Up to "+FormatRupees(params.Loan1MaxPaise)+" over 18 months at 5%."
	default:
		s1.State, s1.Detail = StateBlocked, "Needs basic training completed first."
	}

	adv1 := Step{Key: string(KAdvTraining), Label: "Advanced training, 15 days (optional)"}
	if hasAdv {
		adv1.State, adv1.On, adv1.Detail = StateDone, adv.On, describe(adv)
	} else {
		adv1.State, adv1.Detail = StateOptional, "Optional. One of the two ways to qualify for the second loan tranche."
	}

	pl.Loan2, pl.Loan2Open = loan2Conditions(eff, params, today)
	s2 := Step{Key: string(KLoan2), Label: "Second loan tranche (optional)"}
	switch {
	case hasLoan2:
		s2.State, s2.On, s2.Detail = StateDone, loan2.On, describe(loan2)
	case pl.Loan2Open:
		s2.State, s2.Detail = StateOptional, "Every condition below is met on the record. The bank decides."
	default:
		var unmet []string
		for _, c := range pl.Loan2 {
			if !c.Met {
				unmet = append(unmet, c.Label)
			}
		}
		s2.State, s2.Detail = StateBlocked, "Not yet: "+strings.Join(unmet, "; ")+"."
	}
	return []Step{s1, adv1, s2}
}

func loan2Conditions(eff []Event, params Params, today Date) ([]Condition, bool) {
	loan1, hasLoan1 := latest(eff, KLoan1)
	status, hasStatus := latest(eff, KLoan1Status)
	_, hasAdv := latest(eff, KAdvTraining)
	digitalUse := false
	for _, e := range eff {
		if e.Kind == KDigitalMonth && e.Count > 0 {
			digitalUse = true
		}
	}
	var cs []Condition
	c1 := Condition{Label: "First tranche availed", Met: hasLoan1, Source: pibURL}
	if hasLoan1 {
		c1.Detail = "Disbursed " + loan1.On.String() + "."
	} else {
		c1.Detail = "No first-tranche disbursement recorded."
	}
	cs = append(cs, c1)

	c2 := Condition{Label: "First loan account standard (or fully repaid)", Source: pibURL}
	switch {
	case !hasStatus:
		c2.Detail = "No account status recorded. Record what the bank says."
	case status.Outcome == "overdue":
		c2.Detail = "Recorded overdue on " + status.On.String() + "."
	default:
		c2.Met = true
		c2.Detail = "Recorded " + status.Outcome + " on " + status.On.String() + "."
	}
	c2.Detail += " Sources differ: PIB (16 Sep 2025) says a standard account; Indian Bank and SIDBI say the first tranche fully repaid. Ask the bank which it applies."
	cs = append(cs, c2)

	c3 := Condition{Label: "Digital transactions adopted, or advanced training done", Met: digitalUse || hasAdv, Source: pibURL}
	switch {
	case hasAdv && digitalUse:
		c3.Detail = "Both recorded."
	case hasAdv:
		c3.Detail = "Advanced training recorded."
	case digitalUse:
		c3.Detail = "Digital transactions recorded."
	default:
		c3.Detail = "Neither recorded."
	}
	cs = append(cs, c3)

	c4 := Condition{Label: fmt.Sprintf("%d months since the first disbursement", params.Loan2GapMonths), Source: indianBank}
	if hasLoan1 {
		from := AddMonths(loan1.On, params.Loan2GapMonths)
		c4.Met = !today.Before(from)
		c4.Detail = "From " + from.String() + ". Stated by Indian Bank, not on the portal."
	} else {
		c4.Detail = "Counts from the first disbursement, which is not recorded."
	}
	cs = append(cs, c4)

	all := true
	for _, c := range cs {
		all = all && c.Met
	}
	return cs, all
}

func moneyLines(eff []Event, params Params) []MoneyLine {
	var out []MoneyLine
	for _, e := range eff {
		switch e.Kind {
		case KBasicTraining, KAdvTraining:
			expected := int64(e.Days) * e.RatePaise
			line := MoneyLine{Label: map[Kind]string{KBasicTraining: "Basic training stipend", KAdvTraining: "Advanced training stipend"}[e.Kind], Seq: e.Seq, Expected: FormatRupees(expected), Recorded: e.HasAmount,
				Reasoning: fmt.Sprintf("%d days × %s a day (the rate when this entry was made)", e.Days, FormatRupees(e.RatePaise))}
			if e.HasAmount {
				line.Received = FormatRupees(e.AmountPaise)
				line.GapPaise = expected - e.AmountPaise
				line.Gap = FormatRupees(line.GapPaise)
			} else {
				line.Received = "not recorded"
			}
			out = append(out, line)
		case KToolkitIssued:
			line := MoneyLine{Label: "Toolkit e-voucher", Seq: e.Seq, Expected: "up to " + FormatRupees(params.ToolkitMaxPaise), Recorded: e.HasAmount,
				Reasoning: "The scheme states a grant of up to this amount; a voucher for less is not by itself wrong."}
			if e.HasAmount {
				line.Received = FormatRupees(e.AmountPaise)
			} else {
				line.Received = "not recorded"
			}
			out = append(out, line)
		}
	}
	return out
}

func digitalMonths(eff []Event) ([]DigitalMonth, string) {
	var out []DigitalMonth
	var totalExpected, totalCredited int64
	for _, e := range eff {
		if e.Kind != KDigitalMonth {
			continue
		}
		counted := e.Count
		if counted > e.Cap {
			counted = e.Cap
		}
		expected := int64(counted) * e.RatePaise
		d := DigitalMonth{Seq: e.Seq, Month: e.Month, Count: e.Count, Counted: counted, OverCap: e.Count - counted, Cap: e.Cap, Expected: FormatRupees(expected)}
		totalExpected += expected
		if e.HasAmount {
			d.Credited = FormatRupees(e.AmountPaise)
			d.GapPaise = expected - e.AmountPaise
			totalCredited += e.AmountPaise
		} else {
			d.Credited, d.CreditedNone = "not recorded", true
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Month < out[j].Month })
	if len(out) == 0 {
		return out, ""
	}
	return out, fmt.Sprintf("Expected %s across %d month(s) at the figures in force when each was recorded; recorded as credited %s.",
		FormatRupees(totalExpected), len(out), FormatRupees(totalCredited))
}

// orderWarnings flags entries dated before the stage they depend on. They are
// not refused, because records are often typed in late and the paper may be
// right, but they are shown so a wrong date does not pass unseen.
func orderWarnings(eff []Event, params Params) []string {
	first := map[Kind]Date{}
	for _, e := range eff {
		if _, seen := first[e.Kind]; !seen {
			first[e.Kind] = e.On
		}
	}
	var out []string
	needs := func(k, before Kind) {
		on, has := first[k]
		if !has {
			return
		}
		dep, hasDep := first[before]
		if !hasDep {
			out = append(out, fmt.Sprintf("%s is recorded, but %s is not.", kindLabel(k), kindLabel(before)))
		} else if on.Before(dep) {
			out = append(out, fmt.Sprintf("%s is dated %s, before %s on %s. Check both dates.", kindLabel(k), on, kindLabel(before), dep))
		}
	}
	for i := 1; i < len(chain); i++ {
		needs(chain[i].kind, chain[i-1].kind)
	}
	needs(KLoan1, KBasicTraining)
	needs(KLoan1Status, KLoan1)
	needs(KAdvTraining, KBasicTraining)
	needs(KLoan2, KLoan1)
	if l1, ok := first[KLoan1]; ok {
		if l2, ok := first[KLoan2]; ok && l2.Before(AddMonths(l1, params.Loan2GapMonths)) && !l2.Before(l1) {
			out = append(out, fmt.Sprintf("The second tranche (%s) is less than %d months after the first (%s). Check the dates.", l2, params.Loan2GapMonths, l1))
		}
	}
	for _, e := range eff {
		if (e.Kind == KVerifyGP || e.Kind == KVerifyDIC || e.Kind == KVerifyScreening) && e.Outcome == "rejected" {
			for _, later := range eff {
				if later.On.After(e.On) && later.Kind != e.Kind && later.Kind != KDigitalMonth && later.Kind != KLoan1Status {
					out = append(out, fmt.Sprintf("%s is recorded as rejected on %s, but later stages are recorded too. If it was re-examined and passed, record that.", kindLabel(e.Kind), e.On))
					break
				}
			}
		}
	}
	return out
}

func describe(e Event) string {
	var parts []string
	if e.Outcome != "" {
		parts = append(parts, e.Outcome)
	}
	if e.Days > 0 {
		parts = append(parts, fmt.Sprintf("%d days", e.Days))
	}
	if e.HasAmount {
		parts = append(parts, FormatRupees(e.AmountPaise))
	}
	if e.Ref != "" {
		parts = append(parts, "ref "+e.Ref)
	}
	parts = append(parts, "entry #"+fmt.Sprint(e.Seq))
	return "On " + e.On.String() + ": " + strings.Join(parts, ", ") + "."
}

func kindLabel(k Kind) string {
	if info, ok := kindInfo(k); ok {
		return info.Label
	}
	return string(k)
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
