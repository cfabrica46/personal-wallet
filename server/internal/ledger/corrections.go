package ledger

import (
	"database/sql"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

type CorrectionInput struct {
	Reason        string `json:"reason"`
	EffectiveDate string `json:"effective_date"`
}
type OpeningAdjustmentInput struct {
	CorrectionInput
	Currency   money.Currency `json:"currency"`
	DeltaMinor string         `json:"delta_minor"`
}

var signedMinorPattern = regexp.MustCompile(`^-?[1-9][0-9]*$`)

func validateCorrection(in CorrectionInput, originalDate string) error {
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > 500 {
		return problem(422, "invalid_reason", "reason", "Indica un motivo de 1 a 500 caracteres.")
	}
	if in.EffectiveDate < originalDate {
		return problem(422, "invalid_date", "effective_date", "La corrección no puede ser anterior al evento original.")
	}
	return nil
}

func (s *Service) AdjustOpening(id string, in OpeningAdjustmentInput, key string) (RecordedMovement, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		OpeningAdjustmentInput
	}{"opening-adjustment", id, in}, func(tx *sql.Tx, r *writeResult) error {
		var account, date, currency string
		err := tx.QueryRow(`SELECT l.account_id,e.effective_date,l.currency FROM events e JOIN legs l ON l.event_id=e.id WHERE e.id=? AND e.kind='opening'`, id).Scan(&account, &date, &currency)
		if err == sql.ErrNoRows {
			return problem(422, "invalid_opening", "event_id", "Selecciona una apertura existente.")
		}
		if err != nil {
			return err
		}
		if err := validateCorrection(in.CorrectionInput, date); err != nil {
			return err
		}
		n, err := strconv.ParseInt(in.DeltaMinor, 10, 64)
		if err != nil || !signedMinorPattern.MatchString(in.DeltaMinor) {
			return problem(422, "invalid_amount", "delta_minor", "Indica un delta firmado no nulo en unidades menores.")
		}
		if string(in.Currency) != currency {
			return problem(422, "currency_mismatch", "currency", "Usa la moneda de la apertura.")
		}
		a, err := activeAccount(tx, account, "event_id")
		if err != nil {
			return err
		}
		if err := validateMovementDate(tx, account, in.EffectiveDate, s.Now()); err != nil {
			return err
		}
		r.accountID, r.eventID = account, NewID("evt")
		if _, err := tx.Exec(`INSERT INTO events(id,kind,occurred_at,created_at,idempotency_key,effective_date,reason) VALUES(?,'adjustment',?,?,?,?,?)`, r.eventID, in.EffectiveDate, s.Now().UTC().Format(time.RFC3339Nano), key, in.EffectiveDate, in.Reason); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO opening_adjustments(event_id,opening_event_id) VALUES(?,?)`, r.eventID, id); err != nil {
			return err
		}
		if err := attributeCycle(tx, r.eventID, "", in.EffectiveDate); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO legs(id,event_id,account_id,amount,currency,role) VALUES(?,?,?,?,?,'main')`, NewID("leg"), r.eventID, account, n, currency); err != nil {
			return err
		}
		if err := checkDailyCloses(tx, a); err != nil {
			return err
		}
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		// An explicit adjustment may expose over-allocation, but never negative funds.
		_, err = projectWalletMode(tx, in.Currency, today, true)
		return err
	})
	return RecordedMovement{r.eventID}, err
}

