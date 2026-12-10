package validate

import (
	"testing"

	"github.com/team-bit-bytes/night-watch/internal/apierr"
)

// decodeAndValidate runs the full path a request takes.
func decodeAndValidate(t *testing.T, body string) (*apierr.Error, string) {
	t.Helper()
	raw, err := Decode([]byte(body))
	if err != nil {
		return err, ""
	}
	_, err = Event(raw)
	if err != nil {
		return err, ""
	}
	return nil, ""
}

// base is a valid TRANSFER body that tests mutate.
const base = `{
  "session_id": "S-014", "seq": 6, "type": "TRANSFER",
  "ts": "2026-12-10T23:20:00+06:00", "received_at": "2026-12-10T23:20:03+06:00",
  "customer": {"id": "C-113", "segment": "SALARIED", "age_band": "26-35",
    "account_age_days": 1460, "last_active_days": 1,
    "avg_monthly_out": 30000, "home_geo": "Rajshahi"},
  "account_id": "A-113", "amount": 15000, "rail": "NPSB",
  "device_id": "D-ff02", "geo": "Dhaka",
  "counterparty": {"account_id": "X-771", "bank": "Eastern Bank",
    "name": "Rakib Traders", "first_seen": null},
  "memo": "invest bonus"
}`

// TestValidTransfer checks that a well-formed event passes.
func TestValidTransfer(t *testing.T) {
	if err, _ := decodeAndValidate(t, base); err != nil {
		t.Fatalf("valid transfer rejected: %s", err.Code)
	}
}

