package ledger

import (
	"database/sql"
	"encoding/json"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

type FundInput struct {
	Name      string         `json:"name"`
	Currency  money.Currency `json:"currency"`
	Purpose   string         `json:"purpose"`
	Group     string         `json:"group"`
	Target    string         `json:"target_minor"`
	Milestone string         `json:"milestone_minor"`
}

type AllocationInput struct {
	Source      string         `json:"source"`
	Destination string         `json:"destination"`
	Currency    money.Currency `json:"currency"`
	Amount      string         `json:"amount_minor"`
	Date        string         `json:"effective_date"`
}

type FundGroupInput struct {
	FundID string `json:"fund_id"`
	Group  string `json:"group"`
}

// Classification is metadata: regrouping must not create a financial entry.
func (s *Service) SetFundGroup(in FundGroupInput, key string) (string, error) {
	in.Group = strings.TrimSpace(in.Group)
	r, err := s.recordOnce(key, in, func(tx *sql.Tx, r *writeResult) error {
		if utf8.RuneCountInString(in.Group) > 100 {
			return problem(422, "invalid_group", "group", "El grupo admite hasta 100 caracteres.")
		}
		var purpose string
		err := tx.QueryRow(`SELECT purpose FROM funds WHERE id=? AND archived=0`, in.FundID).Scan(&purpose)
		if err == sql.ErrNoRows {
			return problem(404, "fund_not_found", "", "No se encontró una cuenta virtual activa.")
		}
		if err != nil {
			return err
		}
		if purpose == "surplus" {
			return problem(422, "system_fund", "", "Sobrante es una cuenta del sistema.")
		}
		r.fundID = in.FundID
		if err = ensureGroup(tx, in.Group); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE funds SET group_id=(SELECT id FROM fund_groups WHERE name=?) WHERE id=?`, in.Group, in.FundID)
		return err
	})
	return r.fundID, err
}

func ensureGroup(tx *sql.Tx, name string) error {
	if name == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO fund_groups(id,name) VALUES(?,?) ON CONFLICT(name) DO NOTHING`, NewID("grp"), name)
	return err
}

type VirtualAccount struct {
	FundInput
	ID      string `json:"id"`
	Balance string `json:"balance_minor"`
}

type Allocation struct {
	Date        string `json:"date"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Amount      string `json:"amount_minor"`
	Kind        string `json:"kind"`
}

type Wallet struct {
	Currency      money.Currency    `json:"currency"`
	Physical      string            `json:"physical_minor"`
	Available     string            `json:"unassigned_minor"`
	Funds         []*VirtualAccount `json:"funds"`
	History       []Allocation      `json:"history"`
	Overallocated bool              `json:"overallocated"`
}

func positive(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || !minorPattern.MatchString(value) {
		return 0, problem(422, "invalid_amount", "amount_minor", "Usa un importe positivo representable en unidades menores.")
	}
	return n, nil
}

func (s *Service) CreateFund(in FundInput, key string) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Group = strings.TrimSpace(in.Group)
	result, err := s.recordOnce(key, in, func(tx *sql.Tx, r *writeResult) error {
		if !money.Supported(in.Currency) || (in.Purpose != "saving" && in.Purpose != "monthly") {
			return problem(422, "invalid_fund", "", "Selecciona una moneda y tipo de cuenta virtual válidos.")
		}
		if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || utf8.RuneCountInString(in.Group) > 100 {
			return problem(422, "invalid_name", "name", "Usa un nombre de hasta 100 caracteres.")
		}
		var target, step int64
		var err error
		if in.Target != "" {
			if target, err = positive(in.Target); err != nil {
				return err
			}
		}
		if in.Milestone != "" {
			if step, err = positive(in.Milestone); err != nil {
				return err
			}
			if step > target {
				return problem(422, "invalid_milestone", "", "El hito requiere una meta igual o mayor.")
			}
		}
		var exists int
		if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM funds WHERE name=?)`, in.Name).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			return problem(409, "name_taken", "name", "Ya existe ese nombre de cuenta virtual.")
		}
		if err = ensureGroup(tx, in.Group); err != nil {
			return err
		}
		r.fundID = NewID("fund")
		now := s.Now().UTC().Format(time.RFC3339Nano)
		_, err = tx.Exec(`INSERT INTO funds(id,name,currency,purpose,group_id,milestone,created_at) VALUES(?,?,?,?,(SELECT id FROM fund_groups WHERE name=?),NULLIF(?,0),?)`, r.fundID, in.Name, in.Currency, in.Purpose, in.Group, step, now)
		if err == nil && target > 0 {
			_, err = tx.Exec(`INSERT INTO goals(id,name,fund_id,target_amount,status,created_at) VALUES(?,?,?,?,'active',?)`, NewID("goal"), in.Name, r.fundID, target, now)
		}
		return err
	})
	return result.fundID, err
}

