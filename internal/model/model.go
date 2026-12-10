// Package model holds the wire types of the Night Watch API.
//
// Problem Statement §7: every request is one JSON object, an envelope every
// event has plus the fields of its type.
package model

import "time"

// Location is the fixed Bangladesh Standard Time zone.
//
// Agent.md §1: all time in time.Time with a fixed +06:00 location.
var Location = time.FixedZone("BST", 6*3600)

// Event types. Problem Statement §7.3.
const (
	TypeSessionStart  = "SESSION_START"
	TypeSessionEnd    = "SESSION_END"
	TypeRulesUpdate   = "RULES_UPDATE"
	TypeLogin         = "LOGIN"
	TypeSimSwap       = "SIM_SWAP"
	TypeDeviceChange  = "DEVICE_CHANGE"
	TypePasswordReset = "PASSWORD_RESET"
	TypeBeneficiary   = "BENEFICIARY_ADD"
	TypeTransfer      = "TRANSFER"
	TypeMFSCashout    = "MFS_CASHOUT"
	TypeCardTxn       = "CARD_TXN"
	TypeBillPay       = "BILL_PAY"
	TypeSalaryCredit  = "SALARY_CREDIT"
	TypeRemittanceIn  = "REMITTANCE_IN"
	TypeVerdict       = "ANALYST_VERDICT"
)

// EventTypes is the set of known event types.
var EventTypes = map[string]bool{
	TypeSessionStart:  true,
	TypeSessionEnd:    true,
	TypeRulesUpdate:   true,
	TypeLogin:         true,
	TypeSimSwap:       true,
	TypeDeviceChange:  true,
	TypePasswordReset: true,
	TypeBeneficiary:   true,
	TypeTransfer:      true,
	TypeMFSCashout:    true,
	TypeCardTxn:       true,
	TypeBillPay:       true,
	TypeSalaryCredit:  true,
	TypeRemittanceIn:  true,
	TypeVerdict:       true,
}

// Rails. Problem Statement §7.4.
const (
	RailNPSB     = "NPSB"
	RailBEFTN    = "BEFTN"
	RailRTGS     = "RTGS"
	RailINTERNAL = "INTERNAL"
)

// Rails is the set of known transfer rails.
var Rails = map[string]bool{
	RailNPSB:     true,
	RailBEFTN:    true,
	RailRTGS:     true,
	RailINTERNAL: true,
}

// Entry modes. Problem Statement §7.4.
const (
	EntryOnline = "ONLINE"
	EntryPOS    = "POS"
)

// EntryModes is the set of known card entry modes.
var EntryModes = map[string]bool{
	EntryOnline: true,
	EntryPOS:    true,
}

// Customer segments. Problem Statement §7.5.
const (
	SegmentStudent     = "STUDENT"
	SegmentSalaried    = "SALARIED"
	SegmentBusiness    = "BUSINESS"
	SegmentElderly     = "ELDERLY"
	SegmentExpatFamily = "EXPAT_FAMILY"
	SegmentGeneral     = "GENERAL"
)

// Segments is the set of known customer segments.
var Segments = map[string]bool{
	SegmentStudent:     true,
	SegmentSalaried:    true,
	SegmentBusiness:    true,
	SegmentElderly:     true,
	SegmentExpatFamily: true,
	SegmentGeneral:     true,
}

// Age bands. Problem Statement §7.5.
const (
	AgeBand18to25 = "18-25"
	AgeBand26to35 = "26-35"
	AgeBand36to45 = "36-45"
	AgeBand46to59 = "46-59"
	AgeBand60plus = "60+"
)

// AgeBands is the set of known customer age bands.
var AgeBands = map[string]bool{
	AgeBand18to25: true,
	AgeBand26to35: true,
	AgeBand36to45: true,
	AgeBand46to59: true,
	AgeBand60plus: true,
}

// Verdicts. Problem Statement §8.3 / §10.4.
const (
	VerdictFraud = "FRAUD"
	VerdictLegit = "LEGIT"
)

// Verdicts is the set of known analyst verdicts.
var Verdicts = map[string]bool{
	VerdictFraud: true,
	VerdictLegit: true,
}

// Decisions. Problem Statement §8.2.
const (
	DecisionApprove = "APPROVE"
	DecisionHold    = "HOLD"
	DecisionDecline = "DECLINE"
	DecisionACK     = "ACK"
)

// Reason codes. Problem Statement §8.3.
const (
	ReasonAccountTakeover      = "ACCOUNT_TAKEOVER"
	ReasonMuleActivity         = "MULE_ACTIVITY"
	ReasonSocialEngineering    = "SOCIAL_ENGINEERING_SCAM"
	ReasonCardTesting          = "CARD_TESTING"
	ReasonDormantReactivation  = "DORMANT_REACTIVATION"
	ReasonNone                 = "NONE"
	ReasonAccountFrozen        = "ACCOUNT_FROZEN"
	ReasonInsufficientFunds    = "INSUFFICIENT_FUNDS"
	ReasonHoldCapacityExceeded = "HOLD_CAPACITY_EXCEEDED"
)

// Action type. Problem Statement §8.2.
const ActionFreeze = "FREEZE"

// Customer is the customer block repeated on every event.
//
// Problem Statement §7.5: a customer's profile never changes within a night.
type Customer struct {
	ID             string `json:"id"`
	Segment        string `json:"segment"`
	AgeBand        string `json:"age_band"`
	AccountAgeDays int64  `json:"account_age_days"`
	LastActiveDays int64  `json:"last_active_days"`
	AvgMonthlyOut  int64  `json:"avg_monthly_out"`
	HomeGeo        string `json:"home_geo"`
}

