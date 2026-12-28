# PM Vishwakarma Enrollment & Benefit Tracker

Part of **Open MSME**, free and open-source software for micro and small businesses in India and the Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>.

A single-binary tool that keeps one file per artisan for the **PM Vishwakarma Scheme (Ministry of MSME)**. For each artisan it gives a pre-check against the scheme's published exclusions, the documents for the CSC enrolment, and a stage-by-stage record from registration to the second loan tranche. It names the next action, what is missing, and where an application has stalled. It runs on your own machine and makes no network call.

> **Before enrolling anyone:** the scheme's 30 lakh registration target has been met. The portal shows no closing notice, but we could not confirm that new applicants are still accepted. Ask at the CSC first.

## What it does

- **Eligibility pre-check.** The 18 trades, hands and tools, self-employed in the unorganised sector, engaged in the trade, 18 or older on the date of registration, nobody in the family in government service, one member per family, and no loan under a similar Central or State credit scheme in the past five years. Every rule is shown with its outcome and source. An unanswered question gives no verdict. The best result is "no exclusion found in these answers", never "eligible".
- **Family look-alikes.** Ration card numbers and spouse-name/village pairs are matched with case, spaces and punctuation removed. A possible family member is flagged on both files and turns the pre-check into "ask at the CSC".
- **Documents and a printable CSC pre-fill sheet.** This is the tool's own working checklist, not the official form.
- **Stage tracker.** CSC registration → Gram Panchayat/ULB → District Implementation Committee → Screening Committee → certificate and ID card → skill verification → basic training → toolkit e-voucher issued → redeemed, then the optional first loan, advanced training and second loan. A rejection stops the chain and shows the reason. A stage that has waited longer than a threshold you set is marked stalled.
- **Second-tranche gate.** Each condition is shown met or unmet with its source: first tranche availed; account standard or repaid (sources differ, and the tool says so); digital transactions or advanced training; six months since the first disbursement (bank-stated, can be set to 0).
- **Money against the stated figures.** The expected stipend (days × rate), the toolkit voucher, and the digital incentive per month (capped at 100 transactions), each compared with what was recorded as received. A difference is a question to ask, not a sum owed.
- **Append-only benefit log.** No edit and no delete. A correction supersedes and a withdrawal strikes out; both stay visible. Each entry keeps the rate and cap in force when it was made. Replay is by event date, so a correction typed in late gives the same result.

## Who it's for

Artisans in the 18 PM Vishwakarma trades, and the CSC village-level entrepreneurs and NGO facilitators who enrol them and follow their benefits.

## The rules it implements

| Rule or figure | Value used | Source | Read on |
|---|---|---|---|
| Training stipend | Rs 500 per day | https://pmvishwakarma.gov.in/ | 2026-12-29 |
| Basic / advanced training | 5–7 days (40 h) / 15 days (120 h) | https://pmvishwakarma.gov.in/ | 2026-12-29 |
| Toolkit incentive | up to Rs 15,000, as an e-voucher | https://pmvishwakarma.gov.in/ ; PIB backgrounder 16 Sep 2025 https://static.pib.gov.in/WriteReadData/specificdocs/documents/2025/sep/doc2025916638501.pdf | 2026-12-29 |
| First loan tranche | up to Rs 1 lakh, 18 months, 5%; after basic training | portal; PIB 16 Sep 2025 | 2026-12-29 |
| Second loan tranche | up to Rs 2 lakh, 30 months, 5%; first tranche availed, standard account, digital transactions or advanced training | portal; PIB 16 Sep 2025 | 2026-12-29 |
| Second tranche: first fully repaid; not before 6 months after first disbursement | applied as a bank-stated, editable condition | https://indianbank.bank.in/en/ind-pm-vishwakarma ; SIDBI FAQ https://www.sidbi.in/blog/how-to-apply-for-pm-vishwakarma-scheme | 2026-12-29 |
| Digital incentive | Re 1 per transaction, up to 100 transactions a month | portal; PIB 16 Sep 2025 | 2026-12-29 |
| 18 trades | as listed on the portal (sculptor and stone breaker are one entry) | portal | 2026-12-29 |
| Eligibility | hands and tools; one of the 18 trades; unorganised sector, self-employed; 18+ on the date of registration; engaged in the trade on that date; no loan under a similar Central/State credit scheme (e.g. PMEGP, PM SVANidhi, Mudra) in the past 5 years; one member per family (husband, wife, unmarried children); no one in the family in government service | portal; PIB 16 Sep 2025 | 2026-12-29 |
| Documents | Aadhaar with linked mobile, bank account details, ration card where available | SIDBI FAQ (published 8 Oct 2026) | 2026-12-29 |
| Verification | Gram Panchayat/ULB → District Implementation Committee → Screening Committee | SIDBI FAQ | 2026-12-29 |
| No fee at the CSC for enrolment (printed on the pre-fill sheet) | "no fee is required to be paid to the CSC for enrolment" | SIDBI FAQ (published 8 Oct 2026) | 2026-12-29 |
| Registration target met; open to new applicants? | **not confirmed**; the tool tells the user to ask at the CSC | law check of 22 Dec 2026, portal | 2026-12-22 |
| Income-tax payers excluded | **not found in any official source**; asked, never applied as an exclusion | (media explainers only) | 2026-12-29 |
| Repaid Mudra / PM SVANidhi borrowers allowed inside 5 years | **not confirmed**; gives "ask at the CSC" | not on the portal | 2026-12-29 |

Every figure is a parameter under **Scheme figures**, shown with its source. Changing one is flagged, and entries already in the log keep the figure they were recorded with. "Stalled after 60 days" is this tool's own convention: no official timeline exists.

Edge rules this tool chose, because no source settles them: a birthday on 29 February counts from 1 March in other years. A prior loan dated exactly five years before registration gives "ask at the CSC". A prior-loan date or date of birth after the registration date is treated as a typing error.

## Install and run

Go 1.25 or later, standard library only.

```sh
go build -o pm-vishwakarma-enrollment-benefit .
./pm-vishwakarma-enrollment-benefit                       # http://127.0.0.1:8080/
./pm-vishwakarma-enrollment-benefit -addr 127.0.0.1:8137 -data ~/vishwakarma.json
go test ./...
```

### Your data

One JSON file at the `-data` path (default `./pm-vishwakarma-enrollment-benefit-data.json`). It is written atomically with mode 0600, so your user account on that computer and an administrator can read it, nobody else. It holds names, dates of birth, villages, spouse names, ration card numbers, mobile numbers, bank names and IFSC codes. It holds **no Aadhaar number and no bank account number**. Nothing is sent anywhere, and no identifier appears in a log line or a file name. An empty, cut-off or unreadable data file is refused at start-up rather than opened as an empty register; put your backup copy in its place.

## Scope and accuracy

- It does **not** enrol anyone, talk to the PM Vishwakarma portal, or see an application's real status. It knows only what you record.
- The pre-check is **not** an eligibility decision. The verification committees decide, and the bank decides a loan.
- The pre-fill sheet is this tool's own layout, not the official registration form.
- Expected amounts use the scheme's stated maxima and rates. The tool cannot see case-specific payment rules, so a difference is a prompt to ask, not an entitlement.
- One machine, one data file. Nothing syncs between devices.
- The log has no tamper-evidence (no hash chain). It is append-only through this tool, but anyone who can edit the JSON file can change it.

## Licence

MIT. See [LICENSE](LICENSE).
