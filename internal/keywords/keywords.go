// Package keywords holds the keyword table of Rule Language §2 as Go data.
//
// Agent.md §1: internal/keywords/ holds the keyword table as Go data (facts,
// features, event fields).
//
// Rule Language §2: every keyword a rule can use, and what it means. A rule
// can only use what this table defines. A keyword that is not in the table
// counts as missing.
package keywords

// Kind says what kind of fact a keyword is.
type Kind int

const (
	// KindEvent is a field of the current event, event.<path>.
	KindEvent Kind = iota
	// KindBuiltin is a built-in fact of the event.
	KindBuiltin
	// KindFeature is a value computed from the night's history.
	KindFeature
)

// Keyword is one row of the keyword table.
type Keyword struct {
	// Name is the keyword, as a rule reads it.
	Name string
	// Kind is what kind of fact it is.
	Kind Kind
	// Window is the number of minutes of a windowed feature, 0 when the
	// keyword has no window.
	Window int
	// EventTypes lists the event types a feature counts, empty for a
	// keyword that is not a filtered feature.
	EventTypes []string
}

// Event field keywords. Rule Language §2, "Event fields".
const (
	EventType                  = "event.type"
	EventAmount                = "event.amount"
	EventAccountID             = "event.account_id"
	EventCustomerID            = "event.customer.id"
	EventCustomerSegment       = "event.customer.segment"
	EventCustomerAgeBand       = "event.customer.age_band"
	EventCustomerAccountAge    = "event.customer.account_age_days"
	EventCustomerLastActive    = "event.customer.last_active_days"
	EventCustomerAvgMonthlyOut = "event.customer.avg_monthly_out"
	EventCustomerHomeGeo       = "event.customer.home_geo"
	EventGeo                   = "event.geo"
	EventDeviceID              = "event.device_id"
	EventRail                  = "event.rail"
	EventMemo                  = "event.memo"
	EventCounterpartyAccountID = "event.counterparty.account_id"
	EventCounterpartyBank      = "event.counterparty.bank"
	EventCounterpartyName      = "event.counterparty.name"
	EventCounterpartyFirstSeen = "event.counterparty.first_seen"
	EventAgentID               = "event.agent_id"
	EventCardID                = "event.card_id"
	EventMerchantID            = "event.merchant.id"
	EventMerchantCategory      = "event.merchant.category"
	EventMerchantCountry       = "event.merchant.country"
	EventEntryMode             = "event.entry_mode"
	EventBillerCategory        = "event.biller_category"
	EventSource                = "event.source"
	EventSourceCountry         = "event.source_country"
	EventSuccess               = "event.success"
	EventOldDeviceID           = "event.old_device_id"
	EventNewDeviceID           = "event.new_device_id"
	EventMethod                = "event.method"
	EventBeneficiaryAccountID  = "event.beneficiary.account_id"
	EventBeneficiaryBank       = "event.beneficiary.bank"
	EventBeneficiaryName       = "event.beneficiary.name"
	EventRefSeq                = "event.ref_seq"
	EventVerdict               = "event.verdict"
)

// Built-in fact keywords. Rule Language §2, "Built-in facts".
const (
	AccountBalance                   = "account.balance"
	TxnHour                          = "txn.hour"
	TxnGeoIsHome                     = "txn.geo_is_home"
	TxnAmountPct                     = "txn.amount_pct_of_monthly_avg"
	CounterpartyIsNew                = "counterparty.is_new"
	CounterpartyFirstSeenDays        = "counterparty.first_seen_days"
	CounterpartyConfirmedFraud       = "counterparty.confirmed_fraud"
	CounterpartyMinsSinceBeneficiary = "counterparty.mins_since_beneficiary_add"
)