// TestMalformedJSON covers Problem Statement §8.4: MALFORMED_JSON.
func TestMalformedJSON(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"not json", `not json at all`},
		{"array not object", `[1,2,3]`},
		{"string not object", `"hello"`},
		{"number not object", `42`},
		{"null not object", `null`},
		{"truncated", `{"session_id":`},
		{"trailing content", `{"session_id":"S-1"} {"extra":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, _ := decodeAndValidate(t, tc.body)
			if err == nil || err.Code != apierr.CodeMalformedJSON {
				t.Fatalf("want MALFORMED_JSON, got %v", err)
			}
		})
	}
}

// TestMissingField covers Problem Statement §8.4: MISSING_FIELD for a
// required field that is absent or present with the value null.
func TestMissingField(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"session_id absent", `{"seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"session_id null", `{"session_id":null,"seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"seq absent", `{"session_id":"S-1","type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"seq null", `{"session_id":"S-1","seq":null,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"type absent", `{"session_id":"S-1","seq":1,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"type null", `{"session_id":"S-1","seq":1,"type":null,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"ts absent", `{"session_id":"S-1","seq":1,"type":"SESSION_END","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"ts null", `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":null,"received_at":"2026-12-10T23:20:00+06:00"}`},
		{"received_at absent", `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00"}`},
		{"received_at null", `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":null}`},
		{"customer absent", `{"session_id":"S-1","seq":1,"type":"LOGIN","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"customer null", `{"session_id":"S-1","seq":1,"type":"LOGIN","customer":null,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"account_id absent", `{"session_id":"S-1","seq":1,"type":"BILL_PAY","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"amount":5,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"counterparty absent", `{"session_id":"S-1","seq":1,"type":"TRANSFER","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"rail":"NPSB","device_id":"D-1","geo":"Dhaka","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"first_seen absent", `{"session_id":"S-1","seq":1,"type":"TRANSFER","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"rail":"NPSB","device_id":"D-1","geo":"Dhaka","counterparty":{"account_id":"X-1","bank":"B","name":"N"},"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"success absent", `{"session_id":"S-1","seq":1,"type":"LOGIN","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"device_id":"D-1","geo":"Dhaka","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"verdict absent", `{"session_id":"S-1","seq":1,"type":"ANALYST_VERDICT","ref_seq":3,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, _ := decodeAndValidate(t, tc.body)
			if err == nil || err.Code != apierr.CodeMissingField {
				t.Fatalf("want MISSING_FIELD, got %v", err)
			}
		})
	}
}

// TestInvalidField covers Problem Statement §8.4: INVALID_FIELD for a wrong
// type or an impossible value.
func TestInvalidField(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"amount fractional", `{"session_id":"S-1","seq":1,"type":"BILL_PAY","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":15.5,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"amount string", `{"session_id":"S-1","seq":1,"type":"BILL_PAY","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":"15","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"amount zero", `{"session_id":"S-1","seq":1,"type":"BILL_PAY","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":0,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"amount negative", `{"session_id":"S-1","seq":1,"type":"BILL_PAY","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":-5,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"unknown rail", `{"session_id":"S-1","seq":1,"type":"TRANSFER","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"rail":"SWIFT","device_id":"D-1","geo":"Dhaka","counterparty":{"account_id":"X-1","bank":"B","name":"N","first_seen":null},"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"bad timestamp", `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10 23:20:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"timestamp no offset", `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"timestamp fractional seconds", `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00.500+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"seq zero", `{"session_id":"S-1","seq":0,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"seq negative", `{"session_id":"S-1","seq":-1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"seq fractional", `{"session_id":"S-1","seq":1.5,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"unknown segment", `{"session_id":"S-1","seq":1,"type":"LOGIN","customer":{"id":"C-1","segment":"CRYPTO","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"device_id":"D-1","geo":"Dhaka","success":true,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"unknown age band", `{"session_id":"S-1","seq":1,"type":"LOGIN","customer":{"id":"C-1","segment":"STUDENT","age_band":"70-80","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"device_id":"D-1","geo":"Dhaka","success":true,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"success not bool", `{"session_id":"S-1","seq":1,"type":"LOGIN","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"device_id":"D-1","geo":"Dhaka","success":"yes","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"unknown entry_mode", `{"session_id":"S-1","seq":1,"type":"CARD_TXN","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"card_id":"CARD-1","merchant":{"id":"M-1","category":"GROCERY","country":"BD"},"entry_mode":"ATM","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"unknown verdict", `{"session_id":"S-1","seq":1,"type":"ANALYST_VERDICT","ref_seq":3,"verdict":"MAYBE","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"merchant not object", `{"session_id":"S-1","seq":1,"type":"CARD_TXN","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"card_id":"CARD-1","merchant":"GROCERY","entry_mode":"POS","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"customer not object", `{"session_id":"S-1","seq":1,"type":"LOGIN","customer":"C-1","device_id":"D-1","geo":"Dhaka","success":true,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
		{"session_id wrong type", `{"session_id":42,"seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, _ := decodeAndValidate(t, tc.body)
			if err == nil || err.Code != apierr.CodeInvalidField {
				t.Fatalf("want INVALID_FIELD, got %v", err)
			}
		})
	}
}

// TestUnknownType covers Problem Statement §8.4: UNKNOWN_TYPE.
func TestUnknownType(t *testing.T) {
	err, _ := decodeAndValidate(t, `{"session_id":"S-1","seq":1,"type":"TELEPORT","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`)
	if err == nil || err.Code != apierr.CodeUnknownType {
		t.Fatalf("want UNKNOWN_TYPE, got %v", err)
	}
}

// TestMemoMayBeAbsentOrNull checks the one optional field.
//
// Problem Statement §7.3: memo may be absent or null.
func TestMemoMayBeAbsentOrNull(t *testing.T) {
	withoutMemo := `{"session_id":"S-1","seq":1,"type":"TRANSFER","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"rail":"NPSB","device_id":"D-1","geo":"Dhaka","counterparty":{"account_id":"X-1","bank":"B","name":"N","first_seen":null},"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`
	if err, _ := decodeAndValidate(t, withoutMemo); err != nil {
		t.Fatalf("memo absent rejected: %s", err.Code)
	}
	withNull := `{"session_id":"S-1","seq":1,"type":"TRANSFER","customer":{"id":"C-1","segment":"STUDENT","age_band":"18-25","account_age_days":10,"last_active_days":1,"avg_monthly_out":0,"home_geo":"Dhaka"},"account_id":"A-1","amount":5,"rail":"NPSB","device_id":"D-1","geo":"Dhaka","counterparty":{"account_id":"X-1","bank":"B","name":"N","first_seen":null},"memo":null,"ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00"}`
	if err, _ := decodeAndValidate(t, withNull); err != nil {
		t.Fatalf("memo null rejected: %s", err.Code)
	}
}

// TestUnknownExtraFieldsIgnored checks Problem Statement §7.1: fields not
// listed in the document may appear on any event and are ignored.
func TestUnknownExtraFieldsIgnored(t *testing.T) {
	withExtra := `{"session_id":"S-1","seq":1,"type":"SESSION_END","ts":"2026-12-10T23:20:00+06:00","received_at":"2026-12-10T23:20:00+06:00","surprise":{"nested":[1,2]},"another":"x"}`
	if err, _ := decodeAndValidate(t, withExtra); err != nil {
		t.Fatalf("unknown fields rejected: %s", err.Code)
	}
}

// TestSessionStartValid checks a well-formed SESSION_START.
func TestSessionStartValid(t *testing.T) {
	body := `{"session_id":"S-014","seq":1,"type":"SESSION_START","ts":"2026-12-10T22:30:00+06:00","received_at":"2026-12-10T22:30:00+06:00","config":{"night_start":"2026-12-10T22:30:00+06:00","night_end":"2026-12-11T04:00:00+06:00","hold_capacity_per_hour":5,"gap_timeout_ms":1500,"accounts":[{"account_id":"A-113","customer_id":"C-113","balance":80000}],"rules":{"version":"R-1","default":{"decision":"APPROVE","reason":"NONE"},"rules":[{"id":"R-ATO-02","priority":10,"enabled":true,"text":"Some rule text."}]}}}`
	if err, _ := decodeAndValidate(t, body); err != nil {
		t.Fatalf("valid session start rejected: %s", err.Code)
	}
}

// TestSessionStartMissingConfig checks MISSING_FIELD for a SESSION_START
// without its config.
func TestSessionStartMissingConfig(t *testing.T) {
	body := `{"session_id":"S-014","seq":1,"type":"SESSION_START","ts":"2026-12-10T22:30:00+06:00","received_at":"2026-12-10T22:30:00+06:00"}`
	err, _ := decodeAndValidate(t, body)
	if err == nil || err.Code != apierr.CodeMissingField {
		t.Fatalf("want MISSING_FIELD, got %v", err)
	}
}

// TestErrorStatuses checks the status of each code.
//
// Problem Statement §8.4: status and code are both graded.
func TestErrorStatuses(t *testing.T) {
	cases := map[string]int{
		apierr.CodeMalformedJSON:     400,
		apierr.CodeMissingField:      400,
		apierr.CodeInvalidField:      400,
		apierr.CodeUnknownType:       400,
		apierr.CodeUnknownSession:    400,
		apierr.CodeUnknownAccount:    400,
		apierr.CodePayloadMismatch:   409,
		apierr.CodeStaleSeq:          409,
		apierr.CodeCompilationFailed: 422,
	}
	for code, want := range cases {
		if got := apierr.StatusFor(code); got != want {
			t.Errorf("%s: want status %d, got %d", code, want, got)
		}
	}
}
