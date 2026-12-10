package httpapi

import (
	"net/http"
	"net/url"

	"personal-wallet/server/internal/ledger"
)

func eventFilter(w http.ResponseWriter, r *http.Request) (ledger.EventFilter, bool) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		failure(w, &ledger.Problem{Status: 422, Code: "invalid_filter", Message: "Consulta inválida."})
		return ledger.EventFilter{}, false
	}
	for key, values := range q {
		switch key {
		case "account_id", "kind", "category_id", "from", "to":
		default:
			failure(w, &ledger.Problem{Status: 422, Code: "invalid_filter", Field: key, Message: "Filtro desconocido."})
			return ledger.EventFilter{}, false
		}
		if len(values) != 1 || values[0] == "" {
			failure(w, &ledger.Problem{Status: 422, Code: "invalid_filter", Field: key, Message: "Indica un único valor no vacío por filtro."})
			return ledger.EventFilter{}, false
		}
	}
	return ledger.EventFilter{AccountID: q.Get("account_id"), Kind: q.Get("kind"), CategoryID: q.Get("category_id"), From: q.Get("from"), To: q.Get("to")}, true
}

func registerTracker(mux *http.ServeMux, s *ledger.Service) {
	mux.HandleFunc("POST /api/conversions", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.ConversionInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.Convert(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, v)
	})
	mux.HandleFunc("POST /api/events/{id}/reversals", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CorrectionInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.Reverse(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, v)
	})
	mux.HandleFunc("POST /api/events/{id}/adjustments", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.OpeningAdjustmentInput
		if !decode(w, r, &in) {
			return
		}
		v, err := s.AdjustOpening(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, v)
	})
	mux.HandleFunc("PATCH /api/accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.AccountUpdate
		if !decode(w, r, &in) {
			return
		}
		v, err := s.UpdateAccount(r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, map[string]string{"version_id": v})
	})
	mux.HandleFunc("POST /api/accounts/{id}/archive", func(w http.ResponseWriter, r *http.Request) {
		var in *struct{}
		if !decode(w, r, &in) {
			return
		}
		if in == nil {
			failure(w, &ledger.Problem{Status: 400, Code: "invalid_json", Message: "Envía un objeto JSON vacío para confirmar el archivo."})
			return
		}
		v, err := s.ArchiveAccount(r.PathValue("id"), r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, map[string]string{"version_id": v})
	})
	mux.HandleFunc("GET /api/accounts/{id}/versions", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.AccountVersions(r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		f, ok := eventFilter(w, r)
		if !ok {
			return
		}
		v, err := s.GlobalEvents(f)
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.EventDetail(r.PathValue("id"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("GET /api/reports", func(w http.ResponseWriter, r *http.Request) {
		f, ok := eventFilter(w, r)
		if !ok {
			return
		}
		v, err := s.Reports(f)
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
}
