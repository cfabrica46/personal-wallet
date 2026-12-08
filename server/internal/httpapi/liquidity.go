package httpapi

import (
	"net/http"
	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
)

func registerLiquidity(mux *http.ServeMux, s *ledger.Service) {
	mux.HandleFunc("GET /api/liquidity", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Liquidity(money.Currency(r.URL.Query().Get("currency")))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, v)
	})
	mux.HandleFunc("POST /api/liquidity/buffer", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.LiquidityBufferInput
		if !decode(w, r, &in) {
			return
		}
		id, err := s.SetLiquidityBuffer(in, r.Header.Get("Idempotency-Key"))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 201, map[string]string{"id": id})
	})
}
