// Package session holds the per-night state of the service: the session
// registry, the sequencer and the session itself.
//
// Agent.md §1: a session is one simulated night; nights are fully isolated.
package session

import (
	"sync"

	"github.com/ruet/nightwatch/internal/apierr"
	"github.com/ruet/nightwatch/internal/model"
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

// Session is one simulated night.
//
// Agent.md §1: the Session struct lives here, with the sequencer state.
type Session struct {
	ID string

	mu sync.Mutex
}

// Decide handles one event of this session.
//
// Phase 1 owns only the part that does not need the sequencer: a session that
// exists must have been started by a SESSION_START, and every other event of
// an unknown session is UNKNOWN_SESSION.
//
// Phase 2 replaces this with the full sequencer.
func (s *Session) Decide(e *model.Event) (*model.Response, *apierr.Error) {
	return nil, apierr.New(apierr.CodeUnknownSession)
}
