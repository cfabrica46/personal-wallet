package ledger

import (
	"database/sql"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}
type CategoryInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}
type CategoryUpdate struct {
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

func (s *Service) Categories() ([]Category, error) {
	rows, err := s.DB.Query(`SELECT id,name,kind,archived FROM categories ORDER BY name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.Archived); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func validateCategoryName(tx *sql.Tx, name, except string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return problem(422, "invalid_name", "name", "Usa entre 1 y 100 caracteres.")
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM categories WHERE name=? AND id!=?`, name, except).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return problem(409, "name_taken", "name", "Ya existe una categoría con ese nombre.")
	}
	return nil
}

func (s *Service) CreateCategory(in CategoryInput, key string) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	payload := struct {
		Operation string
		CategoryInput
	}{"create-category", in}
	result, err := s.recordOnce(key, payload, func(tx *sql.Tx, r *writeResult) error {
		if err := validateCategoryName(tx, in.Name, ""); err != nil {
			return err
		}
		if in.Kind != "expense" && in.Kind != "income" {
			return problem(422, "invalid_kind", "kind", "Selecciona gasto o ingreso.")
		}
		r.categoryID = NewID("cat")
		_, err := tx.Exec(`INSERT INTO categories(id,name,kind) VALUES(?,?,?)`, r.categoryID, in.Name, in.Kind)
		return err
	})
	return result.categoryID, err
}

func (s *Service) UpdateCategory(id string, in CategoryUpdate, key string) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	payload := struct {
		Operation string
		ID        string
		CategoryUpdate
	}{"update-category", id, in}
	r, err := s.recordOnce(key, payload, func(tx *sql.Tx, r *writeResult) error {
		var archived bool
		err := tx.QueryRow(`SELECT archived FROM categories WHERE id=?`, id).Scan(&archived)
		if err == sql.ErrNoRows {
			return problem(422, "invalid_category", "category_id", "Categoría no encontrada.")
		}
		if err != nil {
			return err
		}
		if archived {
			return problem(422, "category_archived", "category_id", "La categoría está archivada.")
		}
		if err := validateCategoryName(tx, in.Name, id); err != nil {
			return err
		}
		r.categoryID = id
		_, err = tx.Exec(`UPDATE categories SET name=?,archived=? WHERE id=?`, in.Name, in.Archived, id)
		return err
	})
	return r.categoryID, err
}

func validateExpenseCategory(tx *sql.Tx, id string) error {
	return validateMovementCategory(tx, id, "expense")
}

func validateMovementCategory(tx *sql.Tx, id, expected string) error {
	var kind string
	var archived bool
	err := tx.QueryRow(`SELECT kind,archived FROM categories WHERE id=?`, id).Scan(&kind, &archived)
	if err == sql.ErrNoRows {
		return problem(422, "invalid_category", "category_id", "Categoría no encontrada.")
	}
	if err != nil {
		return err
	}
	if archived {
		return problem(422, "category_archived", "category_id", "La categoría está archivada. Selecciona otra o registra sin categoría.")
	}
	if kind != expected {
		return problem(422, "category_kind_mismatch", "category_id", "Selecciona una categoría compatible con el movimiento.")
	}
	return nil
}

type BudgetInput struct {
	CategoryID  string         `json:"category_id"`
	Currency    money.Currency `json:"currency"`
	Month       string         `json:"month"`
	AmountMinor string         `json:"amount_minor"`
}

func validBudgetPeriod(currency money.Currency, month string) error {
	if !money.Supported(currency) {
		return problem(422, "unsupported_currency", "currency", "Selecciona PEN o USD.")
	}
	date, err := time.Parse("2006-01", month)
	if err != nil || date.Format("2006-01") != month || date.Year() < 1 {
		return problem(422, "invalid_month", "month", "Usa un mes YYYY-MM válido.")
	}
	return nil
}

