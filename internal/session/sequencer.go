package session

import (
	"context"
	"sync"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// pending is an event that arrived and is waiting for its turn.
//
// Agent.md §4: a buffered event waits on its result channel.
type pending struct {
	event *model.Event
	hash  string
	// done is closed when the event has been answered.
	done chan struct{}
	// resp and err hold the answer once done is closed.
	resp *model.Response
	err  *apierr.Error
}

// stored is the answer of a sequence number that was already processed.
//
// Problem Statement §6: answer a duplicate with exactly the response you
// gave that seq the first time, even if the rules have changed since.
type stored struct {
	hash string
	resp *model.Response
	err  *apierr.Error
	// event is the event that produced the answer.
	event *model.Event
}

// sequencer holds the ordering state of one session.
//
// Agent.md §4: state is nextSeq, buffer map[seq]*pending, stored
// map[seq]{payloadHash, response/status}, gaveUp set.
type sequencer struct {
	mu sync.Mutex

	// night is the state this sequencer orders the events of.
	night *night

	// nextSeq is the sequence number the session expects next.
	nextSeq int64
	// buffer holds events that arrived before their turn.
	buffer map[int64]*pending
	// inFlight holds events that have claimed their turn and are being
	// processed or waiting in the ready queue.
	inFlight map[int64]*pending
	// ready holds claimed events waiting for the active drain loop.
	ready []*pending
	// stored holds the answers of processed sequence numbers.
	stored map[int64]stored
	// gaveUp holds sequence numbers the night moved past without them.
	gaveUp map[int64]bool

	// gapTimeout is how long to wait for a missing event.
	gapTimeout time.Duration
	// timer is the running gap timer, if any.
	timer *time.Timer
	// processing guards against re-entrant draining.
	processing bool
}

// newSequencer builds a sequencer for a night.
func newSequencer(n *night, gapTimeout time.Duration) *sequencer {
	return &sequencer{
		night:      n,
		nextSeq:    1,
		buffer:     make(map[int64]*pending),
		inFlight:   make(map[int64]*pending),
		stored:     make(map[int64]stored),
		gaveUp:     make(map[int64]bool),
		gapTimeout: gapTimeout,
	}
}

// enqueue places a validated event in the night and waits for its answer.
//
// The event's answer may come from three places:
//   - it is the next sequence number, so it is processed now;
//   - it is already known, so its stored answer is returned;
//   - it arrives early, so it is buffered and waited for.
//
// Agent.md §4: one goroutine-safe processor per session (mutex or actor
// channel). All state mutation happens inside it, strictly in seq order.
func (s *sequencer) enqueue(ctx context.Context, e *model.Event, hash string) (*model.Response, *apierr.Error) {
	s.mu.Lock()

	// 1. A sequence number the night has already moved past or claimed.
	if e.Seq < s.nextSeq {
		if st, ok := s.stored[e.Seq]; ok {
			s.mu.Unlock()
			if st.hash != hash {
				// A known seq arrives with a different payload.
				return nil, apierr.New(apierr.CodePayloadMismatch)
			}
			return st.resp, st.err
		}
		if p, ok := s.inFlight[e.Seq]; ok {
			s.mu.Unlock()
			if p.hash != hash {
				return nil, apierr.New(apierr.CodePayloadMismatch)
			}
			return waitFor(ctx, p)
		}
		if s.gaveUp[e.Seq] {
			s.mu.Unlock()
			return nil, apierr.New(apierr.CodeStaleSeq)
		}
		// The seq was never processed and was not given up: it is a
		// payload mismatch against a seq the night knows nothing about.
		s.mu.Unlock()
		return nil, apierr.New(apierr.CodePayloadMismatch)
	}

	// 2. The sequence number is already buffered.
	if p, ok := s.buffer[e.Seq]; ok {
		s.mu.Unlock()
		if p.hash != hash {
			return nil, apierr.New(apierr.CodePayloadMismatch)
		}
		// The same payload: wait on the same result channel.
		return waitFor(ctx, p)
	}

	// 3. The sequence number is the one the session expects next.
	if e.Seq == s.nextSeq {
		p := &pending{event: e, hash: hash, done: make(chan struct{})}
		s.inFlight[e.Seq] = p
		s.nextSeq++
		s.stopGapTimerLocked()
		s.drainReadyLocked()

		if s.processing {
			s.ready = append(s.ready, p)
			s.mu.Unlock()
			return waitFor(ctx, p)
		}
		s.processing = true
		s.mu.Unlock()

		s.drain(p)
		return waitFor(ctx, p)
	}

	// 4. The sequence number is in the future: buffer it and wait.
	p := &pending{event: e, hash: hash, done: make(chan struct{})}
	s.buffer[e.Seq] = p
	s.startGapTimerLocked()
	s.mu.Unlock()

	return waitFor(ctx, p)
}

// waitFor blocks until a pending event is answered.
//
// Agent.md §4: never block a request longer than ~gap_timeout + processing;
// never wait forever. The request context also ends the wait, so a client
// that gives up does not hold the processor.
func waitFor(ctx context.Context, p *pending) (*model.Response, *apierr.Error) {
	select {
	case <-p.done:
		return p.resp, p.err
	case <-ctx.Done():
		return nil, apierr.New(apierr.CodeStaleSeq)
	}
}

// drain runs p and then drains any ready or buffered consecutive events.
// Caller must have set s.processing = true before calling.
func (s *sequencer) drain(p *pending) {
	cur := p
	for {
		s.answer(cur)

		s.mu.Lock()
		s.drainReadyLocked()
		if len(s.ready) > 0 {
			cur = s.ready[0]
			s.ready = s.ready[1:]
			s.mu.Unlock()
			continue
		}
		s.processing = false
		if len(s.buffer) > 0 {
			s.startGapTimerLocked()
		}
		s.mu.Unlock()
		return
	}
}

// drainReadyLocked moves any consecutive buffered events starting at s.nextSeq
// into s.inFlight and s.ready. Caller holds s.mu.
func (s *sequencer) drainReadyLocked() {
	for {
		next, ok := s.buffer[s.nextSeq]
		if !ok {
			return
		}
		delete(s.buffer, s.nextSeq)
		s.inFlight[s.nextSeq] = next
		s.nextSeq++
		s.ready = append(s.ready, next)
	}
}

// answer runs one event through the night and stores its answer under its
// sequence number.
func (s *sequencer) answer(p *pending) {
	resp, err := s.night.process(p.event)

	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.inFlight, p.event.Seq)
	p.resp = resp
	p.err = err
	if err == nil && resp != nil {
		s.stored[p.event.Seq] = stored{hash: p.hash, resp: resp, event: p.event}
	} else if err != nil {
		// A 422 takes its seq's turn: a duplicate gets the same 422.
		s.stored[p.event.Seq] = stored{hash: p.hash, err: err, event: p.event}
	}
	close(p.done)
}

