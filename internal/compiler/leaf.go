package compiler

import (
	"regexp"
	"strings"

	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// The boundary phrases. Rule Language §1.7.
//
// gte: "X or more", "at least X". lte: "X or less", "no more than X".
// gt: "more than X". lt: "less than X".
//
// The spec forbids "over", "under", "above", "below", "up to", "within",
// "between", "around", "about", and anything vague, so only the published
// phrases are here.
var boundaryPatterns = []struct {
	op     string
	phrase string
}{
	{rules.OpGTE, "or more"},
	{rules.OpGTE, "at least"},
	{rules.OpLTE, "or less"},
	{rules.OpLTE, "at most"},
	{rules.OpLTE, "no more than"},
	{rules.OpGT, "more than"},
	{rules.OpLT, "less than"},
}

// The list and comparison phrases. Rule Language §1.7.
var (
	reIsOneOf     = regexp.MustCompile(`(?i)\bis one of\b`)
	reIsNoneOf    = regexp.MustCompile(`(?i)\bis none of\b`)
	reContainsAny = regexp.MustCompile(`(?i)\bcontains any of these\b`)
	reIsNotEqual  = regexp.MustCompile(`(?i)\b(is not equal to|is something other than)\b`)
	reIsEqual     = regexp.MustCompile(`(?i)\bis equal to\b`)
	reIsMissing   = regexp.MustCompile(`(?i)\b(is missing or null|is missing|is null)\b`)
)

// parseLeaf reads one condition phrase.
//
// A phrase the compiler cannot read becomes a condition that is never true.
func parseLeaf(text string) rules.Condition {
	text = strings.TrimSpace(text)
	if text == "" {
		return neverMatch()
	}

	// is_missing is checked first: it has no value.
	if loc := reIsMissing.FindStringIndex(text); loc != nil {
		fact, ok := matchFact(text[:loc[0]])
		if !ok {
			return neverMatch()
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    rules.OpIsMissing,
			Value: rules.Value{},
		}
	}

	// A list comparison.
	if loc := reContainsAny.FindStringIndex(text); loc != nil {
		fact, ok := matchFact(text[:loc[0]])
		if !ok {
			return neverMatch()
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    rules.OpContainsAny,
			Value: rules.ArrayValue(parseStringList(text[loc[1]:])),
		}
	}
	if loc := reIsNoneOf.FindStringIndex(text); loc != nil {
		fact, ok := matchFact(text[:loc[0]])
		if !ok {
			return neverMatch()
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    rules.OpNotIn,
			Value: rules.ArrayValue(parseStringList(text[loc[1]:])),
		}
	}
	if loc := reIsOneOf.FindStringIndex(text); loc != nil {
		fact, ok := matchFact(text[:loc[0]])
		if !ok {
			return neverMatch()
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    rules.OpIn,
			Value: rules.ArrayValue(parseStringList(text[loc[1]:])),
		}
	}

	// A comparison with a boundary.
	if op, value, fact, ok := matchBoundary(text); ok {
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    op,
			Value: rules.IntValue(value),
		}
	}

	// An equality.
	if loc := reIsNotEqual.FindStringIndex(text); loc != nil {
		fact, ok := matchFact(text[:loc[0]])
		if !ok {
			return neverMatch()
		}
		value, ok := parseValue(text[loc[1]:])
		if !ok {
			return neverMatch()
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    rules.OpNEQ,
			Value: value,
		}
	}
	if loc := reIsEqual.FindStringIndex(text); loc != nil {
		fact, ok := matchFact(text[:loc[0]])
		if !ok {
			return neverMatch()
		}
		value, ok := parseValue(text[loc[1]:])
		if !ok {
			return neverMatch()
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  fact,
			Op:    rules.OpEQ,
			Value: value,
		}
	}

	// A bare fact with no comparison.
	//
	// The desk says some facts as a statement rather than a comparison:
	// "it's a transfer to a payee they have never paid before" is
	// counterparty.is_new eq true.
	if fact, ok := matchFact(text); ok {
		if isBooleanFact(fact) {
			return rules.Condition{
				Kind:  rules.KindLeaf,
				Fact:  fact,
				Op:    rules.OpEQ,
				Value: rules.BoolValue(true),
			}
		}
	}

	// Anything else is a truthiness test, which the language does not have.
	return neverMatch()
}