func (s *Service) SetBudget(in BudgetInput, key string) (string, error) {
	payload := struct {
		Operation string
		BudgetInput
	}{"set-monthly-budget", in}
	r, err := s.recordOnce(key, payload, func(tx *sql.Tx, r *writeResult) error {
		if err := validBudgetPeriod(in.Currency, in.Month); err != nil {
			return err
		}
		if err := validateExpenseCategory(tx, in.CategoryID); err != nil {
			return err
		}
		amount, err := strconv.ParseInt(in.AmountMinor, 10, 64)
		if err != nil || amount <= 0 || !minorPattern.MatchString(in.AmountMinor) {
			return problem(422, "invalid_amount", "amount_minor", "Usa un límite positivo en unidades menores.")
		}
		r.budgetVersionID = NewID("bdg")
		_, err = tx.Exec(`INSERT INTO monthly_budget_versions(id,category_id,currency,month,amount,created_at) VALUES(?,?,?,?,?,?)`,
			r.budgetVersionID, in.CategoryID, in.Currency, in.Month, amount, s.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
	return r.budgetVersionID, err
}

type BudgetVersion struct {
	ID          string `json:"id"`
	AmountMinor string `json:"amount_minor"`
	CreatedAt   string `json:"created_at"`
}
type BudgetRow struct {
	CategoryID     string          `json:"category_id"`
	Name           string          `json:"name"`
	Archived       bool            `json:"archived"`
	ConsumedMinor  string          `json:"consumed_minor"`
	LimitMinor     *string         `json:"limit_minor"`
	RemainingMinor *string         `json:"remaining_minor"`
	Versions       []BudgetVersion `json:"versions"`
}
type MonthlyBudgetReport struct {
	Currency money.Currency `json:"currency"`
	Month    string         `json:"month"`
	Rows     []BudgetRow    `json:"rows"`
}

func (s *Service) MonthlyBudgets(currency money.Currency, month string) (MonthlyBudgetReport, error) {
	out := MonthlyBudgetReport{Currency: currency, Month: month, Rows: []BudgetRow{}}
	if err := validBudgetPeriod(currency, month); err != nil {
		return out, err
	}
	// One snapshot: category state, immutable budget versions and executed spending.
	err := s.InTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id,name,archived FROM categories WHERE kind='expense' ORDER BY name,id`)
		if err != nil {
			return err
		}
		for rows.Next() {
			r := BudgetRow{ConsumedMinor: "0", Versions: []BudgetVersion{}}
			if err := rows.Scan(&r.CategoryID, &r.Name, &r.Archived); err != nil {
				rows.Close()
				return err
			}
			out.Rows = append(out.Rows, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		out.Rows = append(out.Rows, BudgetRow{Name: "Sin categoría", ConsumedMinor: "0", Versions: []BudgetVersion{}})
		indices := map[string]int{}
		totals := make([]big.Int, len(out.Rows))
		for i, r := range out.Rows {
			indices[r.CategoryID] = i
		}
		// Sum in arbitrary precision, not SQLite SUM (which can overflow across accounts).
		rows, err = tx.Query(`SELECT COALESCE(category_id,''),amount FROM financial_effects
			WHERE original_kind='expense' AND currency=? AND substr(effective_date,1,7)=?`, currency, month)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var amount int64
			if err := rows.Scan(&id, &amount); err != nil {
				rows.Close()
				return err
			}
			i, ok := indices[id]
			if !ok {
				rows.Close()
				return problem(500, "invalid_category_history", "", "El historial contiene una categoría incompatible.")
			}
			var v big.Int
			totals[i].Sub(&totals[i], v.SetInt64(amount))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		rows, err = tx.Query(`SELECT category_id,id,CAST(amount AS TEXT),created_at FROM monthly_budget_versions WHERE currency=? AND month=? ORDER BY revision`, currency, month)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var version BudgetVersion
			if err := rows.Scan(&id, &version.ID, &version.AmountMinor, &version.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			i, ok := indices[id]
			if !ok {
				rows.Close()
				return problem(500, "invalid_category_history", "", "El presupuesto contiene una categoría incompatible.")
			}
			out.Rows[i].Versions = append(out.Rows[i].Versions, version)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for i := range out.Rows {
			r := &out.Rows[i]
			r.ConsumedMinor = totals[i].String()
			if len(r.Versions) > 0 {
				limit := r.Versions[len(r.Versions)-1].AmountMinor
				r.LimitMinor = &limit
				var remaining big.Int
				remaining.SetString(limit, 10)
				remaining.Sub(&remaining, &totals[i])
				text := remaining.String()
				r.RemainingMinor = &text
			}
		}
		return nil
	})
	return out, err
}
