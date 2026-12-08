package ledger

import (
	"database/sql"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type MovementInput struct {
	Kind          string         `json:"kind"`
	Currency      money.Currency `json:"currency"`
	AmountMinor   string         `json:"amount_minor"`
	EffectiveDate string         `json:"effective_date"`
	FundID        string         `json:"fund_id,omitempty"`
	CategoryID    string         `json:"category_id,omitempty"`
	CycleID       string         `json:"cycle_id,omitempty"`
}

type RecordedMovement struct {
	EventID string `json:"event_id"`
}

func (s *Service) RecordMovement(accountID string, in MovementInput, key string) (RecordedMovement, error) {
	payload := struct {
		AccountID string `json:"account_id"`
		MovementInput
	}{accountID, in}
	result, err := s.recordOnce(key, payload, func(tx *sql.Tx, result *writeResult) error {
		return s.recordMovementTx(tx, accountID, in, key, result)
	})
	return RecordedMovement{result.eventID}, err
}

// Shared transaction body: planned payments and ordinary movements use the same
// financial checks, without nested transactions or a second idempotency record.
func (s *Service) recordMovementTx(tx *sql.Tx, accountID string, in MovementInput, key string, result *writeResult) error {
	if in.Kind != "income" && in.Kind != "expense" {
		return problem(422, "invalid_kind", "kind", "Selecciona ingreso o gasto.")
	}
	units, err := strconv.ParseInt(in.AmountMinor, 10, 64)
	if err != nil || units <= 0 || !minorPattern.MatchString(in.AmountMinor) {
		return problem(422, "invalid_amount", "amount_minor", "Usa un importe positivo en unidades menores, sin signo ni ceros iniciales.")
	}
	account, err := getAccount(tx, accountID)
	if e, ok := err.(*Error); ok && e.Code == CodeNotFound {
		return problem(404, "account_not_found", "", "Cuenta no encontrada.")
	}
	if err != nil {
		return err
	}
	if account.Archived {
		return problem(422, "account_archived", "", "La cuenta está archivada.")
	}
	if !money.Supported(in.Currency) || account.Currency != in.Currency {
		return problem(422, "currency_mismatch", "currency", "La moneda debe coincidir con la cuenta.")
	}
	now := s.Now()
	if err := validateMovementDate(tx, accountID, in.EffectiveDate, now); err != nil {
		return err
	}
	if in.Kind == "expense" {
		units = -units // strictly positive int64 magnitude
	}
	if in.CategoryID != "" {
		if in.Kind != "expense" {
			return problem(422, "category_kind_mismatch", "category_id", "En este recorrido solo se categorizan gastos.")
		}
		if err := validateExpenseCategory(tx, in.CategoryID); err != nil {
			return err
		}
	}
	result.accountID, result.eventID = accountID, NewID("evt")
	_, err = tx.Exec(`INSERT INTO events(id,kind,occurred_at,created_at,idempotency_key,effective_date,category_id) VALUES(?,?,?,?,?,?,NULLIF(?,''))`,
		result.eventID, in.Kind, in.EffectiveDate, now.UTC().Format(time.RFC3339Nano), key, in.EffectiveDate, in.CategoryID)
	if err != nil {
		return err
	}
	if err = attributeCycle(tx, result.eventID, in.CycleID, in.EffectiveDate); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO legs(id,event_id,account_id,amount,currency,role) VALUES(?,?,?,?,?,'main')`,
		NewID("leg"), result.eventID, accountID, units, in.Currency)
	if err != nil {
		return err
	}
	if err = checkDailyCloses(tx, account); err != nil {
		return err
	}
	if in.FundID != "" {
		if in.Kind != "expense" {
			return problem(422, "invalid_source", "", "Solo un gasto puede consumir una cuenta virtual.")
		}
		if err = validateFund(tx, in.FundID, in.Currency); err != nil {
			return err
		}
		if err = s.virtualEntry(tx, NewID("op"), AllocationInput{Source: in.FundID, Date: in.EffectiveDate}, -units, result.eventID); err != nil {
			return err
		}
	}
	today, err := walletToday(tx, now)
	if err != nil {
		return err
	}
	_, err = projectWallet(tx, in.Currency, today)
	return err
}

func validateMovementDate(tx *sql.Tx, accountID, date string, now time.Time) error {
	var opening string
	var zone sql.NullString
	err := tx.QueryRow(`SELECT e.effective_date,s.timezone FROM events e JOIN legs l ON l.event_id=e.id
		CROSS JOIN settings s WHERE e.kind='opening' AND l.account_id=? AND s.id=1`, accountID).Scan(&opening, &zone)
	if err != nil {
		return err
	}
	if !zone.Valid {
		return problem(422, "timezone_required", "", "La cuenta no tiene un calendario financiero configurado.")
	}
	loc, err := time.LoadLocation(zone.String)
	if err != nil {
		return err
	}
	parsed, err := time.Parse(time.DateOnly, date)
	if err != nil || parsed.Format(time.DateOnly) != date || date < opening || date > now.In(loc).Format(time.DateOnly) {
		return problem(422, "invalid_date", "effective_date", "Usa una fecha desde la apertura ("+opening+") hasta hoy.")
	}
	return nil
}

// Only closes are financial checkpoints. Accumulate exactly even when an
// arbitrary order within one date would temporarily overflow int64.
func checkDailyCloses(tx *sql.Tx, account *accountRow) error {
	rows, err := tx.Query(`SELECT e.effective_date,l.amount FROM legs l JOIN events e ON e.id=l.event_id WHERE l.account_id=? ORDER BY 1`, account.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var day string
	var balance, delta big.Int
	check := func() error {
		if balance.Sign() < 0 {
			return problem(422, "negative_close", "amount_minor", fmt.Sprintf("El cierre de %s el %s quedaría negativo. Revisa el importe o la fecha.", account.Name, day))
		}
		if !balance.IsInt64() {
			return problem(422, "balance_overflow", "amount_minor", fmt.Sprintf("El cierre de %s el %s excede el saldo admitido.", account.Name, day))
		}
		return nil
	}
	for rows.Next() {
		var date string
		var units int64
		if err := rows.Scan(&date, &units); err != nil {
			return err
		}
		if date != day && day != "" {
			if err := check(); err != nil {
				return err
			}
		}
		day = date
		balance.Add(&balance, delta.SetInt64(units))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return check()
}
