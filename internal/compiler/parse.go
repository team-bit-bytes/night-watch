package compiler

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// The connector words of the condition.
//
// Rule Language §1.7: grouping is said as "both ... and ...", "either ... or
// ...", "all of these: ...", "any one of these: ...", or a spoken list.
//
// The order of the checks below is the precedence of the connectors: the
// outermost split is found first, so a nested "either" inside an "and" does
// not break the outer group.
var (
	reNotCase   = regexp.MustCompile(`(?i)\bit is not the case that\b`)
	reEitherOr  = regexp.MustCompile(`(?i)\b(either|either one of|any one of these|any one of|one of these)\b`)
	reBothAnd   = regexp.MustCompile(`(?i)\bboth\b`)
	reAllOf     = regexp.MustCompile(`(?i)\b(all of these|all of the following)\b`)
	reAnyOf     = regexp.MustCompile(`(?i)\b(any of these|any of the following)\b`)
	reListIntro = regexp.MustCompile(`(?i)^\s*(one|two|three|four|five|six|seven|eight|nine|ten|\d+)\s+(things|conditions|items)\b`)
	// The group-introducing phrases of the desk's speech.
	//
	// "when three things come together:" introduces an all.
	reComeTogether = regexp.MustCompile(`(?i)^.*?\bwhen\b[^:]*?\b(one|two|three|four|five|six|seven|eight|nine|ten|\d+)\s+(things|conditions|items)\s+come together\s*[:,]?`)
	// "on top of both of those" introduces another conjunct.
	reOnTopOf = regexp.MustCompile(`(?i)\bon top of (both|all|either) of (those|these)\b`)
)

// parseCondition reads a condition from the text of a rule.
//
// The text is split on its top-level connectors and each part is read as a
// leaf or as a nested group.
func parseCondition(text string) rules.Condition {
	text = normalizeCondition(text)

	// "on top of both of those" is a redundant wrapper around the conjunct
	// that follows it, so it is removed.
	text = reOnTopOf.ReplaceAllString(text, " ")
	// "it is not the case that ..." wraps the whole group.
	if loc := reNotCase.FindStringIndex(text); loc != nil {
		inner := parseCondition(text[loc[1]:])
		return rules.Condition{Kind: rules.KindNot, Not: &inner}
	}

	// "when three things come together: A, B and C" is an all.
	//
	// The phrase may sit after the leading "If ... when", so the anchor is
	// not at the start of the text. It is read before the top-level "and"
	// split, because the list it introduces is the whole group.
	if loc := reComeTogether.FindStringIndex(text); loc != nil {
		rest := text[loc[1]:]
		rest = strings.TrimPrefix(strings.TrimSpace(rest), ":")
		return rules.Condition{Kind: rules.KindAll, All: parseList(rest)}
	}

	// "all of these: ..." and "any one of these: ..." introduce a list.
	if loc := reAllOf.FindStringIndex(text); loc != nil {
		return rules.Condition{Kind: rules.KindAll, All: parseList(text[loc[1]:])}
	}
	if loc := reAnyOf.FindStringIndex(text); loc != nil && !precededByWord(text, loc[0], "contains") {
		return rules.Condition{Kind: rules.KindAny, Any: parseList(text[loc[1]:])}
	}

	// A spoken list: "three things: A, B and C".
	if reListIntro.MatchString(text) {
		rest := text[reListIntro.FindStringIndex(text)[1]:]
		// The colon is optional.
		rest = strings.TrimPrefix(strings.TrimSpace(rest), ":")
		return rules.Condition{Kind: rules.KindAll, All: parseList(rest)}
	}

	// A top-level ", and" or " and " is an all.
	//
	// This split comes before the group connectors, because a group
	// connector may sit inside one conjunct of the list.
	if parts := splitOnTopAnd(text); len(parts) > 1 {
		return rules.Condition{Kind: rules.KindAll, All: parseAll(parts)}
	}

	// "either ... or ..." is an any.
	if loc := findTopLevel(text, reEitherOr); loc != nil && !precededByWord(text, loc[0], "is") && !precededByWord(text, loc[0], "contains") {
		if parts := splitOnConnector(text, reEitherOr); len(parts) == 2 {
			return rules.Condition{Kind: rules.KindAny, Any: parseAll(parts)}
		}
	}

	// "both ... and ..." is an all.
	if parts := splitOnConnector(text, reBothAnd); len(parts) == 2 {
		return rules.Condition{Kind: rules.KindAll, All: parseAll(parts)}
	}

	// A top-level ", " list of conjuncts.
	//
	// Rule Language §1.7: a spoken list is a group of conditions.
	// Skip splitting when the comma is part of a leaf list operator ("is one of A, B" or "contains any of these, ignoring case: ...").
	if !isLeafListPhrase(text) {
		if parts := splitTopLevel(text, ", "); len(parts) > 1 {
			return rules.Condition{Kind: rules.KindAll, All: parseAll(parts)}
		}
	}

	return parseLeaf(text)
}

