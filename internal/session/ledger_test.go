package session

import (
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// The rules of this file are written in the published rule language, so that
// the compiler is exercised on the way to the pipeline.
//
// Rule Language §1.7: the outcome is always said completely, once.

// holdRule holds every transfer of 50000 Taka or more.
const holdRule = "If the amount is 50000 Taka or more, hold it for the analysts as an account takeover, and keep checking the rest."

// declineFreezeRule declines a transfer to a payee the customer has never
// paid before and freezes the account.
const declineFreezeRule = "If it's a transfer to a payee they have never paid before, decline it as an account takeover, freeze the account, and don't check any further rules."

// approveRule approves everything.
const approveRule = "If the amount is 1 Taka or more, approve it with no fraud reason, and keep checking the rest."

// fraudPayeeRule declines a transfer to a payee the analysts have confirmed
// as a fraudster.
//
// It reads counterparty.confirmed_fraud, so the fact is reported in the
// answers of the events it applies to.
const fraudPayeeRule = "If the payee has been confirmed as a fraudster, decline it as an account takeover, and don't check any further rules."

// ruleset builds a ruleset of the given texts.
func ruleset(version string, texts ...string) *model.Ruleset {
	rs := &model.Ruleset{
		Version: version,
		Default: model.RuleOutcome{Decision: model.DecisionApprove, Reason: model.ReasonNone},
	}
	for i, text := range texts {
		rs.Rules = append(rs.Rules, model.Rule{
			ID:       ruleID(i),
			Priority: int64(10 * (i + 1)),
			Enabled:  true,
			Text:     text,
		})
	}
	return rs
}

// ruleID names the rule at an index.
func ruleID(i int) string {
	return "R-" + string(rune('A'+i))
}

// TestMoneyInIsAlwaysCredited checks step 1 of the pipeline.
//
// Problem Statement §10.2 step 1: money coming in is credited and answered
// APPROVE with ["NONE"], and no rules are applied to it.
func TestMoneyInIsAlwaysCredited(t *testing.T) {
	// The rules would hold every event of 50000 Taka or more, so a money-in
	// event that reaches the rule engine would be held.
	h := newHarness(t, []model.Account{account("A-1", "C-1", 1000)}, ruleset("R-1", holdRule), 5)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00", map[string]any{
		"type":       model.TypeSalaryCredit,
		"account_id": "A-1",
		"amount":     50000,
		"source":     "EMPLOYER",
		"customer":   customerBlock(),
	})
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionApprove {
		t.Errorf("decision = %s, want APPROVE", resp.Decision)
	}
	if len(resp.ReasonCodes) != 1 || resp.ReasonCodes[0] != model.ReasonNone {
		t.Errorf("reason_codes = %v, want [NONE]", resp.ReasonCodes)
	}
	if len(resp.MatchedRules) != 0 {
		t.Errorf("matched_rules = %v, want []", resp.MatchedRules)
	}
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 51000 {
		t.Errorf("balance_after = %v, want 51000", resp.BalanceAfter)
	}
}

// TestMoneyInIsCreditedIntoAFrozenAccount checks that a freeze does not stop
// money coming in.
//
// Problem Statement §10.5: money coming in is not affected by a freeze.
func TestMoneyInIsCreditedIntoAFrozenAccount(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 1000)}, ruleset("R-1", declineFreezeRule), 5)

	// A transfer to a new payee freezes the account.
	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 1000, model.RailNPSB, "A-9", nil))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionDecline {
		t.Fatalf("decision = %s, want DECLINE", resp.Decision)
	}

	// Money coming in is still credited.
	resp, apiErr = h.sendAt(3, "2026-12-10T22:02:00+06:00", map[string]any{
		"type":           model.TypeRemittanceIn,
		"account_id":     "A-1",
		"amount":         500,
		"source_country": "US",
		"customer":       customerBlock(),
	})
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionApprove {
		t.Errorf("decision = %s, want APPROVE", resp.Decision)
	}
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 1500 {
		t.Errorf("balance_after = %v, want 1500", resp.BalanceAfter)
	}
}

