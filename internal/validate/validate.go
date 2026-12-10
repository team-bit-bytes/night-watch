// Package validate turns a raw decoded event into a typed event or an error.
//
// Agent.md §2: decode with json.Decoder + UseNumber() into map[string]any first
// (to tell missing/null/wrong type apart and to reject 15.5 or "15" as amount),
// then into typed structs.
//
// Problem Statement §8.4: each invalid test event has exactly one problem, so
// check order only matters for sanity. An invalid event changes no state, is
// not stored, and does not take its seq's turn.
package validate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Raw is a decoded request body: the JSON object as a generic map.
type Raw map[string]any

// Decode reads the request body into a Raw.
//
// Problem Statement §8.4: MALFORMED_JSON when the body is not valid JSON, or
// not a JSON object.
func Decode(body []byte) (Raw, *apierr.Error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	// UseNumber keeps numbers as json.Number, so 15.5 and "15" stay
	// distinguishable from the integer 15.
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, apierr.New(apierr.CodeMalformedJSON)
	}
	// Reject trailing content after the first JSON value.
	if dec.More() {
		return nil, apierr.New(apierr.CodeMalformedJSON)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, apierr.New(apierr.CodeMalformedJSON)
	}
	return Raw(obj), nil
}

// Event validates a raw body and returns the typed event.
//
// The returned error carries the HTTP status and code of the first problem
// found; the caller maps it to {"error": CODE}.
func Event(raw Raw) (*model.Event, *apierr.Error) {
	e := &model.Event{}

	if err := requiredString(raw, "session_id", &e.SessionID); err != nil {
		return nil, err
	}
	if err := requiredInt(raw, "seq", &e.Seq); err != nil {
		return nil, err
	}
	// A seq is the event's place in the night, 1..N. Problem Statement §7.2.
	if e.Seq <= 0 {
		return nil, apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredString(raw, "type", &e.Type); err != nil {
		return nil, err
	}
	if !model.EventTypes[e.Type] {
		return nil, apierr.New(apierr.CodeUnknownType)
	}
	if err := requiredTimestamp(raw, "ts", &e.TS); err != nil {
		return nil, err
	}
	// received_at is present but never used by any rule or step.
	if err := requiredTimestamp(raw, "received_at", &e.ReceivedAt); err != nil {
		return nil, err
	}

	if err := validateTypeFields(raw, e); err != nil {
		return nil, err
	}
	return e, nil
}

// validateTypeFields validates the fields that belong to the event's type.
//
// Problem Statement §7.3: every listed field is required, except memo, which
// may be absent or null.
func validateTypeFields(raw Raw, e *model.Event) *apierr.Error {
	switch e.Type {
	case model.TypeSessionStart:
		return validateSessionStart(raw, e)
	case model.TypeRulesUpdate:
		return validateRuleset(raw, e)
	case model.TypeLogin:
		return validateLogin(raw, e)
	case model.TypeSimSwap:
		return validateSimSwap(raw, e)
	case model.TypeDeviceChange:
		return validateDeviceChange(raw, e)
	case model.TypePasswordReset:
		return validatePasswordReset(raw, e)
	case model.TypeBeneficiary:
		return validateBeneficiary(raw, e)
	case model.TypeTransfer:
		return validateTransfer(raw, e)
	case model.TypeMFSCashout:
		return validateMFSCashout(raw, e)
	case model.TypeCardTxn:
		return validateCardTxn(raw, e)
	case model.TypeBillPay:
		return validateBillPay(raw, e)
	case model.TypeSalaryCredit:
		return validateSalaryCredit(raw, e)
	case model.TypeRemittanceIn:
		return validateRemittanceIn(raw, e)
	case model.TypeVerdict:
		return validateVerdict(raw, e)
	case model.TypeSessionEnd:
		return nil
	}
	return apierr.New(apierr.CodeUnknownType)
}

func validateSessionStart(raw Raw, e *model.Event) *apierr.Error {
	cfgRaw, ok := raw["config"]
	if !ok || cfgRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	cfgMap, ok := cfgRaw.(map[string]any)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	cfg := &model.Config{}
	if err := requiredTimestampString(cfgMap, "night_start", &cfg.NightStart); err != nil {
		return err
	}
	if err := requiredTimestampString(cfgMap, "night_end", &cfg.NightEnd); err != nil {
		return err
	}
	if err := requiredInt(cfgMap, "hold_capacity_per_hour", &cfg.HoldCapacityPerHour); err != nil {
		return err
	}
	if err := requiredInt(cfgMap, "gap_timeout_ms", &cfg.GapTimeoutMS); err != nil {
		return err
	}
	if cfg.HoldCapacityPerHour < 0 || cfg.GapTimeoutMS <= 0 {
		return apierr.New(apierr.CodeInvalidField)
	}

	accountsRaw, ok := cfgMap["accounts"]
	if !ok || accountsRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	accountsList, ok := accountsRaw.([]any)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	for _, item := range accountsList {
		accMap, ok := item.(map[string]any)
		if !ok {
			return apierr.New(apierr.CodeInvalidField)
		}
		acc := model.Account{}
		if err := requiredString(accMap, "account_id", &acc.AccountID); err != nil {
			return err
		}
		if err := requiredString(accMap, "customer_id", &acc.CustomerID); err != nil {
			return err
		}
		if err := requiredInt(accMap, "balance", &acc.Balance); err != nil {
			return err
		}
		if acc.Balance < 0 {
			return apierr.New(apierr.CodeInvalidField)
		}
		cfg.Accounts = append(cfg.Accounts, acc)
	}

	rulesRaw, ok := cfgMap["rules"]
	if !ok || rulesRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	rules, err := parseRuleset(rulesRaw)
	if err != nil {
		return err
	}
	cfg.Rules = rules
	e.Config = cfg
	return nil
}

func validateRuleset(raw Raw, e *model.Event) *apierr.Error {
	rulesRaw, ok := raw["rules"]
	if !ok || rulesRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	rules, err := parseRuleset(rulesRaw)
	if err != nil {
		return err
	}
	e.Rules = rules
	return nil
}

// parseRuleset reads the JSON parts of a ruleset.
//
// Problem Statement §9: only version, default and each rule's id, priority
// and enabled are JSON; the rest of a rule arrives as English text.
// Rule Language §1.1: rulesets from the grader are always well-formed, so
// this only checks the shape that a missing field would break.
func parseRuleset(v any) (*model.Ruleset, *apierr.Error) {
	rMap, ok := v.(map[string]any)
	if !ok {
		return nil, apierr.New(apierr.CodeInvalidField)
	}
	rs := &model.Ruleset{}
	if err := requiredString(rMap, "version", &rs.Version); err != nil {
		return nil, err
	}
	defRaw, ok := rMap["default"]
	if !ok || defRaw == nil {
		return nil, apierr.New(apierr.CodeMissingField)
	}
	defMap, ok := defRaw.(map[string]any)
	if !ok {
		return nil, apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredString(defMap, "decision", &rs.Default.Decision); err != nil {
		return nil, err
	}
	if err := requiredString(defMap, "reason", &rs.Default.Reason); err != nil {
		return nil, err
	}
	if !validDecision(rs.Default.Decision) || !validReason(rs.Default.Reason) {
		return nil, apierr.New(apierr.CodeInvalidField)
	}

	rulesRaw, ok := rMap["rules"]
	if !ok || rulesRaw == nil {
		return nil, apierr.New(apierr.CodeMissingField)
	}
	rulesList, ok := rulesRaw.([]any)
	if !ok {
		return nil, apierr.New(apierr.CodeInvalidField)
	}
	for _, item := range rulesList {
		ruleMap, ok := item.(map[string]any)
		if !ok {
			return nil, apierr.New(apierr.CodeInvalidField)
		}
		rule := model.Rule{}
		if err := requiredString(ruleMap, "id", &rule.ID); err != nil {
			return nil, err
		}
		if err := requiredInt(ruleMap, "priority", &rule.Priority); err != nil {
			return nil, err
		}
		enabledRaw, ok := ruleMap["enabled"]
		if !ok || enabledRaw == nil {
			return nil, apierr.New(apierr.CodeMissingField)
		}
		enabled, ok := enabledRaw.(bool)
		if !ok {
			return nil, apierr.New(apierr.CodeInvalidField)
		}
		rule.Enabled = enabled
		if err := requiredString(ruleMap, "text", &rule.Text); err != nil {
			return nil, err
		}
		rs.Rules = append(rs.Rules, rule)
	}
	return rs, nil
}

func validateLogin(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "device_id", &e.DeviceID); err != nil {
		return err
	}
	if err := requiredString(raw, "geo", &e.Geo); err != nil {
		return err
	}
	successRaw, ok := raw["success"]
	if !ok || successRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	success, ok := successRaw.(bool)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	e.Success = &success
	return nil
}

func validateSimSwap(raw Raw, e *model.Event) *apierr.Error {
	return validateCustomer(raw, e)
}

func validateDeviceChange(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "old_device_id", &e.OldDeviceID); err != nil {
		return err
	}
	return requiredString(raw, "new_device_id", &e.NewDeviceID)
}

