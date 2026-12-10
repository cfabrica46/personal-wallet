package ledger

import (
	"database/sql"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type ConversionInput struct {
	SourceAccountID        string         `json:"source_account_id"`
	DestinationAccountID   string         `json:"destination_account_id"`
	SourceCurrency         money.Currency `json:"source_currency"`
	DestinationCurrency    money.Currency `json:"destination_currency"`
	SourceAmountMinor      string         `json:"source_amount_minor"`
	DestinationAmountMinor string         `json:"destination_amount_minor"`
	SourceFeeMinor         string         `json:"source_fee_minor"`
	EffectiveDate          string         `json:"effective_date"`
}

func (s *Service) Convert(in ConversionInput, key string) (RecordedMovement, error) {
	r, err := s.recordOnce(key, struct {
		Operation string
		ConversionInput
	}{"conversion", in}, func(tx *sql.Tx, r *writeResult) error {
		src, err := positiveUnits(in.SourceAmountMinor)
		if err != nil {
			return problem(422, "invalid_amount", "source_amount_minor", "Usa un principal positivo en unidades menores.")
		}
		dst, err := positiveUnits(in.DestinationAmountMinor)
		if err != nil {
			return problem(422, "invalid_amount", "destination_amount_minor", "Usa un importe destino positivo en unidades menores.")
		}
		fee, err := strconv.ParseInt(in.SourceFeeMinor, 10, 64)
		if err != nil || !minorPattern.MatchString(in.SourceFeeMinor) {
			return problem(422, "invalid_amount", "source_fee_minor", "Indica la comisión en unidades menores, incluido cero.")
		}
		_, err = (money.Amount{Units: src, Currency: in.SourceCurrency}).Add(money.Amount{Units: fee, Currency: in.SourceCurrency})
		if err != nil {
			return problem(422, "invalid_amount", "source_fee_minor", "El débito total no es representable.")
		}
		if in.SourceAccountID == in.DestinationAccountID || in.SourceCurrency == in.DestinationCurrency {
			return problem(422, "currency_mismatch", "destination_account_id", "Una conversión requiere cuentas distintas de monedas diferentes.")
		}
		accounts := []*accountRow{}
		for _, endpoint := range []struct {
			id, field string
			currency  money.Currency
		}{
			{in.SourceAccountID, "source_account_id", in.SourceCurrency}, {in.DestinationAccountID, "destination_account_id", in.DestinationCurrency},
		} {
			a, err := activeAccount(tx, endpoint.id, endpoint.field)
			if err != nil {
				return err
			}
			if !money.Supported(endpoint.currency) || a.Currency != endpoint.currency {
				return problem(422, "currency_mismatch", endpoint.field, "La moneda debe coincidir con la cuenta.")
			}
			if err := validateMovementDate(tx, a.ID, in.EffectiveDate, s.Now()); err != nil {
				return err
			}
			accounts = append(accounts, a)
		}
		r.accountID, r.eventID = in.SourceAccountID, NewID("evt")
		if _, err := tx.Exec(`INSERT INTO events(id,kind,occurred_at,created_at,idempotency_key,effective_date) VALUES(?,'conversion',?,?,?,?)`,
			r.eventID, in.EffectiveDate, s.Now().UTC().Format(time.RFC3339Nano), key, in.EffectiveDate); err != nil {
			return err
		}
		if err := attributeCycle(tx, r.eventID, "", in.EffectiveDate); err != nil {
			return err
		}
		for _, leg := range []struct {
			account  string
			n        int64
			currency money.Currency
			role     string
		}{
			{in.SourceAccountID, -src, in.SourceCurrency, "source"}, {in.DestinationAccountID, dst, in.DestinationCurrency, "destination"}, {in.SourceAccountID, -fee, in.SourceCurrency, "fee"},
		} {
			if leg.role == "fee" && fee == 0 {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO legs(id,event_id,account_id,amount,currency,role) VALUES(?,?,?,?,?,?)`, NewID("leg"), r.eventID, leg.account, leg.n, leg.currency, leg.role); err != nil {
				return err
			}
		}
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		for _, a := range accounts {
			if err := checkDailyCloses(tx, a); err != nil {
				return err
			}
			if _, err := projectWallet(tx, a.Currency, today); err != nil {
				return err
			}
		}
		return nil
	})
	return RecordedMovement{r.eventID}, err
}

func activeAccount(tx *sql.Tx, id, field string) (*accountRow, error) {
	a, err := getAccount(tx, id)
	if e, ok := err.(*Error); ok && e.Code == CodeNotFound {
		return nil, problem(404, "account_not_found", field, "Cuenta no encontrada.")
	}
	if err != nil {
		return nil, err
	}
	if a.Archived {
		return nil, problem(422, "account_archived", field, "La cuenta está archivada.")
	}
	return a, nil
}
