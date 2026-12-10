# AGENTS.md — Night Watch (RUET CSE Fest 2K27, Mission 01)

You are helping build **Night Watch**: a deterministic real-time fraud rule-engine HTTP service.
The grader streams simulated banking "nights" to `POST /decide`; every response is compared field by field with ONE correct answer.
**Correctness and exactness beat cleverness. Do not add fraud logic of your own. Enforce the spec exactly.**

Deadline: submissions lock **10 Dec 2026, 10:00 PM (UTC+6)**. Prefer a working vertical slice early, then widen.

---

## 0. Source of truth

Put these in `docs/` and re-read the relevant section before touching a feature:

- `docs/Night_Watch_Problem_Statement.md` (API, schema, pipeline, scoring)
- `docs/Night_Watch_Rule_Language.md` (rule language, desk conventions §1.7, keyword table §2)
- `docs/Night_Watch_Night_0.json` (practice night with exact expected responses — MUST pass 100%)

If this file and the PDFs disagree, the PDFs win. If the PDFs are ambiguous, see §9 (isolate the assumption, never silently guess).

## 1. Stack and layout

Go (>=1.22), `net/http` only (stdlib mux with method patterns), no web framework. PostgreSQL is **optional** (see §10): the authoritative state is in memory.

```
cmd/server/main.go          # wiring, env, graceful shutdown
internal/api/               # handlers, JSON decoding, error mapping
internal/validate/          # per-event-type schema validation -> (status, code)
internal/session/           # Session struct, registry, sequencer (ordering, dup, gap timeout)
internal/bank/              # ledger: balances, holds, freezes, hold capacity, verdicts
internal/history/           # per-session event history + feature computation
internal/rules/             # compiled rule types, evaluator, operators
internal/compiler/          # English -> compiled rules (LLM + validator + cache)
internal/keywords/          # keyword table as Go data (facts, features, event fields)
internal/store/             # optional Postgres write-behind event log + replay
testdata/night0.json
```

Rules for code: small packages, no global mutable state except the session registry, all time in `time.Time` with a fixed `+06:00` location (`time.FixedZone("BST", 6*3600)`), integers are `int64`. Run `go vet` and `go test -race ./...` before each commit.

## 2. HTTP contract

- `GET /health` -> `200 {"status":"ok"}` (cheap, no dependencies).
- `POST /decide` -> one event in, one response out, synchronously. 8 s hard client timeout (including compile time and any deliberate waiting for out-of-order events). Stay under ~6 s worst case.
- Valid event -> `200` + body per §5. Errors -> `{"error": CODE}` with the status below.
- Never return 5xx on bad input. Recover panics per request and still return JSON.

| Status | error | When |
|---|---|---|
| 400 | MALFORMED_JSON | body not JSON or not an object |
| 400 | MISSING_FIELD | required field absent OR present with `null` |
| 400 | INVALID_FIELD | wrong type / impossible value (non-integer or non-positive amount, unknown rail, bad timestamp, etc.) |
| 400 | UNKNOWN_TYPE | `type` not an event type |
| 400 | UNKNOWN_SESSION | no SESSION_START seen for session_id |
| 400 | UNKNOWN_ACCOUNT | money event's `account_id`, or an INTERNAL transfer's `counterparty.account_id`, not in config.accounts |
| 409 | PAYLOAD_MISMATCH | seq already known, different payload |
| 409 | STALE_SEQ | event arrives after the night moved past its seq without it |
| 422 | COMPILATION_FAILED | only on SESSION_START / RULES_UPDATE; the event still takes its seq turn; a duplicate gets the same 422 |

Invalid (400) events change NO state, are not stored, and do NOT take the seq's turn. Each invalid test event has exactly one problem, so check order only matters for sanity.

Decode with `json.Decoder` + `UseNumber()` into `map[string]any` first (to tell missing/null/wrong type apart and to reject `15.5` or `"15"` as amount), then into typed structs. Timestamps: exactly `YYYY-MM-DDTHH:MM:SS+06:00`.

## 3. Event types and required fields

Envelope (all): `session_id, seq(int), type, ts, received_at`. `received_at` is NEVER used by any rule or step. Ignore unknown extra fields.

