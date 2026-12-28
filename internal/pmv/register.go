package pmv

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Register is everything a facilitator keeps: the scheme figures in force,
// the artisans, and one append-only log of what has happened to each.
type Register struct {
	Params   Params    `json:"params"`
	Artisans []Profile `json:"artisans"`
	Events   []Event   `json:"events"`
	NextSeq  int       `json:"nextSeq"`
	NextID   int       `json:"nextId"`
}

// New is an empty register with the published figures.
func New() *Register {
	return &Register{Params: DefaultParams(), Artisans: []Profile{}, Events: []Event{}, NextSeq: 1, NextID: 1}
}

// Normalise repairs what an older or hand-edited file may lack, without
// inventing anything: missing lists become empty ones and the counters move
// past every number already used, so no two entries can share a number.
func (r *Register) Normalise() {
	if r.Artisans == nil {
		r.Artisans = []Profile{}
	}
	if r.Events == nil {
		r.Events = []Event{}
	}
	if r.Params == (Params{}) {
		r.Params = DefaultParams()
	}
	for _, e := range r.Events {
		if e.Seq >= r.NextSeq {
			r.NextSeq = e.Seq + 1
		}
	}
	for _, a := range r.Artisans {
		var n int
		if _, err := fmt.Sscanf(a.ID, "A%d", &n); err == nil && n >= r.NextID {
			r.NextID = n + 1
		}
	}
	if r.NextSeq < 1 {
		r.NextSeq = 1
	}
	if r.NextID < 1 {
		r.NextID = 1
	}
}

// Find returns an artisan by id.
func (r *Register) Find(id string) (Profile, bool) {
	for _, a := range r.Artisans {
		if a.ID == id {
			return a, true
		}
	}
	return Profile{}, false
}

