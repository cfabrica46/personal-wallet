package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func TestTransferHTTPContractAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := ledger.NewService(db)
	if _, err := s.ConfigureTimezone("Etc/UTC"); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, name := range []string{"A", "B"} {
		in := ledger.CreateAccountInput{Name: name, Currency: "PEN", Kind: "cash", Liquidity: "liquid"}
		in.Opening.AmountMinor, in.Opening.EffectiveDate = "10000", "2026-01-01"
		result, err := s.CreateAccount(in, name)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, result.AccountID)
	}
	h := New(s, []string{"http://127.0.0.1:8787"}, "")
	call := func(body, key, origin, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8787/api/transfers", bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Origin", origin)
		if host != "" {
			r.Host = host
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	payload := ledger.TransferInput{SourceAccountID: ids[0], DestinationAccountID: ids[1], Currency: "PEN", AmountMinor: "100", EffectiveDate: "2026-01-02"}
	data, _ := json.Marshal(payload)
	body := string(data)
	for _, origin := range []string{"null", "https://hostile.invalid", "http://localhost:9999"} {
		if w := call(body, "security", origin, ""); w.Code != 403 {
			t.Fatal(w.Code, w.Body)
		}
	}
	if w := call(body, "security", "", "hostile.invalid"); w.Code != 403 {
		t.Fatal(w.Code, w.Body)
	}
	for _, invalid := range []string{`{"unknown":1}`, `{} {}`, `{"amount_minor":1}`} {
		if w := call(invalid, "json", "", ""); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, key := range []string{"", "bad key"} {
		if w := call(body, key, "", ""); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, amount := range []string{"0", "-1", "01", "1.1", "9223372036854775808"} {
		in := payload
		in.AmountMinor = amount
		bad, _ := json.Marshal(in)
		w := call(string(bad), "invalid", "", "")
		var failure struct{ Error struct{ Code string } }
		if w.Code != 422 || json.Unmarshal(w.Body.Bytes(), &failure) != nil || failure.Error.Code != "invalid_amount" {
			t.Fatal(w.Code, w.Body)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind='transfer'`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	w := call(body, "transfer", "", "")
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	first := w.Body.String()
	var result ledger.RecordedMovement
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.EventID == "" {
		t.Fatal(first, err)
	}
	if w := call(body, "transfer", "", ""); w.Code != 201 || w.Body.String() != first {
		t.Fatal(w.Code, w.Body)
	}
	payload.AmountMinor = "101"
	changed, _ := json.Marshal(payload)
	if w := call(string(changed), "transfer", "", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	for _, id := range ids {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/accounts/"+id+"/events", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var events []ledger.Event
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &events) != nil || len(events) != 2 || events[1].CounterpartyName == "" || events[1].ID != result.EventID {
			t.Fatal(w.Code, w.Body)
		}
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind='transfer'`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
