package session

import (
	"time"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
	"github.com/team-bit-bytes/night-watch/internal/bank"
	"github.com/team-bit-bytes/night-watch/internal/history"
	"github.com/team-bit-bytes/night-watch/internal/model"
	"github.com/team-bit-bytes/night-watch/internal/rules"
)

// night is the state of one simulated night.
//
// Agent.md §1: the Session struct holds the sequencer state, the ledger, the
// history and the live ruleset. Every method is called inside the session
// lock, so the state needs no locking of its own.
type night struct {
	// seq is the sequencer of the night.
	seq *sequencer
	// ledger holds the balances, holds, freezes and capacity.
	ledger *bank.Ledger
	// history holds the events already processed, in sequence order.
	history *history.History
	// rules is the ruleset in force.
	rules *rulesetHolder
	// gapTimeout is how long to wait for a missing event.
	gapTimeout time.Duration
	// currentCustomerID is the customer of the event being processed. It is
	// set for the duration of one event.
	currentCustomerID string
	// beneficiaryAdds maps a customer id to the time they last added each
	// payee as a beneficiary.
	beneficiaryAdds map[string]map[string]time.Time
}

// rulesetHolder holds the live ruleset and the compiled rules of it.
//
// Rule Language §1.8: after a failed RULES_UPDATE the previous ruleset stays
// in force; after a failed SESSION_START the night exists with no rules and
// every event that reaches the rule engine gets the ruleset's default.
type rulesetHolder struct {
	// version is the name of the ruleset, for logs.
	version string
	// default is the outcome used when no rule matches.
	defaultOutcome outcome
	// rules are the compiled rules, in evaluation order.
	rules []compiledRule
	// requiredFacts is every feature and built-in fact an enabled rule
	// reads, even a rule that is never evaluated.
	requiredFacts []string
}

// outcome is what a rule or a default does.
type outcome struct {
	decision string
	reason   string
	freeze   bool
}

// compiledRule is one rule of the live ruleset.
type compiledRule struct {
	id        string
	priority  int64
	enabled   bool
	condition rules.Condition
	then      outcome
	stop      bool
}

// process runs one event through the night and returns its answer.
//
// The pipeline is Problem Statement §10.2. The first step that produces a
// response ends the pipeline, except that steps 5 to 7 always follow step 4.
func (n *night) process(e *model.Event) (*model.Response, *apierr.Error) {
	// The current event is appended to the history after its response is
	// computed.
	//
	// Rule Language §1.6: the current event is appended to the history
	// AFTER its response is computed, so "earlier" excludes it.
	defer func() {
		n.history.Append(e)
		n.recordBeneficiaryAdd(e)
	}()

	if e.Customer != nil {
		n.currentCustomerID = e.Customer.ID
	} else {
		n.currentCustomerID = ""
	}

	switch e.Type {
	case model.TypeSessionStart:
		return n.plainACK(e), nil
	case model.TypeSessionEnd:
		return n.plainACK(e), nil
	case model.TypeRulesUpdate:
		return n.applyRulesUpdate(e)
	case model.TypeVerdict:
		return n.applyVerdict(e)
	}

	if !e.IsMoney() {
		// Every other event is a plain ACK.
		return n.plainACK(e), nil
	}

	return n.decideMoney(e)
}

// plainACK is the answer of a non-money event.
//
// Problem Statement §8.2: for every non-money event, the correct response is
// {"decision":"ACK","reason_codes":["NONE"],"matched_rules":[],"actions":[]}.
func (n *night) plainACK(e *model.Event) *model.Response {
	return &model.Response{
		Decision:     model.DecisionACK,
		ReasonCodes:  []string{model.ReasonNone},
		MatchedRules: []string{},
		Actions:      []model.Action{},
	}
}
