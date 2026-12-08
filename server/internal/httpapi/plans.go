package httpapi

import (
	"net/http"
	"personal-wallet/server/internal/ledger"
)

func registerPlans(mux *http.ServeMux, s *ledger.Service) {
	mux.HandleFunc("GET /api/plans", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Plans()
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/plans", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.PlanInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.CreatePlan(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/plans/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.PlanUpdate
		if !decode(w, r, &in) {
			return
		}
		id, err := s.UpdatePlan(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/plans/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.PlanVersionInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.CancelPlan(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/plans/{id}/payments", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.PlanPaymentInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.PayPlan(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
}