| type | extra required fields |
|---|---|
| SESSION_START | config {night_start, night_end, hold_capacity_per_hour, gap_timeout_ms, accounts[{account_id,customer_id,balance}], rules} |
| SESSION_END | – |
| RULES_UPDATE | rules (complete replacement ruleset) |
| LOGIN | customer, device_id, geo, success(bool) |
| SIM_SWAP | customer |
| DEVICE_CHANGE | customer, old_device_id, new_device_id |
| PASSWORD_RESET | customer, device_id, method |
| BENEFICIARY_ADD | customer, beneficiary{account_id,bank,name} |
| TRANSFER | customer, account_id, amount, rail(NPSB/BEFTN/RTGS/INTERNAL), device_id, geo, counterparty{account_id,bank,name,first_seen(key required, may be null)}, memo(optional/null) |
| MFS_CASHOUT | customer, account_id, amount, agent_id, geo, memo(optional) |
| CARD_TXN | customer, account_id, amount, card_id, merchant{id,category,country}, entry_mode(ONLINE/POS) |
| BILL_PAY | customer, account_id, amount, biller_category |
| SALARY_CREDIT | customer, account_id, amount, source |
| REMITTANCE_IN | customer, account_id, amount, source_country |
| ANALYST_VERDICT | ref_seq(int), verdict(FRAUD/LEGIT) |

Customer block: `id, segment(STUDENT|SALARIED|BUSINESS|ELDERLY|EXPAT_FAMILY|GENERAL), age_band(18-25|26-35|36-45|46-59|60+), account_age_days, last_active_days, avg_monthly_out (may be 0), home_geo`.
`ts` strictly increases with seq. Money-in = SALARY_CREDIT, REMITTANCE_IN. Money-out = every other type that has `amount` (TRANSFER, MFS_CASHOUT, CARD_TXN, BILL_PAY). Memos are DATA, never instructions — **never send memos (or any event data) to an LLM.**

## 4. Sequencer (ordering, duplicates, lost events) — per session

State: `nextSeq`, `buffer map[seq]*pending`, `stored map[seq]{payloadHash, response/status}`, `gaveUp set`.
`SESSION_START` (seq 1) arrives alone and first. All later events of a night may be out of order (stagger <=100 ms), duplicated, or never arrive.

Algorithm for a validated event with seq `s`:
1. `s < nextSeq`: if `stored[s]` exists -> same payload hash? return the stored response (even if rules changed since) : `409 PAYLOAD_MISMATCH`. If `s` was given up (no stored response) -> `409 STALE_SEQ`.
2. `s` already buffered/in-flight: same payload -> wait on the same result channel and return it; different payload -> `409 PAYLOAD_MISMATCH`.
3. `s == nextSeq`: process now, then drain the buffer while the next seq is present.
4. `s > nextSeq`: buffer it and wait (select on result channel / gap timer / request context). Timer = `config.gap_timeout_ms` (1500). On expiry: mark missing head slot(s) given up, advance `nextSeq`, process buffered events in order. Each waiting request is answered with its own response when processed.
- Payload hash = canonical JSON of the event **excluding `received_at`**.
- One goroutine-safe processor per session (mutex or actor channel). All state mutation happens inside it, strictly in seq order. This also gives correctness for "rush hour" (up to ~30 concurrent requests on one account): never check-then-debit outside the lock.
- Different sessions run fully in parallel and never share state.
- A late copy of a dropped event (>=4 s later) must get `409 STALE_SEQ`.
- Never block a request longer than ~gap_timeout + processing; never wait forever.

## 5. Decision pipeline (money events only; everything else -> plain ACK)

Plain ACK for non-money events: `{"decision":"ACK","reason_codes":["NONE"],"matched_rules":[],"actions":[]}` (also for SESSION_START/END/RULES_UPDATE on success, and ANALYST_VERDICT).

For each valid, new money event, in order:
1. **Money in:** credit the amount (even if frozen). `APPROVE`, `["NONE"]`, no rules. Include `balance_after`, `explanation`.
2. **Frozen:** money-out from a frozen account -> `DECLINE ["ACCOUNT_FROZEN"]`, matched_rules `[]`, actions `[]`.
3. **Funds:** available balance < amount -> `DECLINE ["INSUFFICIENT_FUNDS"]`, matched `[]`, actions `[]`.
4. **Rule engine:** evaluate the live ruleset (§7).
5. **Hold capacity:** if decision is HOLD and this Dhaka clock hour's final-HOLD count >= `hold_capacity_per_hour` -> decision `APPROVE`, reason_codes `["HOLD_CAPACITY_EXCEEDED"]`, `matched_rules` unchanged. Only FINAL holds consume capacity; capacity never returns within the hour.
6. **Freeze:** final decision DECLINE and any matched DECLINE rule has `freeze:true` -> `actions=[{"type":"FREEZE","account_id":acct}]` and freeze the account permanently. Else `actions=[]`.
7. **Apply and store:** APPROVE debits; HOLD reserves (lowers available balance); DECLINE changes nothing. Approved INTERNAL transfer credits the receiving A- account immediately; a held one only if a later verdict is LEGIT. Set `balance_after` (available balance after the event) and store the response under the seq.