func walletToday(tx *sql.Tx, now time.Time) (string, error) {
	var zone sql.NullString
	if err := tx.QueryRow(`SELECT timezone FROM settings WHERE id=1`).Scan(&zone); err != nil {
		return "", err
	}
	if !zone.Valid {
		return "", problem(422, "timezone_required", "", "Configura primero la zona horaria.")
	}
	loc, err := time.LoadLocation(zone.String)
	if err != nil {
		return "", err
	}
	return now.In(loc).Format(time.DateOnly), nil
}

func validateFund(tx *sql.Tx, id string, currency money.Currency) error {
	f, err := getFund(tx, id)
	if e, ok := err.(*Error); ok && e.Code == CodeNotFound {
		return problem(404, "fund_not_found", "", "Cuenta virtual no encontrada.")
	}
	if err != nil {
		return err
	}
	if f.Archived {
		return problem(422, "fund_archived", "", "La cuenta virtual está archivada.")
	}
	if f.Currency != currency {
		return problem(422, "currency_mismatch", "", "Las monedas deben coincidir.")
	}
	return nil
}

func (s *Service) Allocate(in AllocationInput, key string) (string, error) {
	r, err := s.recordOnce(key, in, func(tx *sql.Tx, r *writeResult) error {
		if in.Source == in.Destination {
			return problem(422, "invalid_route", "", "Selecciona un origen y un destino distintos.")
		}
		for _, id := range []string{in.Source, in.Destination} {
			if id != "" {
				if err := validateFund(tx, id, in.Currency); err != nil {
					return err
				}
				r.fundID = id
			}
		}
		units, err := positive(in.Amount)
		if err != nil {
			return err
		}
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		if _, err = time.Parse(time.DateOnly, in.Date); err != nil || in.Date > today {
			return problem(422, "invalid_date", "effective_date", "Usa una fecha válida hasta hoy.")
		}
		r.operationID = NewID("op")
		if err = s.virtualEntry(tx, r.operationID, in, units, ""); err != nil {
			return err
		}
		_, err = projectWallet(tx, in.Currency, today)
		return err
	})
	return r.operationID, err
}

func (s *Service) virtualEntry(tx *sql.Tx, id string, in AllocationInput, units int64, event string) error {
	_, err := tx.Exec(`INSERT INTO virtual_operations(id,source,destination,amount,effective_date,created_at,event_id) VALUES(?,NULLIF(?,''),NULLIF(?,''),?,?,?,NULLIF(?,''))`, id, in.Source, in.Destination, units, in.Date, s.Now().UTC().Format(time.RFC3339Nano), event)
	return err
}

func (s *Service) Wallet(currency money.Currency) (Wallet, error) {
	var w Wallet
	if !money.Supported(currency) {
		return w, problem(422, "unsupported_currency", "", "Moneda no soportada.")
	}
	err := s.InTx(func(tx *sql.Tx) error {
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		w, err = projectWalletMode(tx, currency, today, true)
		return err
	})
	return w, err
}

// Replay daily closes. Calendar rolls apply only up to the first manual cycle.
func projectWallet(tx *sql.Tx, currency money.Currency, today string) (Wallet, error) {
	return projectWalletMode(tx, currency, today, false)
}

func projectWalletMode(tx *sql.Tx, currency money.Currency, today string, allowOverallocated bool) (Wallet, error) {
	return projectWalletWithContributions(tx, currency, today, allowOverallocated, nil)
}

// Proposed contributions are SELECT-only inputs, ordered after persisted facts
// on the same date, exactly like a newly confirmed allocation.
type proposedContribution struct {
	Date, FundID string
	Units        int64
}

