package ledger

import (
	"database/sql"
	"math/big"
	"strconv"
	"time"

	"personal-wallet/server/internal/money"
)

type EventFilter struct {
	AccountID  string `json:"account_id"`
	Kind       string `json:"kind"`
	CategoryID string `json:"category_id"`
	From       string `json:"from"`
	To         string `json:"to"`
}
type EventLeg struct {
	ID          string         `json:"id"`
	AccountID   string         `json:"account_id"`
	AccountName string         `json:"account_name"`
	Currency    money.Currency `json:"currency"`
	AmountMinor string         `json:"amount_minor"`
	Role        string         `json:"role"`
}
type GlobalEvent struct {
	ID                 string     `json:"id"`
	Kind               string     `json:"kind"`
	EffectiveDate      string     `json:"effective_date"`
	CreatedAt          string     `json:"created_at"`
	Description        string     `json:"description"`
	CategoryID         string     `json:"category_id"`
	CategoryName       string     `json:"category_name"`
	CycleID            string     `json:"cycle_id"`
	CycleName          string     `json:"cycle_name"`
	Reason             string     `json:"reason"`
	ReversesEventID    string     `json:"reverses_event_id"`
	ReversedByEventID  string     `json:"reversed_by_event_id"`
	OpeningEventID     string     `json:"opening_event_id"`
	AdjustmentEventIDs []string   `json:"adjustment_event_ids"`
	Legs               []EventLeg `json:"legs"`
	TransactionRate    string     `json:"transaction_rate,omitempty"`
	EffectiveRate      string     `json:"effective_rate,omitempty"`
	RateUnit           string     `json:"rate_unit,omitempty"`
}

