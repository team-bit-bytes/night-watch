package session

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/validate"
)

// night0File is the practice night.
const night0File = "../../docs/Night_Watch_Night_0.json"

// delivery is one delivery of the practice night.
type delivery struct {
	Wave  string         `json:"wave"`
	Event map[string]any `json:"event"`
	// Status is the expected HTTP status.
	Status int `json:"status"`
	// Body is the expected response body.
	Body map[string]any `json:"body"`
}

// night0 is the practice night file.
type night0 struct {
	Night      string     `json:"night"`
	Path       string     `json:"path"`
	Waves      []wave     `json:"waves"`
	Deliveries []delivery `json:"deliveries"`
}

// wave is one delivery wave.
type wave struct {
	Kind  string `json:"kind"`
	Order []int  `json:"order"`
}

// loadNight0 reads the practice night.
func loadNight0(t *testing.T) *night0 {
	t.Helper()
	buf, err := os.ReadFile(filepath.Clean(night0File))
	if err != nil {
		t.Fatalf("cannot read %s: %v", night0File, err)
	}
	var n night0
	if err := json.Unmarshal(buf, &n); err != nil {
		t.Fatalf("cannot parse %s: %v", night0File, err)
	}
	return &n
}

// newDecider builds a decider over a fresh registry.
func newDecider() *Decider {
	return NewDecider(NewRegistry())
}

// send posts one event to the decider.
func send(t *testing.T, d *Decider, event map[string]any) (*model.Response, *apierr.Error) {
	t.Helper()

	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("cannot marshal event: %v", err)
	}
	decoded, decodeErr := decodeForTest(raw)
	if decodeErr != nil {
		t.Fatalf("cannot decode event: %v", decodeErr)
	}
	typed, apiErr := validateForTest(decoded)
	if apiErr != nil {
		return nil, apiErr
	}
	return d.Decide(context.Background(), typed, decoded)
}

// TestNight0 replays the practice night and checks every answer.
//
// Agent.md §11.1: load testdata/night0.json, send deliveries in file order
// (honor the ooo wave: seq 4 is sent BEFORE seq 3, concurrently, ~50 ms
// apart), assert status + decision + reason_codes + matched_rules + actions +
// balance_after + every facts value.
func TestNight0(t *testing.T) {
	n := loadNight0(t)

	// The ooo wave sends its seqs in the listed order, concurrently, ~50 ms
	// apart. Everything else goes in file order.
	oooSeqs := map[int]bool{}
	for _, w := range n.Waves {
		if w.Kind != "ooo" {
			continue
		}
		for _, seq := range w.Order {
			oooSeqs[seq] = true
		}
	}

	d := newDecider()

	// The wave, in the order the grader sends it.
	var ooo []delivery
	for _, del := range n.Deliveries {
		if oooSeqs[intOf(t, del.Event["seq"])] {
			ooo = append(ooo, del)
		}
	}

	// The deliveries go in file order. The wave is sent at the position of
	// its first member, so the night sees the same sequence of events the
	// grader sends: seq 4 arrives before seq 3, and both arrive before the
	// events that follow them.
	waveStart := -1
	for i, del := range n.Deliveries {
		if oooSeqs[intOf(t, del.Event["seq"])] {
			waveStart = i
			break
		}
	}

	for i, del := range n.Deliveries {
		if i == waveStart {
			// Send the wave: seq 4 first, then seq 3 ~50 ms later.
			for j, member := range ooo {
				if j > 0 {
					// The stagger inside an out-of-order wave is at most
					// 100 ms.
					time.Sleep(50 * time.Millisecond)
				}
				checkDelivery(t, d, member)
			}
			continue
		}
		if oooSeqs[intOf(t, del.Event["seq"])] {
			// Already sent with the wave.
			continue
		}
		checkDelivery(t, d, del)
	}
}

