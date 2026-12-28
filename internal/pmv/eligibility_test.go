package pmv

import (
	"strings"
	"testing"
)

func d(s string) Date {
	v, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return v
}

// complete is an artisan with every question answered and nothing excluding.
func complete() Profile {
	return Profile{ID: "A1", Name: "Test Potter", Trade: "potter", DOB: d("1990-05-10"), Village: "Village X",
		HandsAndTools: Yes, SelfEmployed: Yes, EngagedNow: Yes, GovtService: No, FamilyRegistered: No,
		IncomeTaxPayer: No, PriorLoan: No}
}

func finding(t *testing.T, e Eligibility, prefix string) Finding {
	t.Helper()
	for _, f := range e.Findings {
		if strings.HasPrefix(f.Rule, prefix) {
			return f
		}
	}
	t.Fatalf("no finding starting %q in %+v", prefix, e.Findings)
	return Finding{}
}

// Failure mode 1: a pre-check that reads as a grant of eligibility.
func TestNoAnswerSetEverReadsAsEligible(t *testing.T) {
	e := CheckEligibility(complete(), d("2026-12-29"), "today", DefaultParams(), nil)
	if e.Verdict != VerdictNoneFound {
		t.Fatalf("verdict %q, want %q: %s", e.Verdict, VerdictNoneFound, e.Headline)
	}
	h := strings.ToLower(e.Headline)
	if !strings.Contains(h, "not a finding of eligibility") || !strings.Contains(h, "enrolment may have closed") {
		t.Fatalf("the best verdict does not say it is not eligibility: %q", e.Headline)
	}
	if finding(t, e, "Enrolment is open").Outcome != OutcomeCheck {
		t.Fatal("whether enrolment is open is presented as settled")
	}
	for _, f := range e.Findings {
		if f.Source == "" && f.Basis != "unconfirmed" {
			t.Errorf("rule %q has no source and is not marked unconfirmed", f.Rule)
		}
	}
}

func TestAnUnansweredQuestionGivesNoVerdict(t *testing.T) {
	p := complete()
	p.GovtService = Unanswered
	e := CheckEligibility(p, d("2026-12-29"), "today", DefaultParams(), nil)
	if e.Verdict != VerdictIncomplete {
		t.Fatalf("verdict %q with an unanswered question", e.Verdict)
	}
	p = complete()
	p.Trade = ""
	if v := CheckEligibility(p, d("2026-12-29"), "", DefaultParams(), nil).Verdict; v != VerdictIncomplete {
		t.Fatalf("no trade chosen gave %q", v)
	}
}

func TestExclusionsNameTheRule(t *testing.T) {
	cases := map[string]func(*Profile){
		"government service": func(p *Profile) { p.GovtService = Yes },
		"family registered":  func(p *Profile) { p.FamilyRegistered = Yes },
		"not self-employed":  func(p *Profile) { p.SelfEmployed = No },
		"not in the trade":   func(p *Profile) { p.Trade = "plumber" },
	}
	for name, change := range cases {
		p := complete()
		change(&p)
		e := CheckEligibility(p, d("2026-12-29"), "", DefaultParams(), nil)
		if e.Verdict != VerdictExcluded || !strings.Contains(e.Headline, "Excluded on the answers given: ") {
			t.Errorf("%s: verdict %q, headline %q", name, e.Verdict, e.Headline)
		}
	}
	// An exclusion outranks an unanswered question.
	p := complete()
	p.GovtService, p.IncomeTaxPayer = Yes, Unanswered
	if v := CheckEligibility(p, d("2026-12-29"), "", DefaultParams(), nil).Verdict; v != VerdictExcluded {
		t.Fatalf("got %q", v)
	}
}

// The income-tax exclusion named in the catalog entry is not in any official
// source read: it must prompt a question, never exclude on its own.
func TestIncomeTaxIsACheckNotAnExclusion(t *testing.T) {
	p := complete()
	p.IncomeTaxPayer = Yes
	e := CheckEligibility(p, d("2026-12-29"), "", DefaultParams(), nil)
	if e.Verdict != VerdictCheck {
		t.Fatalf("verdict %q", e.Verdict)
	}
	if f := finding(t, e, "Income-tax"); f.Basis != "unconfirmed" || f.Outcome != OutcomeCheck {
		t.Fatalf("%+v", f)
	}
}

// Failure mode 2: date boundaries. Age is counted on the registration date.
func TestAgeBoundaryOnTheEighteenthBirthday(t *testing.T) {
	p := complete()
	p.DOB = d("2008-12-30")
	if f := finding(t, CheckEligibility(p, d("2026-12-29"), "", DefaultParams(), nil), "At least 18"); f.Outcome != OutcomeExcluded ||
		!strings.Contains(f.Detail, "Turns 18 on 2026-12-30") {
		t.Fatalf("a day before the 18th birthday: %+v", f)
	}
	if f := finding(t, CheckEligibility(p, d("2026-12-30"), "", DefaultParams(), nil), "At least 18"); f.Outcome != OutcomeOK {
		t.Fatalf("on the 18th birthday: %+v", f)
	}
}

