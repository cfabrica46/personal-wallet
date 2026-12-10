package httpapi

import (
	"net/http"

	"personal-wallet/server/internal/ledger"
)

func registerIncomeDistribution(mux *http.ServeMux, s *ledger.Service) {
	mux.HandleFunc("POST /api/plans/{id}/collections", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.PlanPaymentInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.CollectPlan(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, v)
	})
	mux.HandleFunc("GET /api/income-rules", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.IncomeRules()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/income-rules", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.IncomeRuleInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.CreateIncomeRule(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/income-rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.IncomeRuleUpdate
		if !decode(w, r, &in) {
			return
		}
		id, err := s.UpdateIncomeRule(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/incomes/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if !decode(w, r, &in) {
			return
		}
		v, err := s.PreviewDistribution(r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/incomes/{id}/distribution", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.DistributionConfirmation
		if !decode(w, r, &in) {
			return
		}
		id, err := s.ConfirmDistribution(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("GET /api/distributions", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Distributions()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/distributions/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Distribution(r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
}
