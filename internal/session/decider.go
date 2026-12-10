package session

import (
	"context"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Decider routes an event to the session of its night.
//
// Problem Statement §6: every night has its own new session_id, and nights
// are fully isolated. Different sessions run fully in parallel and never
// share state.
type Decider struct {
	registry *Registry
}

// NewDecider builds a Decider over a registry.
func NewDecider(registry *Registry) *Decider {
	return &Decider{registry: registry}
}

// Decide handles one event.
//
// Problem Statement §8.4: UNKNOWN_SESSION when the session_id has had no
// SESSION_START.
func (d *Decider) Decide(ctx context.Context, e *model.Event, raw map[string]any) (*model.Response, *apierr.Error) {
	hash := payloadHash(raw)

	s := d.registry.Get(e.SessionID)
	if s == nil {
		// The SESSION_START creates the night.
		//
		// Problem Statement §6: seq 1 is always SESSION_START and the
		// grader sends it alone, waiting for the ACK.
		if e.Type != model.TypeSessionStart {
			return nil, apierr.New(apierr.CodeUnknownSession)
		}
		s = &Session{ID: e.SessionID}
		d.registry.create(e.SessionID, s)
	}
	return s.Decide(ctx, e, hash)
}
