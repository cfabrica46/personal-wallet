// Package httpapi maps transport contracts to ledger services; it owns no balances.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"

	driver "modernc.org/sqlite"
	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
)

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, err error) {
	var p *ledger.Problem
	if !errors.As(err, &p) {
		p = &ledger.Problem{Code: "internal_error", Message: "No se pudo completar la operación.", Status: 500}
		var dbErr *driver.Error
		if errors.As(err, &dbErr) && (dbErr.Code()&255 == 5 || dbErr.Code()&255 == 6) {
			p = &ledger.Problem{Code: "database_busy", Message: "La base está ocupada. Reintenta con la misma key.", Status: 503}
		}
	}
	send(w, p.Status, map[string]any{"error": p})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		failure(w, &ledger.Problem{Code: "invalid_json", Message: "Se requiere application/json.", Status: 400})
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	err = d.Decode(v)
	if err == nil {
		var extra any
		if d.Decode(&extra) != io.EOF {
			err = errors.New("trailing JSON")
		}
	}
	if err != nil {
		failure(w, &ledger.Problem{Code: "invalid_json", Message: "JSON inválido, demasiado grande o con campos desconocidos.", Status: 400})
		return false
	}
	return true
}

// New allows only explicit local hosts/origins. No wildcard CORS or cookies.
func New(s *ledger.Service, origins []string, staticDir string) http.Handler {
	mux := http.NewServeMux()
	registerPlans(mux, s)
	registerLiquidity(mux, s)
	registerTracker(mux, s)
	registerIncomeDistribution(mux, s)
	mux.HandleFunc("GET /api/planning", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Planning()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/cycles", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CycleInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.StartCycle(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/planning/calendar", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CalendarInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.SetCalendar(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/planning/budgets", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.PeriodBudgetInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.SetPeriodBudget(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("GET /api/planning/budgets", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.PeriodBudgets(ledger.PeriodQuery{CycleID: q.Get("cycle_id"), Currency: money.Currency(q.Get("currency")), Kind: q.Get("kind"), ReferenceDate: q.Get("reference_date"), CalendarID: q.Get("calendar_id"), PeriodID: q.Get("period_id")})
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/categories", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Categories()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/categories", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CategoryInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.CreateCategory(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"category_id": id})
	})
	mux.HandleFunc("POST /api/categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CategoryUpdate
		if !decode(w, r, &in) {
			return
		}
		id, err := s.UpdateCategory(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, map[string]string{"category_id": id})
	})
	mux.HandleFunc("POST /api/budgets", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.BudgetInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.SetBudget(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"budget_version_id": id})
	})
	mux.HandleFunc("GET /api/budgets", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MonthlyBudgets(money.Currency(r.URL.Query().Get("currency")), r.URL.Query().Get("month"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/wallet/{currency}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Wallet(money.Currency(r.PathValue("currency")))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/funds", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.FundInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.CreateFund(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"fund_id": id})
	})
	mux.HandleFunc("POST /api/allocations", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.AllocationInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.Allocate(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"operation_id": id})
	})
	mux.HandleFunc("POST /api/fund-group", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.FundGroupInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.SetFundGroup(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, map[string]string{"fund_id": id})
	})
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Settings()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Timezone string `json:"timezone"`
		}
		if !decode(w, r, &in) {
			return
		}
		v, err := s.ConfigureTimezone(in.Timezone)
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/transfers", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.TransferInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.Transfer(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, v)
	})
	mux.HandleFunc("POST /api/accounts", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CreateAccountInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.CreateAccount(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		w.Header().Set("Location", "/api/accounts/"+v.AccountID)
		send(w, 201, v)
	})
	mux.HandleFunc("GET /api/accounts", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Accounts()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Account(r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/accounts/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.MovementInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.RecordMovement(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, v)
	})
	mux.HandleFunc("GET /api/accounts/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Events(r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		failure(w, &ledger.Problem{Code: "not_found", Message: "Ruta no encontrada.", Status: 404})
	})
	if staticDir != "" {
		files := http.FileServer(http.Dir(staticDir))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				w.WriteHeader(405)
				return
			}
			files.ServeHTTP(w, r)
		})
	}
	hosts := map[string]bool{}
	allowed := map[string]bool{}
	for _, origin := range origins {
		u, err := url.Parse(origin)
		if err == nil {
			hosts[u.Host] = true
			allowed[origin] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		field := ""
		if !hosts[r.Host] {
			field = "host"
		} else if r.Header.Get("Origin") != "" && !allowed[r.Header.Get("Origin")] {
			field = "origin"
		} else if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			field = "sec_fetch_site"
		}
		if field != "" {
			failure(w, &ledger.Problem{Code: "forbidden_origin", Field: field, Message: "Host u origen no autorizado. Usa la URL local del servidor; si usas Vite, inicia el backend con -dev y el puerto correspondiente.", Status: 403})
			return
		}
		mux.ServeHTTP(w, r)
	})
}
