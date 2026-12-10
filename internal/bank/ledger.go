// Package bank holds the ledger of one night: the balances, the holds, the
// freezes, the analyst capacity and the analyst verdicts.
//
// Agent.md §1: internal/bank/ holds the ledger: balances, holds, freezes,
// hold capacity, verdicts.
//
// Problem Statement §10: the available balance is what is left after every
// approved debit, every reserved hold and every credit so far.
package bank

import (
	"time"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// Hold is a reserved amount waiting for an analyst.
//
// Problem Statement §10.4: FRAUD returns the reserved amount to the sender,
// LEGIT turns the reservation into a final debit.
type Hold struct {
	// Seq is the sequence number of the event that created the hold.
	Seq int64
	// AccountID is the account the amount was reserved from.
	AccountID string
	// Amount is the reserved amount.
	Amount int64
	// ToAccountID is the account to credit when the hold is captured and
	// the transfer was INTERNAL.
	ToAccountID string
	// Resolved is true once an analyst has answered the verdict.
	Resolved bool
}

// Ledger is the money state of one night.
//
// All of its methods are called inside the session lock, so it needs no
// locking of its own.
type Ledger struct {
	// balances is the available balance of every account of the night.
	balances map[string]int64
	// frozen holds the accounts that are frozen for the rest of the night.
	frozen map[string]bool
	// holds holds the open reservations by sequence number.
	holds map[int64]*Hold
	// holdCount counts the final holds taken in each Dhaka hour.
	holdCount map[int]int
	// confirmedFraud holds the payees an analyst confirmed as fraudsters.
	confirmedFraud map[string]bool
	// capacity is how many holds the analysts can take per hour.
	capacity int64
	// location is the Dhaka clock.
	location *time.Location
}

// New builds a Ledger for a night.
//
// Problem Statement §7.7: each account starts the night with the balance in
// config.accounts.
func New(accounts []model.Account, capacity int64, location *time.Location) *Ledger {
	l := &Ledger{
		balances:       make(map[string]int64, len(accounts)),
		frozen:         make(map[string]bool),
		holds:          make(map[int64]*Hold),
		holdCount:      make(map[int]int),
		confirmedFraud: make(map[string]bool),
		capacity:       capacity,
		location:       location,
	}
	for _, a := range accounts {
		l.balances[a.AccountID] = a.Balance
	}
	return l
}

// KnownAccount reports whether an account is one of the night's accounts.
//
// Problem Statement §8.4: UNKNOWN_ACCOUNT when a money event's account_id is
// not in config.accounts.
func (l *Ledger) KnownAccount(accountID string) bool {
	_, ok := l.balances[accountID]
	return ok
}

// Balance returns the available balance of an account.
func (l *Ledger) Balance(accountID string) int64 {
	return l.balances[accountID]
}

// Frozen reports whether an account is frozen.
//
// Problem Statement §10.5: a freeze lasts for the rest of the night and
// cannot be undone.
func (l *Ledger) Frozen(accountID string) bool {
	return l.frozen[accountID]
}

// Freeze freezes an account.
func (l *Ledger) Freeze(accountID string) {
	l.frozen[accountID] = true
}

// Credit adds money to an account.
//
// Problem Statement §10.1: money coming in is always credited, even into a
// frozen account.
func (l *Ledger) Credit(accountID string, amount int64) {
	l.balances[accountID] += amount
}

// Debit removes money from an account.
//
// Only called after the pipeline has checked that the funds are there.
func (l *Ledger) Debit(accountID string, amount int64) {
	l.balances[accountID] -= amount
}

// Reserve lowers the available balance by a held amount.
//
// Problem Statement §10.1: HOLD reserves it, which lowers the available
// balance until an analyst decides.
func (l *Ledger) Reserve(accountID string, amount int64) {
	l.balances[accountID] -= amount
}

// Release returns a reserved amount to the sender.
//
// Problem Statement §10.4: FRAUD returns the reserved amount to the sender.
func (l *Ledger) Release(accountID string, amount int64) {
	l.balances[accountID] += amount
}

// Capture turns a reservation into a final debit.
//
// Problem Statement §10.4: LEGIT turns the reservation into a final debit.
//
// The reservation already lowered the available balance, so capturing it does
// not move money a second time: the reserved amount simply stays taken. Only
// the credit of an INTERNAL transfer still has to happen.
func (l *Ledger) Capture(accountID string, amount int64) {
	_ = accountID
	_ = amount
}

// OpenHold records a new hold and takes one unit of analyst capacity.
//
// Problem Statement §10.3: the analysts can take at most
// hold_capacity_per_hour holds in each hour, by the Dhaka clock, in which
// the held events happened. Only final HOLDs use capacity.
func (l *Ledger) OpenHold(h *Hold, at time.Time) {
	l.holds[h.Seq] = h
	l.holdCount[l.Hour(at)]++
}

// Hour is the Dhaka clock hour of a time.
//
// Problem Statement §10.3: the hour is by the Dhaka clock.
func (l *Ledger) Hour(at time.Time) int {
	return at.In(l.location).Hour()
}

// CapacityUsed reports how many holds this Dhaka hour has already taken.
func (l *Ledger) CapacityUsed(at time.Time) int {
	return l.holdCount[l.Hour(at)]
}

// CapacityExhausted reports whether this hour's analyst capacity is used up.
//
// Problem Statement §10.3: capacity never comes back during that hour, not
// even when an analyst resolves a hold.
func (l *Ledger) CapacityExhausted(at time.Time) bool {
	return int64(l.CapacityUsed(at)) >= l.capacity
}

// Hold returns the open hold of a sequence number.
//
// Problem Statement §10.4: a verdict has a money effect only if the stored
// decision for that event was HOLD and the hold is still open.
func (l *Ledger) Hold(seq int64) *Hold {
	h, ok := l.holds[seq]
	if !ok || h.Resolved {
		return nil
	}
	return h
}

// ResolveHold marks a hold resolved.
func (l *Ledger) ResolveHold(seq int64) {
	if h, ok := l.holds[seq]; ok {
		h.Resolved = true
	}
}

// ConfirmFraud marks a payee as a confirmed fraudster.
//
// Problem Statement §10.4: a FRAUD verdict on a TRANSFER also tells you that
// its payee is a fraudster, whatever you decided about that transfer. A
// repeated verdict changes nothing more.
func (l *Ledger) ConfirmFraud(payeeAccountID string) {
	l.confirmedFraud[payeeAccountID] = true
}

// ConfirmedFraud reports whether a payee is a confirmed fraudster.
func (l *Ledger) ConfirmedFraud(payeeAccountID string) bool {
	return l.confirmedFraud[payeeAccountID]
}