func precededByWord(text string, idx int, word string) bool {
	prefix := strings.TrimSpace(strings.ToLower(text[:idx]))
	return strings.HasSuffix(prefix, word)
}

func isLeafListPhrase(text string) bool {
	return reContainsAny.MatchString(text) || reIsOneOf.MatchString(text) || reIsNoneOf.MatchString(text)
}

// parseAll reads each part of a group.
func parseAll(parts []string) []rules.Condition {
	children := make([]rules.Condition, 0, len(parts))
	for _, part := range parts {
		children = append(children, parseCondition(part))
	}
	return children
}

// The tidying patterns of the condition text.
var (
	reLeadingIf  = regexp.MustCompile(`(?i)^\s*if\s+`)
	reEmptyComma = regexp.MustCompile(`\s*,\s*(?:,\s*)+`)
	reSpaceComma = regexp.MustCompile(`\s+,`)
)

// normalizeCondition tidies the condition text before it is split.
//
// It drops the leading "If" and the punctuation that the removal of the
// outcome words left behind.
func normalizeCondition(text string) string {
	text = strings.TrimSpace(text)

	// The leading "If" of a rule.
	text = reLeadingIf.ReplaceAllString(text, " ")

	// The empty commas the removal of the outcome words left behind.
	text = reEmptyComma.ReplaceAllString(text, ",")

	// The space before a comma.
	text = reSpaceComma.ReplaceAllString(text, ",")

	return strings.TrimSpace(strings.Trim(text, " ,."))
}

// splitOnConnector splits a text on a connector at the top level.
//
// The connector may appear only once, and only outside quotes and brackets.
func splitOnConnector(text string, re *regexp.Regexp) []string {
	loc := findTopLevel(text, re)
	if loc == nil {
		return []string{text}
	}
	before := text[:loc[0]]
	after := text[loc[1]:]

	// "either X or Y": the "or" is the second half of the connector.
	//
	// It is the last top-level "or" that separates the two halves. An
	// earlier "or" may belong to a boundary phrase such as "50000 Taka or
	// more", so the boundary phrases are skipped.
	if orLoc := findSeparatorOr(after); orLoc != nil {
		left := strings.TrimSpace(after[:orLoc[0]])
		if b := strings.TrimSpace(before); b != "" {
			left = b + " " + left
		}
		return []string{left, after[orLoc[1]:]}
	}
	return []string{before, after}
}

// reOr matches the "or" of an "either ... or ..." connector.
var reOr = regexp.MustCompile(`(?i)\bor\b`)

// findSeparatorOr finds the "or" that separates the two halves of an
// "either ... or ..." connector.
//
// A "or" that belongs to a boundary phrase ("50000 Taka or more", "60
// minutes ago or less") is not a separator.
func findSeparatorOr(text string) []int {
	depth := 0
	inQuote := false

	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"':
			inQuote = !inQuote
			continue
		case '(', '[':
			if !inQuote {
				depth++
			}
			continue
		case ')', ']':
			if !inQuote {
				depth--
			}
			continue
		}
		if inQuote || depth > 0 {
			continue
		}
		loc := reOr.FindStringIndex(text[i:])
		if loc == nil {
			return nil
		}
		start := i + loc[0]
		end := i + loc[1]
		if isBoundaryOr(text, start, end) {
			// Keep looking: the separator comes later.
			i = end
			continue
		}
		return []int{start, end}
	}
	return nil
}