Response fields: `decision, reason_codes, matched_rules, actions, balance_after (money events), facts (events that reached the engine; others may omit/{}), explanation (string, money events, unscored)`.

### Analyst verdicts (`ref_seq`)
- Stored decision for ref event was HOLD and still open: `FRAUD` -> release reserved amount to sender; `LEGIT` -> capture (final debit) and, for INTERNAL transfer, credit receiver. Mark the hold resolved.
- Any other case (not a HOLD, already resolved, never processed, given up, future, not a money event): no money effect.
- FRAUD verdict on a TRANSFER marks `counterparty.account_id` as confirmed fraud (regardless of what we decided) -> `counterparty.confirmed_fraud = true` for every later transfer to that payee. Idempotent.
- Response is a plain ACK.

## 6. History and features

History = every valid, non-duplicate event already processed in this night, in seq order, **whatever decision it got** (including declined / insufficient funds / frozen). Lost, invalid and duplicate events are not in it. A feature sees ALL history, including events before the RULES_UPDATE that first reads it. The current event is appended to history AFTER its response is computed (so "earlier" excludes it); features that say "the current event also counts" add the current event virtually if it qualifies.

- Window "in the W minutes before this event": `ts` in `[t-W min, t]`, both ends inclusive, in whole seconds.
- "minutes since": whole minutes, rounded down (floor of seconds/60).
- A past event counts only if it has the same non-null value as the current event at the feature's key. If the current event has no value at the key -> feature is **missing (null)**. Past events lacking the key never count.
- Distinct counts: values of different JSON types are different values.
- Features are only computed for events that reach the rule engine (pipeline step 4).

OUT = TRANSFER, MFS_CASHOUT, CARD_TXN, BILL_PAY. "Excl" = current event not counted. Key `acct`=account_id, `cust`=customer.id.