func TestLeapDayBirthdayCountsFromFirstMarch(t *testing.T) {
	if a := AgeOn(d("2008-02-29"), d("2026-02-28")); a != 17 {
		t.Fatalf("age on 28 Feb 2026 = %d, want 17", a)
	}
	if a := AgeOn(d("2008-02-29"), d("2026-03-01")); a != 18 {
		t.Fatalf("age on 1 Mar 2026 = %d, want 18", a)
	}
	if a := AgeOn(d("2008-02-29"), d("2028-02-29")); a != 20 {
		t.Fatalf("age on 29 Feb 2028 = %d, want 20", a)
	}
	p := complete()
	p.DOB = d("2008-02-29")
	f := finding(t, CheckEligibility(p, d("2026-02-28"), "", DefaultParams(), nil), "At least 18")
	if f.Outcome != OutcomeExcluded || !strings.Contains(f.Detail, "Turns 18 on 2026-03-01") {
		t.Fatalf("%+v", f)
	}
}

func TestPriorLoanFiveYearWindow(t *testing.T) {
	on := d("2026-12-29")
	cases := []struct {
		scheme, loanOn string
		repaid         Answer
		want           string
	}{
		{"pmegp", "2021-12-28", No, OutcomeOK},        // a day more than five years before
		{"pmegp", "2021-12-29", No, OutcomeCheck},     // exactly five years: not stated, ask
		{"pmegp", "2021-12-30", No, OutcomeExcluded},  // inside
		{"pmegp", "2025-06-01", Yes, OutcomeExcluded}, // repaid does not help PMEGP
		{"mudra", "2025-06-01", Yes, OutcomeCheck},    // repaid Mudra: some guidelines allow, ask
		{"svanidhi", "2025-06-01", No, OutcomeExcluded},
		{"mudra", "", No, OutcomeMissing},
		{"", "2025-06-01", No, OutcomeMissing},
		{"other", "2027-01-05", No, OutcomeMissing}, // after the registration date: a typing error
	}
	for _, c := range cases {
		p := complete()
		p.PriorLoan, p.PriorLoanScheme, p.PriorLoanRepaid = Yes, c.scheme, c.repaid
		if c.loanOn != "" {
			p.PriorLoanOn = d(c.loanOn)
		}
		f := priorLoanFinding(p, on, DefaultParams())
		if f.Outcome != c.want {
			t.Errorf("%s loan on %s (repaid %q): %q, want %q (%s)", c.scheme, c.loanOn, c.repaid, f.Outcome, c.want, f.Detail)
		}
	}
}

// Failure mode 3: one member per family, typed two ways.
func TestFamilyLookalikesMatchAcrossSpelling(t *testing.T) {
	r := New()
	a, _ := r.PutArtisan(Profile{Name: "Asha Rao", Village: "Kumbharwada", RationCard: "MH-12/3456"})
	b, _ := r.PutArtisan(Profile{Name: "Ramesh Rao", Village: "kumbharwada ", SpouseName: "asha  rao.", RationCard: ""})
	c, _ := r.PutArtisan(Profile{Name: "Someone Else", Village: "Elsewhere", RationCard: "mh 12 3456"})
	if got := r.Lookalikes(b); len(got) != 1 || !strings.Contains(got[0], "Asha Rao") {
		t.Fatalf("spouse match: %v", got)
	}
	if got := r.Lookalikes(a); len(got) != 2 {
		t.Fatalf("Asha should match Ramesh (spouse) and the same ration card: %v", got)
	}
	if got := r.Lookalikes(c); len(got) != 1 || !strings.Contains(got[0], "same ration card") {
		t.Fatalf("ration card match: %v", got)
	}
	p := complete()
	e := CheckEligibility(p, d("2026-12-29"), "", DefaultParams(), r.Lookalikes(a))
	if e.Verdict != VerdictCheck || finding(t, e, "Only one member").Outcome != OutcomeCheck {
		t.Fatalf("a look-alike family member did not raise a check: %s", e.Headline)
	}
}

func TestMissingDocuments(t *testing.T) {
	p := Profile{DocAadhaar: Yes, DocMobileLinked: No, DocBank: Yes, DocFamilyList: Yes}
	got := MissingDocuments(p)
	if len(got) != 1 || !strings.Contains(got[0], "Mobile") {
		t.Fatalf("%v", got)
	}
	if got := MissingDocuments(Profile{}); len(got) != 4 {
		t.Fatalf("an empty profile is missing %d documents, want 4", len(got))
	}
}