// TestFrozenAccountIsDeclined checks step 2 of the pipeline.
//
// Problem Statement §10.2 step 2: a frozen account is declined with
// ["ACCOUNT_FROZEN"], and the response has matched_rules [] and actions [].
func TestFrozenAccountIsDeclined(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", declineFreezeRule), 5)

	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 1000, model.RailNPSB, "A-9", nil))
	if resp.Decision != model.DecisionDecline {
		t.Fatalf("decision = %s, want DECLINE", resp.Decision)
	}
	if len(resp.Actions) != 1 || resp.Actions[0].Type != model.ActionFreeze {
		t.Fatalf("actions = %v, want one FREEZE", resp.Actions)
	}
	if resp.Actions[0].AccountID != "A-1" {
		t.Errorf("freeze account_id = %s, want A-1", resp.Actions[0].AccountID)
	}

	// The next money-out from the frozen account is declined for the freeze.
	resp, apiErr := h.sendAt(3, "2026-12-10T22:02:00+06:00",
		transfer("A-1", 1000, model.RailNPSB, "A-8", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionDecline {
		t.Errorf("decision = %s, want DECLINE", resp.Decision)
	}
	if len(resp.ReasonCodes) != 1 || resp.ReasonCodes[0] != model.ReasonAccountFrozen {
		t.Errorf("reason_codes = %v, want [ACCOUNT_FROZEN]", resp.ReasonCodes)
	}
	if len(resp.MatchedRules) != 0 {
		t.Errorf("matched_rules = %v, want []", resp.MatchedRules)
	}
	if len(resp.Actions) != 0 {
		t.Errorf("actions = %v, want []", resp.Actions)
	}
	// A decline changes nothing.
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 100000 {
		t.Errorf("balance_after = %v, want 100000", resp.BalanceAfter)
	}
}

// TestInsufficientFundsIsDeclined checks step 3 of the pipeline.
//
// Problem Statement §10.2 step 3: an available balance lower than the amount
// is declined with ["INSUFFICIENT_FUNDS"].
func TestInsufficientFundsIsDeclined(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 1000)}, ruleset("R-1", approveRule), 5)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 5000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionDecline {
		t.Errorf("decision = %s, want DECLINE", resp.Decision)
	}
	if len(resp.ReasonCodes) != 1 || resp.ReasonCodes[0] != model.ReasonInsufficientFunds {
		t.Errorf("reason_codes = %v, want [INSUFFICIENT_FUNDS]", resp.ReasonCodes)
	}
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 1000 {
		t.Errorf("balance_after = %v, want 1000", resp.BalanceAfter)
	}
}

// TestHoldReservesTheAmount checks that a HOLD lowers the available balance.
//
// Problem Statement §10.1: HOLD reserves the amount, which lowers the
// available balance until an analyst decides.
func TestHoldReservesTheAmount(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", holdRule), 5)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}
	if len(resp.ReasonCodes) != 1 || resp.ReasonCodes[0] != model.ReasonAccountTakeover {
		t.Errorf("reason_codes = %v, want [ACCOUNT_TAKEOVER]", resp.ReasonCodes)
	}
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 50000 {
		t.Errorf("balance_after = %v, want 50000", resp.BalanceAfter)
	}
}

// TestApproveDebitsTheAmount checks that an APPROVE takes the money.
//
// Problem Statement §10.1: APPROVE on a money-out event debits the amount.
func TestApproveDebitsTheAmount(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", approveRule), 5)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionApprove {
		t.Fatalf("decision = %s, want APPROVE", resp.Decision)
	}
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 50000 {
		t.Errorf("balance_after = %v, want 50000", resp.BalanceAfter)
	}
}

