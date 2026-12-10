package compiler

import (
	"reflect"
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// modelRuleset is the ruleset of the practice night, R-2.
var modelRuleset = model.Ruleset{
	Version: "R-2",
	Default: model.RuleOutcome{Decision: model.DecisionApprove, Reason: model.ReasonNone},
	Rules: []model.Rule{
		{ID: "R-ATO-02", Priority: 10, Enabled: true, Text: textB},
		{ID: "R-ATO-03", Priority: 20, Enabled: true, Text: textC},
	},
}

// TestRequiredOrder guards the read order of required facts. The order is
// user-visible: it decides the order of facts inside an explanation.
func TestRequiredOrder(t *testing.T) {
	compiled, required, err := CompileRuleset(&modelRuleset)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	want := map[string][]string{
		"R-ATO-02": {"f.mins_since_sim_swap", "counterparty.is_new", "f.out_count_10m"},
		"R-ATO-03": {"f.failed_logins_45m", "f.mins_since_sim_swap"},
	}
	for _, c := range compiled {
		expected, ok := want[c.ID]
		if !ok {
			continue
		}
		if got := requiredFacts(c.When); !reflect.DeepEqual(got, expected) {
			t.Errorf("rule %s required facts = %v, want %v", c.ID, got, expected)
		}
	}

	wantDedupe := []string{
		"f.mins_since_sim_swap",
		"counterparty.is_new",
		"f.out_count_10m",
		"f.failed_logins_45m",
	}
	if !reflect.DeepEqual(required, wantDedupe) {
		t.Errorf("deduplicated required facts = %v, want %v", required, wantDedupe)
	}
}