// Feature keywords. Rule Language §2, "Features".
const (
	FeatureAgents90m             = "f.agents_90m"
	FeatureBills20m              = "f.bills_20m"
	FeatureCard30m               = "f.card_30m"
	FeatureCardCnt5m             = "f.card_cnt_5m"
	FeatureCardCount10m          = "f.card_count_10m"
	FeatureCardMax120m           = "f.card_max_120m"
	FeatureCardMax30m            = "f.card_max_30m"
	FeatureCardTxn15m            = "f.card_txn_15m"
	FeatureCashCount60m          = "f.cash_count_60m"
	FeatureCashMax45m            = "f.cash_max_45m"
	FeatureCashouts10m           = "f.cashouts_10m"
	FeatureCpSenders30m          = "f.cp_senders_30m"
	FeatureCustAmt60m            = "f.cust_amt_60m"
	FeatureDevBig60m             = "f.dev_big_60m"
	FeatureDevFail30m            = "f.dev_fail_30m"
	FeatureDevPeople60m          = "f.dev_people_60m"
	FeatureDevices60m            = "f.devices_60m"
	FeatureFailed25m             = "f.failed_25m"
	FeatureLastMemo              = "f.last_memo"
	FeatureLastOutMemo           = "f.last_out_memo"
	FeatureLastResetMethod       = "f.last_reset_method"
	FeatureMinsSinceDeviceChange = "f.mins_since_device_change"
	FeatureMinsSinceFail         = "f.mins_since_fail"
	FeatureMinsSinceLogin        = "f.mins_since_login"
	FeatureMinsSinceOut          = "f.mins_since_out"
	FeatureMinsSinceReset        = "f.mins_since_reset"
	FeatureMinsSinceSimSwap      = "f.mins_since_sim_swap"
	FeatureNewDevice             = "f.new_device"
	FeatureOutCnt60m             = "f.out_cnt_60m"
	FeatureOutNewSum90m          = "f.out_new_sum_90m"
	FeatureOutSum30mInc          = "f.out_sum_30m_inc"
	FeaturePayers60m             = "f.payers_60m"
	FeatureSenders15m            = "f.senders_15m"
	FeatureSendersToCp60m        = "f.senders_to_cp_60m"
	FeatureSmallCard10m          = "f.small_card_10m"
	FeatureTrMax60m              = "f.tr_max_60m"
)

// OutCountWindows are the windows of the f.out_count_{N}m family.
//
// Rule Language §2: N is 10, 15, 20, 25 or 30; no other window is defined.
var OutCountWindows = []int{10, 15, 20, 25, 30}

// OutSumWindows are the windows of the f.out_sum_{N}m family.
//
// Rule Language §2: N is 15, 30, 60 or 90; no other window is defined.
var OutSumWindows = []int{15, 30, 60, 90}

// FailedLoginWindows are the windows of the f.failed_logins_{N}m family.
//
// Rule Language §2: N is 20, 30, 45 or 60; no other window is defined.
var FailedLoginWindows = []int{20, 30, 45, 60}

// table is every keyword of the table, by name.
var table = map[string]Keyword{}

func register(k Keyword) {
	table[k.Name] = k
}