// TestHoldCapacityIsExceeded checks step 5 of the pipeline.
//
// Problem Statement §10.2 step 5: a HOLD in an hour whose capacity is used up
// becomes APPROVE with ["HOLD_CAPACITY_EXCEEDED"], and matched_rules does not
// change.
func TestHoldCapacityIsExceeded(t *testing.T) {
	// One hold per hour.
	h := newHarness(t,
		[]model.Account{account("A-1", "C-1", 200000), account("A-2", "C-2", 200000)},
		ruleset("R-1", holdRule), 1)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}

	// The second hold of the same hour has no capacity left.
	resp, apiErr = h.sendAt(3, "2026-12-10T22:05:00+06:00",
		transfer("A-2", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionApprove {
		t.Errorf("decision = %s, want APPROVE", resp.Decision)
	}
	if len(resp.ReasonCodes) != 1 || resp.ReasonCodes[0] != model.ReasonHoldCapacityExceeded {
		t.Errorf("reason_codes = %v, want [HOLD_CAPACITY_EXCEEDED]", resp.ReasonCodes)
	}
	// matched_rules does not change.
	if len(resp.MatchedRules) != 1 {
		t.Errorf("matched_rules = %v, want one rule", resp.MatchedRules)
	}
	// The money is taken, because the decision is APPROVE.
	if resp.BalanceAfter == nil || *resp.BalanceAfter != 150000 {
		t.Errorf("balance_after = %v, want 150000", resp.BalanceAfter)
	}
}

// TestHoldCapacityIsPerHour checks that the capacity is per Dhaka hour.
//
// Problem Statement §10.3: the capacity is per hour, by the Dhaka clock, and
// it never comes back during that hour.
func TestHoldCapacityIsPerHour(t *testing.T) {
	h := newHarness(t,
		[]model.Account{account("A-1", "C-1", 200000), account("A-2", "C-2", 200000)},
		ruleset("R-1", holdRule), 1)

	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}

	// The next hour has its own capacity.
	resp, apiErr := h.sendAt(3, "2026-12-10T23:01:00+06:00",
		transfer("A-2", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionHold {
		t.Errorf("decision = %s, want HOLD", resp.Decision)
	}
}

// TestFraudVerdictReleasesTheHold checks step 10.4 of the pipeline.
//
// Problem Statement §10.4: a FRAUD verdict on an open hold returns the
// reserved amount to the sender.
func TestFraudVerdictReleasesTheHold(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", holdRule), 5)

	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}
	if *resp.BalanceAfter != 50000 {
		t.Fatalf("balance_after = %d, want 50000", *resp.BalanceAfter)
	}

	// The analyst says it is fraud: the amount goes back to the sender.
	resp, apiErr := h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictFraud))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionACK {
		t.Errorf("decision = %s, want ACK", resp.Decision)
	}

	// The balance of the sender is back to where it was.
	balance := h.balanceOf("A-1")
	if balance != 100000 {
		t.Errorf("balance = %d, want 100000", balance)
	}
}

// TestLegitVerdictCapturesTheHold checks step 10.4 of the pipeline.
//
// Problem Statement §10.4: a LEGIT verdict turns the reservation into a final
// debit.
func TestLegitVerdictCapturesTheHold(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", holdRule), 5)

	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}

	resp, apiErr := h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictLegit))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionACK {
		t.Errorf("decision = %s, want ACK", resp.Decision)
	}

	// The reserved amount stays taken.
	balance := h.balanceOf("A-1")
	if balance != 50000 {
		t.Errorf("balance = %d, want 50000", balance)
	}
}

