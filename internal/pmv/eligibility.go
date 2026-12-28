package pmv

import (
	"fmt"
	"strings"
	"time"
)

// Answer is a yes/no question that may not have been asked yet. "" is
// "not answered", and an unanswered question never counts as a pass.
type Answer string

const (
	Yes        Answer = "yes"
	No         Answer = "no"
	Unanswered Answer = ""
)

// Similar credit schemes the portal names as examples.
var priorSchemes = map[string]string{
	"pmegp":    "PMEGP",
	"svanidhi": "PM SVANidhi",
	"mudra":    "Mudra",
	"other":    "another Central or State self-employment credit scheme",
}

// Profile is one artisan: who they are, their answers to the eligibility
// questions, and which documents they have ready for the CSC. It deliberately
// has no Aadhaar number and no bank account number: the CSC reads the Aadhaar
// card and the passbook in front of it, and a file of those numbers is a file
// that can leak.
type Profile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Trade      string `json:"trade"`
	DOB        Date   `json:"dob"`
	Village    string `json:"village"`
	SpouseName string `json:"spouseName"`
	RationCard string `json:"rationCard"`
	Mobile     string `json:"mobile"`
	BankName   string `json:"bankName"`
	BankIFSC   string `json:"bankIfsc"`
	Notes      string `json:"notes"`

	HandsAndTools    Answer `json:"handsAndTools"`
	SelfEmployed     Answer `json:"selfEmployed"`
	EngagedNow       Answer `json:"engagedNow"`
	GovtService      Answer `json:"govtService"`
	FamilyRegistered Answer `json:"familyRegistered"`
	IncomeTaxPayer   Answer `json:"incomeTaxPayer"`
	PriorLoan        Answer `json:"priorLoan"`
	PriorLoanScheme  string `json:"priorLoanScheme"`
	PriorLoanOn      Date   `json:"priorLoanOn"`
	PriorLoanRepaid  Answer `json:"priorLoanRepaid"`

	DocAadhaar      Answer `json:"docAadhaar"`
	DocMobileLinked Answer `json:"docMobileLinked"`
	DocBank         Answer `json:"docBank"`
	DocRationCard   Answer `json:"docRationCard"`
	DocFamilyList   Answer `json:"docFamilyList"`
}

// Outcome of one eligibility rule.
const (
	OutcomeOK       = "ok"
	OutcomeExcluded = "excluded"
	OutcomeCheck    = "check"
	OutcomeMissing  = "missing"
)

// Overall verdicts. There is deliberately no "eligible": eligibility is
// decided by the three-stage verification after CSC enrolment, not here.
const (
	VerdictExcluded   = "excluded"
	VerdictIncomplete = "incomplete"
	VerdictCheck      = "check"
	VerdictNoneFound  = "no-exclusion-found"
)

// Finding is one rule, applied, with where the rule comes from.
type Finding struct {
	Rule    string `json:"rule"`
	Outcome string `json:"outcome"`
	Detail  string `json:"detail"`
	Basis   string `json:"basis"`
	Source  string `json:"source"`
}

// Eligibility is the pre-check: every rule's finding and the worst of them.
type Eligibility struct {
	Verdict  string    `json:"verdict"`
	Headline string    `json:"headline"`
	On       Date      `json:"on"`
	OnBasis  string    `json:"onBasis"`
	Findings []Finding `json:"findings"`
}

// AgeOn is the age in whole years on a day. Someone born on 29 February has
// their birthday on 1 March in a year with no 29th: the later reading, so
// the tool never counts anyone as of age a day early.
func AgeOn(dob, on Date) int {
	if dob.Zero() || on.Zero() {
		return 0
	}
	age := on.Year - dob.Year
	birthday := Date{Year: on.Year, Month: dob.Month, Day: dob.Day}
	if dob.Month == time.February && dob.Day == 29 && DaysInMonth(on.Year, time.February) == 28 {
		birthday = Date{Year: on.Year, Month: time.March, Day: 1}
	}
	if on.Before(birthday) {
		age--
	}
	return age
}

