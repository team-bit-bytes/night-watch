package history

import (
	"testing"
	"time"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func ts(hh, mm, ss int) time.Time {
	return time.Date(2026, 12, 10, hh, mm, ss, 0, model.Location)
}

func TestWindowEdgesAndCurrentInclusion(t *testing.T) {
	h := New()
	cust := &model.Customer{ID: "C-1", HomeGeo: "DHAKA", AvgMonthlyOut: 2000}

	// Exactly t - 10m: must be included in 10m window.
	h.Append(&model.Event{
		Type: model.TypeTransfer, AccountID: "A-1", Amount: 1000, TS: ts(22, 0, 0),
		Customer: cust, Counterparty: &model.Counterparty{AccountID: "P-1"},
		Memo: strPtr("rent"),
	})
	// 1 second before t - 10m: must be excluded from 10m window.
	// Note: history is in seq order, so test window edges cleanly with t=22:10:00.
	h2 := New()
	h2.Append(&model.Event{
		Type: model.TypeTransfer, AccountID: "A-1", Amount: 500, TS: ts(21, 59, 59),
		Customer: cust, Counterparty: &model.Counterparty{AccountID: "P-1"},
	})
	h2.Append(&model.Event{
		Type: model.TypeTransfer, AccountID: "A-1", Amount: 1000, TS: ts(22, 0, 0),
		Customer: cust, Counterparty: &model.Counterparty{AccountID: "P-1"},
		Memo: strPtr("first"),
	})
	h2.Append(&model.Event{
		Type: model.TypeMFSCashout, AccountID: "A-1", Amount: 2000, TS: ts(22, 10, 0),
		Customer: cust, AgentID: "AG-1",
	})

	cur := &model.Event{
		Type: model.TypeTransfer, AccountID: "A-1", Amount: 3000, TS: ts(22, 10, 0),
		Geo: "DHAKA", Customer: cust, Counterparty: &model.Counterparty{AccountID: "P-1", FirstSeen: strPtr("2026-12-08")},
	}
	ctx := &Context{
		Counter:  NewCounter(h2, cur),
		Event:    cur,
		Balance:  9000,
		Location: model.Location,
	}

	if got := Compute("f.out_count_10m", ctx); !got.Has || got.Int != 2 {
		t.Errorf("f.out_count_10m = %+v, want 2", got)
	}
	if got := Compute("f.out_sum_30m", ctx); !got.Has || got.Int != 3500 {
		t.Errorf("f.out_sum_30m = %+v, want 3500", got)
	}
	if got := Compute("f.out_sum_30m_inc", ctx); !got.Has || got.Int != 6500 {
		t.Errorf("f.out_sum_30m_inc = %+v, want 6500", got)
	}
	// Latest MFS_CASHOUT has no memo -> f.last_out_memo must be missing, while f.last_memo is "first".
	if got := Compute("f.last_out_memo", ctx); got.Has {
		t.Errorf("f.last_out_memo = %+v, want missing", got)
	}
	if got := Compute("f.last_memo", ctx); !got.Has || got.Str != "first" {
		t.Errorf("f.last_memo = %+v, want 'first'", got)
	}

	// Built-in facts
	if got := Builtin("txn.geo_is_home", ctx); !got.Has || !got.Bool {
		t.Errorf("txn.geo_is_home = %+v, want true", got)
	}
	if got := Builtin("txn.amount_pct_of_monthly_avg", ctx); !got.Has || got.Int != 150 {
		t.Errorf("txn.amount_pct_of_monthly_avg = %+v, want 150", got)
	}
	if got := Builtin("counterparty.first_seen_days", ctx); !got.Has || got.Int != 2 {
		t.Errorf("counterparty.first_seen_days = %+v, want 2", got)
	}

	// Missing key -> missing feature (card_id not on TRANSFER)
	if got := Compute("f.card_cnt_5m", ctx); got.Has {
		t.Errorf("f.card_cnt_5m on transfer = %+v, want missing", got)
	}
	_ = h
}

func TestMinutesSinceFloorAndEmptyMax(t *testing.T) {
	h := New()
	cust := &model.Customer{ID: "C-1"}
	h.Append(&model.Event{
		Type: model.TypeLogin, Customer: cust, Success: boolPtr(false), TS: ts(22, 0, 10),
	})

	cur := &model.Event{
		Type: model.TypeTransfer, AccountID: "A-1", Amount: 100, Customer: cust, TS: ts(22, 5, 9),
	}
	ctx := &Context{Counter: NewCounter(h, cur), Event: cur, Location: model.Location}

	// 4m59s -> floor is 4 minutes
	if got := Compute("f.mins_since_fail", ctx); !got.Has || got.Int != 4 {
		t.Errorf("f.mins_since_fail = %+v, want 4", got)
	}
	if got := Compute("f.mins_since_login", ctx); got.Has {
		t.Errorf("f.mins_since_login = %+v, want missing", got)
	}
	if got := Compute("f.tr_max_60m", ctx); got.Has {
		t.Errorf("f.tr_max_60m = %+v, want missing", got)
	}
}