// PutArtisan adds a new artisan (empty ID) or replaces an existing one's
// profile. The profile is the facilitator's working notes and answers, so it
// can be edited; the benefit log cannot.
func (r *Register) PutArtisan(p Profile) (Profile, error) {
	p.Name = trimTo(p.Name, 120)
	if p.Name == "" {
		return Profile{}, fmt.Errorf("give the artisan's name")
	}
	if p.Trade != "" {
		if _, ok := TradeByCode(p.Trade); !ok {
			return Profile{}, fmt.Errorf("%q is not one of the 18 trades", p.Trade)
		}
	}
	if p.PriorLoanScheme != "" {
		if _, ok := priorSchemes[p.PriorLoanScheme]; !ok {
			return Profile{}, fmt.Errorf("%q is not a loan scheme this form offers", p.PriorLoanScheme)
		}
	}
	for name, a := range map[string]Answer{
		"hands and tools": p.HandsAndTools, "self-employed": p.SelfEmployed, "engaged now": p.EngagedNow,
		"government service": p.GovtService, "family registered": p.FamilyRegistered, "income tax": p.IncomeTaxPayer,
		"prior loan": p.PriorLoan, "prior loan repaid": p.PriorLoanRepaid, "Aadhaar": p.DocAadhaar,
		"mobile linked": p.DocMobileLinked, "bank": p.DocBank, "ration card": p.DocRationCard, "family list": p.DocFamilyList,
	} {
		if a != Yes && a != No && a != Unanswered {
			return Profile{}, fmt.Errorf("the answer to %q must be yes, no or blank", name)
		}
	}
	if m := strings.TrimSpace(p.Mobile); m != "" {
		digits := strings.TrimPrefix(strings.ReplaceAll(m, " ", ""), "+91")
		if len(digits) != 10 || strings.Trim(digits, "0123456789") != "" {
			return Profile{}, fmt.Errorf("%q is not a 10-digit Indian mobile number", m)
		}
		p.Mobile = digits
	}
	if ifsc := strings.ToUpper(strings.TrimSpace(p.BankIFSC)); ifsc != "" {
		// IFSC: four letters, a nought, six letters or digits.
		ok := len(ifsc) == 11 && ifsc[4] == '0'
		for i, c := range ifsc {
			if i < 4 && !unicode.IsLetter(c) || i > 4 && !unicode.IsLetter(c) && !unicode.IsDigit(c) {
				ok = false
			}
		}
		if !ok {
			return Profile{}, fmt.Errorf("%q is not an IFSC code (four letters, a 0, then six letters or digits)", p.BankIFSC)
		}
		p.BankIFSC = ifsc
	}
	if !p.DOB.Zero() && p.DOB.After(Today()) {
		return Profile{}, fmt.Errorf("the date of birth %s is in the future", p.DOB)
	}
	for _, f := range []*string{&p.Village, &p.SpouseName, &p.RationCard, &p.BankName, &p.Notes} {
		*f = trimTo(*f, 300)
	}
	if p.PriorLoan != Yes { // answers that belong to a loan that was not taken
		p.PriorLoanScheme, p.PriorLoanOn, p.PriorLoanRepaid = "", Date{}, Unanswered
	}

	if p.ID == "" {
		p.ID = fmt.Sprintf("A%d", r.NextID)
		r.NextID++
		r.Artisans = append(r.Artisans, p)
		return p, nil
	}
	for i := range r.Artisans {
		if r.Artisans[i].ID == p.ID {
			r.Artisans[i] = p
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("no artisan %q in this register", p.ID)
}

// RemoveArtisan deletes a profile that has nothing in its log: a mistaken or
// abandoned entry. Once a stage is recorded the artisan stays, because the
// log is the record.
func (r *Register) RemoveArtisan(id string) error {
	for _, e := range r.Events {
		if e.Artisan == id {
			return fmt.Errorf("this artisan has entries in the benefit log, which cannot be deleted")
		}
	}
	for i, a := range r.Artisans {
		if a.ID == id {
			r.Artisans = append(r.Artisans[:i], r.Artisans[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no artisan %q in this register", id)
}

// stages that happen once: a second entry would count a stipend or a loan twice.
var once = map[Kind]bool{KRegistered: true, KCertificate: true, KSkillVerified: true, KBasicTraining: true, KToolkitIssued: true,
	KToolkitRedeemed: true, KLoan1: true, KAdvTraining: true, KLoan2: true}

// Append adds one entry to the log, stamping its number and recording time.
func (r *Register) Append(in EventInput, now time.Time) (Event, error) {
	if _, ok := r.Find(in.Artisan); !ok {
		return Event{}, fmt.Errorf("no artisan %q in this register", in.Artisan)
	}
	today := NewDate(now.Year(), now.Month(), now.Day())
	var target *Event
	if in.Supersedes != 0 {
		for i := range r.Events {
			if r.Events[i].Seq == in.Supersedes {
				target = &r.Events[i]
			}
		}
		if target == nil || target.Artisan != in.Artisan {
			return Event{}, fmt.Errorf("entry #%d is not in this artisan's log", in.Supersedes)
		}
		if target.Void {
			return Event{}, fmt.Errorf("entry #%d is itself a withdrawal and cannot be corrected", in.Supersedes)
		}
		for _, e := range r.Events {
			if e.Supersedes == in.Supersedes {
				return Event{}, fmt.Errorf("entry #%d was already corrected by #%d: correct #%d instead", in.Supersedes, e.Seq, e.Seq)
			}
		}
		if in.Void {
			in.Kind = target.Kind
		}
	}
	ev, err := buildEvent(in, r.Params, today)
	if err != nil {
		return Event{}, err
	}
	// A correction fixes what was typed, not the scheme figure the original was owed at.
	if target != nil && !ev.Void && target.Kind == ev.Kind {
		ev.RatePaise, ev.Cap = target.RatePaise, target.Cap
	}

	// A second entry for a once-only stage, or for a month already counted,
	// must be a correction of the first.
	eff := Effective(r.artisanEvents(in.Artisan))
	for _, e := range eff {
		if e.Seq == in.Supersedes {
			continue
		}
		if !ev.Void && e.Kind == ev.Kind && once[ev.Kind] {
			return Event{}, fmt.Errorf("%s is already recorded as entry #%d. To change it, correct that entry", kindLabel(ev.Kind), e.Seq)
		}
		if !ev.Void && ev.Kind == KDigitalMonth && e.Kind == KDigitalMonth && e.Month == ev.Month {
			return Event{}, fmt.Errorf("%s is already recorded as entry #%d. To change it, correct that entry", ev.Month, e.Seq)
		}
	}

	ev.Seq = r.NextSeq
	r.NextSeq++
	ev.Recorded = now.Format(time.RFC3339)
	r.Events = append(r.Events, ev)
	return ev, nil
}

func (r *Register) artisanEvents(id string) []Event {
	var out []Event
	for _, e := range r.Events {
		if e.Artisan == id {
			out = append(out, e)
		}
	}
	return out
}

// fold makes "Asha Rao", "asha  rao" and "A.Sha-Rao" the same key: letters and
// digits only, lower case.
func fold(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// Lookalikes names the other artisans in this register who may be the same
// family: the same ration card, or one recorded as the other's spouse in the
// same village. Names are matched with case, spaces and punctuation removed.
func (r *Register) Lookalikes(p Profile) []string {
	var out []string
	for _, o := range r.Artisans {
		if o.ID == p.ID {
			continue
		}
		var why []string
		if fold(p.RationCard) != "" && fold(p.RationCard) == fold(o.RationCard) {
			why = append(why, "same ration card")
		}
		sameVillage := fold(p.Village) == fold(o.Village)
		if sameVillage && fold(p.SpouseName) != "" && fold(p.SpouseName) == fold(o.Name) {
			why = append(why, "recorded as this artisan's spouse, same village")
		}
		if sameVillage && fold(o.SpouseName) != "" && fold(o.SpouseName) == fold(p.Name) {
			why = append(why, "records this artisan as spouse, same village")
		}
		if fold(p.Name) != "" && fold(p.Name) == fold(o.Name) && sameVillage {
			why = append(why, "same name and village: possibly entered twice")
		}
		if len(why) > 0 {
			out = append(out, fmt.Sprintf("%s (%s): %s", o.Name, o.ID, strings.Join(why, ", ")))
		}
	}
	return out
}

// File is everything the interface shows for one artisan.
type File struct {
	Profile     Profile     `json:"profile"`
	Eligibility Eligibility `json:"eligibility"`
	Pipeline    Pipeline    `json:"pipeline"`
	Log         []LogEntry  `json:"log"`
	Lookalikes  []string    `json:"lookalikes"`
}

// LogEntry is an entry as shown, with what has become of it.
type LogEntry struct {
	Event
	Label        string `json:"label"`
	SupersededBy int    `json:"supersededBy,omitempty"`
}

// File builds one artisan's file as of today.
func (r *Register) File(id string, today Date) (File, error) {
	p, ok := r.Find(id)
	if !ok {
		return File{}, fmt.Errorf("no artisan %q in this register", id)
	}
	events := r.artisanEvents(id)
	f := File{Profile: p, Lookalikes: r.Lookalikes(p), Log: []LogEntry{}}
	on, basis := today, "today, as this artisan is not yet registered"
	if reg, has := latest(Effective(events), KRegistered); has {
		on, basis = reg.On, "the CSC registration date"
	}
	f.Eligibility = CheckEligibility(p, on, basis, r.Params, f.Lookalikes)
	f.Pipeline = BuildPipeline(p, f.Eligibility, events, r.Params, today)
	by := map[int]int{}
	for _, e := range events {
		if e.Supersedes != 0 {
			by[e.Supersedes] = e.Seq
		}
	}
	for _, e := range events {
		f.Log = append(f.Log, LogEntry{Event: e, Label: kindLabel(e.Kind), SupersededBy: by[e.Seq]})
	}
	if f.Lookalikes == nil {
		f.Lookalikes = []string{}
	}
	return f, nil
}

// BoardRow is one artisan on the overview.
type BoardRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Trade       string `json:"trade"`
	Village     string `json:"village"`
	Verdict     string `json:"verdict"`
	Stage       string `json:"stage"`
	Next        string `json:"next"`
	NextKind    string `json:"nextKind"`
	Missing     int    `json:"missing"`
	Lookalikes  int    `json:"lookalikes"`
	Warnings    int    `json:"warnings"`
	WaitingDays int    `json:"waitingDays"`
}

var boardOrder = map[string]int{"stalled": 0, "stop": 1, "act": 2, "wait": 3, "done": 4}

// Board is every artisan, the ones that need someone to act first.
func (r *Register) Board(today Date) []BoardRow {
	rows := []BoardRow{}
	for _, a := range r.Artisans {
		f, _ := r.File(a.ID, today)
		trade := ""
		if t, ok := TradeByCode(a.Trade); ok {
			trade = t.Label
		}
		rows = append(rows, BoardRow{ID: a.ID, Name: a.Name, Trade: trade, Village: a.Village, Verdict: f.Eligibility.Verdict,
			Stage: f.Pipeline.Stage, Next: f.Pipeline.Next, NextKind: f.Pipeline.NextKind, Missing: len(f.Pipeline.Missing),
			Lookalikes: len(f.Lookalikes), Warnings: len(f.Pipeline.Warnings), WaitingDays: f.Pipeline.WaitingDays})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if boardOrder[rows[i].NextKind] != boardOrder[rows[j].NextKind] {
			return boardOrder[rows[i].NextKind] < boardOrder[rows[j].NextKind]
		}
		return rows[i].WaitingDays > rows[j].WaitingDays
	})
	return rows
}