// CheckEligibility applies the published rules to an artisan's answers on a
// day: the CSC registration date if there is one, otherwise today. lookalikes
// names other artisans in this register who may be the same family.
func CheckEligibility(p Profile, on Date, onBasis string, params Params, lookalikes []string) Eligibility {
	e := Eligibility{On: on, OnBasis: onBasis}
	add := func(rule, outcome, detail, basis, source string) {
		e.Findings = append(e.Findings, Finding{rule, outcome, detail, basis, source})
	}
	yesNo := func(rule string, a Answer, failOn Answer, failDetail, okDetail string) {
		switch a {
		case Unanswered:
			add(rule, OutcomeMissing, "Not answered yet.", basisPortal, portalURL)
		case failOn:
			add(rule, OutcomeExcluded, failDetail, basisPortal, portalURL)
		default:
			add(rule, OutcomeOK, okDetail, basisPortal, portalURL)
		}
	}

	// 1. Trade
	if t, ok := TradeByCode(p.Trade); ok {
		add("Works in one of the 18 trades", OutcomeOK, t.Label+".", basisPortal, portalURL)
	} else if strings.TrimSpace(p.Trade) == "" {
		add("Works in one of the 18 trades", OutcomeMissing, "No trade chosen.", basisPortal, portalURL)
	} else {
		add("Works in one of the 18 trades", OutcomeExcluded, fmt.Sprintf("%q is not one of the 18 trades on the portal.", p.Trade), basisPortal, portalURL)
	}
	yesNo("Works with hands and tools", p.HandsAndTools, No, "The scheme is for artisans working with hands and tools.", "Yes.")
	yesNo("Unorganised sector, self-employed", p.SelfEmployed, No, "The scheme is for the unorganised sector on a self-employment basis.", "Yes.")
	yesNo("Engaged in the trade on the date of registration", p.EngagedNow, No, "The portal requires being engaged in the trade on the registration date.", "Yes.")

	// 2. Age on the date of registration
	switch {
	case p.DOB.Zero():
		add(fmt.Sprintf("At least %d years old on the date of registration", params.MinAgeYears), OutcomeMissing, "No date of birth recorded.", basisPortal, portalURL)
	case p.DOB.After(on):
		add(fmt.Sprintf("At least %d years old on the date of registration", params.MinAgeYears), OutcomeMissing, fmt.Sprintf("The date of birth %s is after %s: check it.", p.DOB, on), basisPortal, portalURL)
	default:
		age := AgeOn(p.DOB, on)
		rule := fmt.Sprintf("At least %d years old on the date of registration", params.MinAgeYears)
		if age < params.MinAgeYears {
			turns := AddMonths(p.DOB, 12*params.MinAgeYears)
			if p.DOB.Month == time.February && p.DOB.Day == 29 && turns.Day == 28 {
				turns = AddDays(turns, 1)
			}
			add(rule, OutcomeExcluded, fmt.Sprintf("Age %d on %s. Turns %d on %s.", age, on, params.MinAgeYears, turns), basisPortal, portalURL)
		} else {
			add(rule, OutcomeOK, fmt.Sprintf("Age %d on %s.", age, on), basisPortal, portalURL)
		}
	}

	// 3. Government service, self or family
	yesNo("Not in government service, nor any family member (husband, wife, unmarried children)", p.GovtService, Yes,
		"A person in government service and their family members are not eligible.", "No one in the family is in government service.")

	// 4. One member per family
	famRule := "Only one member of the family (husband, wife, unmarried children) registers"
	switch {
	case p.FamilyRegistered == Unanswered:
		add(famRule, OutcomeMissing, "Not answered yet.", basisPortal, portalURL)
	case p.FamilyRegistered == Yes:
		add(famRule, OutcomeExcluded, "Another member of this family is already registered.", basisPortal, portalURL)
	case len(lookalikes) > 0:
		add(famRule, OutcomeCheck, "Answered no, but this register holds a possible family member: "+strings.Join(lookalikes, "; ")+". Confirm before enrolling both.", basisPortal, portalURL)
	default:
		add(famRule, OutcomeOK, "No other family member registered, as answered.", basisPortal, portalURL)
	}

	// 5. Prior loan under a similar scheme in the look-back window
	e.Findings = append(e.Findings, priorLoanFinding(p, on, params))

	// 6. Income tax: named in the catalog entry this tool was built from, but
	// not found in any official source read on 29 December 2026.
	taxRule := "Income-tax payer (rule not confirmed)"
	switch p.IncomeTaxPayer {
	case Unanswered:
		add(taxRule, OutcomeMissing, "Not answered yet.", "unconfirmed", "")
	case Yes:
		add(taxRule, OutcomeCheck, "Some explainers say income-tax payers are not eligible. The official portal and the PIB backgrounder of 16 Sep 2025 do not say so. Ask at the CSC before enrolling.", "unconfirmed", "")
	default:
		add(taxRule, OutcomeOK, "Not an income-tax payer.", "unconfirmed", "")
	}

	// 7. Whether enrolment is still open is something no answer can settle.
	add("Enrolment is open for new applicants", OutcomeCheck, "The 30 lakh registration target has been met. The portal shows no closing notice, but this could not be confirmed. Ask at the CSC that registration is still open.", "unconfirmed", portalURL)

	e.Verdict, e.Headline = summarise(e.Findings)
	return e
}

