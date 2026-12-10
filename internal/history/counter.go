package history

import (
	"sort"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// The event types of the feature table.
var (
	// OutTypes are the four kinds of outgoing payment.
	//
	// Rule Language §2: "Outgoing payments are always said with their four
	// kinds" - transfers, MFS cash-outs, card payments or bill payments.
	OutTypes = []string{model.TypeTransfer, model.TypeMFSCashout, model.TypeCardTxn, model.TypeBillPay}
	// TransferType is a transfer.
	TransferType = []string{model.TypeTransfer}
	// MFSOutType is an MFS cash-out.
	MFSOutType = []string{model.TypeMFSCashout}
	// CardType is a card payment.
	CardType = []string{model.TypeCardTxn}
	// BillType is a bill payment.
	BillType = []string{model.TypeBillPay}
	// LoginType is a login.
	LoginType = []string{model.TypeLogin}
	// TransferLoginTypes are transfers and logins.
	TransferLoginTypes = []string{model.TypeTransfer, model.TypeLogin}
	// TransferMFSOutTypes are transfers and MFS cash-outs.
	TransferMFSOutTypes = []string{model.TypeTransfer, model.TypeMFSCashout}
	// LoginTransferTypes are logins and transfers.
	LoginTransferTypes = []string{model.TypeLogin, model.TypeTransfer}
	// ResetType is a password reset.
	ResetType = []string{model.TypePasswordReset}
	// SimSwapType is a SIM swap.
	SimSwapType = []string{model.TypeSimSwap}
	// DeviceChangeType is a device change.
	DeviceChangeType = []string{model.TypeDeviceChange}
)

// Counter is a feature computation over the history.
//
// The current event is passed in because several features say that the
// current event also counts.
type Counter struct {
	hist  *History
	event *model.Event
	// now is the ts of the current event.
	now time.Time
}

// NewCounter builds a Counter for one event.
func NewCounter(hist *History, e *model.Event) *Counter {
	return &Counter{hist: hist, event: e, now: e.TS}
}

// keyValue returns the value of the current event at a key.
//
// Rule Language §1.6 item 3: if the current event has no value at the key,
// the feature is missing.
func (c *Counter) keyValue(key string) (string, bool) {
	if c.event == nil {
		return "", false
	}
	switch key {
	case KeyAccount:
		if c.event.AccountID == "" {
			return "", false
		}
		return c.event.AccountID, true
	case KeyCustomer:
		if c.event.Customer == nil || c.event.Customer.ID == "" {
			return "", false
		}
		return c.event.Customer.ID, true
	case KeyCard:
		if c.event.CardID == "" {
			return "", false
		}
		return c.event.CardID, true
	case KeyDevice:
		if c.event.DeviceID == "" {
			return "", false
		}
		return c.event.DeviceID, true
	case KeyCounterparty:
		if c.event.Counterparty == nil || c.event.Counterparty.AccountID == "" {
			return "", false
		}
		return c.event.Counterparty.AccountID, true
	}
	return "", false
}

// matching returns the earlier entries that count for a feature.
//
// Rule Language §1.6: the events of the given types, of the same key, whose
// ts is in the window. The current event counts only when the feature says
// so.
func (c *Counter) matching(types []string, key string, window int, includeCurrent bool) ([]Entry, bool) {
	value, ok := c.keyValue(key)
	if !ok {
		// The current event has no value at the key: the feature is missing.
		return nil, false
	}
	entries := c.hist.InWindow(c.now, window)
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		e := entry.Event
		if !containsType(types, e.Type) {
			continue
		}
		if eventKey(e, key) != value {
			continue
		}
		out = append(out, entry)
	}
	if includeCurrent {
		if currentQualifies(c.event, types, key, value) {
			out = append(out, Entry{Event: c.event, Amount: c.event.Amount, HasAmount: c.event.IsMoney()})
		}
	}
	return out, true
}

// currentQualifies reports whether the current event counts for a feature.
//
// Rule Language §1.6: the current event also counts if it qualifies.
func currentQualifies(e *model.Event, types []string, key, value string) bool {
	if e == nil || !containsType(types, e.Type) {
		return false
	}
	return eventKey(e, key) == value
}

// Count returns the number of matching events.
func (c *Counter) Count(types []string, key string, window int, includeCurrent bool) (int64, bool) {
	entries, ok := c.matching(types, key, window, includeCurrent)
	if !ok {
		return 0, false
	}
	return int64(len(entries)), true
}