func projectWalletWithContributions(tx *sql.Tx, currency money.Currency, today string, allowOverallocated bool, proposed []proposedContribution) (Wallet, error) {
	w := Wallet{Currency: currency, Funds: []*VirtualAccount{}, History: []Allocation{}}
	rows, err := tx.Query(`
		SELECT f.id, CASE WHEN purpose='surplus' THEN 'Sobrante' ELSE f.name END,
		       purpose, COALESCE(g.name,''),
		       COALESCE((SELECT target_amount FROM goals WHERE fund_id=f.id AND status='active' ORDER BY id LIMIT 1),''),
		       COALESCE(milestone,'')
		FROM funds f LEFT JOIN fund_groups g ON g.id=f.group_id
		WHERE f.currency=? ORDER BY f.name,f.id`, currency)
	if err != nil {
		return w, err
	}
	values := map[string]*big.Int{}
	var surplus string
	for rows.Next() {
		f := &VirtualAccount{}
		if err = rows.Scan(&f.ID, &f.Name, &f.Purpose, &f.Group, &f.Target, &f.Milestone); err != nil {
			rows.Close()
			return w, err
		}
		f.Currency = currency
		w.Funds = append(w.Funds, f)
		values[f.ID] = new(big.Int)
		if f.Purpose == "surplus" {
			surplus = f.ID
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return w, err
	}
	rows.Close()
	var cycleCutoff string
	if err := tx.QueryRow(`SELECT COALESCE(MIN(start_date),'') FROM budget_cycles`).Scan(&cycleCutoff); err != nil {
		return w, err
	}
	query := `
		SELECT e.effective_date day,'','','physical' kind,l.amount,o.sequence seq
		FROM legs l JOIN events e ON e.id=l.event_id JOIN wallet_order o ON o.kind='physical' AND o.item_id=l.id WHERE l.currency=?
		UNION ALL
		SELECT effective_date, COALESCE(source,''), COALESCE(destination,''),
		       CASE WHEN cr.operation_id IS NOT NULL THEN 'cycle_rollover'
		            WHEN event_id IS NOT NULL THEN 'expense'
		            WHEN source IS NULL THEN 'contribution'
		            WHEN destination IS NULL THEN 'release' ELSE 'transfer' END,
		       amount,o.sequence
		FROM virtual_operations v JOIN funds f ON f.id=COALESCE(v.source,v.destination)
		JOIN wallet_order o ON o.kind='virtual' AND o.item_id=v.id
		LEFT JOIN cycle_rollovers cr ON cr.operation_id=v.id
		WHERE f.currency=?
		UNION ALL
		SELECT substr(a.occurred_at,1,10),'',a.fund_id,a.kind,a.amount,o.sequence
		FROM allocation_entries a JOIN funds f ON f.id=a.fund_id
		JOIN wallet_order o ON o.kind='legacy' AND o.item_id=a.id
		WHERE f.currency=?`
	args := []any{currency, currency, currency}
	if len(proposed) > 0 {
		body, err := json.Marshal(proposed)
		if err != nil {
			return w, err
		}
		query += ` UNION ALL SELECT json_extract(value,'$.Date'), '', json_extract(value,'$.FundID'), 'contribution', json_extract(value,'$.Units'), 9223372036854775807 FROM json_each(?)`
		args = append(args, string(body))
	}
	query += ` ORDER BY day,seq`
	rows, err = tx.Query(query, args...)
	if err != nil {
		return w, err
	}
	defer rows.Close()
	var physical, allocated big.Int
	check := func(day string) error {
		for _, f := range w.Funds {
			if values[f.ID].Sign() < 0 {
				return problem(422, "insufficient_fund", "amount_minor", "Saldo insuficiente en "+f.Name+" al cierre del "+day+".")
			}
		}
		if !allowOverallocated && physical.Cmp(&allocated) < 0 {
			return problem(422, "insufficient_unassigned", "amount_minor", "Saldo sin asignar insuficiente en "+string(currency)+" al cierre del "+day+".")
		}
		return nil
	}
	roll := func(last, next string) {
		if cycleCutoff != "" {
			if last >= cycleCutoff {
				return
			}
			if next > cycleCutoff {
				next = cycleCutoff
			}
		}
		if last == "" || last[:7] == next[:7] {
			return
		}
		date, _ := time.Parse(time.DateOnly, last[:7]+"-01")
		boundary := date.AddDate(0, 1, 0).Format(time.DateOnly)
		for _, f := range w.Funds {
			v := values[f.ID]
			if f.Purpose == "monthly" && v.Sign() > 0 {
				w.History = append(w.History, Allocation{boundary, f.ID, surplus, v.String(), "rollover"})
				values[surplus].Add(values[surplus], v)
				v.SetInt64(0)
			}
		}
	}
	var last string
	for rows.Next() {
		var a Allocation
		var sequence int64
		var n int64
		if err = rows.Scan(&a.Date, &a.Source, &a.Destination, &a.Kind, &n, &sequence); err != nil {
			return w, err
		}
		if len(a.Date) != 10 {
			return w, problem(409, "invalid_history", "", "Fecha histórica no válida.")
		}
		if a.Date != last && last != "" {
			if err = check(last); err != nil {
				return w, err
			}
			roll(last, a.Date)
		}
		last = a.Date
		delta := big.NewInt(n)
		if a.Kind == "physical" {
			physical.Add(&physical, delta)
			continue
		}
		if a.Source != "" {
			values[a.Source].Sub(values[a.Source], delta)
			allocated.Sub(&allocated, delta)
		}
		if a.Destination != "" {
			values[a.Destination].Add(values[a.Destination], delta)
			allocated.Add(&allocated, delta)
		}
		a.Amount = delta.String()
		w.History = append(w.History, a)
	}
	if err = rows.Err(); err != nil {
		return w, err
	}
	if err = check(last); err != nil {
		return w, err
	}
	roll(last, today)
	for _, f := range w.Funds {
		f.Balance = values[f.ID].String()
	}
	w.Physical = physical.String()
	w.Available = new(big.Int).Sub(&physical, &allocated).String()
	w.Overallocated = physical.Cmp(&allocated) < 0
	return w, nil
}