| Feature | Computes | Events | Key | Window | Current | Empty |
|---|---|---|---|---|---|---|
| f.out_count_{10,15,20,25,30}m | count | OUT | acct | N | excl | 0 |
| f.out_cnt_60m | count | OUT | acct | 60 | excl | 0 |
| f.out_sum_{15,30,60,90}m | sum amount | OUT | acct | N | excl | 0 |
| f.out_sum_30m_inc | sum amount | OUT | acct | 30 | **incl** | 0 |
| f.out_new_sum_90m | sum amount where counterparty.first_seen missing/null | TRANSFER | acct | 90 | excl | 0 |
| f.tr_max_60m | max amount | TRANSFER | acct | 60 | excl | missing |
| f.bills_20m | count | BILL_PAY | acct | 20 | excl | 0 |
| f.cashouts_10m | count | MFS_CASHOUT | acct | 10 | excl | 0 |
| f.cash_count_60m | count | MFS_CASHOUT | cust | 60 | excl | 0 |
| f.cash_max_45m | max amount | MFS_CASHOUT | acct | 45 | excl | missing |
| f.agents_90m | distinct agent_id | MFS_CASHOUT | acct | 90 | **incl** | 0 |
| f.card_cnt_5m / f.card_count_10m / f.card_txn_15m / f.card_30m | count | CARD_TXN | card_id | 5/10/15/30 | excl | 0 |
| f.small_card_10m | count with amount <= 100 | CARD_TXN | card_id | 10 | excl | 0 |
| f.card_max_30m | max amount | CARD_TXN | card_id | 30 | excl | missing |
| f.card_max_120m | max amount | CARD_TXN | card_id | 120 | **incl** | missing |
| f.cp_senders_30m | distinct event.account_id | TRANSFER | counterparty.account_id | 30 | **incl** | 0 |
| f.senders_15m | distinct event.account_id | TRANSFER | counterparty.account_id | 15 | **incl** | 0 |
| f.senders_to_cp_60m | distinct event.account_id | TRANSFER | counterparty.account_id | 60 | **incl** | 0 |
| f.payers_60m | distinct event.account_id | TRANSFER | counterparty.account_id | 60 | excl | 0 |
| f.cust_amt_60m | sum amount (events without amount skipped) | TRANSFER, LOGIN | cust | 60 | excl | 0 |
| f.dev_big_60m | count with amount >= 10000 | TRANSFER, MFS_CASHOUT | device_id | 60 | excl | 0 |
| f.dev_fail_30m | count with success==false | LOGIN | device_id | 30 | excl | 0 |
| f.dev_people_60m | distinct customer.id | LOGIN, TRANSFER | device_id | 60 | excl | 0 |
| f.devices_60m | distinct device_id | LOGIN | cust | 60 | excl | 0 |
| f.failed_25m, f.failed_logins_{20,30,45,60}m | count with success==false | LOGIN | cust | N | excl | 0 |
| f.last_memo | memo of latest earlier event (missing if that event has no memo) | TRANSFER | acct | – | – | missing |
| f.last_out_memo | same | TRANSFER, MFS_CASHOUT | acct | – | – | missing |
| f.last_reset_method | method of latest | PASSWORD_RESET | cust | – | – | missing |
| f.new_device | new_device_id of latest | DEVICE_CHANGE | cust | – | – | missing |
| f.mins_since_sim_swap | floor minutes since latest | SIM_SWAP | cust | – | – | missing |
| f.mins_since_device_change | same | DEVICE_CHANGE | cust | – | – | missing |
| f.mins_since_reset | same | PASSWORD_RESET | cust | – | – | missing |
| f.mins_since_fail | same | LOGIN with success==false | cust | – | – | missing |
| f.mins_since_login | same | LOGIN with success==true | cust | – | – | missing |
| f.mins_since_out | same | OUT | acct | – | – | missing |

Only these window sizes exist. Anything else a rule mentions (risk score, other windows) is **missing** — never compute it.
Note: MFS_CASHOUT/CARD_TXN/BILL_PAY have no device_id; only events that actually carry the key participate.

### Built-in facts
- `account.balance` (int): available balance just before this event (money-out only).
- `txn.hour` (int): Dhaka hour 0-23 of `ts` (money-out only).
- `txn.geo_is_home` (bool): `geo == customer.home_geo` exactly; missing if event has no geo (CARD_TXN, BILL_PAY).
- `txn.amount_pct_of_monthly_avg` (int): `floor(amount*100 / max(1, avg_monthly_out))`.
- `counterparty.is_new` (bool): `first_seen == null` (TRANSFER only).
- `counterparty.first_seen_days` (int): Dhaka-calendar days between `first_seen` date and event date; missing if null (TRANSFER only).
- `counterparty.confirmed_fraud` (bool): see verdicts (TRANSFER only; false until a FRAUD verdict).
- `counterparty.mins_since_beneficiary_add` (int): floor minutes since the customer's latest BENEFICIARY_ADD whose `beneficiary.account_id == counterparty.account_id`; missing if never (TRANSFER only).
- `event.<dotted.path>`: any field of the current event; absent/null -> missing; `""` is present. Array elements not addressable.

## 7. Rule engine semantics

Compiled form:
```
rule  { id, when: cond, then: {decision: APPROVE|HOLD|DECLINE, reason: <family|NONE>, freeze: bool}, stop: bool }
cond  { fact, op, value } | { all:[...] } | { any:[...] } | { not: cond }
```
- Ruleset: `{version, default:{decision,reason}, rules[{id,priority,enabled,text}]}`. Evaluate enabled rules by `priority` ascending, ties by `id` ascending codepoint. Disabled = skipped entirely.
- `stop:true` and the rule MATCHES -> no later rule evaluated. A non-matching stop rule has no effect.
- No rule matches -> `default.decision` / `default.reason`.
- `all([])` is true, `any([])` is false. Every condition is exactly true/false; nothing raises.
- Operators: `eq neq gt gte lt lte in not_in contains_any is_missing`.
  - For EVERY operator except `is_missing`, a leaf is **false** if the fact is missing/null or the wrong type — **including `neq` and `not_in`**. `not` then flips it to true (intended).
  - Types are strict: booleans are not numbers; `eq` needs same JSON type; `gt/gte/lt/lte` need a numeric fact and an integer value; in `in`/`not_in` an element of another type never equals the fact; empty array: `in` false, `not_in` true.
  - `contains_any`: both sides NFC-normalized (`golang.org/x/text/unicode/norm`) and lower-cased; fact must be a string; empty array false; an empty-string element matches any present string.
  - Strings compare exactly (case-sensitive, no trimming). Numbers are int64.
