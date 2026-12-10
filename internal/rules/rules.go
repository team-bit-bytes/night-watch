// Package rules holds the compiled rule types and the evaluator.
//
// Rule Language §1.1: a compiled rule has a condition, an outcome and a stop
// flag. A condition compares facts with values using operators.
//
// Agent.md §7: the engine itself is plain deterministic Go.
package rules

import (
	"sort"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Operators. Rule Language §1.4.
const (
	OpEQ          = "eq"
	OpNEQ         = "neq"
	OpGT          = "gt"
	OpGTE         = "gte"
	OpLT          = "lt"
	OpLTE         = "lte"
	OpIn          = "in"
	OpNotIn       = "not_in"
	OpContainsAny = "contains_any"
	OpIsMissing   = "is_missing"
)

// CompiledRule is one rule of a live ruleset.
//
// Rule Language §1.1: compiled rule {id, when, then, stop}.
type CompiledRule struct {
	ID string
	// Priority is the evaluation order. Rule Language §1.2: lower is
	// evaluated first, ties are broken by id in ascending codepoint order.
	Priority int64
	When     Condition
	Then     Outcome
	Stop     bool
}

// Outcome is what a rule does when it matches.
//
// Rule Language §1.2: then {decision, reason, freeze}. Freeze is only
// meaningful on a DECLINE rule.
type Outcome struct {
	Decision string
	Reason   string
	Freeze   bool
}

// Ruleset is a compiled ruleset in force.
//
// Rule Language §1.2: rules are evaluated by priority ascending, ties broken
// by id in ascending codepoint order. Disabled rules are skipped completely.
type Ruleset struct {
	Version string
	Default Outcome
	Rules   []CompiledRule

	// RequiredFacts is every feature and built-in fact that an enabled rule
	// reads, even a rule that is never evaluated.
	//
	// Problem Statement §8.2: facts carries the value of every feature and
	// every built-in fact that an enabled rule of the live ruleset reads,
	// computed for this event, with null for a missing value.
	RequiredFacts []string
}

// Sort orders the rules by priority ascending, then id ascending.
//
// Rule Language §1.2: lower priority is evaluated first; ties are broken by
// id in ascending codepoint order.
func (r *Ruleset) Sort() {
	sort.SliceStable(r.Rules, func(i, j int) bool {
		if r.Rules[i].Priority != r.Rules[j].Priority {
			return r.Rules[i].Priority < r.Rules[j].Priority
		}
		return r.Rules[i].ID < r.Rules[j].ID
	})
}

// Priority is the evaluation order of a rule.
type priority struct {
	priority int64
	id       string
}

// Condition is a compiled condition.
//
// Rule Language §1.3: a condition is a leaf comparison, an all, an any or a
// not.
type Condition struct {
	// Fact is the keyword the leaf compares. Empty for a group.
	Fact string
	// Op is the operator of the leaf. Empty for a group.
	Op string
	// Value is the value the leaf compares against.
	Value Value
	// All is the children of an all. An empty all is true.
	All []Condition
	// Any is the children of an any. An empty any is false.
	Any []Condition
	// Not is the child of a not.
	Not *Condition
	// Kind says which shape this condition has.
	Kind ConditionKind
}

// ConditionKind is the shape of a condition.
type ConditionKind int

const (
	// KindLeaf compares a fact with a value.
	KindLeaf ConditionKind = iota
	// KindAll is true when every child is true.
	KindAll
	// KindAny is true when at least one child is true.
	KindAny
	// KindNot is true when its child is false.
	KindNot
)

// Match is one matched rule of an evaluation.
type Match struct {
	ID      string
	Outcome Outcome
	Freeze  bool
}

// Result is the outcome of evaluating a ruleset against one event.
type Result struct {
	// Decision is the resolved decision: APPROVE, HOLD or DECLINE.
	Decision string
	// ReasonCodes are the reasons of the matched rules in evaluation order,
	// deduplicated, with NONE dropped when another reason exists.
	ReasonCodes []string
	// MatchedRules are the ids of the matched rules in evaluation order.
	MatchedRules []string
	// Freeze is true when any matched DECLINE rule asked for a freeze.
	Freeze bool
}

// Resolve combines the matched rules into one result.
//
// ASSUMPTION A1: several rules may match when none of them stops the
// evaluation. The documents do not spell out how decision and reason_codes
// combine, so this is the current assumption: matched_rules lists all matched
// rule ids in evaluation order; the final decision is the most severe among
// them (DECLINE > HOLD > APPROVE); reason_codes are the reasons of the matched
// rules in evaluation order, deduplicated, with NONE dropped when other
// reasons exist.
//
// Night 0 has only one match, so this is untested. The whole assumption lives
// in this one function so that it can be flipped in minutes: the alternative
// reading is that the last matched rule wins.
func Resolve(matches []Match, def Outcome) Result {
	if len(matches) == 0 {
		return Result{Decision: def.Decision, ReasonCodes: []string{def.Reason}}
	}

	res := Result{
		MatchedRules: make([]string, 0, len(matches)),
		ReasonCodes:  make([]string, 0, len(matches)),
	}
	seen := make(map[string]bool, len(matches))
	hasOther := false

	for _, m := range matches {
		res.MatchedRules = append(res.MatchedRules, m.ID)
		if m.Freeze && m.Outcome.Decision == model.DecisionDecline {
			res.Freeze = true
		}
		reason := m.Outcome.Reason
		if reason != "" && reason != model.ReasonNone {
			hasOther = true
		}
		if !seen[reason] {
			seen[reason] = true
			res.ReasonCodes = append(res.ReasonCodes, reason)
		}
	}

	// The most severe matched decision wins.
	decision := matches[0].Outcome.Decision
	for _, m := range matches[1:] {
		if severity(m.Outcome.Decision) > severity(decision) {
			decision = m.Outcome.Decision
		}
	}
	res.Decision = decision

	// Drop NONE when the matched rules gave a real reason.
	if hasOther {
		filtered := res.ReasonCodes[:0]
		for _, rc := range res.ReasonCodes {
			if rc != model.ReasonNone {
				filtered = append(filtered, rc)
			}
		}
		res.ReasonCodes = filtered
	}
	if len(res.ReasonCodes) == 0 {
		res.ReasonCodes = []string{model.ReasonNone}
	}
	return res
}

// severity ranks decisions so that the most severe one can be picked.
//
// ASSUMPTION A1: DECLINE > HOLD > APPROVE.
func severity(decision string) int {
	switch decision {
	case model.DecisionDecline:
		return 3
	case model.DecisionHold:
		return 2
	case model.DecisionApprove:
		return 1
	default:
		return 0
	}
}