func init() {
	// Event fields.
	for _, name := range []string{
		EventType, EventAmount, EventAccountID, EventCustomerID,
		EventCustomerSegment, EventCustomerAgeBand, EventCustomerAccountAge,
		EventCustomerLastActive, EventCustomerAvgMonthlyOut, EventCustomerHomeGeo,
		EventGeo, EventDeviceID, EventRail, EventMemo,
		EventCounterpartyAccountID, EventCounterpartyBank, EventCounterpartyName,
		EventCounterpartyFirstSeen, EventAgentID, EventCardID, EventMerchantID,
		EventMerchantCategory, EventMerchantCountry, EventEntryMode,
		EventBillerCategory, EventSource, EventSourceCountry, EventSuccess,
		EventOldDeviceID, EventNewDeviceID, EventMethod,
		EventBeneficiaryAccountID, EventBeneficiaryBank, EventBeneficiaryName,
		EventRefSeq, EventVerdict,
	} {
		register(Keyword{Name: name, Kind: KindEvent})
	}

	// Built-in facts.
	for _, name := range []string{
		AccountBalance, TxnHour, TxnGeoIsHome, TxnAmountPct,
		CounterpartyIsNew, CounterpartyFirstSeenDays, CounterpartyConfirmedFraud,
		CounterpartyMinsSinceBeneficiary,
	} {
		register(Keyword{Name: name, Kind: KindBuiltin})
	}

	// Features with a fixed window.
	for _, k := range []Keyword{
		{Name: FeatureAgents90m, Kind: KindFeature, Window: 90},
		{Name: FeatureBills20m, Kind: KindFeature, Window: 20},
		{Name: FeatureCard30m, Kind: KindFeature, Window: 30},
		{Name: FeatureCardCnt5m, Kind: KindFeature, Window: 5},
		{Name: FeatureCardCount10m, Kind: KindFeature, Window: 10},
		{Name: FeatureCardMax120m, Kind: KindFeature, Window: 120},
		{Name: FeatureCardMax30m, Kind: KindFeature, Window: 30},
		{Name: FeatureCardTxn15m, Kind: KindFeature, Window: 15},
		{Name: FeatureCashCount60m, Kind: KindFeature, Window: 60},
		{Name: FeatureCashMax45m, Kind: KindFeature, Window: 45},
		{Name: FeatureCashouts10m, Kind: KindFeature, Window: 10},
		{Name: FeatureCpSenders30m, Kind: KindFeature, Window: 30},
		{Name: FeatureCustAmt60m, Kind: KindFeature, Window: 60},
		{Name: FeatureDevBig60m, Kind: KindFeature, Window: 60},
		{Name: FeatureDevFail30m, Kind: KindFeature, Window: 30},
		{Name: FeatureDevPeople60m, Kind: KindFeature, Window: 60},
		{Name: FeatureDevices60m, Kind: KindFeature, Window: 60},
		{Name: FeatureFailed25m, Kind: KindFeature, Window: 25},
		{Name: FeaturePayers60m, Kind: KindFeature, Window: 60},
		{Name: FeatureSenders15m, Kind: KindFeature, Window: 15},
		{Name: FeatureSendersToCp60m, Kind: KindFeature, Window: 60},
		{Name: FeatureSmallCard10m, Kind: KindFeature, Window: 10},
		{Name: FeatureTrMax60m, Kind: KindFeature, Window: 60},
		{Name: FeatureOutCnt60m, Kind: KindFeature, Window: 60},
		{Name: FeatureOutNewSum90m, Kind: KindFeature, Window: 90},
		{Name: FeatureOutSum30mInc, Kind: KindFeature, Window: 30},
	} {
		register(k)
	}

	// Features without a window: the latest-value and minutes-since family.
	for _, name := range []string{
		FeatureLastMemo, FeatureLastOutMemo, FeatureLastResetMethod,
		FeatureMinsSinceDeviceChange, FeatureMinsSinceFail, FeatureMinsSinceLogin,
		FeatureMinsSinceOut, FeatureMinsSinceReset, FeatureMinsSinceSimSwap,
		FeatureNewDevice,
	} {
		register(Keyword{Name: name, Kind: KindFeature})
	}

	// The windowed families.
	for _, n := range OutCountWindows {
		register(Keyword{Name: OutCountName(n), Kind: KindFeature, Window: n})
	}
	for _, n := range OutSumWindows {
		register(Keyword{Name: OutSumName(n), Kind: KindFeature, Window: n})
	}
	for _, n := range FailedLoginWindows {
		register(Keyword{Name: FailedLoginsName(n), Kind: KindFeature, Window: n})
	}
}

// OutCountName is the keyword of the f.out_count_{N}m family.
func OutCountName(n int) string { return "f.out_count_" + itoa(n) + "m" }

// OutSumName is the keyword of the f.out_sum_{N}m family.
func OutSumName(n int) string { return "f.out_sum_" + itoa(n) + "m" }

// FailedLoginsName is the keyword of the f.failed_logins_{N}m family.
func FailedLoginsName(n int) string { return "f.failed_logins_" + itoa(n) + "m" }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Lookup returns the keyword of a name.
//
// Rule Language §1.5: a leaf's fact is a keyword of the table, of one of
// three kinds. Anything else counts as missing.
func Lookup(name string) (Keyword, bool) {
	k, ok := table[name]
	return k, ok
}

// Exists reports whether a name is a keyword of the table.
func Exists(name string) bool {
	_, ok := table[name]
	return ok
}

// All returns every keyword of the table.
//
// The compiler sends this to the model and the validator checks against it.
func All() []Keyword {
	out := make([]Keyword, 0, len(table))
	for _, k := range table {
		out = append(out, k)
	}
	return out
}

// Names returns every keyword name of the table, sorted.
func Names() []string {
	out := make([]string, 0, len(table))
	for name := range table {
		out = append(out, name)
	}
	sortStrings(out)
	return out
}

// sortStrings sorts in place. It is a tiny helper so the package has no
// dependency beyond the standard library.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
