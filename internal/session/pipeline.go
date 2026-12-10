package session

import (
	"fmt"
	"strings"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/bank"
	"github.com/team-bit-bytes/night-watch/internal/model"
)

// decideMoney runs the decision pipeline of Problem Statement §10.2.
//
// Every valid, new money event goes through these steps in this order. The
// first step that produces a response ends the pipeline, except that steps 5
// to 7 always follow step 4.
func (n *night) decideMoney(e *model.Event) (*model.Response, *apierr.Error) {
	// Step 1. Money coming in.
	//
	// Problem Statement §10.2: credit the amount; respond APPROVE with
	// ["NONE"]. No rules.
	if e.IsMoneyIn() {
		if !n.ledger.KnownAccount(e.AccountID) {
			return nil, apierr.New(apierr.CodeUnknownAccount)
		}
		n.ledger.Credit(e.AccountID, e.Amount)
		balance := n.ledger.Balance(e.AccountID)
		return &model.Response{
			Decision:     model.DecisionApprove,
			ReasonCodes:  []string{model.ReasonNone},
			MatchedRules: []string{},
			Actions:      []model.Action{},
			BalanceAfter: &balance,
			Explanation: fmt.Sprintf(
				"Money in of %d Taka credited; no rules are applied to money coming in.",
				e.Amount),
		}, nil
	}

	// The account of a money-out event must be one of the night's accounts.
	//
	// Problem Statement §8.4: UNKNOWN_ACCOUNT when a money event's account_id
	// is not in config.accounts.
	if !n.ledger.KnownAccount(e.AccountID) {
		return nil, apierr.New(apierr.CodeUnknownAccount)
	}

	// An INTERNAL transfer names another account of the night.
	if e.Type == model.TypeTransfer && e.Rail == model.RailINTERNAL && e.Counterparty != nil {
		if !n.ledger.KnownAccount(e.Counterparty.AccountID) {
			return nil, apierr.New(apierr.CodeUnknownAccount)
		}
	}

	// Step 2. Frozen account.
	//
	// Problem Statement §10.2: DECLINE with ["ACCOUNT_FROZEN"].
	if n.ledger.Frozen(e.AccountID) {
		return n.simpleDecline(e, model.ReasonAccountFrozen, "the account is frozen")
	}

	// Step 3. Funds.
	//
	// Problem Statement §10.2: available balance lower than amount: DECLINE
	// with ["INSUFFICIENT_FUNDS"].
	if n.ledger.Balance(e.AccountID) < e.Amount {
		return n.simpleDecline(e, model.ReasonInsufficientFunds,
			fmt.Sprintf("the available balance %d is lower than the amount %d",
				n.ledger.Balance(e.AccountID), e.Amount))
	}

	// Step 4. Rule engine.
	result, facts, factOrder := n.evaluateRules(e)

	decision := result.Decision
	reasonCodes := result.ReasonCodes
	matched := result.MatchedRules
	actions := []model.Action{}

	// Step 5. Hold capacity.
	//
	// Problem Statement §10.2: the decision is HOLD and this hour's capacity
	// is used up: the decision becomes APPROVE and reason_codes becomes
	// ["HOLD_CAPACITY_EXCEEDED"]. matched_rules does not change.
	if decision == model.DecisionHold && n.ledger.CapacityExhausted(e.TS) {
		decision = model.DecisionApprove
		reasonCodes = []string{model.ReasonHoldCapacityExceeded}
	}

	// Step 6. Freeze.
	//
	// Problem Statement §10.2: the final decision is DECLINE and any matched
	// DECLINE rule has freeze true: actions = [{"type":"FREEZE", ...}] and
	// the account is frozen.
	if decision == model.DecisionDecline && result.Freeze {
		actions = append(actions, model.Action{
			Type:      model.ActionFreeze,
			AccountID: e.AccountID,
		})
		n.ledger.Freeze(e.AccountID)
	}

	// Step 7. Apply and store.
	balance, err := n.applyMoney(e, decision)
	if err != nil {
		return nil, err
	}

	return &model.Response{
		Decision:     decision,
		ReasonCodes:  reasonCodes,
		MatchedRules: matched,
		Actions:      actions,
		BalanceAfter: &balance,
		Facts:        facts,
		Explanation:  n.explanation(decision, reasonCodes, matched, factOrder),
	}, nil
}

// simpleDecline is the answer of pipeline steps 2 and 3.
//
// Problem Statement §10.2: responses from steps 2 and 3 have matched_rules []
// and actions [] and are stored like any other response.
func (n *night) simpleDecline(e *model.Event, reason, why string) (*model.Response, *apierr.Error) {
	balance := n.ledger.Balance(e.AccountID)
	return &model.Response{
		Decision:     model.DecisionDecline,
		ReasonCodes:  []string{reason},
		MatchedRules: []string{},
		Actions:      []model.Action{},
		BalanceAfter: &balance,
		Explanation: fmt.Sprintf("Declined: %s, so %d Taka was not sent.",
			why, e.Amount),
	}, nil
}

// applyMoney applies the money effect of a decision.
//
// Problem Statement §10.2 step 7 and §10.1: APPROVE debits the amount, HOLD
// reserves it, DECLINE changes nothing. An approved INTERNAL transfer credits
// the receiving account immediately; a held one only if an analyst later says
// LEGIT.
func (n *night) applyMoney(e *model.Event, decision string) (int64, *apierr.Error) {
	switch decision {
	case model.DecisionApprove:
		n.ledger.Debit(e.AccountID, e.Amount)
		if e.Type == model.TypeTransfer && e.Rail == model.RailINTERNAL && e.Counterparty != nil {
			n.ledger.Credit(e.Counterparty.AccountID, e.Amount)
		}
	case model.DecisionHold:
		n.ledger.Reserve(e.AccountID, e.Amount)
		hold := &bank.Hold{
			Seq:       e.Seq,
			AccountID: e.AccountID,
			Amount:    e.Amount,
		}
		if e.Type == model.TypeTransfer && e.Rail == model.RailINTERNAL && e.Counterparty != nil {
			hold.ToAccountID = e.Counterparty.AccountID
		}
		n.ledger.OpenHold(hold, e.TS)
	}
	return n.ledger.Balance(e.AccountID), nil
}

// explanation builds the human-readable explanation of a decision.
//
// ASSUMPTION A3: the explanation is unscored, so it is generated from the
// matched rules and the facts that produced the decision.
func (n *night) explanation(decision string, reasons, matched []string, facts []factEntry) string {
	var b strings.Builder

	switch {
	case len(matched) > 0:
		fmt.Fprintf(&b, "%s by %s (%s); facts: ", decision, strings.Join(matched, ", "),
			strings.Join(reasons, ", "))
	case len(reasons) > 0:
		fmt.Fprintf(&b, "%s (%s); facts: ", decision, strings.Join(reasons, ", "))
	default:
		fmt.Fprintf(&b, "%s; facts: ", decision)
	}

	if len(facts) == 0 {
		b.WriteString("none")
		return b.String()
	}
	parts := make([]string, 0, len(facts))
	for _, f := range facts {
		parts = append(parts, fmt.Sprintf("%s=%v", f.name, f.value))
	}
	b.WriteString(strings.Join(parts, ", "))
	b.WriteString(".")
	return b.String()
}