func priorLoanFinding(p Profile, on Date, params Params) Finding {
	rule := fmt.Sprintf("No loan under a similar Central/State credit scheme in the past %d years", params.PriorLoanYears)
	f := Finding{Rule: rule, Basis: basisPortal, Source: portalURL}
	switch p.PriorLoan {
	case Unanswered:
		f.Outcome, f.Detail = OutcomeMissing, "Not answered yet."
		return f
	case No:
		f.Outcome, f.Detail = OutcomeOK, "No such loan, as answered."
		return f
	}
	scheme, known := priorSchemes[p.PriorLoanScheme]
	if !known {
		f.Outcome, f.Detail = OutcomeMissing, "A loan was taken, but which scheme is not recorded."
		return f
	}
	if p.PriorLoanOn.Zero() {
		f.Outcome, f.Detail = OutcomeMissing, "A "+scheme+" loan was taken, but the date it was availed is not recorded."
		return f
	}
	if p.PriorLoanOn.After(on) {
		f.Outcome, f.Detail = OutcomeMissing, fmt.Sprintf("The %s loan date %s is after %s: check it.", scheme, p.PriorLoanOn, on)
		return f
	}
	windowStart := AddMonths(on, -12*params.PriorLoanYears)
	switch {
	case p.PriorLoanOn.Before(windowStart):
		f.Outcome, f.Detail = OutcomeOK, fmt.Sprintf("The %s loan of %s is more than %d years before %s.", scheme, p.PriorLoanOn, params.PriorLoanYears, on)
	case p.PriorLoanOn.Equal(windowStart):
		f.Outcome, f.Detail = OutcomeCheck, fmt.Sprintf("The %s loan of %s is exactly %d years before %s. Whether that day counts is not stated: ask at the CSC.", scheme, p.PriorLoanOn, params.PriorLoanYears, on)
	case (p.PriorLoanScheme == "mudra" || p.PriorLoanScheme == "svanidhi") && p.PriorLoanRepaid == Yes:
		f.Outcome, f.Detail = OutcomeCheck, fmt.Sprintf("A %s loan of %s is inside the %d years. Some versions of the guidelines allow Mudra and PM SVANidhi borrowers who have fully repaid; the portal text does not say so. Ask at the CSC.", scheme, p.PriorLoanOn, params.PriorLoanYears)
	default:
		f.Outcome, f.Detail = OutcomeExcluded, fmt.Sprintf("A %s loan of %s is inside the %d years before %s. Clear after %s.", scheme, p.PriorLoanOn, params.PriorLoanYears, on, AddMonths(p.PriorLoanOn, 12*params.PriorLoanYears))
	}
	return f
}

func summarise(findings []Finding) (string, string) {
	var excluded, missing, check []string
	for _, f := range findings {
		switch f.Outcome {
		case OutcomeExcluded:
			excluded = append(excluded, f.Rule)
		case OutcomeMissing:
			missing = append(missing, f.Rule)
		case OutcomeCheck:
			check = append(check, f.Rule)
		}
	}
	switch {
	case len(excluded) > 0:
		return VerdictExcluded, "Excluded on the answers given: " + strings.Join(excluded, "; ") + "."
	case len(missing) > 0:
		return VerdictIncomplete, fmt.Sprintf("Not finished: %d question(s) unanswered, so no verdict.", len(missing))
	case len(check) > 1 || (len(check) == 1 && check[0] != "Enrolment is open for new applicants"):
		return VerdictCheck, "No exclusion found, but ask at the CSC about: " + strings.Join(check, "; ") + "."
	default:
		return VerdictNoneFound, "No exclusion found in these answers. This is not a finding of eligibility: the three-stage verification after CSC enrolment decides, and enrolment may have closed."
	}
}

// MissingDocuments lists what the artisan still needs for the CSC, from the
// documents the SIDBI FAQ (8 Oct 2026) and the PIB backgrounder name.
func MissingDocuments(p Profile) []string {
	var out []string
	if p.DocAadhaar != Yes {
		out = append(out, "Aadhaar card (biometric authentication at the CSC)")
	}
	if p.DocMobileLinked != Yes {
		out = append(out, "Mobile number linked to Aadhaar")
	}
	if p.DocBank != Yes {
		out = append(out, "Bank account details (passbook)")
	}
	if p.DocRationCard != Yes && p.DocFamilyList != Yes {
		out = append(out, "Ration card, or the family details the CSC will ask for if there is none")
	}
	return out
}
