package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
	"testing"
)

func TestPlanningHTTPContractAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := ledger.NewService(db)
	if _, err := s.ConfigureTimezone("Etc/UTC"); err != nil {
		t.Fatal(err)
	}
	h := New(s, []string{"http://127.0.0.1:8787"}, "")
	call := func(method, path, body, key, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/api/cycles", "/api/planning/calendar", "/api/planning/budgets"} {
		for _, origin := range []string{"https://hostile.invalid", "null", "http://localhost:9999"} {
			w := call("POST", path, `{}`, "hostile", origin)
			if w.Code != 403 {
				t.Fatal(path, w.Code, w.Body.String())
			}
		}
	}
	w := call("POST", "/api/cycles", `{"name":"Demo","previous_id":"","unknown":1}`, "bad", "")
	if w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/cycles", `{"name":"Demo","previous_id":""}`, "", "")
	if w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/cycles", `{"name":"Demo","previous_id":""}`, "cycle", "")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	first := w.Body.String()
	w = call("POST", "/api/cycles", `{"name":"Demo","previous_id":""}`, "cycle", "")
	if w.Code != 201 || w.Body.String() != first {
		t.Fatal(w.Body.String())
	}
	w = call("POST", "/api/cycles", `{"name":"Other demo","previous_id":""}`, "stale", "")
	if w.Code != 409 {
		t.Fatal(w.Body.String())
	}
	for _, body := range []string{`{"week_start":1}`, `{"week_start":1,"weekend_start":-1,"weekend_end":0}`, `{"week_start":1.5,"weekend_start":6,"weekend_end":0}`} {
		w = call("POST", "/api/planning/calendar", body, "bad-calendar", "")
		if w.Code != 400 && w.Code != 422 {
			t.Fatal(w.Body.String())
		}
	}
	w = call("GET", "/api/planning", "", "", "")
	var state ledger.PlanningState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || len(state.Cycles) != 1 {
		t.Fatal(w.Body.String())
	}
	w = call("GET", "/api/planning/budgets?currency=PEN&kind=cycle&cycle_id="+state.Cycles[0].ID, "", "", "")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("%d %v", count, err)
	}
}
