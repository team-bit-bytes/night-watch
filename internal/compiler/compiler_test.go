package compiler

import (
	"encoding/json"
	"testing"
)

// The three rule texts of the practice night P-03.
//
// Rule Language §1.7 shows them and their exact compiled JSON.
const (
	textA = "If the customer's SIM was swapped 60 minutes ago or less, and it's a transfer to a payee they have never paid before, and on top of both of those either the amount is 50000 Taka or more or the account has already sent 1 or more outgoing payments (transfers, MFS cash-outs, card payments or bill payments) in the 10 minutes before this one, then decline it as an account takeover, freeze the account, and don't check any further rules."

	textB = "Decline it as an account takeover and freeze the account when three things come together: the customer's latest SIM swap was 60 minutes ago or less, it's a transfer to a payee this customer has never paid before, and either the amount is at least 50000 Taka or this account already made at least 1 outgoing payment (a transfer, MFS cash-out, card payment or bill payment) in the 10 minutes before this one. Once that matches, don't check any further rules."

	textC = "If the customer has failed to log in 2 or more times in the 45 minutes before this event, and their SIM was swapped 60 minutes ago or less, hold it for the analysts as an account takeover, and keep checking the rest."
)

// dump prints the compiled rule of a text.
func dump(t *testing.T, id, text string) {
	t.Helper()
	c := Compile(id, text)
	buf, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatalf("cannot marshal: %v", err)
	}
	t.Logf("%s => %s", id, buf)
}

// TestCompileNight0 prints what the compiler makes of the practice night.
func TestCompileNight0(t *testing.T) {
	dump(t, "R-ATO-02", textA)
	dump(t, "R-ATO-02", textB)
	dump(t, "R-ATO-03", textC)
}
