package ledger

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type DistributionLine struct {
	Rule        IncomeRuleVersion `json:"rule"`
	BaseMinor   string            `json:"base_minor"`
	AmountMinor string            `json:"amount_minor"`
}
type DistributionPreview struct {
	IncomeEventID       string             `json:"income_event_id"`
	Currency            money.Currency     `json:"currency"`
	EffectiveDate       string             `json:"effective_date"`
	IncomeMinor         string             `json:"income_minor"`
	PercentageBaseMinor string             `json:"percentage_base_minor"`
	UnassignedMinor     string             `json:"unassigned_minor"`
	AvailableMinor      string             `json:"available_minor"`
	Lines               []DistributionLine `json:"lines"`
	Executable          bool               `json:"executable"`
	BlockCode           string             `json:"block_code"`
	Token               string             `json:"preview_token"`
}
type DistributionConfirmation struct {
	PreviewToken string `json:"preview_token"`
}
type IncomeDistribution struct {
	ID        string              `json:"id"`
	CreatedAt string              `json:"created_at"`
	Preview   DistributionPreview `json:"snapshot"`
}

func ensureNotDistributed(tx *sql.Tx, id string) error {
	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM income_distributions WHERE income_event_id=? UNION ALL SELECT 1 FROM distributions WHERE income_event_id=?)`, id, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return problem(409, "already_distributed", "event_id", "Este ingreso ya tiene un reparto confirmado.")
	}
	return nil
}
func (s *Service) previewDistributionTx(tx *sql.Tx, id string) (DistributionPreview, error) {
	p := DistributionPreview{IncomeEventID: id, Lines: []DistributionLine{}}
	if err := ensureNotDistributed(tx, id); err != nil {
		return p, err
	}
	income, err := readEligibleIncome(tx, id)
	if err != nil {
		return p, err
	}
	p.Currency, p.EffectiveDate, p.IncomeMinor = income.Currency, income.Date, strconv.FormatInt(income.Units, 10)
	all, err := readIncomeRules(tx)
	if err != nil {
		return p, err
	}
	rules := activeIncomeRules(all, income.Currency, income.Date)
	remaining := income.Units
	for _, r := range rules {
		if err := validateFund(tx, r.FundID, income.Currency); err != nil {
			return p, err
		}
		if r.Kind != "fixed" {
			continue
		}
		units, err := positiveUnits(r.AmountMinor)
		if err != nil {
			return p, err
		}
		if units > remaining {
			units = remaining
		}
		p.Lines = append(p.Lines, DistributionLine{r, strconv.FormatInt(remaining, 10), strconv.FormatInt(units, 10)})
		remaining -= units
	}
	base := remaining
	p.PercentageBaseMinor = strconv.FormatInt(base, 10)
	for _, r := range rules {
		if r.Kind != "percent" {
			continue
		}
		amount, err := (money.Amount{Units: base, Currency: income.Currency}).PercentFloor(r.PercentBP)
		if err != nil {
			return p, err
		}
		remaining -= amount.Units
		p.Lines = append(p.Lines, DistributionLine{r, p.PercentageBaseMinor, strconv.FormatInt(amount.Units, 10)})
	}
	p.UnassignedMinor = strconv.FormatInt(remaining, 10)
	today, err := walletToday(tx, s.Now())
	if err != nil {
		return p, err
	}
	w, err := projectWalletMode(tx, income.Currency, today, true)
	if err != nil {
		return p, err
	}
	p.AvailableMinor = w.Available
	proposed := []proposedContribution{}
	for _, line := range p.Lines {
		units, _ := strconv.ParseInt(line.AmountMinor, 10, 64)
		if units > 0 {
			proposed = append(proposed, proposedContribution{income.Date, line.Rule.FundID, units})
		}
	}
	_, err = projectWalletWithContributions(tx, income.Currency, today, false, proposed)
	if err != nil {
		var issue *Problem
		if !errors.As(err, &issue) {
			return p, err
		}
		p.BlockCode = issue.Code
	} else {
		p.Executable = true
	}
	// Bind the financial snapshot as well as the displayed proposal. Nothing is
	// stored during preview; confirm recomputes this digest under the write lock.
	body, err := json.Marshal(struct {
		Preview DistributionPreview
		Wallet  Wallet
	}{p, w})
	if err != nil {
		return p, err
	}
	hash := sha256.Sum256(body)
	p.Token = hex.EncodeToString(hash[:])
	return p, nil
}
func (s *Service) PreviewDistribution(id string) (DistributionPreview, error) {
	var p DistributionPreview
	err := s.InTx(func(tx *sql.Tx) error { var err error; p, err = s.previewDistributionTx(tx, id); return err })
	return p, err
}
func (s *Service) ConfirmDistribution(id string, in DistributionConfirmation, key string) (string, error) {
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		DistributionConfirmation
	}{"confirm-income-distribution", id, in}, func(tx *sql.Tx, r *writeResult) error {
		p, err := s.previewDistributionTx(tx, id)
		if err != nil {
			return err
		}
		if in.PreviewToken == "" || in.PreviewToken != p.Token {
			return problem(409, "stale_preview", "preview_token", "La propuesta cambió o no es válida. Genera y revisa otra.")
		}
		if !p.Executable {
			return problem(422, p.BlockCode, "", "La propuesta no tiene cobertura en todos los cierres afectados.")
		}
		r.planningID = NewID("dist")
		if _, err := tx.Exec(`INSERT INTO planning_writes(id) VALUES(?)`, r.planningID); err != nil {
			return err
		}
		snapshot, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO income_distributions(id,income_event_id,snapshot,created_at) VALUES(?,?,?,?)`, r.planningID, id, string(snapshot), s.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		for _, line := range p.Lines {
			units, _ := strconv.ParseInt(line.AmountMinor, 10, 64)
			if units == 0 {
				continue
			}
			operation := NewID("op")
			// The distribution link belongs to income_distribution_lines, not
			// virtual_operations.event_id (which exclusively denotes expenses).
			if err := s.virtualEntry(tx, operation, AllocationInput{Destination: line.Rule.FundID, Date: p.EffectiveDate}, units, ""); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO income_distribution_lines(id,distribution_id,rule_version_id,operation_id,fund_id,amount) VALUES(?,?,?,?,?,?)`, NewID("distline"), r.planningID, line.Rule.ID, operation, line.Rule.FundID, units); err != nil {
				return err
			}
		}
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		_, err = projectWallet(tx, p.Currency, today)
		return err
	})
	return r.planningID, err
}
func (s *Service) Distributions() ([]IncomeDistribution, error) {
	return s.readDistributions("")
}
func (s *Service) Distribution(id string) (IncomeDistribution, error) {
	all, err := s.readDistributions(id)
	if err != nil {
		return IncomeDistribution{}, err
	}
	if len(all) == 0 {
		return IncomeDistribution{}, problem(404, "distribution_not_found", "", "Reparto no encontrado.")
	}
	return all[0], nil
}
func (s *Service) readDistributions(id string) ([]IncomeDistribution, error) {
	out := []IncomeDistribution{}
	err := s.InTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id,snapshot,created_at FROM income_distributions WHERE (?='' OR id=?) ORDER BY rowid`, id, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d IncomeDistribution
			var snapshot string
			if err := rows.Scan(&d.ID, &snapshot, &d.CreatedAt); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(snapshot), &d.Preview); err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}
