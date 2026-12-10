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
	{re: regexp.MustCompile(`sum of[^.]*outgoing payments?[^.]*in the (\d+) minutes? before[^.]*including this`), fact: "f.out_sum_%dm_inc", want: 1},
	{re: regexp.MustCompile(`total amount[^.]*outgoing payments?[^.]*in the (\d+) minutes? before[^.]*including this`), fact: "f.out_sum_%dm_inc", want: 1},
	{re: regexp.MustCompile(`outgoing payments?[^.]*in the (\d+) minutes? before[^.]*(?:this one also counts|also counts|including this)`), fact: "f.out_sum_%dm_inc", want: 1},
	{re: regexp.MustCompile(`(?:sum|total amount)[^.]*transfers?[^.]*(?:never paid before|first_seen is (?:missing|null))[^.]*in the (\d+) minutes? before`), fact: "f.out_new_sum_%dm", want: 1},
	{re: regexp.MustCompile(`(?:sum|total amount)[^.]*outgoing payments?[^.]*in the (\d+) minutes? before`), fact: "f.out_sum_%dm", want: 1},
	{re: regexp.MustCompile(`(?:sum|total amount)[^.]*outgoing payments?[^.]*in the last (\d+) minutes`), fact: "f.out_sum_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? \([^)]*\) in the (\d+) minutes? before this one`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? \([^)]*\) in the (\d+) minutes? before`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? \([^)]*\) in the last (\d+) minutes`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? in the (\d+) minutes? before this one`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? in the (\d+) minutes? before`), fact: "f.out_count_%dm", want: 1},
	{re: regexp.MustCompile(`outgoing payments? in the last (\d+) minutes`), fact: "f.out_count_%dm", want: 1},

	// Transfer / MFS / Card / Bill windowed features.
	{re: regexp.MustCompile(`largest[^.]*transfers?[^.]*in the (\d+) minutes? before`), fact: "f.tr_max_%dm", want: 1},
	{re: regexp.MustCompile(`largest[^.]*MFS cash-?outs?[^.]*in the (\d+) minutes? before`), fact: "f.cash_max_%dm", want: 1},
	{re: regexp.MustCompile(`different[^.]*MFS agents?[^.]*in the (\d+) minutes? before`), fact: "f.agents_%dm", want: 1},
	{re: regexp.MustCompile(`MFS cash-?outs?[^.]*(?:same customer|customer)[^.]*in the (\d+) minutes? before`), fact: "f.cash_count_%dm", want: 1},
	{re: regexp.MustCompile(`MFS cash-?outs?[^.]*in the (\d+) minutes? before`), fact: "f.cashouts_%dm", want: 1},
	{re: regexp.MustCompile(`bill payments?[^.]*in the (\d+) minutes? before`), fact: "f.bills_%dm", want: 1},
	{re: regexp.MustCompile(`largest[^.]*card payments?[^.]*in the (\d+) minutes? before`), fact: "f.card_max_%dm", want: 1},
	{re: regexp.MustCompile(`small card payments?[^.]*in the (\d+) minutes? before`), fact: "f.small_card_%dm", want: 1},
	{re: regexp.MustCompile(`card payments?[^.]*at most 100[^.]*in the (\d+) minutes? before`), fact: "f.small_card_%dm", want: 1},
	{re: regexp.MustCompile(`card payments?[^.]*in the (\d+) minutes? before`), fact: "f.card_count_%dm", want: 1},

	// Counterparty & device & customer cross-event features.
	{re: regexp.MustCompile(`different[^.]*(?:accounts?|senders?|payers?)[^.]*(?:same payee|payee account)[^.]*in the (\d+) minutes? before[^.]*(?:also counts|including)`), fact: "f.cp_senders_%dm", want: 1},
	{re: regexp.MustCompile(`different[^.]*(?:accounts?|senders?|payers?)[^.]*(?:same payee|payee account)[^.]*in the (\d+) minutes? before`), fact: "f.payers_%dm", want: 1},
	{re: regexp.MustCompile(`(?:sum|total amount)[^.]*transfers? or logins?[^.]*in the (\d+) minutes? before`), fact: "f.cust_amt_%dm", want: 1},
	{re: regexp.MustCompile(`transfers? or MFS cash-?outs?[^.]*(?:same device|device)[^.]*(?:at least 10000|10000 or more)[^.]*in the (\d+) minutes? before`), fact: "f.dev_big_%dm", want: 1},
	{re: regexp.MustCompile(`failed[^.]*logins?[^.]*(?:same device|device)[^.]*in the (\d+) minutes? before`), fact: "f.dev_fail_%dm", want: 1},
	{re: regexp.MustCompile(`different[^.]*customers?[^.]*(?:same device|device)[^.]*in the (\d+) minutes? before`), fact: "f.dev_people_%dm", want: 1},
	{re: regexp.MustCompile(`different[^.]*devices?[^.]*(?:same customer|customer)[^.]*in the (\d+) minutes? before`), fact: "f.devices_%dm", want: 1},

	// The failed logins.
	{re: regexp.MustCompile(`failed to log in[^.]*?in the (\d+) minutes? before this event`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed to log in[^.]*?in the (\d+) minutes? before this one`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed to log in[^.]*?in the (\d+) minutes? before`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed to log in[^.]*?in the last (\d+) minutes`), fact: "f.failed_logins_%dm", want: 1},
	{re: regexp.MustCompile(`failed logins?[^.]*?in the (\d+) minutes? before`), fact: "f.failed_logins_%dm", want: 1},

	// Latest-value features.
	{re: regexp.MustCompile(`memo of the latest[^.]*(?:transfers? or MFS cash-?outs?|outgoing)`), fact: "f.last_out_memo", want: 0},
	{re: regexp.MustCompile(`memo of the latest[^.]*transfer`), fact: "f.last_memo", want: 0},
	{re: regexp.MustCompile(`method of the latest[^.]*password reset`), fact: "f.last_reset_method", want: 0},
	{re: regexp.MustCompile(`new device of the latest[^.]*device change`), fact: "f.new_device", want: 0},

	// The minutes-since features.
	//
	// Rule Language §1.7: "the customer's latest SIM swap was 60 minutes ago
	// or less" is f.mins_since_sim_swap compared with lte.
	{re: regexp.MustCompile(`sim\s*(?:card\s*)?(?:was\s*)?swapped[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_sim_swap", want: 1},
	{re: regexp.MustCompile(`sim swap[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_sim_swap", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*sim swap`), fact: "f.mins_since_sim_swap", want: 0},
	{re: regexp.MustCompile(`device change[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_device_change", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*device change`), fact: "f.mins_since_device_change", want: 0},
	{re: regexp.MustCompile(`password reset[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_reset", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*password reset`), fact: "f.mins_since_reset", want: 0},
	{re: regexp.MustCompile(`failed login[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_fail", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*failed login`), fact: "f.mins_since_fail", want: 0},
	{re: regexp.MustCompile(`successful login[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_login", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*(?:successful )?login`), fact: "f.mins_since_login", want: 0},
	{re: regexp.MustCompile(`outgoing payment[^.]*?(\d+) minutes? ago`), fact: "f.mins_since_out", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*outgoing payment`), fact: "f.mins_since_out", want: 0},

	// The counterparty facts.
	//
	// Rule Language §1.5: counterparty.is_new is whether the payee is one
	// the customer has never paid before.
	{re: regexp.MustCompile(`payee (?:they|this customer|he|she|the customer) has never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`payee they have never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`payee this customer has never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`never paid before`), fact: "counterparty.is_new", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?confirmed as a fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?is a confirmed fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?was confirmed as a fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?is known to be a fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?has been confirmed as a fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?is a fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`payee[^.]*?fraudster`), fact: "counterparty.confirmed_fraud", want: 0},
	{re: regexp.MustCompile(`first paid this payee[^.]*?(\d+) days ago`), fact: "counterparty.first_seen_days", want: 1},
	{re: regexp.MustCompile(`first paid this payee[^.]*?(\d+) day`), fact: "counterparty.first_seen_days", want: 1},
	{re: regexp.MustCompile(`days[^.]*first paid this payee`), fact: "counterparty.first_seen_days", want: 0},
	{re: regexp.MustCompile(`added this payee as a beneficiary[^.]*?(\d+) minutes? ago`), fact: "counterparty.mins_since_beneficiary_add", want: 1},
	{re: regexp.MustCompile(`added this payee[^.]*?(\d+) minutes? ago`), fact: "counterparty.mins_since_beneficiary_add", want: 1},
	{re: regexp.MustCompile(`minutes since[^.]*added this payee`), fact: "counterparty.mins_since_beneficiary_add", want: 0},

	// The other built-in facts.
	//
	// Rule Language §2, "Built-in facts".
	{re: regexp.MustCompile(`the balance of the account`), fact: "account.balance", want: 0},
	{re: regexp.MustCompile(`available balance`), fact: "account.balance", want: 0},
	{re: regexp.MustCompile(`balance of the customer'?s account`), fact: "account.balance", want: 0},
	{re: regexp.MustCompile(`hour of the day`), fact: "txn.hour", want: 0},
	{re: regexp.MustCompile(`hour[^.]*dhaka`), fact: "txn.hour", want: 0},
	{re: regexp.MustCompile(`the hour`), fact: "txn.hour", want: 0},
	{re: regexp.MustCompile(`in the customer'?s usual city`), fact: "txn.geo_is_home", want: 0},
	{re: regexp.MustCompile(`in their usual city`), fact: "txn.geo_is_home", want: 0},
	{re: regexp.MustCompile(`in the usual city or district`), fact: "txn.geo_is_home", want: 0},
	{re: regexp.MustCompile(`percentage of the customer'?s average monthly`), fact: "txn.amount_pct_of_monthly_avg", want: 0},
	{re: regexp.MustCompile(`percent of the customer'?s average monthly`), fact: "txn.amount_pct_of_monthly_avg", want: 0},

	// The event fields.
	//
	// Rule Language §2, "Event fields".
	{re: regexp.MustCompile(`\bthe event type\b`), fact: "event.type", want: 0},
	{re: regexp.MustCompile(`\bthe amount\b`), fact: "event.amount", want: 0},
	{re: regexp.MustCompile(`\bamount of the (transfer|payment|cash-?out)\b`), fact: "event.amount", want: 0},
	{re: regexp.MustCompile(`\bthe rail\b|\btransfer rail\b`), fact: "event.rail", want: 0},
	{re: regexp.MustCompile(`\bthe memo\b`), fact: "event.memo", want: 0},
	{re: regexp.MustCompile(`\bthe geo\b|\bthe location\b`), fact: "event.geo", want: 0},
	{re: regexp.MustCompile(`\bthe device\b`), fact: "event.device_id", want: 0},
	{re: regexp.MustCompile(`\bthe customer'?s segment\b`), fact: "event.customer.segment", want: 0},
	{re: regexp.MustCompile(`\bthe customer'?s age band\b`), fact: "event.customer.age_band", want: 0},
	{re: regexp.MustCompile(`\bdays since the customer'?s account was opened\b|\baccount age\b`), fact: "event.customer.account_age_days", want: 0},
	{re: regexp.MustCompile(`\bdays since the customer was last active\b|\blast active days\b`), fact: "event.customer.last_active_days", want: 0},
	{re: regexp.MustCompile(`\baverage monthly outgoing\b`), fact: "event.customer.avg_monthly_out", want: 0},
	{re: regexp.MustCompile(`\bcustomer'?s usual city\b|\bhome geo\b`), fact: "event.customer.home_geo", want: 0},
	{re: regexp.MustCompile(`\bpayee'?s account\b`), fact: "event.counterparty.account_id", want: 0},
	{re: regexp.MustCompile(`\bpayee'?s bank\b`), fact: "event.counterparty.bank", want: 0},
	{re: regexp.MustCompile(`\bpayee'?s name\b`), fact: "event.counterparty.name", want: 0},
	{re: regexp.MustCompile(`\bdate this customer first paid this payee\b`), fact: "event.counterparty.first_seen", want: 0},
	{re: regexp.MustCompile(`\bmerchant'?s? category\b|\bwhat the merchant sells\b`), fact: "event.merchant.category", want: 0},
	{re: regexp.MustCompile(`\bmerchant'?s? country\b`), fact: "event.merchant.country", want: 0},
	{re: regexp.MustCompile(`\bthe merchant\b`), fact: "event.merchant.id", want: 0},
	{re: regexp.MustCompile(`\bentry mode\b|\bhow the card was used\b`), fact: "event.entry_mode", want: 0},
	{re: regexp.MustCompile(`\bbiller category\b|\bkind of bill\b`), fact: "event.biller_category", want: 0},
	{re: regexp.MustCompile(`\bthe MFS agent\b|\bagent\b`), fact: "event.agent_id", want: 0},
	{re: regexp.MustCompile(`\bthe card\b`), fact: "event.card_id", want: 0},
	{re: regexp.MustCompile(`\bsource country\b`), fact: "event.source_country", want: 0},
	{re: regexp.MustCompile(`\bthe source\b`), fact: "event.source", want: 0},
	{re: regexp.MustCompile(`\bwhether the login worked\b`), fact: "event.success", want: 0},
	{re: regexp.MustCompile(`\bpassword reset method\b|\bhow the password was reset\b`), fact: "event.method", want: 0},
	{re: regexp.MustCompile(`\bthe account\b`), fact: "event.account_id", want: 0},
	{re: regexp.MustCompile(`\bthe customer\b`), fact: "event.customer.id", want: 0},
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
			name = resolveWindowAlias(p.fact, n)
		}
		if name == "" || !keywords.Exists(name) {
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

// resolveWindowAlias maps template names whose published keyword spelling
// varies by window N (e.g. f.out_cnt_60m, f.failed_25m, f.card_cnt_5m).
func resolveWindowAlias(tmpl string, n int64) string {
	switch tmpl {
	case "f.out_count_%dm":
		if n == 60 {
			return "f.out_cnt_60m"
		}
	case "f.failed_logins_%dm":
		if n == 25 {
			return "f.failed_25m"
		}
	case "f.card_count_%dm":
		switch n {
		case 5:
			return "f.card_cnt_5m"
		case 10:
			return "f.card_count_10m"
		case 15:
			return "f.card_txn_15m"
		case 30:
			return "f.card_30m"
		}
	case "f.cp_senders_%dm":
		switch n {
		case 15:
			return "f.senders_15m"
		case 30:
			return "f.cp_senders_30m"
		case 60:
			return "f.senders_to_cp_60m"
		}
	}
	return ""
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