func (s *Service) Reverse(id string, in CorrectionInput, key string) (RecordedMovement, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		CorrectionInput
	}{"reversal", id, in}, func(tx *sql.Tx, r *writeResult) error {
		var kind, date string
		var category sql.NullString
		err := tx.QueryRow(`SELECT kind,effective_date,category_id FROM events WHERE id=?`, id).Scan(&kind, &date, &category)
		if err == sql.ErrNoRows {
			return problem(404, "event_not_found", "event_id", "Evento no encontrado.")
		}
		if err != nil {
			return err
		}
		if kind != "income" && kind != "expense" && kind != "transfer" && kind != "conversion" {
			return problem(422, "ineligible_reversal", "event_id", "Solo se revierten ingresos, gastos, transferencias o conversiones.")
		}
		if err := validateCorrection(in, date); err != nil {
			return err
		}
		var exists int
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM events WHERE reverses_event_id=?)`, id).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			return problem(409, "already_reversed", "event_id", "El evento ya tiene una reversa.")
		}
		if kind == "income" {
			var distributed bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM income_distributions WHERE income_event_id=? UNION ALL SELECT 1 FROM distributions WHERE income_event_id=?)`, id, id).Scan(&distributed); err != nil {
				return err
			}
			if distributed {
				return problem(409, "distributed_income", "event_id", "El ingreso tiene un reparto confirmado; no se libera ni revierte automáticamente.")
			}
		}
		var planID string
		err = tx.QueryRow(`SELECT plan_id FROM plan_payments WHERE event_id=? UNION ALL SELECT plan_id FROM plan_collections WHERE event_id=?`, id, id).Scan(&planID)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		var plan Plan
		if planID != "" {
			plan, err = readPlan(tx, planID)
			if err != nil {
				return err
			}
			if plan.Status == "completed" || plan.Status == "cancelled" {
				return problem(409, "plan_closed", "event_id", "No se revierten ejecuciones de planes completados o cancelados en este incremento.")
			}
		}
		type leg struct {
			account, currency, role string
			n                       int64
		}
		legs := []leg{}
		rows, err := tx.Query(`SELECT account_id,currency,role,amount FROM legs WHERE event_id=? ORDER BY rowid`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var l leg
			if err := rows.Scan(&l.account, &l.currency, &l.role, &l.n); err != nil {
				rows.Close()
				return err
			}
			legs = append(legs, l)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(legs) == 0 {
			return problem(409, "invalid_history", "", "El evento no tiene legs.")
		}
		accounts := map[string]*accountRow{}
		for _, l := range legs {
			if l.n == math.MinInt64 {
				return problem(422, "invalid_amount", "", "No se puede representar la leg opuesta.")
			}
			if _, ok := accounts[l.account]; ok {
				continue
			}
			a, err := activeAccount(tx, l.account, "event_id")
			if err != nil {
				return err
			}
			if err := validateMovementDate(tx, a.ID, in.EffectiveDate, s.Now()); err != nil {
				return err
			}
			accounts[a.ID] = a
		}
		r.accountID, r.eventID = legs[0].account, NewID("evt")
		if _, err := tx.Exec(`INSERT INTO events(id,kind,occurred_at,created_at,idempotency_key,effective_date,reason,reverses_event_id,category_id) VALUES(?,'reversal',?,?,?,?,?,?,?)`,
			r.eventID, in.EffectiveDate, s.Now().UTC().Format(time.RFC3339Nano), key, in.EffectiveDate, in.Reason, id, category); err != nil {
			return err
		}
		if err := attributeCycle(tx, r.eventID, "", in.EffectiveDate); err != nil {
			return err
		}
		for _, l := range legs {
			if _, err := tx.Exec(`INSERT INTO legs(id,event_id,account_id,amount,currency,role) VALUES(?,?,?,?,?,?)`, NewID("leg"), r.eventID, l.account, -l.n, l.currency, l.role); err != nil {
				return err
			}
		}
		// Use the existing signed allocation ledger for mirrored purpose entries.
		// Unlike virtual_operations it can credit a fund while linking an event.
		if err := s.mirrorAllocations(tx, id, r.eventID, in.EffectiveDate, legs[0].account); err != nil {
			return err
		}
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		for _, l := range legs {
			if err := checkDailyCloses(tx, accounts[l.account]); err != nil {
				return err
			}
		}
		currencies := map[money.Currency]bool{}
		for _, a := range accounts {
			currencies[a.Currency] = true
		}
		for _, currency := range money.SupportedCurrencies() {
			if !currencies[currency] {
				continue
			}
			if _, err := projectWallet(tx, currency, today); err != nil {
				return err
			}
		}
		if planID != "" {
			version := NewID("planrev")
			if err := s.appendPlanVersion(tx, planID, version, plan.PlanInput, "edit"); err != nil {
				return err
			}
			table := "plan_payment_reversals"
			if kind == "income" {
				table = "plan_collection_reversals"
			}
			if _, err := tx.Exec(`INSERT INTO `+table+`(event_id,reversal_event_id,version_id) VALUES(?,?,?)`, id, r.eventID, version); err != nil {
				return err
			}
		}
		return nil
	})
	return RecordedMovement{r.eventID}, err
}

func (s *Service) mirrorAllocations(tx *sql.Tx, original, reversal, date, account string) error {
	type entry struct {
		fund, account string
		n             int64
	}
	entries := []entry{}
	rows, err := tx.Query(`SELECT source,?,amount FROM virtual_operations WHERE event_id=?
		UNION ALL SELECT fund_id,account_id,-amount FROM allocation_entries WHERE event_id=?`, account, original, original)
	if err != nil {
		return err
	}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.fund, &e.account, &e.n); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if _, err := tx.Exec(`INSERT INTO allocation_entries(id,fund_id,account_id,amount,kind,event_id,occurred_at,created_at) VALUES(?,?,?,?,'reversal',?,?,?)`,
			NewID("alloc"), e.fund, e.account, e.n, reversal, date, s.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}
