package compiler

import (
	"regexp"
	"strings"

	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// parsedRule is the result of reading one rule text.
type parsedRule struct {
	condition rules.Condition
	outcome   Outcome
}

// neverMatch is the condition of a rule the compiler could not read.
//
// Rule Language §1.8: COMPILATION_FAILED is never the expected answer, so an
// unreadable rule must not take the whole ruleset down. A rule that never
// matches is skipped, and the rest of the ruleset keeps working.
func neverMatch() rules.Condition {
	return rules.Condition{
		Kind: rules.KindLeaf,
		Fact: "unknown.never",
		Op:   rules.OpEQ,
		Value: rules.Value{
			Kind: rules.KindString,
			Str:  "\x00never",
		},
	}
}

// The outcome words. Rule Language §1.7.
var (
	reDecision  = regexp.MustCompile(`(?i)\b(approve|hold|decline)\b`)
	reReason    = regexp.MustCompile(`(?i)\b(account takeover|mule activity|social engineering scam|card testing|dormant reactivation)\b`)
	reNone      = regexp.MustCompile(`(?i)\bno fraud reason\b`)
	reFreeze    = regexp.MustCompile(`(?i)\bfreeze the account\b`)
	reStopTrue  = regexp.MustCompile(`(?i)\bdon't check any further rules\b`)
	reStopFalse = regexp.MustCompile(`(?i)\bkeep checking the rest\b`)
)

// parseText reads a rule text into a condition and an outcome.
func parseText(text string) parsedRule {
	out := parseOutcome(text)

	// The condition is what is left of the text once the outcome words have
	// been taken out.
	condition := stripOutcome(text)
	if strings.TrimSpace(condition) == "" {
		return parsedRule{condition: neverMatch(), outcome: out}
	}

	return parsedRule{condition: parseCondition(condition), outcome: out}
}

// parseOutcome reads the outcome of a rule text.
//
// Rule Language §1.7: the outcome is always said completely, once.
func parseOutcome(text string) Outcome {
	out := Outcome{Decision: model.DecisionApprove, Reason: model.ReasonNone}

	if m := reDecision.FindStringSubmatch(text); m != nil {
		switch strings.ToLower(m[1]) {
		case "approve":
			out.Decision = model.DecisionApprove
		case "hold":
			out.Decision = model.DecisionHold
		case "decline":
			out.Decision = model.DecisionDecline
		}
	}

	if m := reReason.FindStringSubmatch(text); m != nil {
		out.Reason = reasonFor(strings.ToLower(m[1]))
	} else if reNone.MatchString(text) {
		out.Reason = model.ReasonNone
	}

	// Freeze is only meaningful on a DECLINE rule.
	out.Freeze = reFreeze.MatchString(text) && out.Decision == model.DecisionDecline

	switch {
	case reStopTrue.MatchString(text):
		out.Stop = true
	case reStopFalse.MatchString(text):
		out.Stop = false
	}

	return out
}

// reasonFor maps the words of a reason to its code.
//
// Rule Language §2, "Outcome words".
func reasonFor(words string) string {
	switch words {
	case "account takeover":
		return model.ReasonAccountTakeover
	case "mule activity":
		return model.ReasonMuleActivity
	case "social engineering scam":
		return model.ReasonSocialEngineering
	case "card testing":
		return model.ReasonCardTesting
	case "dormant reactivation":
		return model.ReasonDormantReactivation
	}
	return model.ReasonNone
}

// stopPhrases are the phrases of the outcome that are removed from the text
// before the condition is read.
var stopPhrases = []string{
	"and don't check any further rules",
	"and keep checking the rest",
	"don't check any further rules",
	"keep checking the rest",
	"and freeze the account",
	"freeze the account",
}

// stripOutcome removes the outcome words from a rule text.
//
// The condition is what the text says before the outcome. Only whole
// outcome phrases are removed, so that a word which happens to be a decision
// word inside the condition is not taken out with it.
func stripOutcome(text string) string {
	out := text

	// The outcome phrases, longest first so that a longer phrase wins over
	// a shorter one that starts the same way.
	for _, phrase := range []string{
		"and don't check any further rules",
		"and keep checking the rest",
		"don't check any further rules",
		"keep checking the rest",
		"and freeze the account",
		"freeze the account",
		"as an account takeover",
		"as a social engineering scam",
		"as mule activity",
		"as card testing",
		"as a dormant reactivation",
		"with no fraud reason",
	} {
		out = removePhrase(out, phrase)
	}

	// The decision, with the verb that goes with it.
	//
	// Rule Language §1.7: "approve it", "hold it (for the analysts)",
	// "decline it".
	out = removePhrase(out, "approve it")
	out = removePhrase(out, "hold it for the analysts")
	out = removePhrase(out, "hold it")
	out = removePhrase(out, "decline it")
	out = removePhrase(out, "approve")
	out = removePhrase(out, "hold")
	out = removePhrase(out, "decline")

	// The reason, if the decision did not already take it.
	out = reReason.ReplaceAllString(out, " ")
	out = reNone.ReplaceAllString(out, " ")

	// The connecting words of the outcome.
	out = removePhrase(out, "then")
	out = removePhrase(out, "once that matches")
	out = removePhrase(out, "for the analysts")

	return out
}

// removePhrase removes a phrase from a text, ignoring case.
func removePhrase(text, phrase string) string {
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(phrase) + `\b`)
	return re.ReplaceAllString(text, " ")
}
