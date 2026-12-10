package rules

// FactLookup returns the value of a fact for the current event.
//
// A fact that does not apply to the event is missing, so the lookup returns
// rules.Missing for it. The map is only consulted for the facts that the
// live ruleset reads.
type FactLookup func(fact string) Value

// Eval evaluates a condition against the facts of the current event.
//
// Rule Language §1.3: every condition is exactly true or false. There is no
// third value and nothing ever raises an error.
func Eval(c Condition, facts FactLookup) bool {
	switch c.Kind {
	case KindAll:
		// Rule Language §1.3: an empty all is true.
		for _, child := range c.All {
			if !Eval(child, facts) {
				return false
			}
		}
		return true
	case KindAny:
		// Rule Language §1.3: an empty any is false.
		for _, child := range c.Any {
			if Eval(child, facts) {
				return true
			}
		}
		return false
	case KindNot:
		if c.Not == nil {
			return true
		}
		return !Eval(*c.Not, facts)
	default:
		return evalLeaf(c, facts)
	}
}

// evalLeaf evaluates one fact/op/value comparison.
//
// Rule Language §1.4: for every operator except is_missing, the leaf is false
// if the fact is missing, null, or of a type the operator or value does not
// accept. This includes neq and not_in. A surrounding not then turns that
// false into true, and that is intended.
func evalLeaf(c Condition, facts FactLookup) bool {
	fact := facts(c.Fact)

	// is_missing is the one operator that asks about absence.
	if c.Op == OpIsMissing {
		return fact.IsMissing()
	}

	// Every other operator is false on a missing or null fact.
	if fact.IsMissing() {
		return false
	}

	switch c.Op {
	case OpEQ:
		return fact.Equal(c.Value)

	case OpNEQ:
		// A missing fact already returned above, so neq compares two
		// present values of the same type.
		return !fact.Equal(c.Value)

	case OpGT, OpGTE, OpLT, OpLTE:
		// The fact must be a number and the value an integer.
		if fact.Kind != KindInt || c.Value.Kind != KindInt {
			return false
		}
		switch c.Op {
		case OpGT:
			return fact.Compare(c.Value) > 0
		case OpGTE:
			return fact.Compare(c.Value) >= 0
		case OpLT:
			return fact.Compare(c.Value) < 0
		default:
			return fact.Compare(c.Value) <= 0
		}

	case OpIn, OpNotIn:
		if c.Value.Kind != KindArray {
			return false
		}
		// An element of a different type never equals the fact.
		found := false
		for _, el := range c.Value.Arr {
			if fact.Equal(el) {
				found = true
				break
			}
		}
		if c.Op == OpIn {
			return found
		}
		// An empty array: not_in is true.
		return !found

	case OpContainsAny:
		if c.Value.Kind != KindArray {
			return false
		}
		return fact.ContainsAny(c.Value.Arr)
	}

	// An unknown operator is false; it never raises.
	return false
}

// Evaluate runs a ruleset against the facts of one event.
//
// Rule Language §1.2: the rules are evaluated by priority ascending, ties
// broken by id ascending. A rule with stop=true that matches ends the
// evaluation: no later rule is evaluated. A stop rule that does not match
// has no effect.
//
// Problem Statement §8.2: the facts of an enabled rule that is never
// evaluated are still reported, so the caller computes them from the
// ruleset's RequiredFacts, not from what is evaluated here.
func Evaluate(rs *Ruleset, facts FactLookup) Result {
	matches := make([]Match, 0, 4)

	for _, rule := range rs.Rules {
		if !Eval(rule.When, facts) {
			continue
		}
		matches = append(matches, Match{
			ID:      rule.ID,
			Outcome: rule.Then,
			Freeze:  rule.Then.Freeze,
		})
		if rule.Stop {
			break
		}
	}

	return Resolve(matches, rs.Default)
}
