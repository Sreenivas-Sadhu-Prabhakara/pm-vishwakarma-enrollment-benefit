package pmv

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local)
var today = d("2026-12-29")

func ready() Profile {
	p := complete()
	p.ID = ""
	p.DocAadhaar, p.DocMobileLinked, p.DocBank, p.DocRationCard = Yes, Yes, Yes, Yes
	return p
}

func setup(t *testing.T) (*Register, string) {
	t.Helper()
	r := New()
	p, err := r.PutArtisan(ready())
	if err != nil {
		t.Fatal(err)
	}
	return r, p.ID
}

func must(t *testing.T, r *Register, in EventInput) Event {
	t.Helper()
	ev, err := r.Append(in, now)
	if err != nil {
		t.Fatalf("append %+v: %v", in, err)
	}
	return ev
}

func file(t *testing.T, r *Register, id string) File {
	t.Helper()
	f, err := r.File(id, today)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func stepState(t *testing.T, f File, key string) Step {
	t.Helper()
	for _, s := range f.Pipeline.Steps {
		if s.Key == key {
			return s
		}
	}
	t.Fatalf("no step %q", key)
	return Step{}
}

// Failure mode 4: the next action names the right stage, and a wait that has
// gone on too long is called stalled rather than "in progress".
func TestNextActionWalksTheChain(t *testing.T) {
	r, id := setup(t)
	f := file(t, r, id)
	if f.Pipeline.NextKind != "act" || !strings.Contains(f.Pipeline.Next, "CSC") || !strings.Contains(f.Pipeline.Next, "still open") {
		t.Fatalf("before registration: %q", f.Pipeline.Next)
	}

	must(t, r, EventInput{Artisan: id, Kind: KRegistered, On: "2026-12-01"})
	f = file(t, r, id)
	if f.Pipeline.NextKind != "wait" || !strings.Contains(f.Pipeline.Next, "Gram Panchayat") || f.Pipeline.WaitingDays != 28 {
		t.Fatalf("after registration: %q (%d days)", f.Pipeline.Next, f.Pipeline.WaitingDays)
	}
	if f.Eligibility.On != d("2026-12-01") {
		t.Fatalf("eligibility judged on %s, want the registration date", f.Eligibility.On)
	}

	r.Params.StallDays = 20
	f = file(t, r, id)
	if f.Pipeline.NextKind != "stalled" || stepState(t, f, string(KVerifyGP)).State != StateStalled {
		t.Fatalf("28 days with a 20-day threshold: %q", f.Pipeline.Next)
	}
}

func TestMissingDocumentsAreTheNextAction(t *testing.T) {
	r := New()
	p := complete()
	p.ID = ""
	p.DocAadhaar, p.DocBank = Yes, Yes
	p, _ = r.PutArtisan(p)
	f := file(t, r, p.ID)
	if !strings.Contains(f.Pipeline.Next, "Mobile number linked to Aadhaar") || !strings.Contains(f.Pipeline.Next, "Ration card") {
		t.Fatalf("next = %q", f.Pipeline.Next)
	}
}

func TestExcludedArtisanIsToldNotToEnrol(t *testing.T) {
	r := New()
	p := ready()
	p.GovtService = Yes
	p, _ = r.PutArtisan(p)
	f := file(t, r, p.ID)
	if f.Pipeline.NextKind != "stop" || !strings.Contains(f.Pipeline.Next, "Do not enrol") {
		t.Fatalf("%q", f.Pipeline.Next)
	}
}

func TestRejectionStopsThePipelineWithTheReason(t *testing.T) {
	r, id := setup(t)
	must(t, r, EventInput{Artisan: id, Kind: KRegistered, On: "2026-10-01"})
	must(t, r, EventInput{Artisan: id, Kind: KVerifyGP, On: "2026-10-20", Outcome: "passed"})
	if _, err := r.Append(EventInput{Artisan: id, Kind: KVerifyDIC, On: "2026-11-10", Outcome: "rejected"}, now); err == nil {
		t.Fatal("a rejection without a reason was accepted")
	}
	must(t, r, EventInput{Artisan: id, Kind: KVerifyDIC, On: "2026-11-10", Outcome: "rejected", Reason: "trade not verified"})
	f := file(t, r, id)
	if f.Pipeline.NextKind != "stalled" || !strings.Contains(f.Pipeline.Next, "trade not verified") {
		t.Fatalf("%q", f.Pipeline.Next)
	}
	if stepState(t, f, string(KVerifyScreening)).State != StateLater {
		t.Fatal("a stage after a rejection is not shown as later")
	}
	// Re-examined and passed: the later entry by date wins.
	must(t, r, EventInput{Artisan: id, Kind: KVerifyDIC, On: "2026-12-05", Outcome: "passed"})
	f = file(t, r, id)
	if !strings.Contains(f.Pipeline.Next, "Screening Committee") {
		t.Fatalf("after re-examination: %q", f.Pipeline.Next)
	}
}

// The second loan is never shown as open until every condition is on record.
func TestSecondTrancheNeedsEveryCondition(t *testing.T) {
	r, id := setup(t)
	for _, in := range []EventInput{
		{Kind: KRegistered, On: "2025-01-10"}, {Kind: KVerifyGP, On: "2025-01-20", Outcome: "passed"},
		{Kind: KVerifyDIC, On: "2025-02-01", Outcome: "passed"}, {Kind: KVerifyScreening, On: "2025-02-10", Outcome: "passed"},
		{Kind: KCertificate, On: "2025-02-15"}, {Kind: KSkillVerified, On: "2025-03-01"},
		{Kind: KBasicTraining, On: "2025-03-08", Days: "6", Amount: "3,000"}, {Kind: KToolkitIssued, On: "2025-03-10", Amount: "15,000"},
		{Kind: KToolkitRedeemed, On: "2025-03-20", Amount: "15000"},
	} {
		in.Artisan = id
		must(t, r, in)
	}
	f := file(t, r, id)
	if f.Pipeline.NextKind != "done" || stepState(t, f, string(KLoan1)).State != StateOptional {
		t.Fatalf("after toolkit: %q / %s", f.Pipeline.Next, stepState(t, f, string(KLoan1)).State)
	}
	if f.Pipeline.Loan2Open {
		t.Fatal("second tranche open with no first loan")
	}

	must(t, r, EventInput{Artisan: id, Kind: KLoan1, On: "2026-08-01", Amount: "1,00,000"})
	must(t, r, EventInput{Artisan: id, Kind: KLoan1Status, On: "2026-12-01", Outcome: "standard"})
	if file(t, r, id).Pipeline.Loan2Open {
		t.Fatal("open with no digital use and no advanced training")
	}
	must(t, r, EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-11", Count: "40"})
	f = file(t, r, id)
	if f.Pipeline.Loan2Open {
		t.Fatal("open less than six months after the first disbursement (2026-08-01 + 6 = 2027-02-01)")
	}
	r.Params.Loan2GapMonths = 4
	if f := file(t, r, id); !f.Pipeline.Loan2Open || !strings.Contains(f.Pipeline.Next, "second loan tranche is met") {
		t.Fatalf("not open once every condition is met: %q", f.Pipeline.Next)
	}
	// An overdue account closes it again: the latest status by date wins.
	must(t, r, EventInput{Artisan: id, Kind: KLoan1Status, On: "2026-12-20", Outcome: "overdue"})
	if file(t, r, id).Pipeline.Loan2Open {
		t.Fatal("open with the first loan overdue")
	}

	if _, err := r.Append(EventInput{Artisan: id, Kind: KLoan2, On: "2026-12-21", Amount: "2,00,001"}, now); err == nil {
		t.Fatal("a second tranche above Rs 2,00,000 was accepted")
	}
}

// Failure mode 5: money. The digital incentive is capped per month, and an
// expected stipend uses the rate in force when the entry was made.
func TestDigitalIncentiveCapPerMonth(t *testing.T) {
	r, id := setup(t)
	must(t, r, EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-10", Count: "250", Amount: "100"})
	must(t, r, EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-11", Count: "60", Amount: "50"})
	must(t, r, EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-12", Count: "0"})
	f := file(t, r, id)
	got := f.Pipeline.Digital
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	if got[0].Counted != 100 || got[0].OverCap != 150 || got[0].Expected != "Rs 100.00" || got[0].GapPaise != 0 {
		t.Fatalf("October: %+v", got[0])
	}
	if got[1].Expected != "Rs 60.00" || got[1].GapPaise != 10_00 {
		t.Fatalf("November: %+v", got[1])
	}
	if !strings.Contains(f.Pipeline.DigitalSum, "Expected Rs 160.00") || !strings.Contains(f.Pipeline.DigitalSum, "credited Rs 150.00") {
		t.Fatalf("%q", f.Pipeline.DigitalSum)
	}
	if _, err := r.Append(EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-11", Count: "70"}, now); err == nil {
		t.Fatal("a second entry for November would count the month twice")
	}
}

func TestStipendUsesTheRateSnapshotInTheEntry(t *testing.T) {
	r, id := setup(t)
	must(t, r, EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-10", Days: "7", Amount: "3,000"})
	line := file(t, r, id).Pipeline.Money[0]
	if line.Expected != "Rs 3,500.00" || line.GapPaise != 500_00 {
		t.Fatalf("%+v", line)
	}
	r.Params.StipendPerDayPaise = 600_00 // a later revision must not rewrite an old entry
	if again := file(t, r, id).Pipeline.Money[0]; again.Expected != "Rs 3,500.00" {
		t.Fatalf("a changed rate rewrote history: %+v", again)
	}
}

// Failure mode 6: the log is append-only, a correction supersedes, and the
// order entries were typed in does not change the answer.
func TestCorrectionsSupersedeAndCannotFork(t *testing.T) {
	r, id := setup(t)
	first := must(t, r, EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-10", Days: "5", Amount: "2,500"})
	if _, err := r.Append(EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-11", Days: "6"}, now); err == nil {
		t.Fatal("a second basic-training entry would count the stipend twice")
	}
	fix := must(t, r, EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-10", Days: "7", Amount: "3,500", Supersedes: first.Seq})
	if _, err := r.Append(EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-10", Days: "6", Supersedes: first.Seq}, now); err == nil {
		t.Fatal("an entry was corrected twice, forking the record")
	}
	f := file(t, r, id)
	if len(f.Log) != 2 || f.Log[0].SupersededBy != fix.Seq {
		t.Fatalf("the original is not kept and marked: %+v", f.Log)
	}
	if m := f.Pipeline.Money; len(m) != 1 || m[0].Expected != "Rs 3,500.00" || m[0].GapPaise != 0 {
		t.Fatalf("money after correction: %+v", m)
	}
	// Withdraw the correction: nothing is left, both entries stay in the log.
	if _, err := r.Append(EventInput{Artisan: id, Supersedes: fix.Seq, Void: true}, now); err == nil {
		t.Fatal("a withdrawal without a reason was accepted")
	}
	must(t, r, EventInput{Artisan: id, Supersedes: fix.Seq, Void: true, Reason: "wrong artisan"})
	f = file(t, r, id)
	if len(f.Log) != 3 || len(f.Pipeline.Money) != 0 {
		t.Fatalf("after withdrawal: log %d, money %+v", len(f.Log), f.Pipeline.Money)
	}
}

func TestReplayOrderDoesNotDependOnTypingOrder(t *testing.T) {
	inOrder, a := setup(t)
	late, b := setup(t)
	steps := []EventInput{
		{Kind: KRegistered, On: "2026-09-01"}, {Kind: KVerifyGP, On: "2026-09-15", Outcome: "passed"},
		{Kind: KVerifyDIC, On: "2026-10-01", Outcome: "passed"},
	}
	for _, in := range steps {
		in.Artisan = a
		must(t, inOrder, in)
	}
	// The same facts typed in reverse, with the GP stage first entered wrongly
	// as a rejection and corrected afterwards.
	in := steps[2]
	in.Artisan = b
	must(t, late, in)
	wrong := must(t, late, EventInput{Artisan: b, Kind: KVerifyGP, On: "2026-09-15", Outcome: "rejected", Reason: "typo"})
	must(t, late, EventInput{Artisan: b, Kind: KRegistered, On: "2026-09-01"})
	must(t, late, EventInput{Artisan: b, Kind: KVerifyGP, On: "2026-09-15", Outcome: "passed", Supersedes: wrong.Seq})

	fa, fb := file(t, inOrder, a), file(t, late, b)
	if fa.Pipeline.Next != fb.Pipeline.Next || fa.Pipeline.Stage != fb.Pipeline.Stage || len(fb.Pipeline.Warnings) != 0 {
		t.Fatalf("in order: %q / late: %q (warnings %v)", fa.Pipeline.Next, fb.Pipeline.Next, fb.Pipeline.Warnings)
	}
}

func TestOutOfOrderDatesAreFlagged(t *testing.T) {
	r, id := setup(t)
	must(t, r, EventInput{Artisan: id, Kind: KRegistered, On: "2026-09-01"})
	must(t, r, EventInput{Artisan: id, Kind: KVerifyGP, On: "2026-08-01", Outcome: "passed"})
	must(t, r, EventInput{Artisan: id, Kind: KLoan1, On: "2026-10-01", Amount: "50000"})
	w := strings.Join(file(t, r, id).Pipeline.Warnings, " | ")
	if !strings.Contains(w, "dated 2026-08-01, before Registered") || !strings.Contains(w, "First loan tranche disbursed is recorded, but Basic training completed is not") {
		t.Fatalf("%s", w)
	}
}

func TestEntriesAreValidated(t *testing.T) {
	r, id := setup(t)
	bad := []EventInput{
		{Artisan: id, Kind: KRegistered, On: "2027-01-05"},                       // future
		{Artisan: id, Kind: KRegistered, On: ""},                                 // no date
		{Artisan: id, Kind: "made-up", On: "2026-01-01"},                         // unknown kind
		{Artisan: "A99", Kind: KRegistered, On: "2026-01-01"},                    // unknown artisan
		{Artisan: id, Kind: KVerifyGP, On: "2026-01-01", Outcome: "maybe"},       // bad outcome
		{Artisan: id, Kind: KBasicTraining, On: "2026-01-01", Days: "1,5"},       // comma in a count
		{Artisan: id, Kind: KToolkitIssued, On: "2026-01-01", Amount: "1,50,00"}, // misplaced group
		{Artisan: id, Kind: KToolkitIssued, On: "2026-01-01", Amount: "15,001"},  // above the grant
		{Artisan: id, Kind: KLoan1, On: "2026-01-01"},                            // no amount
		{Artisan: id, Kind: KDigitalMonth, Month: "2026-13", Count: "4"},
		{Artisan: id, Kind: KDigitalMonth, Month: "2027-01", Count: "4"},   // a month not started         // bad month
		{Artisan: id, Kind: KRegistered, On: "2026-01-01", Supersedes: 42}, // unknown target
	}
	for _, in := range bad {
		if _, err := r.Append(in, now); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
	if len(r.Events) != 0 {
		t.Fatalf("refused entries left %d events", len(r.Events))
	}
}

func TestArtisanWithLogCannotBeDeleted(t *testing.T) {
	r, id := setup(t)
	must(t, r, EventInput{Artisan: id, Kind: KRegistered, On: "2026-09-01"})
	if err := r.RemoveArtisan(id); err == nil {
		t.Fatal("deleted an artisan with a benefit log")
	}
	p, _ := r.PutArtisan(Profile{Name: "Typo entry"})
	if err := r.RemoveArtisan(p.ID); err != nil {
		t.Fatal(err)
	}
}

func TestProfileValidation(t *testing.T) {
	r := New()
	for _, p := range []Profile{
		{Name: ""}, {Name: "x", Trade: "plumber"}, {Name: "x", Mobile: "12345"}, {Name: "x", BankIFSC: "SBIN1234567"},
		{Name: "x", HandsAndTools: "maybe"}, {Name: "x", PriorLoanScheme: "kcc", PriorLoan: Yes},
	} {
		if _, err := r.PutArtisan(p); err == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	p, err := r.PutArtisan(Profile{Name: "x", Mobile: "+91 98765 43210", BankIFSC: "sbin0001234", PriorLoan: No, PriorLoanScheme: "mudra"})
	if err != nil || p.Mobile != "9876543210" || p.BankIFSC != "SBIN0001234" || p.PriorLoanScheme != "" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestBoardPutsStalledFirst(t *testing.T) {
	r := New()
	a, _ := r.PutArtisan(ready())
	b, _ := r.PutArtisan(ready())
	must(t, r, EventInput{Artisan: b.ID, Kind: KRegistered, On: "2026-06-01"})
	rows := r.Board(today)
	if rows[0].ID != b.ID || rows[0].NextKind != "stalled" || rows[1].ID != a.ID {
		t.Fatalf("%+v", rows)
	}
}

// Review: a correction typed after a scheme figure changed re-snapshotted the
// new figure, so a 5-day training at Rs 500 corrected to 6 days expected
// Rs 3,600 and showed Rs 600 more as a gap than was ever owed.
func TestCorrectionKeepsTheOriginalsRateAndCap(t *testing.T) {
	r, id := setup(t)
	train := must(t, r, EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-10", Days: "5", Amount: "2,500"})
	month := must(t, r, EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-11", Count: "120", Amount: "100"})
	r.Params.StipendPerDayPaise, r.Params.DigitalPerTxnPaise, r.Params.DigitalMonthlyCap = 600_00, 2_00, 50
	must(t, r, EventInput{Artisan: id, Kind: KBasicTraining, On: "2026-06-10", Days: "6", Amount: "2,500", Supersedes: train.Seq})
	must(t, r, EventInput{Artisan: id, Kind: KDigitalMonth, Month: "2026-11", Count: "130", Amount: "100", Supersedes: month.Seq})
	pl := file(t, r, id).Pipeline
	if m := pl.Money[0]; m.Expected != "Rs 3,000.00" || m.GapPaise != 500_00 {
		t.Fatalf("stipend after a late correction: %+v", m)
	}
	if d := pl.Digital[0]; d.Counted != 100 || d.Expected != "Rs 100.00" {
		t.Fatalf("digital month after a late correction: %+v", d)
	}
}

// Review: a Rs 0 disbursement was accepted and then counted as "first tranche
// availed", opening the second-tranche gate and its six-month clock.
func TestLoanDisbursementMustBeMoreThanNought(t *testing.T) {
	r, id := setup(t)
	for _, k := range []Kind{KLoan1, KLoan2} {
		if _, err := r.Append(EventInput{Artisan: id, Kind: k, On: "2026-10-01", Amount: "0"}, now); err == nil {
			t.Errorf("%s of Rs 0 was accepted", k)
		}
	}
}
