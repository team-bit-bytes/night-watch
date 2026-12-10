package rules

import (
	"reflect"
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

func TestEvalOperatorsAndMissingTypes(t *testing.T) {
	facts := map[string]Value{
		"num":       IntValue(100),
		"str":       StringValue("Hello"),
		"bangla":    StringValue("য\u09bc"), // decomposed NFD form of য় (U+09DF) -> tests NFC
		"empty":     StringValue(""),
		"flag":      BoolValue(true),
		"missing":   Missing,
	}
	lookup := func(name string) Value {
		if v, ok := facts[name]; ok {
			return v
		}
		return Missing
	}

	tests := []struct {
		name string
		cond Condition
		want bool
	}{
		{
			name: "eq same type true",
			cond: Condition{Kind: KindLeaf, Fact: "num", Op: OpEQ, Value: IntValue(100)},
			want: true,
		},
		{
			name: "eq bool vs int false",
			cond: Condition{Kind: KindLeaf, Fact: "flag", Op: OpEQ, Value: IntValue(1)},
			want: false,
		},
		{
			name: "neq on missing is false",
			cond: Condition{Kind: KindLeaf, Fact: "missing", Op: OpNEQ, Value: IntValue(1)},
			want: false,
		},
		{
			name: "not over neq on missing flips to true",
			cond: Condition{Kind: KindNot, Not: &Condition{Kind: KindLeaf, Fact: "missing", Op: OpNEQ, Value: IntValue(1)}},
			want: true,
		},
		{
			name: "neq type mismatch is true for present fact",
			cond: Condition{Kind: KindLeaf, Fact: "flag", Op: OpNEQ, Value: IntValue(1)},
			want: true,
		},
		{
			name: "gt/gte/lt/lte boundaries",
			cond: Condition{
				Kind: KindAll,
				All: []Condition{
					{Kind: KindLeaf, Fact: "num", Op: OpGT, Value: IntValue(99)},
					{Kind: KindLeaf, Fact: "num", Op: OpGTE, Value: IntValue(100)},
					{Kind: KindLeaf, Fact: "num", Op: OpLT, Value: IntValue(101)},
					{Kind: KindLeaf, Fact: "num", Op: OpLTE, Value: IntValue(100)},
				},
			},
			want: true,
		},
		{
			name: "gt on string is false",
			cond: Condition{Kind: KindLeaf, Fact: "str", Op: OpGT, Value: IntValue(0)},
			want: false,
		},
		{
			name: "in empty array is false",
			cond: Condition{Kind: KindLeaf, Fact: "str", Op: OpIn, Value: ArrayValue(nil)},
			want: false,
		},
		{
			name: "not_in empty array is true for present fact",
			cond: Condition{Kind: KindLeaf, Fact: "str", Op: OpNotIn, Value: ArrayValue(nil)},
			want: true,
		},
		{
			name: "not_in on missing is false",
			cond: Condition{Kind: KindLeaf, Fact: "missing", Op: OpNotIn, Value: ArrayValue([]Value{StringValue("x")})},
			want: false,
		},
		{
			name: "in ignores elements of different type",
			cond: Condition{Kind: KindLeaf, Fact: "num", Op: OpIn, Value: ArrayValue([]Value{StringValue("100"), IntValue(100)})},
			want: true,
		},
		{
			name: "contains_any case-insensitive and NFC",
			cond: Condition{Kind: KindLeaf, Fact: "bangla", Op: OpContainsAny, Value: ArrayValue([]Value{StringValue("\u09df")})},
			want: true,
		},
		{
			name: "contains_any empty string element matches present string",
			cond: Condition{Kind: KindLeaf, Fact: "empty", Op: OpContainsAny, Value: ArrayValue([]Value{StringValue("")})},
			want: true,
		},
		{
			name: "contains_any on non-string is false",
			cond: Condition{Kind: KindLeaf, Fact: "num", Op: OpContainsAny, Value: ArrayValue([]Value{StringValue("100")})},
			want: false,
		},
		{
			name: "is_missing true on missing, false on empty string",
			cond: Condition{
				Kind: KindAll,
				All: []Condition{
					{Kind: KindLeaf, Fact: "missing", Op: OpIsMissing},
					{Kind: KindNot, Not: &Condition{Kind: KindLeaf, Fact: "empty", Op: OpIsMissing}},
				},
			},
			want: true,
		},
		{
			name: "empty all is true, empty any is false",
			cond: Condition{
				Kind: KindAll,
				All: []Condition{
					{Kind: KindAll, All: nil},
					{Kind: KindNot, Not: &Condition{Kind: KindAny, Any: nil}},
				},
			},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Eval(tc.cond, lookup); got != tc.want {
				t.Errorf("Eval() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolveAndSort(t *testing.T) {
	def := Outcome{Decision: model.DecisionHold, Reason: model.ReasonMuleActivity}

	// No matches -> default
	res := Resolve(nil, def)
	if res.Decision != model.DecisionHold || !reflect.DeepEqual(res.ReasonCodes, []string{model.ReasonMuleActivity}) {
		t.Fatalf("empty matches = %+v, want default", res)
	}

	// Matched APPROVE with NONE should not be overridden by default HOLD/MULE_ACTIVITY
	res = Resolve([]Match{
		{ID: "R-1", Outcome: Outcome{Decision: model.DecisionApprove, Reason: model.ReasonNone}},
	}, def)
	if res.Decision != model.DecisionApprove {
		t.Errorf("decision = %s, want APPROVE", res.Decision)
	}
	if !reflect.DeepEqual(res.ReasonCodes, []string{model.ReasonNone}) {
		t.Errorf("reason_codes = %v, want [NONE]", res.ReasonCodes)
	}

	// Multiple matches: most severe decision wins, NONE dropped, freeze only on DECLINE
	res = Resolve([]Match{
		{ID: "R-1", Outcome: Outcome{Decision: model.DecisionApprove, Reason: model.ReasonNone}, Freeze: true},
		{ID: "R-2", Outcome: Outcome{Decision: model.DecisionHold, Reason: model.ReasonCardTesting}},
		{ID: "R-3", Outcome: Outcome{Decision: model.DecisionDecline, Reason: model.ReasonAccountTakeover, Freeze: true}, Freeze: true},
	}, def)
	if res.Decision != model.DecisionDecline || !res.Freeze {
		t.Errorf("got decision=%s freeze=%v, want DECLINE freeze=true", res.Decision, res.Freeze)
	}
	if !reflect.DeepEqual(res.MatchedRules, []string{"R-1", "R-2", "R-3"}) {
		t.Errorf("matched = %v", res.MatchedRules)
	}
	if !reflect.DeepEqual(res.ReasonCodes, []string{model.ReasonCardTesting, model.ReasonAccountTakeover}) {
		t.Errorf("reasons = %v", res.ReasonCodes)
	}
}
