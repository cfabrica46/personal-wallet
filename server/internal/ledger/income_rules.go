package ledger

import (
	"database/sql"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

type IncomeRuleInput struct {
	Name          string         `json:"name"`
	Currency      money.Currency `json:"currency"`
	FundID        string         `json:"fund_id"`
	Kind          string         `json:"kind"`
	AmountMinor   string         `json:"amount_minor"`
	PercentBP     int64          `json:"percent_bp"`
	Priority      int64          `json:"priority"`
	EffectiveFrom string         `json:"effective_from"`
	Enabled       bool           `json:"enabled"`
}
type IncomeRuleUpdate struct {
	IncomeRuleInput
	VersionID string `json:"version_id"`
}
type IncomeRuleVersion struct {
	IncomeRuleInput
	ID          string `json:"id"`
	RuleID      string `json:"rule_id"`
	EffectiveTo string `json:"effective_to"`
	CreatedAt   string `json:"created_at"`
}

func readIncomeRules(tx *sql.Tx) ([]IncomeRuleVersion, error) {
	out := []IncomeRuleVersion{}
	rows, err := tx.Query(`SELECT v.id,v.rule_id,r.currency,v.name,v.fund_id,v.kind,COALESCE(CAST(v.amount AS TEXT),''),v.percent_bp,v.priority,v.effective_from,v.enabled,v.created_at,
		COALESCE((SELECT MIN(n.effective_from) FROM income_rule_versions n WHERE n.rule_id=v.rule_id AND n.effective_from>v.effective_from),'')
		FROM income_rule_versions v JOIN income_rules r ON r.id=v.rule_id ORDER BY v.sequence`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r IncomeRuleVersion
		if err := rows.Scan(&r.ID, &r.RuleID, &r.Currency, &r.Name, &r.FundID, &r.Kind, &r.AmountMinor, &r.PercentBP, &r.Priority, &r.EffectiveFrom, &r.Enabled, &r.CreatedAt, &r.EffectiveTo); err != nil {
			return out, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Service) IncomeRules() ([]IncomeRuleVersion, error) {
	var out []IncomeRuleVersion
	err := s.InTx(func(tx *sql.Tx) error { var err error; out, err = readIncomeRules(tx); return err })
	return out, err
}
func activeIncomeRules(all []IncomeRuleVersion, currency money.Currency, date string) []IncomeRuleVersion {
	out := []IncomeRuleVersion{}
	for _, r := range all {
		if r.Currency == currency && r.Enabled && r.EffectiveFrom <= date && (r.EffectiveTo == "" || date < r.EffectiveTo) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "fixed"
		}
		return out[i].Priority < out[j].Priority
	})
	return out
}
func validateIncomeRule(tx *sql.Tx, in IncomeRuleInput) error {
	if !money.Supported(in.Currency) {
		return problem(422, "unsupported_currency", "currency", "Selecciona PEN o USD.")
	}
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 200 {
		return problem(422, "invalid_rule", "name", "Usa un nombre de 1 a 200 caracteres.")
	}
	date, err := time.Parse(time.DateOnly, in.EffectiveFrom)
	if err != nil || date.Format(time.DateOnly) != in.EffectiveFrom || in.Priority < 0 {
		return problem(422, "invalid_rule", "", "Fecha o prioridad inválida.")
	}
	if err := validateFund(tx, in.FundID, in.Currency); err != nil {
		return err
	}
	switch in.Kind {
	case "fixed":
		if _, err := positiveUnits(in.AmountMinor); err != nil {
			return err
		}
		if in.PercentBP != 0 {
			return problem(422, "invalid_rule", "percent_bp", "Una regla fija no admite porcentaje.")
		}
	case "percent":
		if in.AmountMinor != "" || in.PercentBP < 1 || in.PercentBP > 10000 {
			return problem(422, "invalid_rule", "percent_bp", "Usa 1..10000 basis points y ningún importe fijo.")
		}
	default:
		return problem(422, "invalid_rule", "kind", "Selecciona fixed o percent.")
	}
	return nil
}

// Validate every boundary, not only financial today or the new version's start.
func validateIncomeRuleTimeline(tx *sql.Tx) error {
	all, err := readIncomeRules(tx)
	if err != nil {
		return err
	}
	for _, boundary := range all {
		var bp int64
		priorities := map[int64]bool{}
		for _, r := range activeIncomeRules(all, boundary.Currency, boundary.EffectiveFrom) {
			if priorities[r.Priority] {
				return problem(422, "rule_conflict", "priority", "Las reglas activas de una moneda requieren prioridades distintas.")
			}
			priorities[r.Priority] = true
			bp += r.PercentBP
			if bp > 10000 {
				return problem(422, "rule_conflict", "percent_bp", "La suma activa de porcentajes no puede superar 10000 basis points.")
			}
		}
	}
	return nil
}
func (s *Service) CreateIncomeRule(in IncomeRuleInput, key string) (string, error) {
	return s.saveIncomeRule("", IncomeRuleUpdate{IncomeRuleInput: in}, key)
}
func (s *Service) UpdateIncomeRule(id string, in IncomeRuleUpdate, key string) (string, error) {
	if id == "" {
		return "", problem(422, "invalid_rule", "", "Selecciona una regla.")
	}
	return s.saveIncomeRule(id, in, key)
}
func (s *Service) saveIncomeRule(id string, in IncomeRuleUpdate, key string) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		IncomeRuleUpdate
	}{"income-rule", id, in}, func(tx *sql.Tx, r *writeResult) error {
		if err := validateIncomeRule(tx, in.IncomeRuleInput); err != nil {
			return err
		}
		lineage := id
		if id != "" {
			var version, date string
			var currency money.Currency
			err := tx.QueryRow(`SELECT v.id,v.effective_from,r.currency FROM income_rule_versions v JOIN income_rules r ON r.id=v.rule_id WHERE rule_id=? ORDER BY sequence DESC LIMIT 1`, id).Scan(&version, &date, &currency)
			if err == sql.ErrNoRows {
				return problem(404, "rule_not_found", "", "Regla no encontrada.")
			}
			if err != nil {
				return err
			}
			if version != in.VersionID {
				return problem(409, "stale_rule", "version_id", "La regla cambió. Consulta sus versiones.")
			}
			if currency != in.Currency || in.EffectiveFrom <= date {
				return problem(422, "invalid_rule", "", "Moneda inmutable; la nueva vigencia debe empezar después de la anterior.")
			}
		} else if in.VersionID != "" {
			return problem(422, "invalid_rule", "version_id", "Una regla nueva no tiene versión previa.")
		}
		r.planningID = NewID("rule")
		if _, err := tx.Exec(`INSERT INTO planning_writes(id) VALUES(?)`, r.planningID); err != nil {
			return err
		}
		if id == "" {
			lineage = r.planningID
			if _, err := tx.Exec(`INSERT INTO income_rules(id,currency) VALUES(?,?)`, lineage, in.Currency); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO income_rule_versions(id,rule_id,name,fund_id,kind,amount,percent_bp,priority,effective_from,enabled,created_at) VALUES(?,?,?,?,?,NULLIF(?,''),?,?,?,?,?)`,
			r.planningID, lineage, in.Name, in.FundID, in.Kind, in.AmountMinor, in.PercentBP, in.Priority, in.EffectiveFrom, in.Enabled, s.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		return validateIncomeRuleTimeline(tx)
	})
	return r.planningID, err
}