func validatePasswordReset(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "device_id", &e.DeviceID); err != nil {
		return err
	}
	return requiredString(raw, "method", &e.Method)
}

func validateBeneficiary(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	bRaw, ok := raw["beneficiary"]
	if !ok || bRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	bMap, ok := bRaw.(map[string]any)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	b := &model.Beneficiary{}
	if err := requiredString(bMap, "account_id", &b.AccountID); err != nil {
		return err
	}
	if err := requiredString(bMap, "bank", &b.Bank); err != nil {
		return err
	}
	if err := requiredString(bMap, "name", &b.Name); err != nil {
		return err
	}
	e.Beneficiary = b
	return nil
}

func validateTransfer(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "account_id", &e.AccountID); err != nil {
		return err
	}
	if err := requiredAmount(raw, &e.Amount); err != nil {
		return err
	}
	if err := requiredString(raw, "rail", &e.Rail); err != nil {
		return err
	}
	if !model.Rails[e.Rail] {
		return apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredString(raw, "device_id", &e.DeviceID); err != nil {
		return err
	}
	if err := requiredString(raw, "geo", &e.Geo); err != nil {
		return err
	}
	cpRaw, ok := raw["counterparty"]
	if !ok || cpRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	cpMap, ok := cpRaw.(map[string]any)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	cp := &model.Counterparty{}
	if err := requiredString(cpMap, "account_id", &cp.AccountID); err != nil {
		return err
	}
	if err := requiredString(cpMap, "bank", &cp.Bank); err != nil {
		return err
	}
	if err := requiredString(cpMap, "name", &cp.Name); err != nil {
		return err
	}
	// Problem Statement §7.6: first_seen is required but may be null.
	fsRaw, ok := cpMap["first_seen"]
	if !ok {
		return apierr.New(apierr.CodeMissingField)
	}
	if fsRaw != nil {
		fs, ok := fsRaw.(string)
		if !ok {
			return apierr.New(apierr.CodeInvalidField)
		}
		cp.FirstSeen = &fs
	}
	e.Counterparty = cp
	e.Memo = optionalString(raw, "memo")
	return nil
}