// TestVerdictOnANonHoldHasNoMoneyEffect checks the verdict rules.
//
// Problem Statement §10.4: in every other case the verdict has no money
// effect.
func TestVerdictOnANonHoldHasNoMoneyEffect(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", approveRule), 5)

	// An approved transfer is not a hold.
	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if resp.Decision != model.DecisionApprove {
		t.Fatalf("decision = %s, want APPROVE", resp.Decision)
	}

	// A verdict on it changes nothing.
	_, apiErr := h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictLegit))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if balance := h.balanceOf("A-1"); balance != 50000 {
		t.Errorf("balance = %d, want 50000", balance)
	}
}

// TestRepeatedVerdictChangesNothing checks that a hold resolves once.
//
// Problem Statement §10.4: a repeated verdict changes nothing more.
func TestRepeatedVerdictChangesNothing(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", holdRule), 5)

	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", "2026-01-01"))
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}

	// The first verdict releases the hold.
	_, apiErr := h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictFraud))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if balance := h.balanceOf("A-1"); balance != 100000 {
		t.Fatalf("balance = %d, want 100000", balance)
	}

	// The second one does not release it twice.
	_, apiErr = h.sendAt(4, "2026-12-10T22:11:00+06:00", verdict(2, model.VerdictFraud))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if balance := h.balanceOf("A-1"); balance != 100000 {
		t.Errorf("balance = %d, want 100000", balance)
	}
}

// TestApprovedInternalTransferCreditsTheReceiver checks the INTERNAL rail.
//
// Problem Statement §10.1: an approved INTERNAL transfer credits the
// receiving account immediately.
func TestApprovedInternalTransferCreditsTheReceiver(t *testing.T) {
	h := newHarness(t,
		[]model.Account{account("A-1", "C-1", 100000), account("A-2", "C-2", 5000)},
		ruleset("R-1", approveRule), 5)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 20000, model.RailINTERNAL, "A-2", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionApprove {
		t.Fatalf("decision = %s, want APPROVE", resp.Decision)
	}
	if *resp.BalanceAfter != 80000 {
		t.Errorf("sender balance_after = %d, want 80000", *resp.BalanceAfter)
	}
	if balance := h.balanceOf("A-2"); balance != 25000 {
		t.Errorf("receiver balance = %d, want 25000", balance)
	}
}

// TestHeldInternalTransferCreditsTheReceiverOnlyOnLegit checks the INTERNAL
// rail under a hold.
//
// Problem Statement §10.1: a held INTERNAL transfer credits the receiver only
// if an analyst later says LEGIT.
func TestHeldInternalTransferCreditsTheReceiverOnlyOnLegit(t *testing.T) {
	h := newHarness(t,
		[]model.Account{account("A-1", "C-1", 100000), account("A-2", "C-2", 5000)},
		ruleset("R-1", holdRule), 5)

	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailINTERNAL, "A-2", "2026-01-01"))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}
	// The receiver is not credited yet.
	if balance := h.balanceOf("A-2"); balance != 5000 {
		t.Errorf("receiver balance = %d, want 5000", balance)
	}

	// A FRAUD verdict releases the hold and does not credit the receiver.
	_, apiErr = h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictFraud))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if balance := h.balanceOf("A-2"); balance != 5000 {
		t.Errorf("receiver balance = %d, want 5000", balance)
	}
	if balance := h.balanceOf("A-1"); balance != 100000 {
		t.Errorf("sender balance = %d, want 100000", balance)
	}
}

// TestLegitVerdictCreditsTheReceiverOfAnInternalTransfer checks the INTERNAL
// rail under a captured hold.
//
// Problem Statement §10.4: a LEGIT verdict on a held INTERNAL transfer credits
// the receiving account.
func TestLegitVerdictCreditsTheReceiverOfAnInternalTransfer(t *testing.T) {
	h := newHarness(t,
		[]model.Account{account("A-1", "C-1", 100000), account("A-2", "C-2", 5000)},
		ruleset("R-1", holdRule), 5)

	resp, _ := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailINTERNAL, "A-2", "2026-01-01"))
	if resp.Decision != model.DecisionHold {
		t.Fatalf("decision = %s, want HOLD", resp.Decision)
	}

	_, apiErr := h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictLegit))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if balance := h.balanceOf("A-2"); balance != 55000 {
		t.Errorf("receiver balance = %d, want 55000", balance)
	}
	if balance := h.balanceOf("A-1"); balance != 50000 {
		t.Errorf("sender balance = %d, want 50000", balance)
	}
}

