# Night Watch

A deterministic real-time fraud rule-engine HTTP service for **Mission 01 · Online Preliminary**, BYTE CITY — AI Hackathon, RUET CSE Fest 2K27.

The grader streams simulated banking "nights" to `POST /decide`. Every response is compared field by field with one correct answer. Correctness and exactness beat cleverness: the service enforces the published specification exactly and adds no fraud logic of its own.

---

## The problem in one paragraph

Every night is a session with its own accounts, balances, holds, freezes and history. The bank's risk desk writes its fraud rules in **spoken English** and pushes them live mid-night, so a rule's text arrives with the night and must be turned into an exact rule while the night is running. On top of that the delivery is messy: events arrive out of order, twice, late, or never at all. The service must put each night back in order itself, keep every balance right under a rush of concurrent requests, and never wait forever for a lost event.

## Endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/health` | `200 {"status":"ok"}` — cheap, no dependencies |
| `POST` | `/decide` | One event in, one response out, synchronously |

Errors are `{"error": CODE}` with the status of the code.

| Status | Code | When |
|---|---|---|
| 400 | `MALFORMED_JSON` | the body is not JSON, or not a JSON object |
| 400 | `MISSING_FIELD` | a required field is absent, or present with the value `null` |
| 400 | `INVALID_FIELD` | a wrong type or an impossible value |
| 400 | `UNKNOWN_TYPE` | `type` is not an event type |
| 400 | `UNKNOWN_SESSION` | the night has had no `SESSION_START` |
| 400 | `UNKNOWN_ACCOUNT` | an account is not in `config.accounts` |
| 409 | `PAYLOAD_MISMATCH` | a known `seq` arrives with a different payload |
| 409 | `STALE_SEQ` | an event arrives after the night moved past its `seq` |
| 422 | `COMPILATION_FAILED` | a ruleset could not be turned into rules |

## Scoring

100 marks over nine dimensions, plus Taka saved.

| Dimension | Marks | | Dimension | Marks |
|---|---|---|---|---|
| Facts & features | 18 | | Ledger | 10 |
| Rule engine | 14 | | Idempotency | 9 |
| Concurrency | 12 | | Validation | 7 |
| Out-of-order handling | 12 | | Isolation | 6 |
| Consequences (Taka) | 12 | | | |

Each graded field of each response is one check: the HTTP status or error code, `decision`, `reason_codes`, `matched_rules`, `actions`, `balance_after`, and every value inside `facts`.

## Design

**Go standard library only.** `net/http` with method patterns, no web framework. PostgreSQL is optional and adds zero marks by itself: the authoritative state is in memory.

```
cmd/server/main.go # wiring, env, graceful shutdown
internal/api/ # handlers, JSON decoding, error mapping
internal/apierr/ # the error codes and their HTTP statuses
internal/model/ # the wire types of the request and response schemas
internal/validate/ # per-event-type schema validation -> (status, code)
internal/session/ # the Session struct, the registry, the sequencer
internal/bank/ # the ledger: balances, holds, freezes, hold capacity, verdicts
internal/history/ # per-session event history and feature computation
internal/rules/ # compiled rule types, the evaluator, the operators
internal/compiler/ # English -> compiled rules
internal/keywords/ # the keyword table as Go data
```

### The three decisions that shape the code

**The sequencer is the heart of the service.** State per session is `nextSeq`, a buffer of out-of-order events, a map of stored responses, and a set of given-up slots. All state mutation happens inside one per-session lock, strictly in sequence order — this is what makes a rush of ~30 concurrent requests on one account safe, and why there is never a check-then-debit outside the lock. Different nights run fully in parallel and never share state.

**Two-stage decoding.** The body is decoded into `map[string]any` with `json.Number` before it is decoded into typed structs. That is what keeps *absent*, *null* and *wrong type* distinguishable, so `MISSING_FIELD` and `INVALID_FIELD` are never confused, and a decimal or quoted amount is rejected rather than coerced.

**The rule compiler is deterministic — there is no LLM in the loop.** The desk's vocabulary is published and closed (§1.7 of the Rule Language enumerates the boundary words, the grouping words, the outcome words and the list words), and the naming convention makes each fact mechanically recoverable: "Outgoing payments are always said with their four kinds", which is what pins `f.out_count_10m`. The risk table of a rule engine is not worth an external dependency and a network round-trip inside an 8-second budget, and a mistranslated rule is scored *by its effect*: it corrupts decisions, facts, matched rules and balances on every event it touches. A parser that cannot read a rule degrades gracefully instead.

### Isolation and idempotency

- A duplicate delivery answers with **exactly the first response for that `seq`**, even if the ruleset changed since.
- A payload hash is the canonical JSON of the event **excluding `received_at`**, which no rule or pipeline step ever reads.
- An invalid event changes no state, is not stored, and does not take its `seq`'s turn.
- A `422` is different: it *does* take its `seq`'s turn, and a duplicate of it gets the same `422`.

## Running it

```bash
go build -o nightwatch ./cmd/server
PORT=8080 ./nightwatch
```

Or with Docker:

```bash
docker build -t night-watch .
docker run -p 8080:8080 -e PORT=8080 night-watch
```

`GET /health` answers as soon as the process is up.

## Testing

```bash
go vet ./...
go test -race -count=1 ./...
```

The suite covers:

1. **Night 0** — `docs/Night_Watch_Night_0.json` replayed in file order, honouring the out-of-order wave (seq 4 is delivered before seq 3, ~50 ms apart), asserting status, decision, reason codes, matched rules, actions, balance and every `facts` value.
2. **Night 0 concurrent** — the same night delivered as a rush of overlapping requests on one session, under the race detector.
3. **Ledger, verdicts, & sequencer** — frozen accounts, insufficient funds, per-Dhaka-hour hold capacity, freeze actions, `INTERNAL` transfers, analyst verdict release/capture/`confirmed_fraud`, duplicate responses, payload mismatches, stale sequences, gap timeouts, and session isolation.
4. **History & features** — window boundary edges (`[t-W, t]`), current-event inclusion, missing keys, floor-rounded `mins_since_*`, and built-in facts.
5. **Rule engine** — all operators (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `in`, `not_in`, `contains_any` with Unicode NFC + lowercasing, `is_missing`), missing/null/type-mismatch semantics, `not` flipping, and multi-rule resolution.
6. **Compiler** — Night 0 rulesets, required-fact read order, disabled-rule fact exclusion, expanded keyword/alias patterns, and plain-word enum shorthands.
7. **Validation & API** — every error code the API can return, absent/`null`/wrong-type field handling, `/health`, unknown route/method, and panic recovery.

The practice night is **not** the test set. The hidden nights use other accounts, other rulesets and other thresholds, so no answer is ever hard-coded.

## The specification

`docs/` holds the three source documents, and they are the source of truth for every decision in this repository:

- `docs/Night_Watch_Problem_Statement.md` — the API contract, the request and response schemas, the bank mechanics and the scoring.
- `docs/Night_Watch_Rule_Language.md` — the rule language, how the desk speaks, and the keyword table.
- `docs/Night_Watch_Night_0.json` — a practice night with the exact expected response to every delivery.

Where the implementation and the documents disagree, the documents win. Where they are ambiguous, the assumption is isolated behind one function and marked in the source with `// ASSUMPTION Ax`.

## Licence

Private project for RUET CSE Fest 2K27.
