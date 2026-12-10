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

	lower := strings.ToLower(text)
	// Rule Language §1.7: empty list / empty group phrases.
	if strings.Contains(lower, "all of an empty list of conditions") {
		return rules.Condition{Kind: rules.KindAll}
	}
	if strings.Contains(lower, "one of an empty list of values") {
		return rules.Condition{Kind: rules.KindAny}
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

	// Age-band shorthands ("aged 60 or more") must run before boundary matching.
	if cond, ok := matchAgeBandShorthand(lower); ok {
		return cond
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

	// Plain-word published enum and event-type shorthands (Rule Language §1.7).
	if cond, ok := matchShorthand(lower); ok {
		return cond
	}

	// Anything else is a truthiness test, which the language does not have.
	return neverMatch()
}

var ageBandPatterns = []struct {
	re  *regexp.Regexp
	val string
}{
	{re: regexp.MustCompile(`\baged 60 or more\b`), val: "60+"},
	{re: regexp.MustCompile(`\baged (18-25|26-35|36-45|46-59)\b`)},
}

func matchAgeBandShorthand(lower string) (rules.Condition, bool) {
	for _, p := range ageBandPatterns {
		m := p.re.FindStringSubmatch(lower)
		if m == nil {
			continue
		}
		val := p.val
		if val == "" && len(m) > 1 {
			val = m[1]
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  "event.customer.age_band",
			Op:    rules.OpEQ,
			Value: rules.StringValue(val),
		}, true
	}
	return rules.Condition{}, false
}

var shorthandPatterns = []struct {
	re   *regexp.Regexp
	fact string
	val  string
}{
	// Rails (event.rail)
	{re: regexp.MustCompile(`\b(?:sent by|over|via|rail is|by) (npsb|beftn|rtgs|internal)\b`), fact: "event.rail"},
	{re: regexp.MustCompile(`\b(npsb|beftn|rtgs|internal) transfer\b`), fact: "event.rail"},
	// Customer segments (event.customer.segment)
	{re: regexp.MustCompile(`\b(student|salaried|business|elderly|general) customers?\b`), fact: "event.customer.segment"},
	{re: regexp.MustCompile(`\bexpat[ _]family customers?\b`), fact: "event.customer.segment", val: "EXPAT_FAMILY"},
	// Entry modes (event.entry_mode)
	{re: regexp.MustCompile(`\b(?:entry mode is |used )?(online)\b`), fact: "event.entry_mode", val: "ONLINE"},
	{re: regexp.MustCompile(`\b(?:at a point of sale|point of sale|\bpos\b)\b`), fact: "event.entry_mode", val: "POS"},
	// Event types (event.type)
	{re: regexp.MustCompile(`\b(?:it's|it is|event is) (?:a |an )?transfer\b`), fact: "event.type", val: "TRANSFER"},
	{re: regexp.MustCompile(`\b(?:it's|it is|event is) (?:a |an )?mfs cash-?out\b`), fact: "event.type", val: "MFS_CASHOUT"},
	{re: regexp.MustCompile(`\b(?:it's|it is|event is) (?:a |an )?card payment\b`), fact: "event.type", val: "CARD_TXN"},
	{re: regexp.MustCompile(`\b(?:it's|it is|event is) (?:a |an )?bill payment\b`), fact: "event.type", val: "BILL_PAY"},
	{re: regexp.MustCompile(`\b(?:it's|it is|event is) (?:a |an )?salary credit\b`), fact: "event.type", val: "SALARY_CREDIT"},
	{re: regexp.MustCompile(`\b(?:it's|it is|event is) (?:a |an )?incoming remittance\b`), fact: "event.type", val: "REMITTANCE_IN"},
}

func matchShorthand(lower string) (rules.Condition, bool) {
	for _, p := range shorthandPatterns {
		m := p.re.FindStringSubmatch(lower)
		if m == nil {
			continue
		}
		val := p.val
		if val == "" && len(m) > 1 {
			val = strings.ToUpper(m[1])
		}
		return rules.Condition{
			Kind:  rules.KindLeaf,
			Fact:  p.fact,
			Op:    rules.OpEQ,
			Value: rules.StringValue(val),
		}, true
	}
	return rules.Condition{}, false
}

// isBooleanFact reports whether a fact holds a boolean.
//
// Rule Language §1.5: the built-in facts that hold a boolean are
// counterparty.is_new, counterparty.confirmed_fraud and txn.geo_is_home.
func isBooleanFact(fact string) bool {
	switch fact {
	case "counterparty.is_new", "counterparty.confirmed_fraud", "txn.geo_is_home", "event.success":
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

	// Type-named values (Rule Language §1.7): "the number 1", "the string \"7000\"".
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "the number ") {
		if n, ok := parseInt(strings.TrimSpace(text[len("the number "):])); ok {
			return rules.IntValue(n), true
		}
	}
	if strings.HasPrefix(lower, "the string ") {
		text = strings.TrimSpace(text[len("the string "):])
		lower = strings.ToLower(text)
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
	if lower == "true" {
		return rules.BoolValue(true), true
	}
	if lower == "false" {
		return rules.BoolValue(false), true
	}
	if lower == "null" {
		return rules.Missing, false
	}

	// A number, possibly followed by units like "Taka" or "minutes".
	if n, ok := parseInt(text); ok {
		return rules.IntValue(n), true
	}
	if fields := strings.Fields(text); len(fields) == 2 {
		switch strings.ToLower(fields[1]) {
		case "taka", "minute", "minutes", "day", "days":
			if n, ok := parseInt(fields[0]); ok {
				return rules.IntValue(n), true
			}
		}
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
	if strings.Contains(strings.ToLower(text), "empty list") {
		return []rules.Value{}
	}
	out := make([]rules.Value, 0, 4)

	items := splitTopLevel(text, ",")
	expanded := make([]string, 0, len(items))
	for _, item := range items {
		for _, sub := range splitTopLevel(item, " and ") {
			expanded = append(expanded, splitTopLevel(sub, " or ")...)
		}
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