func validateEventFilter(tx *sql.Tx, f EventFilter) error {
	if f.Kind != "" {
		switch f.Kind {
		case "opening", "income", "expense", "transfer", "conversion", "adjustment", "reversal":
		default:
			return problem(422, "invalid_kind", "kind", "Tipo de evento no válido.")
		}
	}
	for _, v := range []struct{ field, value string }{{"from", f.From}, {"to", f.To}} {
		if v.value == "" {
			continue
		}
		d, err := time.Parse(time.DateOnly, v.value)
		if err != nil || d.Year() < 1 || d.Format(time.DateOnly) != v.value {
			return problem(422, "invalid_date", v.field, "Usa una fecha YYYY-MM-DD válida.")
		}
	}
	if f.From != "" && f.To != "" && f.From > f.To {
		return problem(422, "invalid_range", "to", "El final debe ser igual o posterior al inicio.")
	}
	for _, v := range []struct{ field, id, table string }{{"account_id", f.AccountID, "accounts"}, {"category_id", f.CategoryID, "categories"}} {
		if v.id == "" {
			continue
		}
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM `+v.table+` WHERE id=?`, v.id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return problem(422, "invalid_filter", v.field, "La referencia del filtro no existe.")
		}
	}
	return nil
}
func (s *Service) GlobalEvents(f EventFilter) ([]GlobalEvent, error) {
	out := []GlobalEvent{}
	err := s.InTx(func(tx *sql.Tx) error {
		if err := validateEventFilter(tx, f); err != nil {
			return err
		}
		var err error
		out, err = readGlobalEvents(tx, f, "")
		return err
	})
	return out, err
}
func (s *Service) EventDetail(id string) (GlobalEvent, error) {
	var out GlobalEvent
	err := s.InTx(func(tx *sql.Tx) error {
		events, err := readGlobalEvents(tx, EventFilter{}, id)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return problem(404, "event_not_found", "event_id", "Evento no encontrado.")
		}
		out = events[0]
		return nil
	})
	return out, err
}

func readGlobalEvents(tx *sql.Tx, f EventFilter, id string) ([]GlobalEvent, error) {
	rows, err := tx.Query(`SELECT e.id,e.kind,e.effective_date,e.created_at,e.description,COALESCE(e.category_id,''),COALESCE(c.name,''),
		COALESCE(ce.cycle_id,''),COALESCE(bc.name,''),e.reason,COALESCE(e.reverses_event_id,''),
		COALESCE(rev.id,''),COALESCE(oa.opening_event_id,'')
		FROM events e LEFT JOIN categories c ON c.id=e.category_id
		LEFT JOIN cycle_events ce ON ce.event_id=e.id LEFT JOIN budget_cycles bc ON bc.id=ce.cycle_id
		LEFT JOIN events rev ON rev.reverses_event_id=e.id LEFT JOIN opening_adjustments oa ON oa.event_id=e.id
		WHERE (?='' OR e.id=?) AND (?='' OR EXISTS(SELECT 1 FROM legs WHERE event_id=e.id AND account_id=?))
		AND (?='' OR e.kind=?) AND (?='' OR e.category_id=?)
		AND (?='' OR e.effective_date>=?) AND (?='' OR e.effective_date<=?)
		ORDER BY e.effective_date,e.created_at,e.id`, id, id, f.AccountID, f.AccountID, f.Kind, f.Kind, f.CategoryID, f.CategoryID, f.From, f.From, f.To, f.To)
	if err != nil {
		return nil, err
	}
	out := []GlobalEvent{}
	for rows.Next() {
		e := GlobalEvent{Legs: []EventLeg{}, AdjustmentEventIDs: []string{}}
		if err := rows.Scan(&e.ID, &e.Kind, &e.EffectiveDate, &e.CreatedAt, &e.Description, &e.CategoryID, &e.CategoryName, &e.CycleID, &e.CycleName, &e.Reason, &e.ReversesEventID, &e.ReversedByEventID, &e.OpeningEventID); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		e := &out[i]
		rows, err := tx.Query(`SELECT l.id,l.account_id,a.name,l.currency,l.amount,l.role FROM legs l JOIN accounts a ON a.id=l.account_id WHERE event_id=? ORDER BY l.rowid`, e.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var l EventLeg
			if err := rows.Scan(&l.ID, &l.AccountID, &l.AccountName, &l.Currency, &l.AmountMinor, &l.Role); err != nil {
				rows.Close()
				return nil, err
			}
			e.Legs = append(e.Legs, l)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		rows, err = tx.Query(`SELECT event_id FROM opening_adjustments WHERE opening_event_id=? ORDER BY rowid`, e.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var adjustment string
			if err := rows.Scan(&adjustment); err != nil {
				rows.Close()
				return nil, err
			}
			e.AdjustmentEventIDs = append(e.AdjustmentEventIDs, adjustment)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if e.Kind == "conversion" {
			conversionRates(e)
		}
	}
	return out, nil
}
func conversionRates(e *GlobalEvent) {
	var src, dst, fee int64
	var srcCurrency, dstCurrency money.Currency
	for _, l := range e.Legs {
		n, _ := strconv.ParseInt(l.AmountMinor, 10, 64)
		switch l.Role {
		case "source":
			src = -n
			srcCurrency = l.Currency
		case "destination":
			dst = n
			dstCurrency = l.Currency
		case "fee":
			fee = -n
		}
	}
	if src > 0 && dst > 0 && fee >= 0 {
		e.TransactionRate = money.Rate(dst, src)
		// Service checked the all-in debit before writing the event.
		total := new(big.Int).Add(big.NewInt(src), big.NewInt(fee))
		if total.IsInt64() {
			e.EffectiveRate = money.Rate(dst, total.Int64())
		}
		e.RateUnit = string(dstCurrency) + "/" + string(srcCurrency)
	}
}

type CurrencyReport struct {
	Currency               money.Currency `json:"currency"`
	BalanceMinor           string         `json:"balance_minor"`
	IncomeMinor            string         `json:"income_minor"`
	ExpenseMinor           string         `json:"expense_minor"`
	FeeMinor               string         `json:"fee_minor"`
	CorrectiveIncomeMinor  string         `json:"corrective_income_minor"`
	CorrectiveExpenseMinor string         `json:"corrective_expense_minor"`
	CorrectiveFeeMinor     string         `json:"corrective_fee_minor"`
	AdjustmentMinor        string         `json:"adjustment_minor"`
	NetIncomeMinor         string         `json:"net_income_minor"`
	NetExpenseMinor        string         `json:"net_expense_minor"`
	NetFeeMinor            string         `json:"net_fee_minor"`
}
type CategoryReport struct {
	CategoryID      string         `json:"category_id"`
	CategoryName    string         `json:"category_name"`
	Kind            string         `json:"kind"`
	Currency        money.Currency `json:"currency"`
	OrdinaryMinor   string         `json:"ordinary_minor"`
	CorrectiveMinor string         `json:"corrective_minor"`
	NetMinor        string         `json:"net_minor"`
}
type TrackerReport struct {
	Filter     EventFilter      `json:"filter"`
	Currencies []CurrencyReport `json:"currencies"`
	Accounts   []Account        `json:"accounts"`
	Categories []CategoryReport `json:"categories"`
	EventCount int              `json:"event_count"`
}

func (s *Service) Reports(f EventFilter) (TrackerReport, error) {
	out := TrackerReport{Filter: f, Currencies: []CurrencyReport{}, Accounts: []Account{}, Categories: []CategoryReport{}}
	err := s.InTx(func(tx *sql.Tx) error {
		if out.Filter.To == "" {
			today, err := walletToday(tx, s.Now())
			if err != nil {
				return err
			}
			out.Filter.To = today
		}
		f = out.Filter
		if err := validateEventFilter(tx, f); err != nil {
			return err
		}
		var err error
		out.Accounts, err = readAccounts(tx, f.AccountID, f.To)
		if err != nil {
			return err
		}
		events, err := readGlobalEvents(tx, f, "")
		if err != nil {
			return err
		}
		out.EventCount = len(events)
		originalKinds := map[string]string{}
		for _, e := range events {
			if e.Kind == "reversal" {
				var kind string
				if err := tx.QueryRow(`SELECT kind FROM events WHERE id=?`, e.ReversesEventID).Scan(&kind); err != nil {
					return err
				}
				originalKinds[e.ID] = kind
			}
		}
		for _, currency := range money.SupportedCurrencies() {
			var balance, income, expense, fee, ci, ce, cf, adjust big.Int
			for _, a := range out.Accounts {
				if a.Currency == currency {
					n, _ := new(big.Int).SetString(a.BalanceMinor, 10)
					balance.Add(&balance, n)
				}
			}
			type categorySum struct {
				row                  CategoryReport
				ordinary, corrective big.Int
			}
			categories := map[string]*categorySum{}
			order := []string{}
			for _, e := range events {
				kind := e.Kind
				if kind == "reversal" {
					kind = originalKinds[e.ID]
				}
				for _, l := range e.Legs {
					if l.Currency != currency || f.AccountID != "" && l.AccountID != f.AccountID {
						continue
					}
					n, _ := new(big.Int).SetString(l.AmountMinor, 10)
					if e.Kind == "adjustment" {
						adjust.Add(&adjust, n)
						continue
					}
					if l.Role == "fee" {
						if e.Kind == "reversal" {
							cf.Sub(&cf, n)
						} else {
							fee.Sub(&fee, n)
						}
						continue
					}
					if kind != "income" && kind != "expense" {
						continue
					}
					if kind == "expense" {
						n.Neg(n)
					}
					if e.Kind == "reversal" {
						if kind == "income" {
							ci.Add(&ci, n)
						} else {
							ce.Add(&ce, n)
						}
					} else {
						if kind == "income" {
							income.Add(&income, n)
						} else {
							expense.Add(&expense, n)
						}
					}
					key := kind + ":" + e.CategoryID
					if categories[key] == nil {
						categories[key] = &categorySum{row: CategoryReport{CategoryID: e.CategoryID, CategoryName: e.CategoryName, Kind: kind, Currency: currency}}
						order = append(order, key)
					}
					c := categories[key]
					if e.Kind == "reversal" {
						c.corrective.Add(&c.corrective, n)
					} else {
						c.ordinary.Add(&c.ordinary, n)
					}
				}
			}
			out.Currencies = append(out.Currencies, CurrencyReport{Currency: currency, BalanceMinor: balance.String(), IncomeMinor: income.String(), ExpenseMinor: expense.String(), FeeMinor: fee.String(), CorrectiveIncomeMinor: ci.String(), CorrectiveExpenseMinor: ce.String(), CorrectiveFeeMinor: cf.String(), AdjustmentMinor: adjust.String(),
				NetIncomeMinor: new(big.Int).Add(&income, &ci).String(), NetExpenseMinor: new(big.Int).Add(&expense, &ce).String(), NetFeeMinor: new(big.Int).Add(&fee, &cf).String()})
			for _, key := range order {
				c := categories[key]
				c.row.OrdinaryMinor = c.ordinary.String()
				c.row.CorrectiveMinor = c.corrective.String()
				c.row.NetMinor = new(big.Int).Add(&c.ordinary, &c.corrective).String()
				out.Categories = append(out.Categories, c.row)
			}
		}
		return nil
	})
	return out, err
}
