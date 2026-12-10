package ledger

import (
	"database/sql"
	"math/big"
	"sort"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type LiquidityBufferInput struct {
	Currency    money.Currency `json:"currency"`
	AmountMinor string         `json:"amount_minor"`
	VersionID   string         `json:"version_id"`
}
type LiquidityBufferVersion struct {
	ID          string `json:"id"`
	AmountMinor string `json:"amount_minor"`
	CreatedAt   string `json:"created_at"`
}
type LiquidityAccount struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Liquidity    string `json:"liquidity"`
	BalanceMinor string `json:"balance_minor"`
}
type LiquidityCommitment struct {
	ID             string `json:"id"`
	Description    string `json:"description"`
	Date           string `json:"date"`
	FundID         string `json:"fund_id"`
	RemainingMinor string `json:"remaining_minor"`
	CoveredMinor   string `json:"covered_minor"`
	UncoveredMinor string `json:"uncovered_minor"`
	Included       bool   `json:"included"`
	Overdue        bool   `json:"overdue"`
}
type LiquidityExpected struct {
	ID             string `json:"id"`
	Description    string `json:"description"`
	Date           string `json:"date"`
	RemainingMinor string `json:"remaining_minor"`
	Overdue        bool   `json:"overdue"`
}
type LiquidityReport struct {
	Currency              money.Currency           `json:"currency"`
	Today                 string                   `json:"today"`
	CalculatedAt          string                   `json:"calculated_at"`
	Horizon               *string                  `json:"horizon"`
	LiquidMinor           string                   `json:"liquid_minor"`
	ReservedPhysicalMinor string                   `json:"reserved_physical_minor"`
	ProtectedMinor        string                   `json:"protected_minor"`
	CommitmentsMinor      string                   `json:"commitments_minor"`
	CoveredMinor          string                   `json:"covered_minor"`
	UncoveredMinor        string                   `json:"uncovered_minor"`
	BufferMinor           string                   `json:"buffer_minor"`
	BufferVersionID       string                   `json:"buffer_version_id"`
	AvailableMinor        string                   `json:"available_minor"`
	UnassignedMinor       string                   `json:"unassigned_minor"`
	Overallocated         bool                     `json:"overallocated"`
	Accounts              []LiquidityAccount       `json:"accounts"`
	Funds                 []*VirtualAccount        `json:"funds"`
	Commitments           []LiquidityCommitment    `json:"commitments"`
	ExpectedIncomes       []LiquidityExpected      `json:"expected_incomes"`
	BufferVersions        []LiquidityBufferVersion `json:"buffer_versions"`
}