func validateMFSCashout(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "account_id", &e.AccountID); err != nil {
		return err
	}
	if err := requiredAmount(raw, &e.Amount); err != nil {
		return err
	}
	if err := requiredString(raw, "agent_id", &e.AgentID); err != nil {
		return err
	}
	if err := requiredString(raw, "geo", &e.Geo); err != nil {
		return err
	}
	e.Memo = optionalString(raw, "memo")
	return nil
}

func validateCardTxn(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "account_id", &e.AccountID); err != nil {
		return err
	}
	if err := requiredAmount(raw, &e.Amount); err != nil {
		return err
	}
	if err := requiredString(raw, "card_id", &e.CardID); err != nil {
		return err
	}
	mRaw, ok := raw["merchant"]
	if !ok || mRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	mMap, ok := mRaw.(map[string]any)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	m := &model.Merchant{}
	if err := requiredString(mMap, "id", &m.ID); err != nil {
		return err
	}
	if err := requiredString(mMap, "category", &m.Category); err != nil {
		return err
	}
	if err := requiredString(mMap, "country", &m.Country); err != nil {
		return err
	}
	e.Merchant = m
	if err := requiredString(raw, "entry_mode", &e.EntryMode); err != nil {
		return err
	}
	if !model.EntryModes[e.EntryMode] {
		return apierr.New(apierr.CodeInvalidField)
	}
	return nil
}