// TestFraudVerdictMarksThePayeeAsFraudster checks the confirmed-fraud fact.
//
// Problem Statement §10.4: a FRAUD verdict on a TRANSFER tells the bank that
// its payee is a fraudster, whatever was decided about that transfer.
func TestFraudVerdictMarksThePayeeAsFraudster(t *testing.T) {
	// The ruleset reads counterparty.confirmed_fraud, so the fact is
	// reported in the answers.
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)},
		ruleset("R-1", holdRule, fraudPayeeRule), 5)

	_, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 50000, model.RailNPSB, "A-9", nil))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}

	_, apiErr = h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictFraud))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}

	// The next transfer to the same payee reports the payee as a fraudster.
	resp, apiErr := h.sendAt(4, "2026-12-10T22:20:00+06:00",
		transfer("A-1", 1000, model.RailNPSB, "A-9", nil))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	fraud, ok := resp.Facts["counterparty.confirmed_fraud"]
	if !ok {
		t.Fatalf("facts = %v, want counterparty.confirmed_fraud", resp.Facts)
	}
	if fraud != true {
		t.Errorf("counterparty.confirmed_fraud = %v, want true", fraud)
	}
}

// TestUnknownAccountIsRejected checks the account check of the pipeline.
//
// Problem Statement §8.4: UNKNOWN_ACCOUNT when a money event's account_id is
// not in config.accounts.
func TestUnknownAccountIsRejected(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)}, ruleset("R-1", approveRule), 5)

	_, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-99", 1000, model.RailNPSB, "A-9", "2026-01-01"))
	if apiErr == nil {
		t.Fatal("expected an error")
	}
	if apiErr.Code != "UNKNOWN_ACCOUNT" {
		t.Errorf("code = %s, want UNKNOWN_ACCOUNT", apiErr.Code)
	}
}

// TestFraudVerdictOnApprovedTransferMarksPayee checks Problem Statement §10.4:
// a FRAUD verdict on a TRANSFER marks the payee as confirmed fraudster
// regardless of what was decided about that transfer.
func TestFraudVerdictOnApprovedTransferMarksPayee(t *testing.T) {
	h := newHarness(t, []model.Account{account("A-1", "C-1", 100000)},
		ruleset("R-1", fraudPayeeRule), 5)

	// seq 2 is small and APPROVED (not HOLD).
	resp, apiErr := h.sendAt(2, "2026-12-10T22:01:00+06:00",
		transfer("A-1", 1000, model.RailNPSB, "A-9", nil))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Decision != model.DecisionApprove {
		t.Fatalf("decision = %s, want APPROVE", resp.Decision)
	}

	// seq 3 is FRAUD verdict on seq 2.
	if _, apiErr = h.sendAt(3, "2026-12-10T22:10:00+06:00", verdict(2, model.VerdictFraud)); apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}

	// seq 4 to the same payee must see counterparty.confirmed_fraud == true and DECLINE.
	resp, apiErr = h.sendAt(4, "2026-12-10T22:20:00+06:00",
		transfer("A-1", 1000, model.RailNPSB, "A-9", nil))
	if apiErr != nil {
		t.Fatalf("unexpected error %s", apiErr.Code)
	}
	if resp.Facts["counterparty.confirmed_fraud"] != true {
		t.Errorf("counterparty.confirmed_fraud = %v, want true", resp.Facts["counterparty.confirmed_fraud"])
	}
	if resp.Decision != model.DecisionDecline {
		t.Errorf("decision = %s, want DECLINE", resp.Decision)
	}
}
