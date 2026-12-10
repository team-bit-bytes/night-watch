package session

import (
	"github.com/ruet/nightwatch/internal/apierr"
	"github.com/ruet/nightwatch/internal/model"
)

// Decider routes an event to the session of its night.
//
// Problem Statement §6: every night has its own new session_id, and nights
// are fully isolated. Different sessions run fully in parallel and never share
// state.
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
func (d *Decider) Decide(e *model.Event) (*model.Response, *apierr.Error) {
	s := d.registry.Get(e.SessionID)
	if s == nil {
		return nil, apierr.New(apierr.CodeUnknownSession)
	}
	return s.Decide(e)
}
