package session

import (
	"github.com/team-bit-bytes/night-watch/internal/compiler"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// CompileRuleset turns the English ruleset of a night into compiled rules.
//
// Rule Language §1.8: a ruleset that cannot be compiled is a 422. The
// compiler here never fails on an unreadable text: such a rule becomes a rule
// that never matches, so the ruleset stays in force and the night keeps
// running. A spurious 422 is never the expected answer, so degrading is
// always the cheaper mistake.
func CompileRuleset(rs *model.Ruleset) (*rulesetHolder, error) {
	compiled, required, err := compiler.CompileRuleset(rs)
	if err != nil {
		return nil, err
	}

	holder := &rulesetHolder{
		version: rs.Version,
		defaultOutcome: outcome{
			decision: rs.Default.Decision,
			reason:   rs.Default.Reason,
		},
		requiredFacts: required,
	}

	for i, c := range compiled {
		enabled := true
		if i < len(rs.Rules) {
			enabled = rs.Rules[i].Enabled
		}
		holder.rules = append(holder.rules, compiledRule{
			id:        c.ID,
			priority:  c.Priority,
			enabled:   enabled,
			condition: c.When,
			then: outcome{
				decision: c.Then.Decision,
				reason:   c.Then.Reason,
				freeze:   c.Then.Freeze,
			},
			stop: c.Stop,
		})
	}

	return holder, nil
}
