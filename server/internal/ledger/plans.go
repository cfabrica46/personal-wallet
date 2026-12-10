package ledger

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

type PlanInput struct {
	Kind        string         `json:"kind"`
	Currency    money.Currency `json:"currency"`
	Description string         `json:"description"`
	AmountMinor string         `json:"amount_minor"`
	Date        string         `json:"date"`
	CategoryID  string         `json:"category_id"`
	FundID      string         `json:"fund_id"`
	AccountID   string         `json:"account_id"`
}
type PlanVersionInput struct {
	VersionID string `json:"version_id"`
}
type PlanUpdate struct {
	PlanInput
	PlanVersionInput
}
type PlanPaymentInput struct {
	PlanVersionInput
	EventID   string         `json:"event_id"`
	AccountID string         `json:"account_id"`
	Movement  *MovementInput `json:"movement"`
}
type PlanRevision struct {
	PlanInput
	ID        string `json:"id"`
	Action    string `json:"action"`
	CreatedAt string `json:"created_at"`
	Cancelled bool   `json:"cancelled"`
}
type PlanPayment struct {
	EventID         string `json:"event_id"`
	AmountMinor     string `json:"amount_minor"`
	AccountID       string `json:"account_id"`
	EffectiveDate   string `json:"effective_date"`
	CreatedAt       string `json:"created_at"`
	ReversalEventID string `json:"reversal_event_id"`
}
type Plan struct {
	PlanInput
	ID             string         `json:"id"`
	VersionID      string         `json:"version_id"`
	Status         string         `json:"status"`
	ExecutedMinor  string         `json:"executed_minor"`
	RemainingMinor string         `json:"remaining_minor"`
	CancelledMinor string         `json:"cancelled_minor"`
	Versions       []PlanRevision `json:"versions"`
	Payments       []PlanPayment  `json:"payments"`
	Collections    []PlanPayment  `json:"collections"`
}

