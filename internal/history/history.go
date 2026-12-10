// Package history holds the event history of a night and computes the
// features of Rule Language §2 from it.
//
// Agent.md §6: history is every valid, non-duplicate event already processed
// in this night, in seq order, whatever decision it got.
package history

import (
	"sort"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Entry is one processed event of the night.
type Entry struct {
	// Event is the processed event.
	Event *model.Event
	// Amount is the amount of the event, 0 when it has none.
	Amount int64
	// HasAmount says whether the event carried an amount.
	HasAmount bool
}

// History is the processed events of one night, in sequence order.
//
// Rule Language §1.6: the history is every valid, non-duplicate event already
// processed in this night, in seq order, whatever decision it got. Events that
// were never processed (lost, invalid, duplicates) are not in it.
type History struct {
	entries []Entry
}

// New builds an empty history.
func New() *History {
	return &History{}
}

// Append adds a processed event to the history.
//
// Rule Language §1.6: the current event is appended after its response is
// computed, so "earlier" excludes it.
func (h *History) Append(e *model.Event) {
	entry := Entry{Event: e}
	if e.IsMoney() {
		entry.Amount = e.Amount
		entry.HasAmount = true
	}
	h.entries = append(h.entries, entry)
}

// Len returns the number of events in the history.
func (h *History) Len() int { return len(h.entries) }

// Entries returns the history entries, in sequence order.
func (h *History) Entries() []Entry { return h.entries }

// LastByType returns the latest entry of a set of event types that matches a
// key.
//
// Rule Language §2, the "latest" features: f.last_memo, f.last_out_memo,
// f.last_reset_method, f.new_device, f.mins_since_*.
func (h *History) LastByType(types []string, key string, keyValue string) *Entry {
	for i := len(h.entries) - 1; i >= 0; i-- {
		e := h.entries[i].Event
		if !containsType(types, e.Type) {
			continue
		}
		if key != "" && eventKey(e, key) != keyValue {
			continue
		}
		return &h.entries[i]
	}
	return nil
}

// LastWhere returns the latest entry that matches a predicate.
func (h *History) LastWhere(match func(*model.Event) bool) *Entry {
	for i := len(h.entries) - 1; i >= 0; i-- {
		if match(h.entries[i].Event) {
			return &h.entries[i]
		}
	}
	return nil
}

// InWindow returns the entries whose ts is in [t-W minutes, t], both ends
// included.
//
// Rule Language §1.6: "in the W minutes before this event (both ends of the
// window included)" means its ts lies in [t - W, t].
func (h *History) InWindow(t time.Time, windowMinutes int) []Entry {
	start := t.Add(-time.Duration(windowMinutes) * time.Minute)
	out := make([]Entry, 0, 8)
	for _, entry := range h.entries {
		ts := entry.Event.TS
		if ts.Before(start) || ts.After(t) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// SortedTimes returns the timestamps of the history, sorted.
//
// A helper for the minutes-since features.
func (h *History) SortedTimes() []time.Time {
	out := make([]time.Time, 0, len(h.entries))
	for _, entry := range h.entries {
		out = append(out, entry.Event.TS)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// eventKey reads the key of an event for the feature matching.
//
// Rule Language §1.6 item 3: a past event counts only if it has the same
// value as the current event at the feature's key.
func eventKey(e *model.Event, key string) string {
	switch key {
	case KeyAccount:
		return e.AccountID
	case KeyCustomer:
		if e.Customer == nil {
			return ""
		}
		return e.Customer.ID
	case KeyCard:
		return e.CardID
	case KeyDevice:
		return e.DeviceID
	case KeyCounterparty:
		if e.Counterparty == nil {
			return ""
		}
		return e.Counterparty.AccountID
	}
	return ""
}

// The keys of the feature table.
const (
	// KeyAccount is the account_id key.
	KeyAccount = "acct"
	// KeyCustomer is the customer.id key.
	KeyCustomer = "cust"
	// KeyCard is the card_id key.
	KeyCard = "card"
	// KeyDevice is the device_id key.
	KeyDevice = "device"
	// KeyCounterparty is the counterparty.account_id key.
	KeyCounterparty = "cp"
)

// EventKey reads the key of an event.
//
// It is exported so that the feature computation and the compiler agree on
// what a key means.
func EventKey(e *model.Event, key string) string { return eventKey(e, key) }

func containsType(types []string, t string) bool {
	for _, candidate := range types {
		if candidate == t {
			return true
		}
	}
	return false
}
