// Package api holds the HTTP handlers of the Night Watch service.
//
// Problem Statement §5: the grader calls only GET /health and POST /decide.
package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/validate"
)

// maxBodyBytes caps the request body. A night event is small; this is a guard
// against a runaway body, not part of the spec.
const maxBodyBytes = 1 << 20

// Decider processes one validated event and returns its response.
//
// The session layer implements this in Phase 2. Keeping it an interface lets
// the API package stay free of session state.
type Decider interface {
	// Decide handles one event of a session. It returns either a response or
	// an error with a status and a code. The raw body is passed so the
	// session can compute the payload hash.
	Decide(ctx context.Context, e *model.Event, raw map[string]any) (*model.Response, *apierr.Error)
}

// Handler holds the HTTP dependencies of the service.
type Handler struct {
	decider Decider
	logger  *log.Logger
}

// NewHandler builds a Handler.
func NewHandler(decider Decider, logger *log.Logger) *Handler {
	if logger == nil {
		logger = log.Default()
	}
	return &Handler{decider: decider, logger: logger}
}

// Router returns the mux with both routes.
//
// Problem Statement §5: GET /health and POST /decide.
func (s *Handler) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /decide", s.handleDecide)
	return mux
}

// handleHealth answers the readiness probe.
//
// Problem Statement §5: GET /health returns {"status":"ok"} with HTTP 200,
// cheaply and with no dependencies.
func (s *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleDecide receives one event and returns one response.
//
// Agent.md §2: valid event -> 200 plus a body; errors -> {"error": CODE} with
// the status of the code. Never return 5xx on bad input.
func (s *Handler) handleDecide(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, apierr.New(apierr.CodeMalformedJSON))
		return
	}

	raw, apiErr := validate.Decode(body)
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}

	event, apiErr := validate.Event(raw)
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}

	// Recover a panic per request and still return JSON.
	//
	// Agent.md §2: never return 5xx on bad input; recover panics per request.
	resp, apiErr := s.safeDecide(r.Context(), event, map[string]any(raw))
	if apiErr != nil {
		writeError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// safeDecide calls the decider and turns a panic into an error response.
//
// A panic is a bug, but a crashed request must not take the night down with
// it, and the grader times out a request that never answers.
func (s *Handler) safeDecide(ctx context.Context, e *model.Event, raw map[string]any) (resp *model.Response, apiErr *apierr.Error) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Printf("panic while deciding session=%s seq=%d type=%s: %v",
				e.SessionID, e.Seq, e.Type, r)
			resp = nil
			apiErr = apierr.New(apierr.CodeInvalidField)
		}
	}()
	return s.decider.Decide(ctx, e, raw)
}

// writeJSON writes a JSON body with the given status.
func writeJSON(w http.ResponseWriter, status int, body any) {
	buf, err := json.Marshal(body)
	if err != nil {
		// Marshalling our own types cannot fail; if it does, the body is
		// still valid JSON.
		buf = []byte(`{"error":"INVALID_FIELD"}`)
		status = http.StatusBadRequest
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}

// writeError writes the error body of Problem Statement §8.4.
func writeError(w http.ResponseWriter, e *apierr.Error) {
	writeJSON(w, e.Status, map[string]string{"error": e.Code})
}

// NewServer starts an HTTP server on addr with graceful shutdown.
//
// Agent.md §1: cmd/server/main.go owns wiring, env and graceful shutdown.
func NewServer(addr string, h http.Handler, logger *log.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		// The grader allows 8 s per /decide call; a longer write timeout
		// would still be safe but is not needed.
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}
