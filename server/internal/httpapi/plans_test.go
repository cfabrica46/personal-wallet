package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func TestPlansHTTPContractAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := ledger.NewService(db)
	h := New(s, []string{"http://127.0.0.1:8787"}, "")
	call := func(path, body, key, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8787"+path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/api/plans", "/api/plans/demo", "/api/plans/demo/cancel", "/api/plans/demo/payments"} {
		for _, origin := range []string{"https://hostile.invalid", "null", "http://localhost:9999"} {
			if w := call(path, `{}`, "hostile", origin); w.Code != 403 {
				t.Fatal(w.Code, w.Body.String())
			}
		}
		if w := call(path, `{"unknown":1}`, "json", ""); w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w := call(path, `{}`, "", ""); w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	body := `{"kind":"commitment","currency":"PEN","description":"Servicio demo","amount_minor":"10000","date":"2026-03-01","category_id":"","fund_id":"","account_id":""}`
	w := call("/api/plans", body, "create", "")
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	first := w.Body.String()
	w = call("/api/plans", body, "create", "")
	if w.Code != 201 || w.Body.String() != first {
		t.Fatal(w.Code, w.Body.String())
	}
	w = call("/api/plans/"+result.ID+"/cancel", `{"version_id":"outdated"}`, "stale", "")
	if w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = call("/api/plans/"+result.ID+"/payments", `{"version_id":"`+result.ID+`"}`, "invalid-payment", "")
	if w.Code != 422 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = call("/api/plans/"+result.ID+"/cancel", `{"version_id":"`+result.ID+`"}`, "cancel", "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	get := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/plans", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, get)
	var plans []ledger.Plan
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &plans) != nil || len(plans) != 1 || plans[0].CancelledMinor != "10000" {
		t.Fatal(w.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