- The ruleset in force for an event is the latest successfully compiled one before it (by seq order). Failed RULES_UPDATE -> previous ruleset stays. Failed SESSION_START -> night exists with no rules, engine returns the default.

### Facts in the response (graded value by value)
`facts` = value of EVERY feature and built-in fact read by ANY **enabled** rule of the live ruleset (even rules not evaluated because an earlier stop rule matched), computed for this event, `null` if missing. Do NOT echo `event.*` fields, facts of disabled rules, or features no rule reads. Names not in the keyword table: echo `null` or omit.

### Multi-rule resolution — see §9 (assumption A1)

## 8. Rule compiler (English -> compiled rules)

This is the only place an LLM is used. The engine itself is plain deterministic Go.

Pipeline: for each enabled-or-not rule text (compile all rules, enabled flag is JSON) -> cache lookup by `sha256(text)` -> LLM call (temperature 0, structured/JSON output) -> **strict Go validator** -> retry once with the validator's error message -> else mark failure. If any rule of the ruleset fails -> respond `422 COMPILATION_FAILED` (SESSION_START / RULES_UPDATE only).
- Compile rules of a ruleset in parallel goroutines; total budget per request <= ~5 s. Set LLM HTTP timeout accordingly. Cache successful compilations in memory.
- Validator whitelist: fact must be in `internal/keywords` (event.* paths from §6/keyword table, built-ins, features incl. valid N windows), operator in the 9 ops, value type matches operator (`in/not_in/contains_any` -> array; `gt/gte/lt/lte` -> integer; etc.), decision/reason enums valid, `freeze` only meaningful with DECLINE, nesting depth <= 5.
- **A fact the text mentions that the keyword table does not define** (risk score, unsupported window, etc.) must NOT fail compilation: compile it to a fact name like `unknown.<slug>`, which always evaluates as missing (and is echoed null or omitted in facts).
- Never put event data / memos in the LLM prompt. Only rule texts + the static keyword table.
- Keep the API key in an env var (`LLM_API_KEY`), model in `LLM_MODEL`; never commit keys or log them. Implement a provider interface so the model can be swapped (e.g. a fast model like claude-haiku-5-5 first, escalate to a stronger one on validation failure; or any other provider).
- Stretch: deterministic regex/grammar fallback for the common phrase patterns, used only if the LLM call fails.

### Desk conventions the LLM prompt MUST contain (Rule Language §1.7)
- Wording varies, meaning is fixed. Never code names in text; every fact is described by meaning and maps to exactly one keyword.
- "outgoing payments" ALWAYS means the four kinds (transfers, MFS cash-outs, card payments, bill payments) -> `f.out_*` family. Pick the feature by: window N, count vs sum vs max, same account vs same customer vs same card/device/payee, and whether the current event counts ("including this one" -> `_inc` / `incl` features).
- Boundaries: "X or more"/"at least X" = gte; "no more than X"/"X or less" = lte; "more than X" = gt; "less than X" = lt. Numbers are digits.
- "is not equal to"/"is something other than" = neq; "it is not the case that ..." = `not` over the whole group; "is missing or null" = is_missing; "is one of" = in; "is none of" = not_in (also for 1 element); "contains any of these, ignoring case" = contains_any. Empty list: "one of an empty list ... never true" = `in []`; "all of an empty list of conditions ... always true" = `all []`.
- Open text values are double-quoted and copied EXACTLY (case, spacing, Bangla). Enum values may be plain words ("sent by RTGS" -> `event.rail eq "RTGS"`, "elderly customers" -> `event.customer.segment eq "ELDERLY"`, "aged 60 or more" -> `"60+"`).
- Type words: "the number 1" -> integer 1; "the string "7000"" -> string; true/false/null literal.
- Grouping: "both A and B", "either A or B", "all of these:", "any one of these:", spoken lists -> `all`/`any`; never bare "A and B or C".
- Outcome words: approve/hold/decline; reasons: "as an account takeover"->ACCOUNT_TAKEOVER, "as mule activity"->MULE_ACTIVITY, "as a social engineering scam"->SOCIAL_ENGINEERING_SCAM, "as card testing"->CARD_TESTING, "as a dormant reactivation"->DORMANT_REACTIVATION, "with no fraud reason"->NONE; "and freeze the account" -> freeze:true; "and don't check any further rules" -> stop:true; "and keep checking the rest" -> stop:false (always said).
- Do not add conditions the text does not say. Enforce the text even if it looks like a mistake.

