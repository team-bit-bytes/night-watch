package history

import (
	"time"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Value is a feature value, or missing.
//
// A feature is missing when the current event has no value at the feature's
// key, or when a max-style feature has no matching event.
type Value struct {
	Kind ValueKind
	Int  int64
	Str  string
	Bool bool
	// Has says whether the value is present.
	Has bool
}

// ValueKind is the type of a feature value.
type ValueKind int

const (
	// KindInt is an integer feature.
	KindInt ValueKind = iota
	// KindString is a string feature.
	KindString
	// KindBool is a boolean feature.
	KindBool
)

// Int builds an integer value.
func Int(i int64) Value { return Value{Kind: KindInt, Int: i, Has: true} }

// Str builds a string value.
func Str(s string) Value { return Value{Kind: KindString, Str: s, Has: true} }

// Bool builds a boolean value.
func Bool(b bool) Value { return Value{Kind: KindBool, Bool: b, Has: true} }

// Missing is a missing feature value.
var Missing = Value{}

// Context is what the feature computation needs besides the history.
//
// The built-in facts need the state of the night, and the counterparty facts
// need the ledger.
type Context struct {
	// Counter is the counter over the history of the night.
	Counter *Counter
	// Event is the current event.
	Event *model.Event
	// Balance is the available balance just before the event.
	Balance int64
	// ConfirmedFraud reports whether a payee is a confirmed fraudster.
	ConfirmedFraud func(payeeAccountID string) bool
	// BeneficiaryAddedAt returns when the customer last added the payee as
	// a beneficiary, and whether they ever did.
	BeneficiaryAddedAt func(payeeAccountID string) (time.Time, bool)
	// Location is the Dhaka clock.
	Location *time.Location
}

// Compute returns the value of a feature keyword.
//
// Rule Language §2: every feature of the table, and nothing else.
func Compute(name string, ctx *Context) Value {
	c := ctx.Counter

	switch name {
	// The outgoing payment family.
	case "f.out_count_10m":
		return countOr(c.Count(OutTypes, KeyAccount, 10, false))
	case "f.out_count_15m":
		return countOr(c.Count(OutTypes, KeyAccount, 15, false))
	case "f.out_count_20m":
		return countOr(c.Count(OutTypes, KeyAccount, 20, false))
	case "f.out_count_25m":
		return countOr(c.Count(OutTypes, KeyAccount, 25, false))
	case "f.out_count_30m":
		return countOr(c.Count(OutTypes, KeyAccount, 30, false))
	case "f.out_cnt_60m":
		return countOr(c.Count(OutTypes, KeyAccount, 60, false))
	case "f.out_sum_15m":
		return countOr(c.Sum(OutTypes, KeyAccount, 15, false))
	case "f.out_sum_30m":
		return countOr(c.Sum(OutTypes, KeyAccount, 30, false))
	case "f.out_sum_60m":
		return countOr(c.Sum(OutTypes, KeyAccount, 60, false))
	case "f.out_sum_90m":
		return countOr(c.Sum(OutTypes, KeyAccount, 90, false))
	case "f.out_sum_30m_inc":
		return countOr(c.Sum(OutTypes, KeyAccount, 30, true))
	case "f.out_new_sum_90m":
		return countOr(c.SumWhere(TransferType, KeyAccount, 90, false, isNewCounterparty))

	case "f.tr_max_60m":
		return maxOr(c.Max(TransferType, KeyAccount, 60, false))
	case "f.bills_20m":
		return countOr(c.Count(BillType, KeyAccount, 20, false))
	case "f.cashouts_10m":
		return countOr(c.Count(MFSOutType, KeyAccount, 10, false))
	case "f.cash_count_60m":
		return countOr(c.Count(MFSOutType, KeyCustomer, 60, false))
	case "f.cash_max_45m":
		return maxOr(c.Max(MFSOutType, KeyAccount, 45, false))
	case "f.agents_90m":
		return countOr(c.DistinctCount(MFSOutType, KeyAccount, 90, true, func(ev *model.Event) (string, bool) {
			if ev.AgentID == "" {
				return "", false
			}
			return ev.AgentID, true
		}))

	case "f.card_cnt_5m":
		return countOr(c.Count(CardType, KeyCard, 5, false))
	case "f.card_count_10m":
		return countOr(c.Count(CardType, KeyCard, 10, false))
	case "f.card_txn_15m":
		return countOr(c.Count(CardType, KeyCard, 15, false))
	case "f.card_30m":
		return countOr(c.Count(CardType, KeyCard, 30, false))
	case "f.small_card_10m":
		return countOr(c.CountWhere(CardType, KeyCard, 10, false, func(ev *model.Event) bool {
			return ev.IsMoney() && ev.Amount <= 100
		}))
	case "f.card_max_30m":
		return maxOr(c.Max(CardType, KeyCard, 30, false))
	case "f.card_max_120m":
		return maxOr(c.Max(CardType, KeyCard, 120, true))

	case "f.cp_senders_30m":
		return countOr(c.DistinctCount(TransferType, KeyCounterparty, 30, true, func(ev *model.Event) (string, bool) {
			return ev.AccountID, ev.AccountID != ""
		}))
	case "f.senders_15m":
		return countOr(c.DistinctCount(TransferType, KeyCounterparty, 15, true, func(ev *model.Event) (string, bool) {
			return ev.AccountID, ev.AccountID != ""
		}))
	case "f.senders_to_cp_60m":
		return countOr(c.DistinctCount(TransferType, KeyCounterparty, 60, true, func(ev *model.Event) (string, bool) {
			return ev.AccountID, ev.AccountID != ""
		}))
	case "f.payers_60m":
		return countOr(c.DistinctCount(TransferType, KeyCounterparty, 60, false, func(ev *model.Event) (string, bool) {
			return ev.AccountID, ev.AccountID != ""
		}))

	case "f.cust_amt_60m":
		return countOr(c.Sum(TransferLoginTypes, KeyCustomer, 60, false))
	case "f.dev_big_60m":
		return countOr(c.CountWhere(TransferMFSOutTypes, KeyDevice, 60, false, func(ev *model.Event) bool {
			return ev.IsMoney() && ev.Amount >= 10000
		}))
	case "f.dev_fail_30m":
		return countOr(c.CountWhere(LoginType, KeyDevice, 30, false, func(ev *model.Event) bool {
			return ev.Success != nil && !*ev.Success
		}))
	case "f.dev_people_60m":
		return countOr(c.DistinctCount(LoginTransferTypes, KeyDevice, 60, false, func(ev *model.Event) (string, bool) {
			if ev.Customer == nil || ev.Customer.ID == "" {
				return "", false
			}
			return ev.Customer.ID, true
		}))
	case "f.devices_60m":
		return countOr(c.DistinctCount(LoginType, KeyCustomer, 60, false, func(ev *model.Event) (string, bool) {
			if ev.DeviceID == "" {
				return "", false
			}
			return ev.DeviceID, true
		}))

	case "f.failed_25m":
		return countOr(c.CountWhere(LoginType, KeyCustomer, 25, false, failedLogin))
	case "f.failed_logins_20m":
		return countOr(c.CountWhere(LoginType, KeyCustomer, 20, false, failedLogin))
	case "f.failed_logins_30m":
		return countOr(c.CountWhere(LoginType, KeyCustomer, 30, false, failedLogin))
	case "f.failed_logins_45m":
		return countOr(c.CountWhere(LoginType, KeyCustomer, 45, false, failedLogin))
	case "f.failed_logins_60m":
		return countOr(c.CountWhere(LoginType, KeyCustomer, 60, false, failedLogin))

	case "f.last_memo":
		return strOr(c.LastValue(TransferType, KeyAccount, func(ev *model.Event) (string, bool) {
			if ev.Memo == nil {
				return "", false
			}
			return *ev.Memo, true
		}))
	case "f.last_out_memo":
		return strOr(c.LastValue(OutTypes, KeyAccount, func(ev *model.Event) (string, bool) {
			if ev.Memo == nil {
				return "", false
			}
			return *ev.Memo, true
		}))
	case "f.last_reset_method":
		return strOr(c.LastValue(ResetType, KeyCustomer, func(ev *model.Event) (string, bool) {
			if ev.Method == "" {
				return "", false
			}
			return ev.Method, true
		}))
	case "f.new_device":
		return strOr(c.LastValue(DeviceChangeType, KeyCustomer, func(ev *model.Event) (string, bool) {
			if ev.NewDeviceID == "" {
				return "", false
			}
			return ev.NewDeviceID, true
		}))

	case "f.mins_since_sim_swap":
		return countOr(c.MinutesSince(SimSwapType, KeyCustomer, nil))
	case "f.mins_since_device_change":
		return countOr(c.MinutesSince(DeviceChangeType, KeyCustomer, nil))
	case "f.mins_since_reset":
		return countOr(c.MinutesSince(ResetType, KeyCustomer, nil))
	case "f.mins_since_fail":
		return countOr(c.MinutesSince(LoginType, KeyCustomer, failedLogin))
	case "f.mins_since_login":
		return countOr(c.MinutesSince(LoginType, KeyCustomer, func(ev *model.Event) bool {
			return ev.Success != nil && *ev.Success
		}))
	case "f.mins_since_out":
		return countOr(c.MinutesSince(OutTypes, KeyAccount, nil))
	}

	return Missing
}

// failedLogin reports whether a login failed.
func failedLogin(e *model.Event) bool {
	return e.Success != nil && !*e.Success
}

// isNewCounterparty reports whether the payee of a transfer is new.
//
// Rule Language §2: f.out_new_sum_90m sums the transfers whose
// event.counterparty.first_seen is missing or null.
func isNewCounterparty(e *model.Event) bool {
	return e.Counterparty == nil || e.Counterparty.FirstSeen == nil
}

// countOr turns an optional count into a value.
//
// Rule Language §2: a count feature is 0 if nothing counts, but missing when
// the current event has no value at the key.
func countOr(v int64, ok bool) Value {
	if !ok {
		return Missing
	}
	return Int(v)
}

// maxOr turns an optional maximum into a value.
//
// Rule Language §2: a max feature is missing if there is no matching event.
func maxOr(v int64, ok bool) Value {
	if !ok {
		return Missing
	}
	return Int(v)
}

// strOr turns an optional string into a value.
func strOr(v string, ok bool) Value {
	if !ok {
		return Missing
	}
	return Str(v)
}