// isBooleanFact reports whether a fact holds a boolean.
//
// Rule Language §1.5: the built-in facts that hold a boolean are
// counterparty.is_new, counterparty.confirmed_fraud and txn.geo_is_home.
func isBooleanFact(fact string) bool {
	switch fact {
	case "counterparty.is_new", "counterparty.confirmed_fraud", "txn.geo_is_home":
		return true
	}
	return false
}

// matchBoundary reads a boundary comparison: "at least 50000 Taka".
//
// The number sits next to the boundary phrase. It comes before the phrase in
// "50000 Taka or more", and after it in "at least 50000 Taka", so both
// sides are tried.
//
// The fact is the subject of the comparison, which may be before the number
// or after the boundary words.
func matchBoundary(text string) (op string, value int64, fact string, ok bool) {
	lower := strings.ToLower(text)

	for _, p := range boundaryPatterns {
		idx := strings.Index(lower, p.phrase)
		if idx < 0 {
			continue
		}
		n, found := lastNumber(text[:idx])
		if !found {
			// The number may come after the phrase.
			n, found = firstNumber(text[idx+len(p.phrase):])
			if !found {
				continue
			}
		}
		// The fact is the subject of the comparison. It is looked for in
		// the whole phrase, because it may sit before the number
		// ("the amount is 50000 Taka or more") or after the boundary
		// words ("more than 50000 outgoing payments").
		if fact, ok = matchFact(text); ok {
			return p.op, n, fact, true
		}
		return "", 0, "", false
	}
	return "", 0, "", false
}

// reNumber matches an integer, with an optional sign.
var reNumber = regexp.MustCompile(`-?\d+`)

// lastNumber returns the last integer of a text.
func lastNumber(text string) (int64, bool) {
	matches := reNumber.FindAllString(text, -1)
	if len(matches) == 0 {
		return 0, false
	}
	return parseInt(matches[len(matches)-1])
}

// firstNumber returns the first integer of a text.
func firstNumber(text string) (int64, bool) {
	m := reNumber.FindString(text)
	if m == "" {
		return 0, false
	}
	return parseInt(m)
}

// parseValue reads the value of a comparison.
//
// Rule Language §1.7: open text values are double-quoted and copied exactly;
// published enum values may be plain words; booleans are true and false;
// null is null.
func parseValue(text string) (rules.Value, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return rules.Missing, false
	}

	// A quoted string.
	if strings.HasPrefix(text, `"`) {
		end := strings.Index(text[1:], `"`)
		if end < 0 {
			return rules.Missing, false
		}
		return rules.StringValue(text[1 : 1+end]), true
	}

	// A boolean.
	lower := strings.ToLower(text)
	if lower == "true" {
		return rules.BoolValue(true), true
	}
	if lower == "false" {
		return rules.BoolValue(false), true
	}
	if lower == "null" {
		return rules.Missing, false
	}

	// A number, possibly named as a type: "the number 1".
	if n, ok := parseInt(text); ok {
		return rules.IntValue(n), true
	}

	// A plain word: a published enum value.
	word := strings.TrimSpace(text)
	if word == "" || strings.ContainsAny(word, " \t") {
		return rules.Missing, false
	}
	return rules.StringValue(word), true
}

// parseStringList reads the elements of a list.
//
// Rule Language §1.7: every element, in order.
func parseStringList(text string) []rules.Value {
	out := make([]rules.Value, 0, 4)

	items := splitTopLevel(text, ",")
	expanded := make([]string, 0, len(items))
	for _, item := range items {
		expanded = append(expanded, splitTopLevel(item, " and ")...)
		expanded = append(expanded, splitTopLevel(item, " or ")...)
	}

	for _, item := range expanded {
		item = strings.TrimSpace(item)
		item = strings.TrimPrefix(item, "and ")
		item = strings.TrimPrefix(item, "or ")
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		// A quoted string.
		if strings.HasPrefix(item, `"`) {
			end := strings.Index(item[1:], `"`)
			if end < 0 {
				continue
			}
			out = append(out, rules.StringValue(item[1:1+end]))
			continue
		}
		// A plain word.
		if strings.ContainsAny(item, " \t") {
			continue
		}
		out = append(out, rules.StringValue(item))
	}
	return out
}