// reBoundaryOr matches a boundary phrase that ends in "or".
//
// Rule Language §1.7: "X or more", "X or less".
var reBoundaryOr = regexp.MustCompile(`(?i)\bor\s+(more|less)$`)

// isBoundaryOr reports whether the "or" at a position is part of a boundary
// phrase.
func isBoundaryOr(text string, start, end int) bool {
	// Look at the word after the "or".
	rest := text[end:]
	word := reWord.FindString(rest)
	return reBoundaryOr.MatchString(text[start:end] + word)
}

// reWord matches the next word of a text.
var reWord = regexp.MustCompile(`^\s*(\w+)`)

// findTopLevel finds the first match of a pattern outside quotes and brackets.
func findTopLevel(text string, re *regexp.Regexp) []int {
	depth := 0
	inQuote := false

	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"':
			inQuote = !inQuote
			continue
		case '(', '[':
			if !inQuote {
				depth++
			}
			continue
		case ')', ']':
			if !inQuote {
				depth--
			}
			continue
		}
		if inQuote || depth > 0 {
			continue
		}
		if loc := re.FindStringIndex(text[i:]); loc != nil {
			return []int{i + loc[0], i + loc[1]}
		}
	}
	return nil
}

// splitOnTopAnd splits a text on its top-level ", and" or " and ".
//
// The parts are the conjuncts of an all.
func splitOnTopAnd(text string) []string {
	parts := splitTopLevel(text, ", and")
	if len(parts) > 1 {
		return parts
	}
	return splitTopLevel(text, " and ")
}

// splitTopLevel splits a text on a separator, outside quotes and brackets.
func splitTopLevel(text, sep string) []string {
	var parts []string
	depth := 0
	inQuote := false
	start := 0

	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"':
			inQuote = !inQuote
		case '(', '[':
			if !inQuote {
				depth++
			}
		case ')', ']':
			if !inQuote {
				depth--
			}
		}
		if inQuote || depth > 0 {
			continue
		}
		if strings.HasPrefix(text[i:], sep) {
			parts = append(parts, text[start:i])
			i += len(sep) - 1
			start = i + 1
		}
	}
	parts = append(parts, text[start:])
	return parts
}

// parseList reads a spoken list: "three things: A, B and C".
//
// Rule Language §1.7: a spoken list is a group of conditions.
func parseList(text string) []rules.Condition {
	text = strings.TrimSpace(text)

	parts := splitListItems(text)
	children := make([]rules.Condition, 0, len(parts))
	for _, part := range parts {
		children = append(children, parseCondition(part))
	}
	return children
}

// splitListItems splits a spoken list into its items.
//
// The items are separated by commas. A final "and" or "or" joins the last
// item to the previous one only when it is not the start of a group, so
// "A, B and either C or D" keeps the group together.
func splitListItems(text string) []string {
	parts := splitTopLevel(text, ",")
	out := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// The last item may be joined to the previous one with "and":
		// "A, B and C".
		//
		// A group is not split: "A, B and either C or D" is three items.
		//
		// An "or" is never a separator here, because it belongs to a
		// boundary phrase such as "60 minutes ago or less" or to the
		// "either ... or ..." of a group.
		if idx := strings.Index(part, " and "); idx >= 0 && !startsGroup(part[idx+5:]) {
			out = append(out, strings.TrimSpace(part[:idx]))
			out = append(out, strings.TrimSpace(part[idx+5:]))
			continue
		}
		part = strings.TrimPrefix(part, "and ")
		part = strings.TrimPrefix(part, "or ")
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

// startsGroup reports whether a part of a list opens a group.
//
// Rule Language §1.7: "either ... or ...", "both ... and ...", "all of
// these", "any one of these".
func startsGroup(part string) bool {
	part = strings.TrimSpace(part)
	if reEitherOr.MatchString(part) {
		return true
	}
	if reBothAnd.MatchString(part) {
		return true
	}
	if reAllOf.MatchString(part) || reAnyOf.MatchString(part) {
		return true
	}
	return false
}

// parseInt reads the first integer of a text.
func parseInt(text string) (int64, bool) {
	m := reNumber.FindString(text)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(m, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