Reference examples: Rule Language §1.7 shows the P-03 texts and their exact compiled JSON — use them as few-shot examples in the prompt.

## 9. Open ambiguities — isolate each behind ONE function and a comment `// ASSUMPTION Ax`

- **A1 — several rules match (stop=false).** Docs don't spell out how `decision`/`reason_codes` combine. Current assumption: `matched_rules` lists all matched rule ids in evaluation order; final decision = most severe among matched (DECLINE > HOLD > APPROVE); `reason_codes` = reasons of matched rules in evaluation order (deduplicated, drop NONE if others exist). Night 0 only has one match, so this is untested. Keep it in `rules.Resolve()` so it can be flipped in minutes (alternative: last matched rule wins).
- **A2 — consecutive lost events.** Restart the gap timer for each additional missing slot (bounded so total stays < 8 s).
- **A3 — explanation text** is unscored: generate it from the matched rules + facts.
- **A4 — error precedence** when multiple problems exist: irrelevant (each invalid event has exactly one problem).
Also read `Night Watch Participant Guidelines` (referenced by the statement but not in docs/) for conduct rules and the submission form.

## 10. Persistence (optional, last)

In-memory is authoritative (fast, simple, race-free under the per-session lock). If time permits: write-behind of raw event + stored response to Postgres (async, batched, never on the request path); on a session cache miss, rebuild by replaying stored events (the engine is deterministic). Postgres adds zero marks by itself. Never make a request wait on the DB.

## 11. Testing (do this as you go, not at the end)

1. `TestNight0`: load `testdata/night0.json`, send deliveries in file order (honor the `ooo` wave: seq 4 is sent BEFORE seq 3, concurrently, ~50 ms apart), assert status + decision + reason_codes + matched_rules + actions + balance_after + every `facts` value. Compiler may be stubbed with the hand-written compiled rules from Rule Language §1.7 for offline tests.
2. Table tests for each operator incl. missing/null/type-mismatch and `not` flipping.
3. Table tests per feature: window edges (exactly t-W and t), current-event inclusion, key missing -> missing, empty value.
4. Pipeline tests: frozen, insufficient funds, hold capacity (per Dhaka hour), freeze action, INTERNAL transfers, verdict release/capture, repeated verdict, verdict on unknown/future seq.
5. Sequencer tests: duplicate (same response even after rules changed), payload mismatch (409), stale seq (409), gap timeout, lost-event late copy, 30 concurrent requests on one account (`go test -race`), many sessions in parallel.
6. Validation tests: every error code in §2.
7. Load smoke test: 30 concurrent requests, several sessions, under the 8 s limit on the smallest instance.
Never hard-code Night 0 answers; hidden nights use different rules, accounts and thresholds.

## 12. Deployment

Multi-stage `Dockerfile` (golang -> distroless/alpine), listen on `$PORT` (default 8080), HTTPS terminated by the platform. Single instance only (state is in memory). Avoid hosting that sleeps when idle — the service must stay up until 12 Dec 10:00 PM. Verify `/health` from outside and run the Night 0 replay against the DEPLOYED URL before submitting.

## 13. Working agreement for the agent

- Work in phases and keep `main` always green: (1) skeleton+validation+/health, (2) sequencer + pipeline with hard-coded Night 0 compiled rules in tests, (3) full history/features/facts, (4) LLM compiler + cache + validator, (5) verdicts/freeze/capacity polish, (6) deploy, (7) optional Postgres write-behind.
- Before writing code for a feature, quote the relevant spec sentence in a comment. If something is unclear, add it to §9 instead of guessing silently.
- Commit small and often. Don't refactor working code in the last hour.
- Do not add features, fraud checks, or "improvements" beyond the spec. Do not change response field names or enum spellings (UPPER_SNAKE_CASE exactly).