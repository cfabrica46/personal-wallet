package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func TestIncomeDistributionHTTPContractsAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := ledger.NewService(db)
	s.Now = func() time.Time { return time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC) }
	if _, err = s.ConfigureTimezone("UTC"); err != nil {
		t.Fatal(err)
	}
	h := New(s, []string{"http://127.0.0.1:8787", "http://localhost:8787"}, "")
	call := func(method, path string, body any, key, origin, host string) *httptest.ResponseRecorder {
		t.Helper()
		var raw []byte
		if str, ok := body.(string); ok {
			raw = []byte(str)
		} else {
			raw, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewReader(raw))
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
			t.Fatalf("got %d want %d: %s", w.Code, status, w.Body)
		}
	}
	idOf := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		var v map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v["id"]
	}
	account := ledger.CreateAccountInput{Name: "Caja demo", Currency: "PEN", Kind: "cash", Liquidity: "liquid"}
	account.Opening.AmountMinor, account.Opening.EffectiveDate = "0", "2026-01-01"
	a, err := s.CreateAccount(account, "account")
	if err != nil {
		t.Fatal(err)
	}
	p := ledger.PlanInput{Kind: "expected_income", Currency: "PEN", Description: "Cobro demo", AmountMinor: "10000", Date: "2026-03-10", AccountID: a.AccountID}
	plan, err := s.CreatePlan(p, "plan")
	if err != nil {
		t.Fatal(err)
	}
	m := ledger.MovementInput{Kind: "income", Currency: "PEN", AmountMinor: "10000", EffectiveDate: "2026-03-10"}
	req := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: plan}, AccountID: a.AccountID, Movement: &m}
	f, err := s.CreateFund(ledger.FundInput{Name: "Ahorro demo", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	rule := ledger.IncomeRuleInput{Name: "Regla demo", Currency: "PEN", FundID: f, Kind: "percent", PercentBP: 3000, Priority: 1, EffectiveFrom: "2026-01-01", Enabled: true}
	w := call("POST", "/api/plans/"+plan+"/collections", req, "collect", "", "")
	expect(w, 201)
	var col ledger.RecordedCollection
	if err := json.Unmarshal(w.Body.Bytes(), &col); err != nil {
		t.Fatal(err)
	}
	w = call("POST", "/api/income-rules", rule, "rule", "", "")
	expect(w, 201)
	ruleID := idOf(w)
	paths := []struct {
		path    string
		body    any
		mutates bool
	}{
		{"/api/plans/" + plan + "/collections", req, true},
		{"/api/income-rules", rule, true},
		{"/api/income-rules/" + ruleID, ledger.IncomeRuleUpdate{IncomeRuleInput: rule, VersionID: ruleID}, true},
		{"/api/incomes/" + col.EventID + "/preview", struct{}{}, false},
		{"/api/incomes/" + col.EventID + "/distribution", ledger.DistributionConfirmation{PreviewToken: "wrong"}, true},
	}
	for i, route := range paths {
		key := fmt.Sprintf("security-%d", i)
		expect(call("POST", route.path, route.body, key, "https://hostile.invalid", ""), 403)
		expect(call("POST", route.path, route.body, key, "", "hostile.invalid"), 403)
		expect(call("POST", route.path, `{"unknown":1}`, key, "", ""), 400)
		expect(call("POST", route.path, `{} {}`, key, "", ""), 400)
		if route.mutates {
			expect(call("POST", route.path, route.body, "", "", ""), 400)
			expect(call("POST", route.path, route.body, "bad key", "", ""), 400)
		}
	}
	w = call("POST", "/api/incomes/"+col.EventID+"/preview", struct{}{}, "", "", "")
	expect(w, 200)
	var preview ledger.DistributionPreview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || !preview.Executable || preview.Lines[0].AmountMinor != "3000" {
		t.Fatal(preview, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM income_distributions`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	confirm := ledger.DistributionConfirmation{PreviewToken: preview.Token}
	w = call("POST", "/api/incomes/"+col.EventID+"/distribution", confirm, "confirm", "http://localhost:8787", "localhost:8787")
	expect(w, 201)
	dist := idOf(w)
	w = call("POST", "/api/incomes/"+col.EventID+"/distribution", confirm, "confirm", "", "")
	expect(w, 201)
	if idOf(w) != dist {
		t.Fatal("replay changed ID")
	}
	expect(call("POST", "/api/incomes/"+col.EventID+"/distribution", confirm, "duplicate", "", ""), 409)
	expect(call("POST", "/api/incomes/"+col.EventID+"/distribution", ledger.DistributionConfirmation{PreviewToken: "changed"}, "confirm", "", ""), 409)
	for _, path := range []string{"/api/income-rules", "/api/plans", "/api/distributions", "/api/distributions/" + dist} {
		expect(call("GET", path, nil, "", "", ""), 200)
	}
	expect(call("GET", "/api/distributions/missing", nil, "", "", ""), 404)
	expect(call("POST", "/api/incomes/"+a.OpeningEventID+"/preview", struct{}{}, "", "", ""), 422)
}
