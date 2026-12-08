package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func TestLiquidityHTTPContractSecurityAndNoFinancialWrites(t *testing.T) {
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
	call := func(method, path, body, key, origin, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:8787"+path, bytes.NewBufferString(body))
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if host != "" {
			r.Host = host
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, origin := range []string{"null", "https://hostile.invalid", "http://localhost:9999"} {
		if w := call("POST", "/api/liquidity/buffer", `{}`, "bad", origin, ""); w.Code != 403 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, method := range []string{"GET", "POST"} {
		if w := call(method, "/api/liquidity/buffer", `{}`, "bad", "", "hostile.invalid"); w.Code != 403 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, body := range []string{`{"unknown":1}`, `{} {}`, `{"amount_minor":1}`} {
		if w := call("POST", "/api/liquidity/buffer", body, "json", "", ""); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	if w := call("POST", "/api/liquidity/buffer", `{}`, "", "", ""); w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
	for _, body := range []string{`{"currency":"EUR","amount_minor":"0"}`, `{"currency":"PEN","amount_minor":"-1"}`} {
		if w := call("POST", "/api/liquidity/buffer", body, "invalid", "", ""); w.Code != 422 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, currency := range []string{"", "EUR", "pen"} {
		if w := call("GET", "/api/liquidity?currency="+currency, "", "", "", ""); w.Code != 422 {
			t.Fatal(w.Code, w.Body)
		}
	}
	body := `{"currency":"PEN","amount_minor":"123","version_id":""}`
	w := call("POST", "/api/liquidity/buffer", body, "buffer", "", "")
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	first := w.Body.String()
	if w := call("POST", "/api/liquidity/buffer", body, "buffer", "", ""); w.Code != 201 || w.Body.String() != first {
		t.Fatal(w.Code, w.Body)
	}
	if w := call("POST", "/api/liquidity/buffer", body, "stale", "", ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	w = call("GET", "/api/liquidity?currency=PEN", "", "", "", "")
	var r ledger.LiquidityReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.AvailableMinor != "-123" || len(r.BufferVersions) != 1 {
		t.Fatal(w.Code, w.Body)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM liquidity_buffer_versions`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
