// Package session holds the per-night state of the service: the session
// registry, the sequencer and the session itself.
//
// Agent.md §1: a session is one simulated night; nights are fully isolated.
package session

import (
	"context"
	"sync"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/bank"
	"github.com/team-bit-bytes/night-watch/internal/history"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Registry maps session_id to a session.
//
// Agent.md §1: no global mutable state except the session registry.
type Registry struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewRegistry builds an empty registry.
func NewRegistry() *Registry {
	return &Registry{sessions: make(map[string]*Session)}
}

// Get returns the session of a night, or nil when the night is unknown.
//
// Problem Statement §8.4: UNKNOWN_SESSION when the session_id has had no
// SESSION_START.
func (r *Registry) Get(sessionID string) *Session {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.sessions[sessionID]
}

// create adds a session for a night.
func (r *Registry) create(sessionID string, s *Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[sessionID] = s
}

// Session is one simulated night.
//
// Agent.md §1: the Session struct holds the sequencer state, the ledger, the
// history and the live ruleset.
//
// Problem Statement §6: every night has its own new session_id, and nothing
// carries over from one night to another.
type Session struct {
	ID string

	// mu guards the night. Every state mutation happens inside it, so all
	// of it is strictly in sequence order.
	//
	// Agent.md §4: one goroutine-safe processor per session (mutex or
	// actor channel). All state mutation happens inside it, strictly in
	// seq order. This also gives correctness for "rush hour" (up to ~30
	// concurrent requests on one account): never check-then-debit outside
	// the lock.
	mu sync.Mutex

	// night is the state of the night. It is nil until the SESSION_START
	// has been processed.
	night *night
}

// Decide handles one event of this session.
//
// Problem Statement §6: the grader sends SESSION_START alone and waits for
// the ACK before sending anything else in that night.
func (s *Session) Decide(ctx context.Context, e *model.Event, hash string) (*model.Response, *apierr.Error) {
	s.mu.Lock()

	// The SESSION_START creates the night.
	if e.Type == model.TypeSessionStart {
		if s.night != nil {
			// The night already exists: a duplicate of the start.
			s.mu.Unlock()
			return s.seqResponse(e.Seq, hash)
		}
		n, apiErr := newNight(e)
		if apiErr != nil {
			s.mu.Unlock()
			return nil, apiErr
		}
		s.night = n
		s.mu.Unlock()
		return n.seq.enqueue(ctx, e, hash)
	}

	if s.night == nil {
		// Problem Statement §8.4: UNKNOWN_SESSION when the session_id has
		// had no SESSION_START.
		s.mu.Unlock()
		return nil, apierr.New(apierr.CodeUnknownSession)
	}

	s.mu.Unlock()
	return s.night.seq.enqueue(ctx, e, hash)
}

// seqResponse returns the stored answer of a sequence number.
//
// It is used for a duplicate of the SESSION_START.
func (s *Session) seqResponse(seq int64, hash string) (*model.Response, *apierr.Error) {
	s.mu.Lock()
	n := s.night
	s.mu.Unlock()
	if n == nil {
		return nil, apierr.New(apierr.CodeStaleSeq)
	}
	st, ok := n.seq.storedResponse(seq)
	if !ok {
		return nil, apierr.New(apierr.CodeStaleSeq)
	}
	if st.hash != hash {
		return nil, apierr.New(apierr.CodePayloadMismatch)
	}
	return st.resp, st.err
}

// newNight builds the state of a night from its SESSION_START.
func newNight(e *model.Event) (*night, *apierr.Error) {
	if e.Config == nil {
		return nil, apierr.New(apierr.CodeMissingField)
	}
	cfg := e.Config

	gapTimeout := time.Duration(cfg.GapTimeoutMS) * time.Millisecond
	if gapTimeout <= 0 {
		gapTimeout = 1500 * time.Millisecond
	}

	ledger := bank.New(cfg.Accounts, cfg.HoldCapacityPerHour, model.Location)

	n := &night{
		ledger:          ledger,
		history:         history.New(),
		gapTimeout:      gapTimeout,
		beneficiaryAdds: make(map[string]map[string]time.Time),
	}
	n.seq = newSequencer(n, gapTimeout)

	// The ruleset of the night.
	//
	// Rule Language §1.8: after a failed SESSION_START the night exists
	// with its config and accounts but no rules.
	if cfg.Rules != nil {
		compiled, err := CompileRuleset(cfg.Rules)
		if err != nil {
			// The night exists with no rules: every event that reaches
			// the rule engine gets the ruleset's default.
			n.rules = &rulesetHolder{
				defaultOutcome: outcome{decision: model.DecisionApprove, reason: model.ReasonNone},
			}
		} else {
			n.rules = compiled
		}
	} else {
		n.rules = &rulesetHolder{
			defaultOutcome: outcome{decision: model.DecisionApprove, reason: model.ReasonNone},
		}
	}

	return n, nil
}
