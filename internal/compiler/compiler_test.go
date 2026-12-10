package compiler

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// The three rule texts of the practice night P-03.
//
// Rule Language §1.7 shows them and their exact compiled JSON.
const (
	textA = "If the customer's SIM was swapped 60 minutes ago or less, and it's a transfer to a payee they have never paid before, and on top of both of those either the amount is 50000 Taka or more or the account has already sent 1 or more outgoing payments (transfers, MFS cash-outs, card payments or bill payments) in the 10 minutes before this one, then decline it as an account takeover, freeze the account, and don't check any further rules."

	textB = "Decline it as an account takeover and freeze the account when three things come together: the customer's latest SIM swap was 60 minutes ago or less, it's a transfer to a payee this customer has never paid before, and either the amount is at least 50000 Taka or this account already made at least 1 outgoing payment (a transfer, MFS cash-out, card payment or bill payment) in the 10 minutes before this one. Once that matches, don't check any further rules."

	textC = "If the customer has failed to log in 2 or more times in the 45 minutes before this event, and their SIM was swapped 60 minutes ago or less, hold it for the analysts as an account takeover, and keep checking the rest."
)

// dump prints the compiled rule of a text.
func dump(t *testing.T, id, text string) {
	t.Helper()
	c := Compile(id, text)
	buf, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatalf("cannot marshal: %v", err)
	}
	t.Logf("%s => %s", id, buf)
}

// TestCompileNight0 prints what the compiler makes of the practice night.
func TestCompileNight0(t *testing.T) {
	dump(t, "R-ATO-02", textA)
	dump(t, "R-ATO-02", textB)
	dump(t, "R-ATO-03", textC)
}

func TestCompilerExpandedCoverage(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		wantFact string
		wantOp   string
	}{
		{
			name:     "out_cnt_60m alias",
			text:     "If the number of outgoing payments (transfers, MFS cash-outs, card payments or bill payments) in the 60 minutes before this one is 3 or more, hold it for the analysts as mule activity, and keep checking the rest.",
			wantFact: "f.out_cnt_60m",
			wantOp:   rules.OpGTE,
		},
		{
			name:     "failed_25m alias",
			text:     "If the customer has failed to log in 2 or more times in the 25 minutes before this event, decline it as an account takeover, and don't check any further rules.",
			wantFact: "f.failed_25m",
			wantOp:   rules.OpGTE,
		},
		{
			name:     "card_cnt_5m alias",
			text:     "If the number of earlier card payments in the 5 minutes before this event is 4 or more, decline it as card testing, and don't check any further rules.",
			wantFact: "f.card_cnt_5m",
			wantOp:   rules.OpGTE,
		},
		{
			name:     "out_sum_30m_inc",
			text:     "If the sum of outgoing payments in the 30 minutes before this event including this one is 100000 Taka or more, hold it for the analysts as mule activity, and keep checking the rest.",
			wantFact: "f.out_sum_30m_inc",
			wantOp:   rules.OpGTE,
		},
		{
			name:     "memo contains_any",
			text:     `If the memo contains any of these, ignoring case: "urgent", "lottery", hold it for the analysts as a social engineering scam, and keep checking the rest.`,
			wantFact: "event.memo",
			wantOp:   rules.OpContainsAny,
		},
		{
			name:     "unknown window becomes neverMatch",
			text:     "If the number of outgoing payments in the 99 minutes before this one is 3 or more, decline it as mule activity, and keep checking the rest.",
			wantFact: "unknown.never",
			wantOp:   rules.OpEQ,
		},
		{
			name:     "plain-word rail RTGS",
			text:     "If it is sent by RTGS, hold it for the analysts as mule activity, and keep checking the rest.",
			wantFact: "event.rail",
			wantOp:   rules.OpEQ,
		},
		{
			name:     "plain-word elderly customers",
			text:     "If it is for elderly customers, hold it for the analysts as a social engineering scam, and keep checking the rest.",
			wantFact: "event.customer.segment",
			wantOp:   rules.OpEQ,
		},
		{
			name:     "plain-word aged 60 or more",
			text:     "If the customer is aged 60 or more, hold it for the analysts as a social engineering scam, and keep checking the rest.",
			wantFact: "event.customer.age_band",
			wantOp:   rules.OpEQ,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := Compile("T-1", tc.text)
			if c.When.Fact != tc.wantFact || c.When.Op != tc.wantOp {
				t.Errorf("got fact=%q op=%q, want fact=%q op=%q (cond=%+v)",
					c.When.Fact, c.When.Op, tc.wantFact, tc.wantOp, c.When)
			}
		})
	}
}

func TestDisabledRuleFactsExcluded(t *testing.T) {
	rs := &model.Ruleset{
		Version: "R-DIS",
		Default: model.RuleOutcome{Decision: model.DecisionApprove, Reason: model.ReasonNone},
		Rules: []model.Rule{
			{ID: "R-1", Priority: 10, Enabled: true, Text: "If the amount is 50000 Taka or more, hold it for the analysts as an account takeover, and keep checking the rest."},
			{ID: "R-2", Priority: 20, Enabled: false, Text: "If the payee has been confirmed as a fraudster, decline it as an account takeover, and don't check any further rules."},
		},
	}
	_, req, err := CompileRuleset(rs)
	if err != nil {
		t.Fatalf("CompileRuleset failed: %v", err)
	}
	if !reflect.DeepEqual(req, []string{}) {
		t.Errorf("required facts = %v, want [] (disabled rule fact must not be included)", req)
	}
}
