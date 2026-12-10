package ledger

import (
	"database/sql"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type TransferInput struct {
	SourceAccountID      string         `json:"source_account_id"`
	DestinationAccountID string         `json:"destination_account_id"`
	Currency             money.Currency `json:"currency"`
	AmountMinor          string         `json:"amount_minor"`
	EffectiveDate        string         `json:"effective_date"`
}

// Transfer moves physical money, never virtual purpose. Both legs, cycle
// attribution and replay result commit together; retry precedes mutable checks.
func (s *Service) Transfer(in TransferInput, key string) (RecordedMovement, error) {
	payload := struct {
		Operation string `json:"operation"`
		TransferInput
	}{"transfer", in}
	result, err := s.recordOnce(key, payload, func(tx *sql.Tx, result *writeResult) error {
		units, err := strconv.ParseInt(in.AmountMinor, 10, 64)
		if err != nil || units <= 0 || !minorPattern.MatchString(in.AmountMinor) {
			return problem(422, "invalid_amount", "amount_minor", "Usa un importe positivo en unidades menores, sin signo ni ceros iniciales.")
		}
		if in.SourceAccountID == in.DestinationAccountID {
			return problem(422, "same_account", "destination_account_id", "Selecciona una cuenta destino distinta del origen.")
		}
		accounts := make([]*accountRow, 0, 2)
		now := s.Now()
		for _, endpoint := range []struct{ id, field string }{
			{in.SourceAccountID, "source_account_id"},
			{in.DestinationAccountID, "destination_account_id"},
		} {
			account, err := getAccount(tx, endpoint.id)
			if e, ok := err.(*Error); ok && e.Code == CodeNotFound {
				return problem(404, "account_not_found", endpoint.field, "Cuenta no encontrada.")
			}
			if err != nil {
				return err
			}
			if account.Archived {
				return problem(422, "account_archived", endpoint.field, "Selecciona una cuenta activa; esta cuenta está archivada.")
			}
			if !money.Supported(in.Currency) || account.Currency != in.Currency {
				return problem(422, "currency_mismatch", endpoint.field, "Ambas cuentas deben tener la misma moneda que la transferencia.")
			}
			if err := validateMovementDate(tx, account.ID, in.EffectiveDate, now); err != nil {
				return err
			}
			accounts = append(accounts, account)
		}
		result.accountID, result.eventID = in.SourceAccountID, NewID("evt")
		if _, err := tx.Exec(`INSERT INTO events(id,kind,occurred_at,created_at,idempotency_key,effective_date)
			VALUES(?,'transfer',?,?,?,?)`, result.eventID, in.EffectiveDate, now.UTC().Format(time.RFC3339Nano), key, in.EffectiveDate); err != nil {
			return err
		}
		if err := attributeCycle(tx, result.eventID, "", in.EffectiveDate); err != nil {
			return err
		}
		for i, account := range accounts {
			amount, role := -units, "source"
			if i == 1 {
				amount, role = units, "destination"
			}
			if _, err := tx.Exec(`INSERT INTO legs(id,event_id,account_id,amount,currency,role) VALUES(?,?,?,?,?,?)`,
				NewID("leg"), result.eventID, account.ID, amount, in.Currency, role); err != nil {
				return err
			}
		}
		for _, account := range accounts {
			if err := checkDailyCloses(tx, account); err != nil {
				return err
			}
		}
		return nil
	})
	return RecordedMovement{result.eventID}, err
}
