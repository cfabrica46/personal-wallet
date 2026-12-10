package ledger

import (
	"database/sql"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type RecordedCollection struct {
	VersionID string `json:"version_id"`
	EventID   string `json:"event_id"`
}

// CollectPlan uses the ordinary income primitive; linking never creates a second income.
func (s *Service) CollectPlan(id string, in PlanPaymentInput, key string) (RecordedCollection, error) {
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		PlanPaymentInput
	}{"collect-plan", id, in}, func(tx *sql.Tx, r *writeResult) error {
		p, err := openPlan(tx, id, in.VersionID)
		if err != nil {
			return err
		}
		if p.Kind != "expected_income" {
			return problem(422, "invalid_kind", "", "Solo se cobran ingresos esperados.")
		}
		if err := validatePlan(tx, p.PlanInput); err != nil {
			return err
		}
		eventID := in.EventID
		if eventID != "" {
			if in.Movement != nil || in.AccountID != "" {
				return problem(422, "invalid_collection", "", "Elige ingreso existente o ingreso nuevo, no ambos.")
			}
		} else {
			if in.Movement == nil || in.AccountID == "" || in.Movement.Kind != "income" {
				return problem(422, "invalid_collection", "", "Indica un ingreso existente o los datos de un ingreso nuevo.")
			}
			if err := s.recordMovementTx(tx, in.AccountID, *in.Movement, key, r); err != nil {
				return err
			}
			eventID = r.eventID
		}
		income, err := readEligibleIncome(tx, eventID)
		if err != nil {
			return err
		}
		if income.Currency != p.Currency || (p.AccountID != "" && p.AccountID != income.AccountID) {
			return problem(422, "incompatible_income", "event_id", "El ingreso debe coincidir con moneda y cuenta prevista.")
		}
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM plan_collections WHERE event_id=?)`, eventID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return problem(409, "event_already_linked", "event_id", "El ingreso ya está vinculado a un esperado.")
		}
		remaining, _ := strconv.ParseInt(p.RemainingMinor, 10, 64)
		if income.Units > remaining {
			return problem(422, "overcollection", "amount_minor", "El cobro supera el pendiente. Edita primero el total esperado.")
		}
		r.accountID, r.eventID, r.planningID = "", "", NewID("planrev")
		// Existing CHECK uses payment; the collection link gives the public action.
		if err := s.appendPlanVersion(tx, id, r.planningID, p.PlanInput, "payment"); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO plan_collections(event_id,plan_id,version_id,created_at) VALUES(?,?,?,?)`, eventID, id, r.planningID, s.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
	if err != nil {
		return RecordedCollection{}, err
	}
	// The immutable link is the durable event result for this revision, including
	// replay after cancellation/reversal. A failed response read is safe to retry.
	var eventID string
	err = s.DB.QueryRow(`SELECT event_id FROM plan_collections WHERE version_id=?`, r.planningID).Scan(&eventID)
	return RecordedCollection{r.planningID, eventID}, err
}

type eligibleIncome struct {
	AccountID string
	Currency  money.Currency
	Units     int64
	Date      string
}

func readEligibleIncome(tx *sql.Tx, id string) (eligibleIncome, error) {
	var in eligibleIncome
	var kind, category string
	err := tx.QueryRow(`SELECT e.kind,l.account_id,l.currency,l.amount,e.effective_date,COALESCE(e.category_id,'')
		FROM events e JOIN legs l ON l.event_id=e.id WHERE e.id=? AND (SELECT COUNT(*) FROM legs WHERE event_id=e.id)=1`, id).
		Scan(&kind, &in.AccountID, &in.Currency, &in.Units, &in.Date, &category)
	if err == sql.ErrNoRows {
		return in, problem(422, "invalid_income", "event_id", "Selecciona un ingreso ordinario de una sola cuenta.")
	}
	if err != nil {
		return in, err
	}
	if kind != "income" || in.Units <= 0 {
		return in, problem(422, "invalid_income", "event_id", "Solo se permite un ingreso ordinario positivo.")
	}
	var reversed bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM events WHERE reverses_event_id=?)`, id).Scan(&reversed); err != nil {
		return in, err
	}
	if reversed {
		return in, problem(422, "event_reversed", "event_id", "El ingreso ya fue revertido.")
	}
	if _, err := activeAccount(tx, in.AccountID, "event_id"); err != nil {
		return in, err
	}
	if category != "" {
		if err := validateMovementCategory(tx, category, "income"); err != nil {
			return in, err
		}
	}
	return in, nil
}
