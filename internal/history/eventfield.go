package history

import (
	"strings"

	"github.com/team-bit-bytes/night-watch/internal/model"
)

// EventField computes the value of an event.<path> fact.
//
// Rule Language §1.5: any field of the current event by its dotted path. A
// path that is absent in this event, or whose value is null, is missing. An
// empty string is present. Array elements cannot be addressed.
func EventField(path string, e *model.Event) Value {
	if e == nil {
		return Missing
	}

	parts := strings.Split(path, ".")
	if len(parts) < 2 || parts[0] != "event" {
		return Missing
	}
	switch parts[1] {
	case "type":
		return Str(e.Type)
	case "amount":
		if !e.IsMoney() {
			return Missing
		}
		return Int(e.Amount)
	case "account_id":
		if e.AccountID == "" {
			return Missing
		}
		return Str(e.AccountID)
	case "geo":
		if e.Geo == "" {
			return Missing
		}
		return Str(e.Geo)
	case "device_id":
		if e.DeviceID == "" {
			return Missing
		}
		return Str(e.DeviceID)
	case "rail":
		if e.Rail == "" {
			return Missing
		}
		return Str(e.Rail)
	case "memo":
		if e.Memo == nil {
			return Missing
		}
		return Str(*e.Memo)
	case "agent_id":
		if e.AgentID == "" {
			return Missing
		}
		return Str(e.AgentID)
	case "card_id":
		if e.CardID == "" {
			return Missing
		}
		return Str(e.CardID)
	case "entry_mode":
		if e.EntryMode == "" {
			return Missing
		}
		return Str(e.EntryMode)
	case "biller_category":
		if e.BillerCategory == "" {
			return Missing
		}
		return Str(e.BillerCategory)
	case "source":
		if e.Source == "" {
			return Missing
		}
		return Str(e.Source)
	case "source_country":
		if e.SourceCountry == "" {
			return Missing
		}
		return Str(e.SourceCountry)
	case "success":
		if e.Success == nil {
			return Missing
		}
		return Bool(*e.Success)
	case "old_device_id":
		if e.OldDeviceID == "" {
			return Missing
		}
		return Str(e.OldDeviceID)
	case "new_device_id":
		if e.NewDeviceID == "" {
			return Missing
		}
		return Str(e.NewDeviceID)
	case "method":
		if e.Method == "" {
			return Missing
		}
		return Str(e.Method)
	case "ref_seq":
		if e.Type != model.TypeVerdict {
			return Missing
		}
		return Int(e.RefSeq)
	case "verdict":
		if e.Verdict == "" {
			return Missing
		}
		return Str(e.Verdict)
	case "customer":
		if e.Customer == nil || len(parts) < 3 {
			return Missing
		}
		return customerField(parts[2], e.Customer)
	case "counterparty":
		if e.Counterparty == nil || len(parts) < 3 {
			return Missing
		}
		return counterpartyField(parts[2], e.Counterparty)
	case "merchant":
		if e.Merchant == nil || len(parts) < 3 {
			return Missing
		}
		return merchantField(parts[2], e.Merchant)
	case "beneficiary":
		if e.Beneficiary == nil || len(parts) < 3 {
			return Missing
		}
		return beneficiaryField(parts[2], e.Beneficiary)
	}

	return Missing
}

// customerField computes a customer.<field> path.
func customerField(field string, c *model.Customer) Value {
	switch field {
	case "id":
		return Str(c.ID)
	case "segment":
		return Str(c.Segment)
	case "age_band":
		return Str(c.AgeBand)
	case "account_age_days":
		return Int(c.AccountAgeDays)
	case "last_active_days":
		return Int(c.LastActiveDays)
	case "avg_monthly_out":
		return Int(c.AvgMonthlyOut)
	case "home_geo":
		return Str(c.HomeGeo)
	}
	return Missing
}

// counterpartyField computes a counterparty.<field> path.
//
// Problem Statement §7.6: first_seen is the date the customer first paid the
// payee, or null if never.
func counterpartyField(field string, cp *model.Counterparty) Value {
	switch field {
	case "account_id":
		return Str(cp.AccountID)
	case "bank":
		return Str(cp.Bank)
	case "name":
		return Str(cp.Name)
	case "first_seen":
		if cp.FirstSeen == nil {
			return Missing
		}
		return Str(*cp.FirstSeen)
	}
	return Missing
}

// merchantField computes a merchant.<field> path.
func merchantField(field string, m *model.Merchant) Value {
	switch field {
	case "id":
		return Str(m.ID)
	case "category":
		return Str(m.Category)
	case "country":
		return Str(m.Country)
	}
	return Missing
}

// beneficiaryField computes a beneficiary.<field> path.
func beneficiaryField(field string, b *model.Beneficiary) Value {
	switch field {
	case "account_id":
		return Str(b.AccountID)
	case "bank":
		return Str(b.Bank)
	case "name":
		return Str(b.Name)
	}
	return Missing
}