// storedResponse returns the stored answer of a sequence number.
//
// Problem Statement §10.4: a verdict has a money effect only if the stored
// decision for that event was HOLD.
func (s *sequencer) storedResponse(seq int64) (stored, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.stored[seq]
	return st, ok
}

// storedEvent returns the event that was processed under a sequence number.
func (s *sequencer) storedEvent(seq int64) (*model.Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.stored[seq]
	if !ok || st.event == nil {
		return nil, false
	}
	return st.event, true
}

// startGapTimerLocked starts the gap timer if it is not already running.
//
// Agent.md §4: on expiry, mark the missing head slot(s) given up, advance
// nextSeq, and process the buffered events in order.
//
// ASSUMPTION A2: consecutive lost events restart the gap timer for each
// additional missing slot, bounded so that the total stays under the 8 second
// client timeout.
func (s *sequencer) startGapTimerLocked() {
	if s.timer != nil {
		return
	}
	s.timer = time.AfterFunc(s.gapTimeout, s.onGapTimeout)
}

func (s *sequencer) stopGapTimerLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

// onGapTimeout gives up the missing head slot and drains the buffer.
//
// Agent.md §4: on expiry, mark missing head slot(s) given up, advance
// nextSeq, process buffered events in order.
func (s *sequencer) onGapTimeout() {
	s.mu.Lock()
	s.stopGapTimerLocked()

	if len(s.buffer) == 0 {
		s.mu.Unlock()
		return
	}

	// The head slot is missing: the night moves past it.
	s.gaveUp[s.nextSeq] = true
	s.nextSeq++

	// Move any consecutive buffered events into ready.
	s.drainReadyLocked()

	if len(s.ready) > 0 && !s.processing {
		first := s.ready[0]
		s.ready = s.ready[1:]
		s.processing = true
		s.mu.Unlock()
		s.drain(first)
		return
	}

	// If buffered events remain behind another gap, restart the timer.
	if len(s.buffer) > 0 && !s.processing {
		s.startGapTimerLocked()
	}
	s.mu.Unlock()
}