// Read one consistent snapshot, including links and revisions.
func (s *Service) Plans() ([]Plan, error) {
	out := []Plan{}
	err := s.InTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id FROM plans ORDER BY rowid`)
		if err != nil {
			return err
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, id := range ids {
			p, err := readPlan(tx, id)
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return nil
	})
	return out, err
}
func readPlan(tx *sql.Tx, id string) (Plan, error) {
	p := Plan{ID: id, Versions: []PlanRevision{}, Payments: []PlanPayment{}, Collections: []PlanPayment{}}
	err := tx.QueryRow(`SELECT kind,currency FROM plans WHERE id=?`, id).Scan(&p.Kind, &p.Currency)
	if err == sql.ErrNoRows {
		return p, problem(404, "plan_not_found", "", "Plan no encontrado.")
	}
	if err != nil {
		return p, err
	}
	rows, err := tx.Query(`SELECT v.id,description,amount,date,COALESCE(category_id,''),COALESCE(fund_id,''),COALESCE(account_id,''),cancelled,CASE WHEN pr.version_id IS NOT NULL OR cr.version_id IS NOT NULL THEN 'correction' WHEN c.version_id IS NOT NULL THEN 'collection' ELSE action END,v.created_at FROM plan_versions v LEFT JOIN plan_payment_reversals pr ON pr.version_id=v.id LEFT JOIN plan_collection_reversals cr ON cr.version_id=v.id LEFT JOIN plan_collections c ON c.version_id=v.id WHERE v.plan_id=? ORDER BY sequence`, id)
	if err != nil {
		return p, err
	}
	for rows.Next() {
		v := PlanRevision{PlanInput: PlanInput{Kind: p.Kind, Currency: p.Currency}}
		if err := rows.Scan(&v.ID, &v.Description, &v.AmountMinor, &v.Date, &v.CategoryID, &v.FundID, &v.AccountID, &v.Cancelled, &v.Action, &v.CreatedAt); err != nil {
			rows.Close()
			return p, err
		}
		p.Versions = append(p.Versions, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return p, err
	}
	if len(p.Versions) == 0 {
		return p, errors.New("plan missing its initial revision")
	}
	last := p.Versions[len(p.Versions)-1]
	p.PlanInput = last.PlanInput
	p.VersionID = last.ID
	linkQuery := `SELECT e.id,-l.amount,l.account_id,e.effective_date,p.created_at,COALESCE(pr.reversal_event_id,'') FROM plan_payments p JOIN events e ON e.id=p.event_id JOIN legs l ON l.event_id=e.id LEFT JOIN plan_payment_reversals pr ON pr.event_id=e.id WHERE p.plan_id=? ORDER BY p.rowid`
	if p.Kind == "expected_income" {
		linkQuery = `SELECT e.id,l.amount,l.account_id,e.effective_date,p.created_at,COALESCE(pr.reversal_event_id,'') FROM plan_collections p JOIN events e ON e.id=p.event_id JOIN legs l ON l.event_id=e.id LEFT JOIN plan_collection_reversals pr ON pr.event_id=e.id WHERE p.plan_id=? ORDER BY p.rowid`
	}
	rows, err = tx.Query(linkQuery, id)
	if err != nil {
		return p, err
	}
	var executed int64
	for rows.Next() {
		var pay PlanPayment
		if err := rows.Scan(&pay.EventID, &pay.AmountMinor, &pay.AccountID, &pay.EffectiveDate, &pay.CreatedAt, &pay.ReversalEventID); err != nil {
			rows.Close()
			return p, err
		}
		n, _ := strconv.ParseInt(pay.AmountMinor, 10, 64)
		// Payments are bounded by the plan total inside the same write transaction.
		if pay.ReversalEventID == "" {
			executed += n
		}
		if p.Kind == "expected_income" {
			p.Collections = append(p.Collections, pay)
		} else {
			p.Payments = append(p.Payments, pay)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return p, err
	}
	total, _ := strconv.ParseInt(p.AmountMinor, 10, 64)
	p.ExecutedMinor = strconv.FormatInt(executed, 10)
	p.RemainingMinor = strconv.FormatInt(total-executed, 10)
	p.CancelledMinor = "0"
	p.Status = "pending"
	if executed > 0 {
		p.Status = "partial"
	}
	if executed == total {
		p.Status = "completed"
	}
	if last.Cancelled {
		p.Status = "cancelled"
		p.CancelledMinor = p.RemainingMinor
		p.RemainingMinor = "0"
	}
	return p, nil
}
func validatePlan(tx *sql.Tx, in PlanInput) error {
	if in.Kind != "commitment" && in.Kind != "expected_income" {
		return problem(422, "invalid_kind", "kind", "Selecciona compromiso o ingreso esperado.")
	}
	if !money.Supported(in.Currency) {
		return problem(422, "unsupported_currency", "currency", "Selecciona PEN o USD.")
	}
	if n := utf8.RuneCountInString(in.Description); n < 1 || n > 200 {
		return problem(422, "invalid_description", "description", "Usa entre 1 y 200 caracteres.")
	}
	if _, err := positiveUnits(in.AmountMinor); err != nil {
		return err
	}
	d, err := time.Parse(time.DateOnly, in.Date)
	if err != nil || d.Format(time.DateOnly) != in.Date {
		return problem(422, "invalid_date", "date", "Usa una fecha válida.")
	}
	if in.Kind == "expected_income" && (in.FundID != "" || in.CategoryID != "") || in.Kind == "commitment" && in.AccountID != "" {
		return problem(422, "invalid_reference", "", "El compromiso admite categoría/fondo; el esperado admite cuenta prevista.")
	}
	if in.CategoryID != "" {
		if err := validateExpenseCategory(tx, in.CategoryID); err != nil {
			return err
		}
	}
	if in.FundID != "" {
		if err := validateFund(tx, in.FundID, in.Currency); err != nil {
			return err
		}
	}
	if in.AccountID != "" {
		a, err := getAccount(tx, in.AccountID)
		if e, ok := err.(*Error); ok && e.Code == CodeNotFound {
			return problem(422, "invalid_account", "account_id", "Selecciona una cuenta existente.")
		}
		if err != nil {
			return err
		}
		if a.Archived || a.Currency != in.Currency {
			return problem(422, "invalid_account", "account_id", "Selecciona una cuenta activa de la misma moneda.")
		}
	}
	return nil
}
func positiveUnits(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || !minorPattern.MatchString(value) {
		return 0, problem(422, "invalid_amount", "amount_minor", "Usa un importe positivo en unidades menores, sin signo ni ceros iniciales.")
	}
	return n, nil
}
func (s *Service) appendPlanVersion(tx *sql.Tx, id, version string, in PlanInput, action string) error {
	if _, err := tx.Exec(`INSERT INTO planning_writes(id) VALUES(?)`, version); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO plan_versions(id,plan_id,description,amount,date,category_id,fund_id,account_id,cancelled,action,created_at) VALUES(?,?,?,?,?,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),?,?,?)`,
		version, id, in.Description, in.AmountMinor, in.Date, in.CategoryID, in.FundID, in.AccountID, action == "cancel", action, s.Now().UTC().Format(time.RFC3339Nano))
	return err
}
func (s *Service) CreatePlan(in PlanInput, key string) (string, error) {
	in.Description = strings.TrimSpace(in.Description)
	r, err := s.recordOnce(key, struct {
		Operation string
		PlanInput
	}{"create-plan", in}, func(tx *sql.Tx, r *writeResult) error {
		if err := validatePlan(tx, in); err != nil {
			return err
		}
		r.planningID = NewID("plan")
		// Identity and first revision share an ID, each referencing planning_writes.
		if _, err := tx.Exec(`INSERT INTO planning_writes(id) VALUES(?)`, r.planningID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO plans(id,kind,currency) VALUES(?,?,?)`, r.planningID, in.Kind, in.Currency); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO plan_versions(id,plan_id,description,amount,date,category_id,fund_id,account_id,cancelled,action,created_at) VALUES(?,?,?,?,?,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),0,'create',?)`,
			r.planningID, r.planningID, in.Description, in.AmountMinor, in.Date, in.CategoryID, in.FundID, in.AccountID, s.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
	return r.planningID, err
}
func openPlan(tx *sql.Tx, id, version string) (Plan, error) {
	p, err := readPlan(tx, id)
	if err != nil {
		return p, err
	}
	if version != p.VersionID {
		return p, problem(409, "stale_plan", "", "El plan cambió. Actualiza los planes antes de continuar.")
	}
	if p.Status == "completed" || p.Status == "cancelled" {
		return p, problem(409, "plan_closed", "", "El plan está cerrado; su historia se conserva.")
	}
	return p, nil
}
func (s *Service) UpdatePlan(id string, in PlanUpdate, key string) (string, error) {
	in.Description = strings.TrimSpace(in.Description)
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		PlanUpdate
	}{"edit-plan", id, in}, func(tx *sql.Tx, r *writeResult) error {
		p, err := openPlan(tx, id, in.VersionID)
		if err != nil {
			return err
		}
		if in.Kind != p.Kind || in.Currency != p.Currency {
			return problem(422, "immutable_plan", "", "No se puede cambiar el tipo ni la moneda del plan.")
		}
		if err := validatePlan(tx, in.PlanInput); err != nil {
			return err
		}
		total, _ := positiveUnits(in.AmountMinor)
		paid, _ := strconv.ParseInt(p.ExecutedMinor, 10, 64)
		if total < paid {
			return problem(422, "below_executed", "amount_minor", "El total no puede ser menor que lo ejecutado.")
		}
		r.planningID = NewID("planrev")
		return s.appendPlanVersion(tx, id, r.planningID, in.PlanInput, "edit")
	})
	return r.planningID, err
}
func (s *Service) CancelPlan(id string, in PlanVersionInput, key string) (string, error) {
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		PlanVersionInput
	}{"cancel-plan", id, in}, func(tx *sql.Tx, r *writeResult) error {
		p, err := openPlan(tx, id, in.VersionID)
		if err != nil {
			return err
		}
		r.planningID = NewID("planrev")
		return s.appendPlanVersion(tx, id, r.planningID, p.PlanInput, "cancel")
	})
	return r.planningID, err
}
func (s *Service) PayPlan(id string, in PlanPaymentInput, key string) (string, error) {
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		PlanPaymentInput
	}{"pay-plan", id, in}, func(tx *sql.Tx, r *writeResult) error {
		p, err := openPlan(tx, id, in.VersionID)
		if err != nil {
			return err
		}
		if p.Kind != "commitment" {
			return problem(422, "invalid_kind", "", "Para un ingreso esperado usa la operación de cobro, no la de pago.")
		}
		if err := validatePlan(tx, p.PlanInput); err != nil {
			return err
		}
		eventID := in.EventID
		if eventID != "" {
			if in.Movement != nil || in.AccountID != "" {
				return problem(422, "invalid_payment", "", "Elige vincular un gasto o registrar uno, no ambos.")
			}
		} else {
			if in.Movement == nil || in.AccountID == "" || in.Movement.Kind != "expense" {
				return problem(422, "invalid_payment", "", "Selecciona un gasto existente o los datos de un gasto nuevo.")
			}
			var movementResult writeResult
			if err := s.recordMovementTx(tx, in.AccountID, *in.Movement, key, &movementResult); err != nil {
				return err
			}
			eventID = movementResult.eventID
		}
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM events WHERE reverses_event_id=?`, eventID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return problem(422, "event_reversed", "event_id", "El gasto ya fue revertido.")
		}
		if err := tx.QueryRow(`SELECT COUNT(*) FROM plan_payments WHERE event_id=?`, eventID).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return problem(409, "event_already_linked", "event_id", "Este gasto ya está vinculado a un compromiso.")
		}
		var kind, currency, category, fund, accountID string
		var amount int64
		err = tx.QueryRow(`SELECT e.kind,l.currency,-l.amount,COALESCE(e.category_id,''),COALESCE(v.source,''),l.account_id
			FROM events e JOIN legs l ON l.event_id=e.id LEFT JOIN virtual_operations v ON v.event_id=e.id
			WHERE e.id=? AND (SELECT COUNT(*) FROM legs WHERE event_id=e.id)=1`, eventID).Scan(&kind, &currency, &amount, &category, &fund, &accountID)
		if err == sql.ErrNoRows {
			return problem(422, "invalid_event", "event_id", "Selecciona un gasto existente de una sola cuenta.")
		}
		if err != nil {
			return err
		}
		if kind != "expense" || currency != string(p.Currency) || amount <= 0 || (p.CategoryID != "" && category != p.CategoryID) || (p.FundID != "" && fund != p.FundID) {
			field := "event_id"
			if in.EventID == "" {
				field = ""
			}
			return problem(422, "incompatible_expense", field, "El gasto debe coincidir con la moneda y las referencias indicadas del compromiso.")
		}
		a, err := getAccount(tx, accountID)
		if err != nil {
			return err
		}
		if a.Archived {
			return problem(422, "account_archived", "account_id", "La cuenta está archivada.")
		}
		if category != "" {
			if err := validateExpenseCategory(tx, category); err != nil {
				return err
			}
		}
		if fund != "" {
			if err := validateFund(tx, fund, p.Currency); err != nil {
				return err
			}
		}
		remaining, _ := strconv.ParseInt(p.RemainingMinor, 10, 64)
		if amount > remaining {
			return problem(422, "overpayment", "", "El gasto supera el pendiente. Ajusta primero el importe del plan.")
		}
		r.planningID = NewID("planrev")
		if err := s.appendPlanVersion(tx, id, r.planningID, p.PlanInput, "payment"); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO plan_payments(event_id,plan_id,version_id,created_at) VALUES(?,?,?,?)`, eventID, id, r.planningID, s.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
	return r.planningID, err
}