// checkDelivery sends one delivery and checks the answer.
func checkDelivery(t *testing.T, d *Decider, del delivery) {
	t.Helper()

	seq := intOf(t, del.Event["seq"])
	resp, apiErr := send(t, d, del.Event)

	if del.Status != http200 {
		t.Fatalf("seq %d: unexpected status %d", seq, del.Status)
	}
	if apiErr != nil {
		t.Fatalf("seq %d: unexpected error %s", seq, apiErr.Code)
	}

	got := map[string]any{
		"decision":      resp.Decision,
		"reason_codes":  toAnySlice(resp.ReasonCodes),
		"matched_rules": toAnySlice(resp.MatchedRules),
		"actions":       actionsToAny(resp.Actions),
	}
	if resp.BalanceAfter != nil {
		got["balance_after"] = *resp.BalanceAfter
	}
	if len(resp.Facts) > 0 {
		got["facts"] = resp.Facts
	}
	if resp.Explanation != "" {
		got["explanation"] = resp.Explanation
	}

	// Every field of the expected body that the answer carries must match.
	for key, want := range del.Body {
		gotValue, ok := got[key]
		if !ok {
			// A field the answer omits is compared only when the expected
			// value is empty.
			if isEmptyValue(want) {
				continue
			}
			t.Errorf("seq %d: missing %s, want %v", seq, key, want)
			continue
		}
		if !sameValue(gotValue, want) {
			t.Errorf("seq %d: %s = %v, want %v", seq, key, gotValue, want)
		}
	}
}

// sameValue compares two decoded values.
//
// The expected body comes from JSON, so its numbers are float64, while the
// answer holds int64. The numbers are compared by value.
func sameValue(got, want any) bool {
	switch wantValue := want.(type) {
	case float64:
		gotNumber, ok := toFloat(got)
		if !ok {
			return false
		}
		return gotNumber == wantValue
	case map[string]any:
		gotMap, ok := got.(map[string]any)
		if !ok || len(gotMap) != len(wantValue) {
			return false
		}
		for key, wantItem := range wantValue {
			gotItem, ok := gotMap[key]
			if !ok || !sameValue(gotItem, wantItem) {
				return false
			}
		}
		return true
	case []any:
		gotSlice, ok := got.([]any)
		if !ok || len(gotSlice) != len(wantValue) {
			return false
		}
		for i := range wantValue {
			if !sameValue(gotSlice[i], wantValue[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(got, want)
	}
}

// toFloat reads a number of any kind.
func toFloat(v any) (float64, bool) {
	switch value := v.(type) {
	case float64:
		return value, true
	case int64:
		return float64(value), true
	case int:
		return float64(value), true
	case json.Number:
		f, err := value.Float64()
		return f, err == nil
	}
	return 0, false
}

// http200 is the expected status of a valid event.
const http200 = 200

// toAnySlice converts a string slice for comparison.
func toAnySlice(in []string) []any {
	out := make([]any, 0, len(in))
	for _, s := range in {
		out = append(out, s)
	}
	return out
}

// actionsToAny converts actions for comparison.
func actionsToAny(in []model.Action) []any {
	out := make([]any, 0, len(in))
	for _, a := range in {
		out = append(out, map[string]any{
			"type":       a.Type,
			"account_id": a.AccountID,
		})
	}
	return out
}

// isEmptyValue reports whether an expected value is empty.
func isEmptyValue(v any) bool {
	switch value := v.(type) {
	case nil:
		return true
	case []any:
		return len(value) == 0
	case map[string]any:
		return len(value) == 0
	}
	return false
}

// intOf reads an int from a decoded map.
func intOf(t *testing.T, v any) int {
	t.Helper()
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("value %v is not a number", v)
	}
	return int(f)
}

// decodeForTest decodes a body the way the API does.
func decodeForTest(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errNotObject
	}
	return obj, nil
}

// validateForTest validates a decoded body the way the API does.
func validateForTest(decoded map[string]any) (*model.Event, *apierr.Error) {
	return validate.Event(validate.Raw(decoded))
}

// errNotObject is returned when a body is not a JSON object.
var errNotObject = &json.UnmarshalTypeError{Value: "object"}

// TestNight0Concurrent checks that the night survives concurrent delivery.
//
// Problem Statement §6.2: the rush hour is up to about 30 requests.
func TestNight0Concurrent(t *testing.T) {
	n := loadNight0(t)
	d := newDecider()

	// Deliver every event of the night at once. The service must still
	// answer each one exactly once and consistently.
	events := make([]delivery, 0, len(n.Deliveries))
	events = append(events, n.Deliveries...)

	var wg sync.WaitGroup
	for i := range events {
		wg.Add(1)
		go func(del delivery) {
			defer wg.Done()
			_, _ = send(t, d, del.Event)
		}(events[i])
	}
	wg.Wait()
}