// Counterparty is the payee block of a TRANSFER.
//
// Problem Statement §7.6: first_seen is required but may be null.
type Counterparty struct {
	AccountID string  `json:"account_id"`
	Bank      string  `json:"bank"`
	Name      string  `json:"name"`
	FirstSeen *string `json:"first_seen"`
}

// Beneficiary is the payee block of a BENEFICIARY_ADD.
type Beneficiary struct {
	AccountID string `json:"account_id"`
	Bank      string `json:"bank"`
	Name      string `json:"name"`
}

// Merchant is the merchant block of a CARD_TXN.
type Merchant struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Country  string `json:"country"`
}

// Account is one entry of config.accounts. Problem Statement §7.7.
type Account struct {
	AccountID  string `json:"account_id"`
	CustomerID string `json:"customer_id"`
	Balance    int64  `json:"balance"`
}

// Config is the session configuration of a SESSION_START. Problem Statement §7.7.
type Config struct {
	NightStart          string    `json:"night_start"`
	NightEnd            string    `json:"night_end"`
	HoldCapacityPerHour int64     `json:"hold_capacity_per_hour"`
	GapTimeoutMS        int64     `json:"gap_timeout_ms"`
	Accounts            []Account `json:"accounts"`
	Rules               *Ruleset  `json:"rules"`
}

// Ruleset is the ruleset of a SESSION_START or RULES_UPDATE.
//
// Problem Statement §9: only version, default and each rule's id, priority and
// enabled arrive as JSON; the condition, outcome and stop flag arrive as text.
type Ruleset struct {
	Version string      `json:"version"`
	Default RuleOutcome `json:"default"`
	Rules   []Rule      `json:"rules"`
}

// Rule is one spoken rule of a ruleset.
type Rule struct {
	ID       string `json:"id"`
	Priority int64  `json:"priority"`
	Enabled  bool   `json:"enabled"`
	Text     string `json:"text"`
}

// RuleOutcome is the default outcome of a ruleset.
type RuleOutcome struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// Event is the envelope plus the type-specific fields, in typed form.
//
// Unknown extra fields are ignored (Problem Statement §7.1), and each
// type-specific block is a pointer so a missing block stays distinguishable
// from a present one.
type Event struct {
	SessionID  string    `json:"session_id"`
	Seq        int64     `json:"seq"`
	Type       string    `json:"type"`
	TS         time.Time `json:"ts"`
	ReceivedAt time.Time `json:"received_at"`

	Customer *Customer `json:"customer,omitempty"`

	// TRANSFER / MFS_CASHOUT / CARD_TXN / BILL_PAY / SALARY_CREDIT / REMITTANCE_IN
	AccountID string `json:"account_id,omitempty"`
	Amount    int64  `json:"amount,omitempty"`

	// TRANSFER
	Rail         string        `json:"rail,omitempty"`
	DeviceID     string        `json:"device_id,omitempty"`
	Geo          string        `json:"geo,omitempty"`
	Counterparty *Counterparty `json:"counterparty,omitempty"`
	Memo         *string       `json:"memo,omitempty"`

	// MFS_CASHOUT
	AgentID string `json:"agent_id,omitempty"`

	// CARD_TXN
	CardID    string    `json:"card_id,omitempty"`
	Merchant  *Merchant `json:"merchant,omitempty"`
	EntryMode string    `json:"entry_mode,omitempty"`

	// BILL_PAY
	BillerCategory string `json:"biller_category,omitempty"`

	// SALARY_CREDIT
	Source string `json:"source,omitempty"`

	// REMITTANCE_IN
	SourceCountry string `json:"source_country,omitempty"`

	// LOGIN
	Success *bool `json:"success,omitempty"`

	// DEVICE_CHANGE
	OldDeviceID string `json:"old_device_id,omitempty"`
	NewDeviceID string `json:"new_device_id,omitempty"`

	// PASSWORD_RESET
	Method string `json:"method,omitempty"`

	// BENEFICIARY_ADD
	Beneficiary *Beneficiary `json:"beneficiary,omitempty"`

	// ANALYST_VERDICT
	RefSeq  int64  `json:"ref_seq,omitempty"`
	Verdict string `json:"verdict,omitempty"`

	// SESSION_START
	Config *Config `json:"config,omitempty"`

	// RULES_UPDATE
	Rules *Ruleset `json:"rules,omitempty"`
}

// IsMoneyOut reports whether the event takes money out of an account.
//
// Problem Statement §10.1: every event type that carries an amount other than
// SALARY_CREDIT and REMITTANCE_IN is a money-out event.
func (e *Event) IsMoneyOut() bool {
	switch e.Type {
	case TypeTransfer, TypeMFSCashout, TypeCardTxn, TypeBillPay:
		return true
	default:
		return false
	}
}

// IsMoneyIn reports whether the event brings money into an account.
func (e *Event) IsMoneyIn() bool {
	switch e.Type {
	case TypeSalaryCredit, TypeRemittanceIn:
		return true
	default:
		return false
	}
}

// IsMoney reports whether the event is a money event of either kind.
func (e *Event) IsMoney() bool { return e.IsMoneyIn() || e.IsMoneyOut() }

// Response is the answer body. Problem Statement §8.1.
type Response struct {
	Decision     string         `json:"decision"`
	ReasonCodes  []string       `json:"reason_codes"`
	MatchedRules []string       `json:"matched_rules"`
	Actions      []Action       `json:"actions"`
	BalanceAfter *int64         `json:"balance_after,omitempty"`
	Facts        map[string]any `json:"facts,omitempty"`
	Explanation  string         `json:"explanation,omitempty"`
}

// Action is a side effect the bank takes. Problem Statement §8.2.
type Action struct {
	Type      string `json:"type"`
	AccountID string `json:"account_id"`
}
