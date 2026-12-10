package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// payloadHash is the hash of an event's canonical JSON, excluding
// received_at.
//
// Agent.md §4: payload hash = canonical JSON of the event excluding
// received_at. received_at is never used by any rule or step, so two
// deliveries of the same event differ only in it.
func payloadHash(raw map[string]any) string {
	// Copy and drop received_at, so the caller's map is not touched.
	clean := make(map[string]any, len(raw))
	for k, v := range raw {
		if k == "received_at" {
			continue
		}
		clean[k] = v
	}

	// encoding/json sorts map keys, so the output is canonical.
	buf, err := json.Marshal(clean)
	if err != nil {
		// A body that came from the JSON decoder always marshals.
		return ""
	}
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}

// sortSeqs returns the sequence numbers of a map, ascending.
//
// It is used to drain a buffer in sequence order.
func sortSeqs(m map[int64]bool) []int64 {
	out := make([]int64, 0, len(m))
	for seq := range m {
		out = append(out, seq)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
