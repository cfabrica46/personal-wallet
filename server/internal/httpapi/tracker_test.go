package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
	"personal-wallet/server/internal/sqlite"
)

func TestTrackerBackendHTTPContractsAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := ledger.NewService(db)
	if _, err := s.ConfigureTimezone("UTC"); err != nil {
		t.Fatal(err)
	}
	h := New(s, []string{"http://127.0.0.1:8787", "http://localhost:8787"}, "")
	call := func(method, path string, body any, key, origin, host string) *httptest.ResponseRecorder {
		t.Helper()
		var data []byte
		if raw, ok := body.(string); ok {
			data = []byte(raw)
		} else {
			data, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if host != "" {
			r.Host = host
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("status %d want %d: %s", w.Code, status, w.Body)
		}
	}
	create := func(name, currency, amount string) ledger.CreatedAccount {
		in := ledger.CreateAccountInput{Name: name, Currency: money.Currency(currency), Kind: "cash", Liquidity: "liquid"}
		in.Opening.AmountMinor, in.Opening.EffectiveDate = amount, "2026-01-01"
		w := call("POST", "/api/accounts", in, name, "", "")
		expect(w, 201)
		var a ledger.CreatedAccount
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a, b := create("PEN", "PEN", "10000"), create("USD", "USD", "0")
	c, err := s.CreateCategory(ledger.CategoryInput{Name: "Salario", Kind: "income"}, "category")
	if err != nil {
		t.Fatal(err)
	}
	routes := []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/conversions", ledger.ConversionInput{SourceAccountID: a.AccountID, DestinationAccountID: b.AccountID, SourceCurrency: "PEN", DestinationCurrency: "USD", SourceAmountMinor: "100", DestinationAmountMinor: "30", SourceFeeMinor: "1", EffectiveDate: "2026-01-02"}},
		{"POST", "/api/events/" + a.OpeningEventID + "/reversals", ledger.CorrectionInput{Reason: "Prueba", EffectiveDate: "2026-01-02"}},
		{"POST", "/api/events/" + a.OpeningEventID + "/adjustments", ledger.OpeningAdjustmentInput{CorrectionInput: ledger.CorrectionInput{Reason: "Prueba", EffectiveDate: "2026-01-02"}, Currency: "PEN", DeltaMinor: "1"}},
		{"PATCH", "/api/accounts/" + a.AccountID, ledger.AccountUpdate{Name: "Caja", Kind: "cash", Liquidity: "liquid"}},
		{"POST", "/api/accounts/" + b.AccountID + "/archive", struct{}{}},
	}
	var before int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		for _, origin := range []string{"null", "https://hostile.invalid", "http://localhost:9999"} {
			expect(call(route.method, route.path, route.body, "security", origin, ""), 403)
		}
		expect(call(route.method, route.path, route.body, "security", "", "hostile.invalid"), 403)
		for _, body := range []string{`{"unknown":1}`, `{} {}`} {
			expect(call(route.method, route.path, body, "json", "", ""), 400)
		}
		for _, key := range []string{"", "bad key"} {
			expect(call(route.method, route.path, route.body, key, "", ""), 400)
		}
	}
	var after int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&after); err != nil || before != after {
		t.Fatal(before, after, err)
	}
	for _, route := range []string{"/api/events", "/api/reports", "/api/events/" + a.OpeningEventID, "/api/accounts/" + a.AccountID + "/versions"} {
		expect(call("GET", route, nil, "", "https://hostile.invalid", ""), 403)
		expect(call("GET", route, nil, "", "", "hostile.invalid"), 403)
		expect(call("GET", route, nil, "", "", ""), 200)
	}
	for _, query := range []string{"?unknown=x", "?from=", "?kind=income&kind=expense", "?from=2026-02-02&to=2026-01-01", "?to=2026-02-30", "?account_id=missing", "?kind=refund"} {
		expect(call("GET", "/api/events"+query, nil, "", "", ""), 422)
		expect(call("GET", "/api/reports"+query, nil, "", "", ""), 422)
	}
	conv := call("POST", routes[0].path, routes[0].body, "convert", "http://localhost:8787", "localhost:8787")
	expect(conv, 201)
	replay := call("POST", routes[0].path, routes[0].body, "convert", "", "")
	expect(replay, 201)
	if replay.Body.String() != conv.Body.String() {
		t.Fatal("replay changed")
	}
	var converted ledger.RecordedMovement
	if err := json.Unmarshal(conv.Body.Bytes(), &converted); err != nil {
		t.Fatal(err)
	}
	w := call("GET", "/api/events?kind=conversion&account_id="+a.AccountID+"&from=2026-01-02&to=2026-01-02", nil, "", "", "")
	expect(w, 200)
	var history []ledger.GlobalEvent
	if err := json.Unmarshal(w.Body.Bytes(), &history); err != nil || len(history) != 1 || len(history[0].Legs) != 3 {
		t.Fatal(w.Body, err)
	}
	expect(call("POST", "/api/events/"+converted.EventID+"/reversals", ledger.CorrectionInput{Reason: "Error de registro", EffectiveDate: "2026-02-01"}, "reverse", "", ""), 201)
	expect(call("POST", routes[2].path, routes[2].body, "adjust", "", ""), 201)
	expect(call("PATCH", routes[3].path, `{"name":"Caja","kind":"cash","liquidity":"liquid","currency":"USD"}`, "immutable", "", ""), 400)
	expect(call("PATCH", routes[3].path, routes[3].body, "edit", "", ""), 200)
	expect(call("POST", "/api/accounts/"+a.AccountID+"/events", ledger.MovementInput{Kind: "income", Currency: "PEN", AmountMinor: "100", EffectiveDate: "2026-03-01", CategoryID: c}, "income", "", ""), 201)
	expect(call("POST", routes[4].path, "null", "null", "", ""), 400)
	archive := call("POST", routes[4].path, struct{}{}, "archive", "", "")
	expect(archive, 200)
	expect(call("POST", routes[4].path, struct{}{}, "archive", "", ""), 200)
	expect(call("POST", "/api/accounts/"+b.AccountID+"/events", ledger.MovementInput{Kind: "income", Currency: "USD", AmountMinor: "1", EffectiveDate: "2026-03-01"}, "archived", "", ""), 422)
	report := call("GET", "/api/reports?from=2026-02-01&to=2026-02-28", nil, "", "", "")
	expect(report, 200)
	var summary ledger.TrackerReport
	if err := json.Unmarshal(report.Body.Bytes(), &summary); err != nil || summary.Currencies[0].FeeMinor != "0" || summary.Currencies[0].CorrectiveFeeMinor != "-1" || summary.Currencies[0].AdjustmentMinor != "0" {
		t.Fatal(report.Body, err)
	}
	if !strings.Contains(report.Body.String(), `"archived":true`) {
		t.Fatal("archived account excluded")
	}
	expect(call("GET", "/api/events/missing", nil, "", "", ""), 404)
}