func readLiquidityBuffers(tx *sql.Tx, currency money.Currency) ([]LiquidityBufferVersion, error) {
	rows, err := tx.Query(`SELECT id,amount,created_at FROM liquidity_buffer_versions WHERE currency=? ORDER BY sequence`, currency)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LiquidityBufferVersion{}
	for rows.Next() {
		var v LiquidityBufferVersion
		if err := rows.Scan(&v.ID, &v.AmountMinor, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Service) SetLiquidityBuffer(in LiquidityBufferInput, key string) (string, error) {
	r, err := s.recordOnce(key, struct {
		Operation string
		LiquidityBufferInput
	}{"liquidity-buffer", in}, func(tx *sql.Tx, r *writeResult) error {
		if !money.Supported(in.Currency) {
			return problem(422, "unsupported_currency", "currency", "Selecciona PEN o USD.")
		}
		n, err := strconv.ParseInt(in.AmountMinor, 10, 64)
		if err != nil || n < 0 || !minorPattern.MatchString(in.AmountMinor) {
			return problem(422, "invalid_amount", "amount_minor", "Usa un importe no negativo en unidades menores, sin signo ni ceros iniciales.")
		}
		versions, err := readLiquidityBuffers(tx, in.Currency)
		if err != nil {
			return err
		}
		current := ""
		if len(versions) > 0 {
			current = versions[len(versions)-1].ID
		}
		if current != in.VersionID {
			return problem(409, "stale_buffer", "version_id", "El buffer cambió. Actualiza la liquidez y revisa el valor antes de guardar.")
		}
		if err := planningWrite(tx, r); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO liquidity_buffer_versions(id,currency,amount,created_at) VALUES(?,?,?,?)`, r.planningID, in.Currency, n, s.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
	return r.planningID, err
}

// Liquidity reads all dimensions under the same snapshot; it never reserves or
// executes money. Coverage is global purpose coverage, not bank solvency.
func (s *Service) Liquidity(currency money.Currency) (LiquidityReport, error) {
	out := LiquidityReport{Currency: currency, Accounts: []LiquidityAccount{}, Commitments: []LiquidityCommitment{}, ExpectedIncomes: []LiquidityExpected{}, BufferMinor: "0"}
	if !money.Supported(currency) {
		return out, problem(422, "unsupported_currency", "currency", "Selecciona PEN o USD.")
	}
	err := s.InTx(func(tx *sql.Tx) error {
		now := s.Now()
		today, err := walletToday(tx, now)
		if err != nil {
			return err
		}
		out.Today, out.CalculatedAt = today, now.UTC().Format(time.RFC3339Nano)
		w, err := projectWalletMode(tx, currency, today, true)
		if err != nil {
			return err
		}
		out.Funds = w.Funds
		out.UnassignedMinor, out.Overallocated = w.Available, w.Overallocated
		liquid, reserved, protected := new(big.Int), new(big.Int), new(big.Int)
		// Accumulate individual legs in Go: SQLite SUM(int64) can overflow even
		// when every recorded leg and per-account close is individually valid.
		rows, err := tx.Query(`SELECT a.id,a.name,a.liquidity,COALESCE(l.amount,0) FROM accounts a LEFT JOIN legs l ON l.account_id=a.id WHERE a.currency=? ORDER BY a.rowid,l.rowid`, currency)
		if err != nil {
			return err
		}
		balances := map[string]*big.Int{}
		for rows.Next() {
			var a LiquidityAccount
			var amount int64
			if err := rows.Scan(&a.ID, &a.Name, &a.Liquidity, &amount); err != nil {
				rows.Close()
				return err
			}
			if _, ok := balances[a.ID]; !ok {
				balances[a.ID] = new(big.Int)
				out.Accounts = append(out.Accounts, a)
			}
			balances[a.ID].Add(balances[a.ID], big.NewInt(amount))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for i := range out.Accounts {
			a := &out.Accounts[i]
			n := balances[a.ID]
			a.BalanceMinor = n.String()
			if a.Liquidity == "liquid" {
				liquid.Add(liquid, n)
			} else {
				reserved.Add(reserved, n)
			}
		}
		pools := map[string]*big.Int{}
		for _, f := range w.Funds {
			n, _ := new(big.Int).SetString(f.Balance, 10)
			pools[f.ID] = new(big.Int).Set(n)
			protected.Add(protected, n)
		}
		rows, err = tx.Query(`SELECT id FROM plans WHERE currency=? ORDER BY rowid`, currency)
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
			if p.Status != "pending" && p.Status != "partial" {
				continue
			}
			if p.Kind == "expected_income" {
				out.ExpectedIncomes = append(out.ExpectedIncomes, LiquidityExpected{ID: p.ID, Description: p.Description, Date: p.Date, RemainingMinor: p.RemainingMinor, Overdue: p.Date < today})
				if p.Date >= today && (out.Horizon == nil || p.Date < *out.Horizon) {
					date := p.Date
					out.Horizon = &date
				}
			} else {
				out.Commitments = append(out.Commitments, LiquidityCommitment{ID: p.ID, Description: p.Description, Date: p.Date, FundID: p.FundID, RemainingMinor: p.RemainingMinor, Overdue: p.Date < today, CoveredMinor: "0", UncoveredMinor: "0"})
			}
		}
		// Stable sorting preserves persisted creation order for equal dates.
		sort.SliceStable(out.Commitments, func(i, j int) bool { return out.Commitments[i].Date < out.Commitments[j].Date })
		sort.SliceStable(out.ExpectedIncomes, func(i, j int) bool { return out.ExpectedIncomes[i].Date < out.ExpectedIncomes[j].Date })
		total, covered := new(big.Int), new(big.Int)
		for i := range out.Commitments {
			c := &out.Commitments[i]
			c.Included = out.Horizon == nil || c.Date <= *out.Horizon
			if !c.Included {
				continue
			}
			n, _ := new(big.Int).SetString(c.RemainingMinor, 10)
			k := new(big.Int)
			if pool := pools[c.FundID]; pool != nil {
				k.Set(n)
				if k.Cmp(pool) > 0 {
					k.Set(pool)
				}
				pool.Sub(pool, k)
			}
			c.CoveredMinor = k.String()
			c.UncoveredMinor = new(big.Int).Sub(n, k).String()
			total.Add(total, n)
			covered.Add(covered, k)
		}
		out.BufferVersions, err = readLiquidityBuffers(tx, currency)
		if err != nil {
			return err
		}
		if len(out.BufferVersions) > 0 {
			last := out.BufferVersions[len(out.BufferVersions)-1]
			out.BufferMinor, out.BufferVersionID = last.AmountMinor, last.ID
		}
		uncovered := new(big.Int).Sub(total, covered)
		buffer, _ := new(big.Int).SetString(out.BufferMinor, 10)
		available := new(big.Int).Sub(liquid, protected)
		available.Sub(available, uncovered).Sub(available, buffer)
		out.LiquidMinor, out.ReservedPhysicalMinor, out.ProtectedMinor = liquid.String(), reserved.String(), protected.String()
		out.CommitmentsMinor, out.CoveredMinor, out.UncoveredMinor = total.String(), covered.String(), uncovered.String()
		out.AvailableMinor = available.String()
		return nil
	})
	return out, err
}