// Sum returns the sum of the amounts of the matching events.
//
// Rule Language §2: events without an event.amount are skipped.
func (c *Counter) Sum(types []string, key string, window int, includeCurrent bool) (int64, bool) {
	entries, ok := c.matching(types, key, window, includeCurrent)
	if !ok {
		return 0, false
	}
	var total int64
	for _, entry := range entries {
		if !entry.HasAmount {
			continue
		}
		total += entry.Amount
	}
	return total, true
}

// Max returns the largest amount of the matching events.
//
// Rule Language §2: missing if none.
func (c *Counter) Max(types []string, key string, window int, includeCurrent bool) (int64, bool) {
	entries, ok := c.matching(types, key, window, includeCurrent)
	if !ok {
		return 0, false
	}
	var max int64
	found := false
	for _, entry := range entries {
		if !entry.HasAmount {
			continue
		}
		if !found || entry.Amount > max {
			max = entry.Amount
			found = true
		}
	}
	if !found {
		return 0, false
	}
	return max, true
}

// DistinctCount returns the number of different values of a field among the
// matching events.
//
// Rule Language §2: values of different types differ.
func (c *Counter) DistinctCount(types []string, key string, window int, includeCurrent bool, field func(*model.Event) (string, bool)) (int64, bool) {
	entries, ok := c.matching(types, key, window, includeCurrent)
	if !ok {
		return 0, false
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		v, ok := field(entry.Event)
		if !ok {
			continue
		}
		seen[v] = true
	}
	return int64(len(seen)), true
}

// CountWhere returns the number of matching events that satisfy a filter.
func (c *Counter) CountWhere(types []string, key string, window int, includeCurrent bool, filter func(*model.Event) bool) (int64, bool) {
	entries, ok := c.matching(types, key, window, includeCurrent)
	if !ok {
		return 0, false
	}
	var count int64
	for _, entry := range entries {
		if filter(entry.Event) {
			count++
		}
	}
	return count, true
}

// SumWhere returns the sum of the amounts of the matching events that
// satisfy a filter.
func (c *Counter) SumWhere(types []string, key string, window int, includeCurrent bool, filter func(*model.Event) bool) (int64, bool) {
	entries, ok := c.matching(types, key, window, includeCurrent)
	if !ok {
		return 0, false
	}
	var total int64
	for _, entry := range entries {
		if !entry.HasAmount {
			continue
		}
		if filter(entry.Event) {
			total += entry.Amount
		}
	}
	return total, true
}

// MinutesSince returns the whole minutes, rounded down, since the latest
// matching event.
//
// Rule Language §2: minutes are rounded down. Missing if there is none.
func (c *Counter) MinutesSince(types []string, key string, filter func(*model.Event) bool) (int64, bool) {
	value, ok := c.keyValue(key)
	if !ok {
		return 0, false
	}
	entries := c.hist.InWindow(c.now, 0)
	// The window of the "since" features is not limited: it is the latest
	// matching event of the night.
	entries = c.histAll()
	var latest time.Time
	found := false
	for _, entry := range entries {
		e := entry.Event
		if !containsType(types, e.Type) {
			continue
		}
		if eventKey(e, key) != value {
			continue
		}
		if filter != nil && !filter(e) {
			continue
		}
		if !found || e.TS.After(latest) {
			latest = e.TS
			found = true
		}
	}
	if !found {
		return 0, false
	}
	seconds := c.now.Sub(latest).Seconds()
	if seconds < 0 {
		seconds = 0
	}
	return int64(seconds) / 60, true
}

// histAll returns every entry of the history.
//
// The minutes-since features are not windowed: they ask for the latest event
// of the night.
func (c *Counter) histAll() []Entry {
	return c.hist.Entries()
}

// LastValue returns the value of a field of the latest matching event.
//
// Rule Language §2: f.last_memo, f.last_out_memo, f.last_reset_method,
// f.new_device. Missing if there is none, or if that event has no such field.
func (c *Counter) LastValue(types []string, key string, field func(*model.Event) (string, bool)) (string, bool) {
	value, ok := c.keyValue(key)
	if !ok {
		return "", false
	}
	for i := len(c.hist.Entries()) - 1; i >= 0; i-- {
		e := c.hist.Entries()[i].Event
		if !containsType(types, e.Type) {
			continue
		}
		if eventKey(e, key) != value {
			continue
		}
		return field(e)
	}
	return "", false
}

// SortedStrings sorts a slice of strings.
func SortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
