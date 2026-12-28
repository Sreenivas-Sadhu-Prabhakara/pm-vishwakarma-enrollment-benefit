package pmv

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Money in this tool is a whole number of paise in an int64. A stipend, a
// voucher and a loan tranche are added and compared, never multiplied by a
// fraction, so there is no rounding step anywhere: a figure the user types to
// the paisa stays exact to the paisa.

var (
	plainDigits = regexp.MustCompile(`^\d+$`)
	// 1,000 · 10,000 · 100,000 · 1,000,000
	intlGroups = regexp.MustCompile(`^\d{1,3}(,\d{3})+$`)
	// 1,000 · 10,000 · 1,00,000 · 10,00,000 · 1,00,00,000
	indianGroups = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}$`)
)

// ParseRupees reads an amount in rupees, as a person types it, into paise.
//
// A comma is accepted only as a well-formed thousands separator, in Indian
// (1,00,000) or international (100,000) grouping. Anything else is refused and
// the message says what was typed, because stripping every comma turns 1,00,00
// into Rs 10,000 and 1,5 into Rs 15 without a word. A rupee sign, "Rs" or "INR"
// in front is allowed. At most two digits after the decimal point.
func ParseRupees(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	for _, prefix := range []string{"₹", "Rs.", "Rs", "rs.", "rs", "INR", "inr"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
			break
		}
	}
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative; record what was received, which is never below nought", raw)
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if hasPoint && (frac == "" || len(frac) > 2 || !plainDigits.MatchString(frac)) {
		return 0, fmt.Errorf("%q is not an amount: after the decimal point give one or two digits of paise", raw)
	}
	if strings.Contains(whole, ",") {
		if !intlGroups.MatchString(whole) && !indianGroups.MatchString(whole) {
			return 0, fmt.Errorf("%q has a comma in the wrong place: write 1,00,000 or 100,000 or 100000, and use a point, not a comma, for paise", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	if len(whole) > 13 {
		return 0, fmt.Errorf("%q is far larger than any amount in this scheme", raw)
	}
	rupees, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	paise := int64(0)
	if hasPoint {
		if len(frac) == 1 {
			frac += "0"
		}
		paise, _ = strconv.ParseInt(frac, 10, 64)
	}
	return rupees*100 + paise, nil
}

// ParseCount reads a whole number of things — training days, digital
// transactions in a month. Commas are refused outright: no count in this tool
// reaches a thousand often enough to need one, and 1,5 must never become 15.
func ParseCount(raw string, what string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("the number of %s was not given", what)
	}
	if !plainDigits.MatchString(s) || len(s) > 7 {
		return 0, fmt.Errorf("%q is not a whole number of %s: type digits only, with no comma or point", raw, what)
	}
	n, _ := strconv.Atoi(s)
	return n, nil
}

// FormatRupees prints paise as rupees in Indian grouping, always with the
// paise, so Rs 1,00,000.00 and Rs 10,000.00 can never be confused on screen.
func FormatRupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign = "-"
		paise = -paise
	}
	rupees := strconv.FormatInt(paise/100, 10)
	if len(rupees) > 3 {
		head, tail := rupees[:len(rupees)-3], rupees[len(rupees)-3:]
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		rupees = strings.Join(groups, ",") + "," + tail
	}
	return fmt.Sprintf("%sRs %s.%02d", sign, rupees, paise%100)
}
