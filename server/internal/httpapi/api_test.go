package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func TestAccountHTTPFlowAndSecurity(t *testing.T) {
	db, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	static := t.TempDir()
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte("<h1>Synthetic UI</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	h := New(ledger.NewService(db), []string{"http://127.0.0.1:8787"}, static)
	call := func(method, path, body, key, origin string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/", "", "", ""); w.Code != 200 {
		t.Fatal("static UI failed", w.Code)
	}
	if w := call("PUT", "/api/settings", `{"timezone":"UTC"}`, "", "https://hostile.invalid"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call("PUT", "/api/settings", `{"timezone":"UTC","unknown":1}`, "", ""); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	if w := call("PUT", "/api/settings", `{"timezone":"UTC"} {}`, "", ""); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	if w := call("PUT", "/api/settings", `{"timezone":"UTC"}`, "", ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	body := `{"name":"Synthetic","currency":"USD","kind":"cash","liquidity":"liquid","opening":{"amount_minor":"9007199254740993","effective_date":"2026-01-01"}}`
	if w := call("POST", "/api/accounts", body, "", ""); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	w := call("POST", "/api/accounts", body, "request-1", "")
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	first := w.Body.String()
	if w = call("POST", "/api/accounts", body, "request-1", ""); w.Code != 201 || w.Body.String() != first {
		t.Fatal(w.Body.String())
	}
	var result ledger.CreatedAccount
	json.Unmarshal([]byte(first), &result)
	w = call("GET", "/api/accounts/"+result.AccountID, "", "", "")
	var a ledger.Account
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || a.BalanceMinor != "9007199254740993" {
		t.Fatalf("%+v %v", a, err)
	}
	if w := call("GET", "/api/accounts/"+result.AccountID+"/events", "", "", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := call("GET", "/api/accounts/missing", "", "", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	path := "/api/accounts/" + result.AccountID + "/events"
	expense := `{"kind":"expense","amount_minor":"1","effective_date":"2026-01-01","currency":"USD"}`
	for _, tc := range []struct {
		body, key, origin string
		status            int
	}{
		{expense, "expense", "https://hostile.invalid", 403},
		{expense, "", "", 400},
		{`{"amount_minor":1}`, "expense", "", 400},
		{expense, "request-1", "", 409},
	} {
		if w := call("POST", path, tc.body, tc.key, tc.origin); w.Code != tc.status {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	before := call("GET", path, "", "", "")
	var events []ledger.Event
	if err := json.Unmarshal(before.Body.Bytes(), &events); err != nil || len(events) != 1 {
		t.Fatalf("rejected writes: %s", before.Body.String())
	}
	if w := call("POST", path, expense, "expense", ""); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	if w := call("POST", "/api/accounts", `{"opening":{"amount_minor":1}}`, "bad", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
	r := httptest.NewRequest(http.MethodGet, "http://rebind.invalid/api/accounts", nil)
	out := httptest.NewRecorder()
	h.ServeHTTP(out, r)
	if out.Code != 403 {
		t.Fatal("untrusted Host accepted")
	}
}

func TestAccountOriginBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, url, origin, site, forwarded string
		status                             int
	}{
		{"ip", "http://127.0.0.1:8787/api/accounts", "http://127.0.0.1:8787", "same-origin", "", 201},
		{"localhost", "http://localhost:8787/api/accounts", "http://localhost:8787", "same-origin", "", 201},
		{"hostile host", "http://rebind.invalid:8787/api/accounts", "http://127.0.0.1:8787", "", "", 403},
		{"hostile origin", "http://127.0.0.1:8787/api/accounts", "https://hostile.invalid", "", "", 403},
		{"null origin", "http://127.0.0.1:8787/api/accounts", "null", "", "", 403},
		{"wrong scheme", "http://127.0.0.1:8787/api/accounts", "https://localhost:8787", "", "", 403},
		{"wrong port", "http://127.0.0.1:8787/api/accounts", "http://localhost:8788", "", "", 403},
		{"dev not enabled", "http://127.0.0.1:8787/api/accounts", "http://localhost:5173", "", "", 403},
		{"cross-site", "http://127.0.0.1:8787/api/accounts", "http://127.0.0.1:8787", "cross-site", "", 403},
		{"forwarded host ignored", "http://rebind.invalid:8787/api/accounts", "", "", "localhost:8787", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := sqlite.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			service := ledger.NewService(db)
			if _, err := service.ConfigureTimezone("Etc/UTC"); err != nil {
				t.Fatal(err)
			}
			h := New(service, []string{"http://127.0.0.1:8787", "http://localhost:8787"}, "")
			body := `{"name":"Synthetic","currency":"PEN","kind":"cash","liquidity":"liquid","opening":{"amount_minor":"0","effective_date":"2026-01-01"}}`
			r := httptest.NewRequest("POST", tc.url, bytes.NewBufferString(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", "origin-boundary")
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("X-Forwarded-Host", tc.forwarded)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			accounts, err := service.Accounts()
			if err != nil {
				t.Fatal(err)
			}
			if tc.status == 403 && len(accounts) != 0 {
				t.Fatal("forbidden request wrote financial data")
			}
		})
	}
}
