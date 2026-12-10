package history

import (
	"time"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Builtin computes the built-in facts of Rule Language §1.5.
//
// A built-in fact that does not apply to the event is missing.
func Builtin(name string, ctx *Context) Value {
	e := ctx.Event

	switch name {
	// account.balance: what the customer could still spend just before
	// this event. Money-out events only.
	case "account.balance":
		if !e.IsMoneyOut() {
			return Missing
		}
		return Int(ctx.Balance)

	// txn.hour: the hour a clock in Dhaka showed, 0-23. Money-out only.
	case "txn.hour":
		if !e.IsMoneyOut() {
			return Missing
		}
		return Int(int64(e.TS.In(ctx.Location).Hour()))

	// txn.geo_is_home: geo is exactly customer.home_geo. Missing on the
	// money-out events that carry no geo.
	case "txn.geo_is_home":
		if !e.IsMoneyOut() || e.Geo == "" || e.Customer == nil {
			return Missing
		}
		return Bool(e.Geo == e.Customer.HomeGeo)

	// txn.amount_pct_of_monthly_avg: floor(amount * 100 / max(1, avg)).
	case "txn.amount_pct_of_monthly_avg":
		if !e.IsMoneyOut() || e.Customer == nil {
			return Missing
		}
		avg := e.Customer.AvgMonthlyOut
		if avg < 1 {
			avg = 1
		}
		return Int((e.Amount * 100) / avg)

	// counterparty.is_new: first_seen is null. Transfers only.
	case "counterparty.is_new":
		if e.Type != model.TypeTransfer || e.Counterparty == nil {
			return Missing
		}
		return Bool(e.Counterparty.FirstSeen == nil)

	// counterparty.first_seen_days: calendar days between the first_seen
	// date and the event date, in Dhaka.
	case "counterparty.first_seen_days":
		if e.Type != model.TypeTransfer || e.Counterparty == nil || e.Counterparty.FirstSeen == nil {
			return Missing
		}
		first, err := time.Parse("2006-01-02", *e.Counterparty.FirstSeen)
		if err != nil {
			return Missing
		}
		first = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, ctx.Location)
		ts := e.TS.In(ctx.Location)
		eventDay := time.Date(ts.Year(), ts.Month(), ts.Day(), 0, 0, 0, 0, ctx.Location)
		return Int(int64(eventDay.Sub(first).Hours() / 24))

	// counterparty.confirmed_fraud: an analyst confirmed the payee.
	case "counterparty.confirmed_fraud":
		if e.Type != model.TypeTransfer || e.Counterparty == nil {
			return Missing
		}
		if ctx.ConfirmedFraud == nil {
			return Bool(false)
		}
		return Bool(ctx.ConfirmedFraud(e.Counterparty.AccountID))

	// counterparty.mins_since_beneficiary_add: minutes since the customer
	// last added this payee as a beneficiary.
	case "counterparty.mins_since_beneficiary_add":
		if e.Type != model.TypeTransfer || e.Counterparty == nil {
			return Missing
		}
		if ctx.BeneficiaryAddedAt == nil {
			return Missing
		}
		at, ok := ctx.BeneficiaryAddedAt(e.Counterparty.AccountID)
		if !ok {
			return Missing
		}
		seconds := e.TS.Sub(at).Seconds()
		if seconds < 0 {
			seconds = 0
		}
		return Int(int64(seconds) / 60)
	}

	return Missing
}
