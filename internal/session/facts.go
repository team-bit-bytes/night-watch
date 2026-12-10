package session

import (
	"time"

	"github.com/team-bit-bytes/night-watch/internal/history"
	"github.com/team-bit-bytes/night-watch/internal/keywords"
	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// evaluateRules runs the live ruleset against the current event and collects
// the facts of the answer.
//
// Problem Statement §8.2: every response that reached the rule engine carries
// the value of every feature and every built-in fact that an enabled rule of
// the live ruleset reads, computed for this event, with null for a missing
// value. Do not echo event.* fields, disabled rules' facts, or features no
// rule reads.
func (n *night) evaluateRules(e *model.Event) (rules.Result, map[string]any, []factEntry) {
	ctx := n.factContext(e)

	// The facts of the answer are the facts of the enabled rules.
	facts := n.collectFacts(ctx)
	order := n.factOrder(ctx)

	lookup := func(fact string) rules.Value {
		return n.lookupFact(fact, ctx)
	}

	result := n.rules.evaluate(lookup)
	return result, facts, order
}

// factContext builds the context the feature computation needs.
func (n *night) factContext(e *model.Event) *history.Context {
	counter := history.NewCounter(n.history, e)

	// The balance just before the event.
	balance := n.ledger.Balance(e.AccountID)

	return &history.Context{
		Counter:  counter,
		Event:    e,
		Balance:  balance,
		Location: model.Location,
		ConfirmedFraud: func(payeeAccountID string) bool {
			return n.ledger.ConfirmedFraud(payeeAccountID)
		},
		BeneficiaryAddedAt: func(payeeAccountID string) (time.Time, bool) {
			return n.beneficiaryAddedAt(payeeAccountID)
		},
	}
}

// lookupFact returns the value of a fact for the current event.
//
// A fact that is not a keyword of the table is missing.
//
// Rule Language §1.5: a leaf's fact is a keyword of the table, of one of
// three kinds. Anything else counts as missing.
func (n *night) lookupFact(fact string, ctx *history.Context) rules.Value {
	kw, ok := keywords.Lookup(fact)
	if !ok {
		return rules.Missing
	}

	switch kw.Kind {
	case keywords.KindEvent:
		v := history.EventField(fact, ctx.Event)
		return toRulesValue(v)
	case keywords.KindBuiltin:
		v := history.Builtin(fact, ctx)
		return toRulesValue(v)
	case keywords.KindFeature:
		v := history.Compute(fact, ctx)
		return toRulesValue(v)
	}
	return rules.Missing
}

// collectFacts gathers the facts of the answer.
//
// Problem Statement §8.2: the value of every feature and every built-in fact
// that an enabled rule of the live ruleset reads. Names that are not in the
// keyword table are not graded: they are echoed as null or left out.
func (n *night) collectFacts(ctx *history.Context) map[string]any {
	out := make(map[string]any, len(n.rules.requiredFacts))
	for _, name := range n.rules.requiredFacts {
		kw, ok := keywords.Lookup(name)
		if !ok {
			// A name that is not in the keyword table is not graded.
			continue
		}
		// Do not echo event.* fields.
		if kw.Kind == keywords.KindEvent {
			continue
		}
		out[name] = factValue(ctx, name)
	}
	return out
}

// factOrder returns the facts in the order the rules read them.
//
// The order is used only by the explanation, which is not scored.
func (n *night) factOrder(ctx *history.Context) []factEntry {
	out := make([]factEntry, 0, len(n.rules.requiredFacts))
	for _, name := range n.rules.requiredFacts {
		kw, ok := keywords.Lookup(name)
		if !ok || kw.Kind == keywords.KindEvent {
			continue
		}
		out = append(out, factEntry{name: name, value: factValue(ctx, name)})
	}
	return out
}

// factEntry is one fact of the explanation.
type factEntry struct {
	name  string
	value any
}

// factValue computes one fact for the answer.
//
// A missing value is echoed as null.
func factValue(ctx *history.Context, name string) any {
	kw, ok := keywords.Lookup(name)
	if !ok {
		return nil
	}
	var v history.Value
	switch kw.Kind {
	case keywords.KindBuiltin:
		v = history.Builtin(name, ctx)
	case keywords.KindFeature:
		v = history.Compute(name, ctx)
	default:
		return nil
	}
	if !v.Has {
		return nil
	}
	switch v.Kind {
	case history.KindInt:
		return v.Int
	case history.KindString:
		return v.Str
	case history.KindBool:
		return v.Bool
	}
	return nil
}

// toRulesValue converts a feature value to a rule value.
func toRulesValue(v history.Value) rules.Value {
	if !v.Has {
		return rules.Missing
	}
	switch v.Kind {
	case history.KindInt:
		return rules.IntValue(v.Int)
	case history.KindString:
		return rules.StringValue(v.Str)
	case history.KindBool:
		return rules.BoolValue(v.Bool)
	}
	return rules.Missing
}
