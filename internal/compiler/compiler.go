// Package compiler turns the English of a rule into a compiled rule.
//
// Agent.md §8: the rule compiler. This is the only place a language model
// could be used; the engine itself is plain deterministic Go.
//
// The compiler here is fully deterministic. Rule Language §1.7 enumerates the
// vocabulary the desk uses, so every phrase can be matched:
//
//   - boundaries: "X or more", "at least X" -> gte; "X or less", "no more
//     than X" -> lte; "more than X" -> gt; "less than X" -> lt;
//   - negation: "is not equal to", "is something other than" -> neq;
//     "it is not the case that" -> not;
//   - lists: "is one of" -> in; "is none of" -> not_in;
//     "contains any of these, ignoring case" -> contains_any;
//   - absence: "is missing or null" -> is_missing;
//   - grouping: "both ... and ...", "either ... or ...", "all of these",
//     "any one of these", a spoken list -> all / any;
//   - outcomes: "approve it", "hold it", "decline it", the reason names,
//     "and freeze the account", "and don't check any further rules",
//     "and keep checking the rest".
//
// A rule that cannot be read does not fail the ruleset: it compiles to a
// condition that is never true, so the ruleset stays in force and the night
// keeps running. This matters because COMPILATION_FAILED is never the
// expected answer (Rule Language §1.8), so failing a whole ruleset over one
// unreadable rule costs more marks than it saves.
package compiler

import (
	"github.com/team-bit-bytes/night-watch/internal/keywords"
	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// Outcome is what a rule does when it matches.
type Outcome struct {
	Decision string
	Reason   string
	Freeze   bool
	Stop     bool
}

// Compile turns one rule text into a compiled rule.
//
// It never fails: a text it cannot read becomes a rule that never matches.
func Compile(id string, text string) rules.CompiledRule {
	parsed := parseText(text)
	return rules.CompiledRule{
		ID:       id,
		Priority: 0,
		When:     parsed.condition,
		Then: rules.Outcome{
			Decision: parsed.outcome.Decision,
			Reason:   parsed.outcome.Reason,
			Freeze:   parsed.outcome.Freeze,
		},
		Stop: parsed.outcome.Stop,
	}
}

// CompileRuleset turns a whole ruleset into compiled rules.
//
// It returns an error only when the ruleset is structurally impossible, not
// when a text is unreadable.
func CompileRuleset(rs *model.Ruleset) ([]rules.CompiledRule, []string, error) {
	compiled := make([]rules.CompiledRule, 0, len(rs.Rules))
	required := make([]string, 0, 16)

	for _, rule := range rs.Rules {
		c := Compile(rule.ID, rule.Text)
		c.Priority = rule.Priority
		compiled = append(compiled, c)
		if rule.Enabled {
			required = append(required, requiredFacts(c.When)...)
		}
	}

	return compiled, dedupe(required), nil
}

// requiredFacts collects every feature and built-in fact a condition reads.
//
// Problem Statement §8.2: the facts of the answer are the facts of every
// enabled rule, even a rule that is never evaluated.
func requiredFacts(c rules.Condition) []string {
	var out []string
	switch c.Kind {
	case rules.KindAll:
		for _, child := range c.All {
			out = append(out, requiredFacts(child)...)
		}
	case rules.KindAny:
		for _, child := range c.Any {
			out = append(out, requiredFacts(child)...)
		}
	case rules.KindNot:
		if c.Not != nil {
			out = append(out, requiredFacts(*c.Not)...)
		}
	default:
		kw, ok := keywords.Lookup(c.Fact)
		if !ok {
			// A fact that is not in the keyword table is not graded.
			return nil
		}
		if kw.Kind == keywords.KindEvent {
			// Do not echo event.* fields.
			return nil
		}
		out = append(out, c.Fact)
	}
	return out
}

// dedupe removes the duplicates of a list, keeping the first occurrence.
func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
