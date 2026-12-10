package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// stubDecider answers with a fixed response, or a fixed error.
type stubDecider struct {
	resp *model.Response
	err  *apierr.Error
	// panicIn makes the decider panic, to test the recover path.
	panicIn bool
	got     *model.Event
}

func (s *stubDecider) Decide(ctx context.Context, e *model.Event, raw map[string]any) (*model.Response, *apierr.Error) {
	s.got = e
	if s.panicIn {
		panic("boom")
	}
	if s.err != nil {
		return nil, s.err
	}
	return s.resp, nil
}

// newTestServer builds a server over a stub decider.
func newTestServer(d Decider) *httptest.Server {
	return httptest.NewServer(NewHandler(d, nil).Router())
}

// TestHealth checks Problem Statement §5: GET /health returns
// {"status":"ok"} with HTTP 200.
func TestHealth(t *testing.T) {
	srv := newTestServer(&stubDecider{})
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("health request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("health body not json: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf(`want {"status":"ok"}, got %v`, body)
	}
}

// post sends a body to /decide and returns the status and the parsed body.
func post(t *testing.T, srv *httptest.Server, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/decide", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("decide request failed: %v", err)
	}
	defer resp.Body.Close()

	var parsed map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		t.Fatalf("decide body not json: %v", err)
	}
	return resp.StatusCode, parsed
}

// TestDecideMalformedJSON checks that a broken body is a 400 MALFORMED_JSON.
func TestDecideMalformedJSON(t *testing.T) {
	srv := newTestServer(&stubDecider{})
	defer srv.Close()

	status, body := post(t, srv, `{not json`)
	if status != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", status)
	}
	if body["error"] != apierr.CodeMalformedJSON {
		t.Fatalf("want MALFORMED_JSON, got %v", body["error"])
	}
}

// TestDecideUnknownType checks a 400 UNKNOWN_TYPE.
func TestDecideUnknownType(t *testing.T) {
	srv := newTestServer(&stubDecider{})
	defer srv.Close()

	status, body := post(t, srv, `{"session_id":"S-1","seq":1,"type":"NOPE","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", status)
	}
	if body["error"] != apierr.CodeUnknownType {
		t.Fatalf("want UNKNOWN_TYPE, got %v", body["error"])
	}
}

// TestDecideValidEvent checks that a valid event reaches the decider and that
// its response is returned with 200.
func TestDecideValidEvent(t *testing.T) {
	stub := &stubDecider{resp: &model.Response{
		Decision:     model.DecisionACK,
		ReasonCodes:  []string{model.ReasonNone},
		MatchedRules: []string{},
		Actions:      []model.Action{},
	}}
	srv := newTestServer(stub)
	defer srv.Close()

	status, body := post(t, srv, `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`)
	if status != http.StatusOK {
		t.Fatalf("want 200, got %d", status)
	}
	if body["decision"] != model.DecisionACK {
		t.Fatalf("want ACK, got %v", body["decision"])
	}
	if stub.got == nil || stub.got.SessionID != "S-1" {
		t.Fatal("event did not reach the decider")
	}
}

// TestDecideErrorStatus checks that the decider's error status is used.
func TestDecideErrorStatus(t *testing.T) {
	cases := []struct {
		code string
		want int
	}{
		{apierr.CodeUnknownSession, http.StatusBadRequest},
		{apierr.CodeUnknownAccount, http.StatusBadRequest},
		{apierr.CodePayloadMismatch, http.StatusConflict},
		{apierr.CodeStaleSeq, http.StatusConflict},
		{apierr.CodeCompilationFailed, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			srv := newTestServer(&stubDecider{err: apierr.New(tc.code)})
			defer srv.Close()

			status, body := post(t, srv, `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`)
			if status != tc.want {
				t.Fatalf("want %d, got %d", tc.want, status)
			}
			if body["error"] != tc.code {
				t.Fatalf("want %s, got %v", tc.code, body["error"])
			}
		})
	}
}

// TestDecideRecoversPanic checks that a panic still returns JSON.
//
// Agent.md §2: recover panics per request and still return JSON; never
// return 5xx on bad input.
func TestDecideRecoversPanic(t *testing.T) {
	srv := newTestServer(&stubDecider{panicIn: true})
	defer srv.Close()

	status, body := post(t, srv, `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`)
	if status < 400 || status >= 500 {
		t.Fatalf("want a 4xx status, got %d", status)
	}
	if body["error"] == nil {
		t.Fatal("panic did not produce an error body")
	}
}

// TestDecideRejectsUnknownRoute checks that only the two routes exist.
func TestDecideRejectsUnknownRoute(t *testing.T) {
	srv := newTestServer(&stubDecider{})
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/nope")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

// TestDecideRejectsWrongMethod checks that /decide is POST only.
func TestDecideRejectsWrongMethod(t *testing.T) {
	srv := newTestServer(&stubDecider{})
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/decide")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", resp.StatusCode)
	}
}
