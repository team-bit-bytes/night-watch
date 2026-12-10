package session

import (
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// evaluate runs the live ruleset against the facts of one event.
//
// Rule Language §1.2: the rules are evaluated by priority ascending, ties
// broken by id ascending. A matching stop rule ends the evaluation.
func (h *rulesetHolder) evaluate(lookup rules.FactLookup) rules.Result {
	rs := &rules.Ruleset{
		Version: h.version,
		Default: rules.Outcome{
			Decision: h.defaultOutcome.decision,
			Reason:   h.defaultOutcome.reason,
		},
	}
	for _, r := range h.rules {
		if !r.enabled {
			// Rule Language §1.2: a disabled rule is skipped completely.
			continue
		}
		rs.Rules = append(rs.Rules, rules.CompiledRule{
			ID:       r.id,
			Priority: r.priority,
			When:     r.condition,
			Then: rules.Outcome{
				Decision: r.then.decision,
				Reason:   r.then.reason,
				Freeze:   r.then.freeze,
			},
			Stop: r.stop,
		})
	}
	rs.Sort()
	return rules.Evaluate(rs, lookup)
}

// applyRulesUpdate replaces the ruleset of the night.
//
// Rule Language §1.8: a failed RULES_UPDATE leaves the previous ruleset in
// force. The event still takes its seq's turn, and a duplicate of it gets the
// same 422.
func (n *night) applyRulesUpdate(e *model.Event) (*model.Response, *apierr.Error) {
	if e.Rules == nil {
		return nil, apierr.New(apierr.CodeMissingField)
	}

	compiled, err := CompileRuleset(e.Rules)
	if err != nil {
		return nil, apierr.New(apierr.CodeCompilationFailed)
	}
	n.rules = compiled
	return n.plainACK(e), nil
}

// applyVerdict applies an analyst verdict.
//
// Problem Statement §10.4: a verdict has a money effect only if the stored
// decision for that event was HOLD and the hold is still open.
func (n *night) applyVerdict(e *model.Event) (*model.Response, *apierr.Error) {
	// The verdict is about an earlier event of the night.
	ref, ok := n.seq.storedResponse(e.RefSeq)
	if !ok || ref.resp == nil {
		// Never processed, given up, or still in the future: no money effect.
		return n.plainACK(e), nil
	}

	if ref.resp.Decision == model.DecisionHold {
		if hold := n.ledger.Hold(e.RefSeq); hold != nil {
			if e.Verdict == model.VerdictFraud {
				// FRAUD returns the reserved amount to the sender.
				n.ledger.Release(hold.AccountID, hold.Amount)
			} else {
				// LEGIT turns the reservation into a final debit. The reservation
				// already lowered the available balance, so the amount stays taken
				// and no second debit is made. On an INTERNAL transfer the
				// receiving account is credited now.
				n.ledger.Capture(hold.AccountID, hold.Amount)
				if hold.ToAccountID != "" {
					n.ledger.Credit(hold.ToAccountID, hold.Amount)
				}
			}
			n.ledger.ResolveHold(e.RefSeq)
		}
	}

	// A FRAUD verdict on a TRANSFER marks the payee as a confirmed fraudster.
	//
	// Problem Statement §10.4: whatever you decided about that transfer.
	if e.Verdict == model.VerdictFraud {
		original, ok := n.seq.storedEvent(e.RefSeq)
		if ok && original.Type == model.TypeTransfer && original.Counterparty != nil {
			n.ledger.ConfirmFraud(original.Counterparty.AccountID)
		}
	}

	return n.plainACK(e), nil
}

// beneficiaryAddedAt returns when the customer last added a payee as a
// beneficiary.
//
// Rule Language §1.5: the customer's latest BENEFICIARY_ADD whose
// beneficiary.account_id equals counterparty.account_id. Missing if never.
func (n *night) beneficiaryAddedAt(payeeAccountID string) (time.Time, bool) {
	if n.currentCustomerID == "" {
		return time.Time{}, false
	}
	payees, ok := n.beneficiaryAdds[n.currentCustomerID]
	if !ok {
		return time.Time{}, false
	}
	at, ok := payees[payeeAccountID]
	return at, ok
}

// recordBeneficiaryAdd remembers a BENEFICIARY_ADD.
//
// Rule Language §1.5: the customer's latest BENEFICIARY_ADD whose
// beneficiary.account_id equals counterparty.account_id.
func (n *night) recordBeneficiaryAdd(e *model.Event) {
	if e.Customer == nil || e.Beneficiary == nil {
		return
	}
	customerID := e.Customer.ID
	if n.beneficiaryAdds[customerID] == nil {
		n.beneficiaryAdds[customerID] = make(map[string]time.Time)
	}
	n.beneficiaryAdds[customerID][e.Beneficiary.AccountID] = e.TS
}
