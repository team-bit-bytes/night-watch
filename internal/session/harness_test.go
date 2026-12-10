package session

import (
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// The helpers of this file build synthetic nights, so that a test can exercise
// one branch of the pipeline without the practice night.

// harness is a synthetic night and the decider that serves it.
type harness struct {
	t   *testing.T
	d   *Decider
	sid string
}

// newHarness starts a night with the given accounts, rules and capacity.
//
// The night is created by a SESSION_START at seq 1, exactly as the grader
// sends it, so the tests exercise the real path.
func newHarness(t *testing.T, accounts []model.Account, rules *model.Ruleset, capacity int64) *harness {
	t.Helper()

	h := &harness{t: t, d: newDecider(), sid: "S-TEST"}

	h.start(accounts, rules, capacity)
	return h
}

// start sends the SESSION_START of the night.
func (h *harness) start(accounts []model.Account, rules *model.Ruleset, capacity int64) {
	h.t.Helper()

	cfg := map[string]any{
		"night_start":            "2026-12-10T22:00:00+06:00",
		"night_end":              "2026-12-11T02:00:00+06:00",
		"hold_capacity_per_hour": capacity,
		"gap_timeout_ms":         400,
		"accounts":               accountsToAny(accounts),
	}
	if rules != nil {
		cfg["rules"] = rulesToAny(rules)
	}

	event := map[string]any{
		"session_id":  h.sid,
		"seq":         1,
		"type":        model.TypeSessionStart,
		"ts":          "2026-12-10T22:00:00+06:00",
		"received_at": "2026-12-10T22:00:00+06:00",
		"config":      cfg,
	}

	resp, apiErr := send(h.t, h.d, event)
	if apiErr != nil {
		h.t.Fatalf("SESSION_START failed: %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionACK {
		h.t.Fatalf("SESSION_START decision = %s, want ACK", resp.Decision)
	}
}

// accountsToAny converts the accounts for the JSON body.
func accountsToAny(accounts []model.Account) []any {
	out := make([]any, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, map[string]any{
			"account_id":  a.AccountID,
			"customer_id": a.CustomerID,
			"balance":     a.Balance,
		})
	}
	return out
}

// rulesToAny converts a ruleset for the JSON body.
func rulesToAny(rs *model.Ruleset) map[string]any {
	rules := make([]any, 0, len(rs.Rules))
	for _, r := range rs.Rules {
		rules = append(rules, map[string]any{
			"id":       r.ID,
			"priority": r.Priority,
			"enabled":  r.Enabled,
			"text":     r.Text,
		})
	}
	return map[string]any{
		"version": rs.Version,
		"default": map[string]any{
			"decision": rs.Default.Decision,
			"reason":   rs.Default.Reason,
		},
		"rules": rules,
	}
}

// balanceOf reads the current available balance of an account of the night.
//
// It reads the ledger directly, so that a test can check a balance that no
// response carries.
func (h *harness) balanceOf(accountID string) int64 {
	h.t.Helper()

	s := h.d.registry.Get(h.sid)
	if s == nil {
		h.t.Fatalf("no session %s", h.sid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.night == nil {
		h.t.Fatalf("no night for %s", h.sid)
	}
	return s.night.ledger.Balance(accountID)
}

// account is a shorthand for one account of a test night.
func account(id, customer string, balance int64) model.Account {
	return model.Account{AccountID: id, CustomerID: customer, Balance: balance}
}

// sendAt sends one event at a sequence number and a timestamp.
func (h *harness) sendAt(seq int64, ts string, event map[string]any) (*model.Response, *apierr.Error) {
	h.t.Helper()

	event["session_id"] = h.sid
	event["seq"] = seq
	event["ts"] = ts
	event["received_at"] = ts
	return send(h.t, h.d, event)
}

// customerBlock builds the customer block of a test event.
func customerBlock() map[string]any {
	return map[string]any{
		"id":               "C-1",
		"segment":          model.SegmentGeneral,
		"age_band":         model.AgeBand26to35,
		"account_age_days": 400,
		"last_active_days": 3,
		"avg_monthly_out":  100000,
		"home_geo":         "Dhaka",
	}
}

// transfer builds a TRANSFER event body.
func transfer(accountID string, amount int64, rail string, cpAccount string, firstSeen any) map[string]any {
	counterparty := map[string]any{
		"account_id": cpAccount,
		"bank":       "BANK",
		"name":       "Payee",
	}
	if firstSeen != nil {
		counterparty["first_seen"] = firstSeen
	} else {
		counterparty["first_seen"] = nil
	}
	return map[string]any{
		"type":         model.TypeTransfer,
		"account_id":   accountID,
		"amount":       amount,
		"rail":         rail,
		"device_id":    "D-1",
		"geo":          "Dhaka",
		"counterparty": counterparty,
		"customer":     customerBlock(),
	}
}

// verdict builds an ANALYST_VERDICT event body.
func verdict(refSeq int64, v string) map[string]any {
	return map[string]any{
		"type":     model.TypeVerdict,
		"ref_seq":  refSeq,
		"verdict":  v,
		"customer": customerBlock(),
	}
}
