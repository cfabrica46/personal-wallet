package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func TestBudgetHTTPContractAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := New(ledger.NewService(db), []string{"http://127.0.0.1:8787"}, "")
	call := func(method, path, body, key, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/api/categories", "/api/categories/missing", "/api/budgets"} {
		w := call("POST", path, `{}`, "hostile", "https://hostile.invalid")
		if w.Code != 403 {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
	}
	w := call("POST", "/api/categories", `{"name":"Demo","kind":"expense"}`, "", "")
	if w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/categories", `{"name":"Demo","kind":"expense","unknown":1}`, "bad", "")
	if w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/categories", `{"name":"Demo","kind":"expense"}`, "cat", "")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var c struct {
		ID string `json:"category_id"`
	}
	json.Unmarshal(w.Body.Bytes(), &c)
	body := `{"category_id":"` + c.ID + `","currency":"PEN","month":"2026-01","amount_minor":"30000"}`
	w = call("POST", "/api/budgets", body, "budget", "")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	first := w.Body.String()
	w = call("POST", "/api/budgets", body, "budget", "")
	if w.Code != 201 || first != w.Body.String() {
		t.Fatal(w.Body.String())
	}
	w = call("GET", "/api/budgets?currency=PEN&month=2026-01", "", "", "")
	var report ledger.MonthlyBudgetReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || len(report.Rows) != 2 || *report.Rows[0].RemainingMinor != "30000" {
		t.Fatal(w.Body.String())
	}
	w = call("GET", "/api/budgets?currency=PEN&month=2026-13", "", "", "")
	if w.Code != 422 {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/categories/"+c.ID, `{"name":"Demo archived","archived":true}`, "archive", "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/budgets", body, "another", "")
	if w.Code != 422 {
		t.Fatal(w.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM monthly_budget_versions`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("%d %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("metadata changed wealth: %d %v", count, err)
	}
}
