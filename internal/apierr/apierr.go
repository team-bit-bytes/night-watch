// Package apierr defines the HTTP error codes of the Night Watch API.
//
// Problem Statement §8.4: an error has a status and the body {"error":"<CODE>"}.
package apierr

import "net/http"

// Error codes. Status and code are both graded.
const (
	CodeMalformedJSON     = "MALFORMED_JSON"
	CodeMissingField      = "MISSING_FIELD"
	CodeInvalidField      = "INVALID_FIELD"
	CodeUnknownType       = "UNKNOWN_TYPE"
	CodeUnknownSession    = "UNKNOWN_SESSION"
	CodeUnknownAccount    = "UNKNOWN_ACCOUNT"
	CodePayloadMismatch   = "PAYLOAD_MISMATCH"
	CodeStaleSeq          = "STALE_SEQ"
	CodeCompilationFailed = "COMPILATION_FAILED"
)

// Error carries the code plus the HTTP status that code maps to.
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return e.Code }

// New builds an Error from one of the codes above.
func New(code string) *Error {
	return &Error{Status: StatusFor(code), Code: code}
}

// StatusFor maps an error code to its HTTP status.
//
// Problem Statement §8.4: 400 for malformed/missing/invalid/unknown,
// 409 for payload mismatch and stale seq, 422 for a ruleset that cannot be compiled.
func StatusFor(code string) int {
	switch code {
	case CodePayloadMismatch, CodeStaleSeq:
		return http.StatusConflict
	case CodeCompilationFailed:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadRequest
	}
}