func validateBillPay(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "account_id", &e.AccountID); err != nil {
		return err
	}
	if err := requiredAmount(raw, &e.Amount); err != nil {
		return err
	}
	return requiredString(raw, "biller_category", &e.BillerCategory)
}

func validateSalaryCredit(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "account_id", &e.AccountID); err != nil {
		return err
	}
	if err := requiredAmount(raw, &e.Amount); err != nil {
		return err
	}
	return requiredString(raw, "source", &e.Source)
}

func validateRemittanceIn(raw Raw, e *model.Event) *apierr.Error {
	if err := validateCustomer(raw, e); err != nil {
		return err
	}
	if err := requiredString(raw, "account_id", &e.AccountID); err != nil {
		return err
	}
	if err := requiredAmount(raw, &e.Amount); err != nil {
		return err
	}
	return requiredString(raw, "source_country", &e.SourceCountry)
}

func validateVerdict(raw Raw, e *model.Event) *apierr.Error {
	if err := requiredInt(raw, "ref_seq", &e.RefSeq); err != nil {
		return err
	}
	if e.RefSeq <= 0 {
		return apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredString(raw, "verdict", &e.Verdict); err != nil {
		return err
	}
	if !model.Verdicts[e.Verdict] {
		return apierr.New(apierr.CodeInvalidField)
	}
	return nil
}

// validateCustomer reads the customer block.
//
// Problem Statement §7.5: the block has a fixed set of fields.
func validateCustomer(raw Raw, e *model.Event) *apierr.Error {
	cRaw, ok := raw["customer"]
	if !ok || cRaw == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	cMap, ok := cRaw.(map[string]any)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	c := &model.Customer{}
	if err := requiredString(cMap, "id", &c.ID); err != nil {
		return err
	}
	if err := requiredString(cMap, "segment", &c.Segment); err != nil {
		return err
	}
	if !model.Segments[c.Segment] {
		return apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredString(cMap, "age_band", &c.AgeBand); err != nil {
		return err
	}
	if !model.AgeBands[c.AgeBand] {
		return apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredInt(cMap, "account_age_days", &c.AccountAgeDays); err != nil {
		return err
	}
	if err := requiredInt(cMap, "last_active_days", &c.LastActiveDays); err != nil {
		return err
	}
	if err := requiredInt(cMap, "avg_monthly_out", &c.AvgMonthlyOut); err != nil {
		return err
	}
	if c.AvgMonthlyOut < 0 {
		return apierr.New(apierr.CodeInvalidField)
	}
	if err := requiredString(cMap, "home_geo", &c.HomeGeo); err != nil {
		return err
	}
	e.Customer = c
	return nil
}

// requiredString reads a required string field.
//
// Problem Statement §8.4: a required field absent, or present with the value
// null, is MISSING_FIELD; a wrong type is INVALID_FIELD.
func requiredString(raw Raw, key string, dst *string) *apierr.Error {
	v, ok := raw[key]
	if !ok || v == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	s, ok := v.(string)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	*dst = s
	return nil
}

// optionalString reads an optional string field. Absent or null gives nil.
func optionalString(raw Raw, key string) *string {
	v, ok := raw[key]
	if !ok || v == nil {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return nil
	}
	return &s
}

// requiredInt reads a required integer field.
//
// Problem Statement §8.4: a non-integer amount is INVALID_FIELD. json.Number
// lets us tell 15 from 15.5 and from "15".
func requiredInt(raw Raw, key string, dst *int64) *apierr.Error {
	v, ok := raw[key]
	if !ok || v == nil {
		return apierr.New(apierr.CodeMissingField)
	}
	n, ok := v.(json.Number)
	if !ok {
		return apierr.New(apierr.CodeInvalidField)
	}
	i, err := n.Int64()
	if err != nil {
		return apierr.New(apierr.CodeInvalidField)
	}
	*dst = i
	return nil
}

// requiredAmount reads a required amount.
//
// Problem Statement §7.4: amount is a positive whole number of Taka.
func requiredAmount(raw Raw, dst *int64) *apierr.Error {
	if err := requiredInt(raw, "amount", dst); err != nil {
		return err
	}
	if *dst <= 0 {
		return apierr.New(apierr.CodeInvalidField)
	}
	return nil
}

// requiredTimestamp reads a required timestamp field.
//
// Problem Statement §7.2: timestamps are always sent as
// YYYY-MM-DDTHH:MM:SS+06:00, whole seconds, Bangladesh time.
func requiredTimestamp(raw Raw, key string, dst *time.Time) *apierr.Error {
	var s string
	if err := requiredString(raw, key, &s); err != nil {
		return err
	}
	t, err := ParseTimestamp(s)
	if err != nil {
		return apierr.New(apierr.CodeInvalidField)
	}
	*dst = t
	return nil
}

// requiredTimestampString reads a required timestamp, keeping the raw string.
//
// The session config keeps night_start and night_end as given.
func requiredTimestampString(raw Raw, key string, dst *string) *apierr.Error {
	var s string
	if err := requiredString(raw, key, &s); err != nil {
		return err
	}
	if _, err := ParseTimestamp(s); err != nil {
		return apierr.New(apierr.CodeInvalidField)
	}
	*dst = s
	return nil
}

// TimestampLayout is the exact layout of every timestamp in the API.
//
// Problem Statement §7.2: YYYY-MM-DDTHH:MM:SS+06:00.
const TimestampLayout = "2006-01-02T15:04:05-07:00"

// ParseTimestamp parses a timestamp of the API.
//
// Problem Statement §7.2: timestamps are always sent as
// YYYY-MM-DDTHH:MM:SS+06:00, whole seconds, Bangladesh time. The layout is
// fixed, so a missing offset or a different zone spelling is rejected.
//
// time.Parse is lenient about a fractional second after the seconds field, so
// the length is checked too: the format is exactly 25 characters.
func ParseTimestamp(s string) (time.Time, error) {
	if len(s) != len(TimestampLayout) {
		return time.Time{}, fmt.Errorf("invalid timestamp %q: wrong format", s)
	}
	t, err := time.Parse(TimestampLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timestamp %q: %w", s, err)
	}
	return t, nil
}

func validDecision(d string) bool {
	switch d {
	case model.DecisionApprove, model.DecisionHold, model.DecisionDecline:
		return true
	}
	return false
}

func validReason(r string) bool {
	switch r {
	case model.ReasonAccountTakeover, model.ReasonMuleActivity,
		model.ReasonSocialEngineering, model.ReasonCardTesting,
		model.ReasonDormantReactivation, model.ReasonNone:
		return true
	}
	return false
}
