package compiler

import (
	"regexp"
	"strings"

	"github.com/team-bit-bytes/night-watch/internal/keywords"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// factPattern names one keyword of the table by its meaning.
//
// Rule Language §1.7: everything is named by its meaning, with enough detail
// that exactly one keyword of the table fits.
type factPattern struct {
	// re matches the phrase that names the fact. The capture groups are
	// the variable part, which is filled into the template.
	re *regexp.Regexp
	// fact is the keyword, with %d and %s placeholders for the captures.
	fact string
	// want tells how many captures the pattern takes.
	want int
}

// The patterns of the keyword table, in the order they are tried.
//
// The order matters: a more specific pattern comes first, so that "outgoing
// payments in the 10 minutes before this one" is not read as a plain
// "in the 10 minutes before" phrase.
var factPatterns = []factPattern{
	// The outgoing payment family.
	//
	// Rule Language §1.7: outgoing payments are always said with their four
	// kinds: transfers, MFS cash-outs, card payments or bill payments.
	{re: regexp.MustCompile(`outgoing payments? \([^)]*\) in the (\d+) minutes? before this one`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? \([^)]*\) in the (\d+) minutes? before`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? \([^)]*\) in the last (\d+) minutes`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? in the (\d+) minutes? before this one`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? in the (\d+) minutes? before`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? in the last (\d+) minutes`), fact: "f.out_count_%dm", want: 1},

	// The failed logins.
	{re: regexp.MustCompile(`failed to log in[^.]*?in the (\d+) minutes? before this event`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed to log in[^.]*?in the (\d+) minutes? before this one`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed to log in[^.]*?in the (\d+) minutes? before`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed to log in[^.]*?in the last (\d+) minutes`), fact: "f.failed_logins_%dm", want: 1},

	// The other windowed features.
	{re: regexp.MustCompile(`bill payments?[^.]*?in the (\d+) minutes? before`), fact: "f.bills_%dm", want: 1},
	{re: regexp.MustCompile(`MFS cash-?outs?[^.]*?in the (\d+) minutes? before`), fact: "f.cashouts_%dm", want: 1},
	{re: regexp.MustCompile(`card payments?[^.]*?in the (\d+) minutes? before`), fact: "f.card_count_%dm", want: 1},

	// The minutes-since features.
	//
	// Rule Language §1.7: "the customer's latest SIM swap was 60 minutes ago
	// or less" is f.mins_since_sim_swap compared with lte.
	{re: regexp.MustCompile(`sim\s*(?:card\s*)?(?:was\s*)?swapped[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_sim_swap", want: 1},
	{re: regexp.MustCompile(`sim swap[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_sim_swap", want: 1},
	{re: regexp.MustCompile(`device change[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_device_change", want: 1},
	{re: regexp.MustCompile(`password reset[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_reset", want: 1},

	// The counterparty facts.
	//
	// Rule Language §1.5: counterparty.is_new is whether the payee is one
	// the customer has never paid before.
	{re: regexp.MustCompile(`payee (?:they|this customer|he|she|the customer) has never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`payee they have never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`payee this customer has never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`never paid before`), fact: "counterparty.is_new", want: 0},

	// The event fields.
	//
	// The amount: "the amount is 50000 Taka or more".
	{re: regexp.MustCompile(`\bthe amount\b`), fact: "event.amount", want: 0},
	{re: regexp.MustCompile(`\bamount of the (transfer|payment|cash-?out)\b`), fact: "event.amount", want: 0},
	{re: regexp.MustCompile(`\bthe rail\b`), fact: "event.rail", want: 0},
	{re: regexp.MustCompile(`\bthe geo\b|\bthe location\b`), fact: "event.geo", want: 0},
	{re: regexp.MustCompile(`\bthe device\b`), fact: "event.device_id", want: 0},
	{re: regexp.MustCompile(`\bthe customer'?s segment\b`), fact: "event.customer.segment", want: 0},
	{re: regexp.MustCompile(`\bthe customer'?s age band\b`), fact: "event.customer.age_band", want: 0},
}

// matchFact finds the keyword a phrase is about.
//
// The phrase is read as a whole: the patterns of the table are tried in order
// and the first that matches gives the keyword.
func matchFact(text string) (string, bool) {
	lower := strings.ToLower(text)

	for _, p := range factPatterns {
		m := p.re.FindStringSubmatch(lower)
		if m == nil {
			continue
		}
		if p.want == 0 {
			return p.fact, true
		}
		// The capture is a number that goes into the keyword.
		n, ok := parseInt(m[1])
		if !ok {
			continue
		}
		name := strings.Replace(p.fact, "%d", itoa(n), 1)
		if !keywords.Exists(name) {
			// The window of the pattern is not one the table defines.
			//
			// Rule Language §1.6 item 5: a rule that mentions something
			// the table does not define reads a missing fact.
			return "", false
		}
		return name, true
	}

	return "", false
}

// itoa formats an integer.
func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// unused keeps the rules import used when the file is edited.
var _ = rules.OpEQ
