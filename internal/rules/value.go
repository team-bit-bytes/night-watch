package rules

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Value is the right-hand side of a comparison, or the value of a fact.
//
// Rule Language §1.4: types are strict. JSON has strings, numbers and
// booleans, and booleans are not numbers. A number in a ruleset and a numeric
// fact is a whole number that may exceed 32 bits.
type Value struct {
	// Kind says which of the fields below carries the value.
	Kind ValueKind
	// Int is the value of an integer.
	Int int64
	// Str is the value of a string.
	Str string
	// Bool is the value of a boolean.
	Bool bool
	// Arr is the value of an array.
	Arr []Value
	// HasInt says whether an integer was present.
	HasInt bool
}

// ValueKind is the type of a Value.
type ValueKind int

const (
	// KindMissing is a missing or null value.
	KindMissing ValueKind = iota
	// KindInt is an integer.
	KindInt
	// KindString is a string.
	KindString
	// KindBool is a boolean.
	KindBool
	// KindArray is an array.
	KindArray
)

// Missing is the value of a fact that is missing or null.
var Missing = Value{Kind: KindMissing}

// IntValue builds an integer value.
func IntValue(i int64) Value { return Value{Kind: KindInt, Int: i, HasInt: true} }

// StringValue builds a string value.
func StringValue(s string) Value { return Value{Kind: KindString, Str: s} }

// BoolValue builds a boolean value.
func BoolValue(b bool) Value { return Value{Kind: KindBool, Bool: b} }

// ArrayValue builds an array value.
func ArrayValue(vs []Value) Value { return Value{Kind: KindArray, Arr: vs} }

// IsMissing reports whether the value is missing or null.
func (v Value) IsMissing() bool { return v.Kind == KindMissing }

// Equal compares two values with strict typing.
//
// Rule Language §1.4: eq needs the same JSON type. An element of a different
// type never equals the fact.
func (v Value) Equal(o Value) bool {
	if v.Kind != o.Kind {
		return false
	}
	switch v.Kind {
	case KindMissing:
		return true
	case KindInt:
		return v.Int == o.Int
	case KindString:
		return v.Str == o.Str
	case KindBool:
		return v.Bool == o.Bool
	case KindArray:
		if len(v.Arr) != len(o.Arr) {
			return false
		}
		for i := range v.Arr {
			if !v.Arr[i].Equal(o.Arr[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// Compare orders two numeric values.
//
// The caller has already checked that both are integers.
func (v Value) Compare(o Value) int {
	switch {
	case v.Int < o.Int:
		return -1
	case v.Int > o.Int:
		return 1
	default:
		return 0
	}
}

// ContainsAny reports whether the fact contains one of the elements.
//
// Rule Language §1.4: after Unicode NFC normalization and lower-casing of
// both sides, the fact contains at least one element as a substring. An empty
// array is false. A fact that is not a string is false. An empty-string
// element matches any present string.
func (v Value) ContainsAny(elements []Value) bool {
	if v.Kind != KindString || len(elements) == 0 {
		return false
	}
	haystack := normalizeLower(v.Str)
	for _, el := range elements {
		if el.Kind != KindString {
			continue
		}
		if strings.Contains(haystack, normalizeLower(el.Str)) {
			return true
		}
	}
	return false
}

// normalizeLower applies NFC normalization and lower-casing.
//
// Rule Language §1.4: contains_any normalizes both sides with NFC and
// lower-cases them.
func normalizeLower(s string) string {
	return strings.ToLower(norm.NFC.String(s))
}
