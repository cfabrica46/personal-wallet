package ledger

import (
	"database/sql"
	"math/big"
	"time"

	"personal-wallet/server/internal/money"
)

type Calendar struct {
	ID           string `json:"id"`
	WeekStart    int    `json:"week_start"`
	WeekendStart int    `json:"weekend_start"`
	WeekendEnd   int    `json:"weekend_end"`
}
type CalendarInput struct {
	WeekStart    *int `json:"week_start"`
	WeekendStart *int `json:"weekend_start"`
	WeekendEnd   *int `json:"weekend_end"`
}
type SavedPeriod struct {
	ID         string         `json:"id"`
	CycleID    string         `json:"cycle_id"`
	Currency   money.Currency `json:"currency"`
	Kind       string         `json:"kind"`
	StartDate  string         `json:"start_date"`
	EndDate    string         `json:"end_date"`
	CalendarID string         `json:"calendar_id"`
}
type PlanningState struct {
	Cycles   []Cycle       `json:"cycles"`
	Calendar Calendar      `json:"calendar"`
	Periods  []SavedPeriod `json:"periods"`
}

func readCalendar(tx *sql.Tx, id string) (Calendar, error) {
	var c Calendar
	query := `SELECT id,week_start,weekend_start,weekend_end FROM planning_calendars ORDER BY revision DESC LIMIT 1`
	args := []any{}
	if id != "" {
		query = `SELECT id,week_start,weekend_start,weekend_end FROM planning_calendars WHERE id=?`
		args = append(args, id)
	}
	err := tx.QueryRow(query, args...).Scan(&c.ID, &c.WeekStart, &c.WeekendStart, &c.WeekendEnd)
	if err == sql.ErrNoRows {
		if id != "" {
			return c, problem(422, "invalid_calendar", "calendar_id", "Calendario no encontrado.")
		}
		c.WeekendStart, c.WeekendEnd = 6, 0
		err = tx.QueryRow(`SELECT week_start FROM settings WHERE id=1`).Scan(&c.WeekStart)
	}
	return c, err
}
func (s *Service) SetCalendar(in CalendarInput, key string) (string, error) {
	payload := struct {
		Operation string
		CalendarInput
	}{"set-calendar", in}
	r, err := s.recordOnce(key, payload, func(tx *sql.Tx, r *writeResult) error {
		for _, day := range []*int{in.WeekStart, in.WeekendStart, in.WeekendEnd} {
			if day == nil || *day < 0 || *day > 6 {
				return problem(422, "invalid_calendar", "", "Selecciona los tres días del calendario (0 a 6).")
			}
		}
		if err := planningWrite(tx, r); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO planning_calendars(id,week_start,weekend_start,weekend_end) VALUES(?,?,?,?)`, r.planningID, *in.WeekStart, *in.WeekendStart, *in.WeekendEnd)
		return err
	})
	return r.planningID, err
}
func (s *Service) Planning() (PlanningState, error) {
	out := PlanningState{Periods: []SavedPeriod{}}
	err := s.InTx(func(tx *sql.Tx) error {
		var err error
		out.Cycles, err = readCycles(tx)
		if err != nil {
			return err
		}
		out.Calendar, err = readCalendar(tx, "")
		if err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT p.id,p.cycle_id,p.currency,p.kind,p.start_date,p.end_date,COALESCE(p.calendar_id,'')
			FROM period_budget_versions p JOIN (
				SELECT MIN(revision) revision FROM period_budget_versions
				GROUP BY cycle_id,currency,kind,start_date,end_date,calendar_id
			) first ON first.revision=p.revision ORDER BY p.start_date,p.kind,p.revision`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p SavedPeriod
			if err := rows.Scan(&p.ID, &p.CycleID, &p.Currency, &p.Kind, &p.StartDate, &p.EndDate, &p.CalendarID); err != nil {
				return err
			}
			out.Periods = append(out.Periods, p)
		}
		return rows.Err()
	})
	return out, err
}

type PeriodQuery struct {
	CycleID       string         `json:"cycle_id"`
	Currency      money.Currency `json:"currency"`
	Kind          string         `json:"kind"`
	ReferenceDate string         `json:"reference_date"`
	CalendarID    string         `json:"calendar_id"`
	PeriodID      string         `json:"period_id,omitempty"`
}
type PeriodBudgetInput struct {
	PeriodQuery
	CategoryID  string `json:"category_id"`
	AmountMinor string `json:"amount_minor"`
}

func resolvePeriod(tx *sql.Tx, q PeriodQuery) (SavedPeriod, error) {
	p := SavedPeriod{CycleID: q.CycleID, Currency: q.Currency, Kind: q.Kind}
	if !money.Supported(q.Currency) {
		return p, problem(422, "unsupported_currency", "currency", "Selecciona PEN o USD.")
	}
	cycles, err := readCycles(tx)
	if err != nil {
		return p, err
	}
	var cycle *Cycle
	for i := range cycles {
		if cycles[i].ID == q.CycleID {
			cycle = &cycles[i]
			break
		}
	}
	if cycle == nil {
		return p, problem(422, "invalid_cycle", "cycle_id", "Selecciona un ciclo existente.")
	}
	if q.PeriodID != "" {
		err := tx.QueryRow(`SELECT id,cycle_id,currency,kind,start_date,end_date,COALESCE(calendar_id,'') FROM period_budget_versions WHERE id=? AND cycle_id=? AND currency=?`, q.PeriodID, q.CycleID, q.Currency).
			Scan(&p.ID, &p.CycleID, &p.Currency, &p.Kind, &p.StartDate, &p.EndDate, &p.CalendarID)
		if err == sql.ErrNoRows {
			return p, problem(422, "invalid_period", "period_id", "Control guardado no encontrado.")
		}
		return p, err
	}
	if q.Kind == "cycle" {
		p.StartDate = cycle.StartDate
		return p, nil
	}
	if q.Kind != "weekly" && q.Kind != "weekend" {
		return p, problem(422, "invalid_period", "kind", "Selecciona ciclo, semana o fin de semana.")
	}
	date, err := time.Parse(time.DateOnly, q.ReferenceDate)
	if err != nil || date.Format(time.DateOnly) != q.ReferenceDate || date.Year() < 1 {
		return p, problem(422, "invalid_date", "reference_date", "Selecciona una fecha de referencia válida.")
	}
	calendar, err := readCalendar(tx, q.CalendarID)
	if err != nil {
		return p, err
	}
	p.CalendarID = calendar.ID
	start := date.AddDate(0, 0, -(int(date.Weekday())-calendar.WeekStart+7)%7)
	end := start.AddDate(0, 0, 6)
	if q.Kind == "weekend" {
		start = start.AddDate(0, 0, (calendar.WeekendStart-calendar.WeekStart+7)%7)
		end = start.AddDate(0, 0, (calendar.WeekendEnd-calendar.WeekendStart+7)%7)
	}
	if start.Year() < 1 || end.Year() > 9999 {
		return p, problem(422, "invalid_date", "reference_date", "El intervalo queda fuera del calendario soportado.")
	}
	p.StartDate, p.EndDate = start.Format(time.DateOnly), end.Format(time.DateOnly)
	return p, nil
}
func (s *Service) SetPeriodBudget(in PeriodBudgetInput, key string) (string, error) {
	payload := struct {
		Operation string
		PeriodBudgetInput
	}{"set-period-budget", in}
	r, err := s.recordOnce(key, payload, func(tx *sql.Tx, r *writeResult) error {
		p, err := resolvePeriod(tx, in.PeriodQuery)
		if err != nil {
			return err
		}
		if err := validateExpenseCategory(tx, in.CategoryID); err != nil {
			return err
		}
		amount, err := positive(in.AmountMinor)
		if err != nil {
			return err
		}
		if p.Kind != "cycle" && in.PeriodID == "" {
			current, err := readCalendar(tx, "")
			if err != nil {
				return err
			}
			if current.ID != in.CalendarID {
				return problem(409, "stale_calendar", "", "El calendario cambió. Actualiza y revisa el intervalo antes de guardar.")
			}
		}
		if p.Kind != "cycle" {
			var overlap int
			err := tx.QueryRow(`SELECT COUNT(*) FROM period_budget_versions WHERE cycle_id=? AND category_id=? AND currency=? AND kind=?
				AND start_date<=? AND end_date>=? AND NOT(start_date=? AND end_date=?)`,
				p.CycleID, in.CategoryID, p.Currency, p.Kind, p.EndDate, p.StartDate, p.StartDate, p.EndDate).Scan(&overlap)
			if err != nil {
				return err
			}
			if overlap > 0 {
				return problem(409, "overlapping_period", "", "Ese intervalo se solapa con otro control del mismo tipo. Selecciona el control guardado para modificarlo.")
			}
		}
		if err := planningWrite(tx, r); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO period_budget_versions(id,cycle_id,category_id,currency,kind,start_date,end_date,calendar_id,amount,created_at)
			VALUES(?,?,?,?,?,?,?,NULLIF(?,''),?,?)`, r.planningID, p.CycleID, in.CategoryID, p.Currency, p.Kind, p.StartDate, p.EndDate, p.CalendarID, amount, s.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
	return r.planningID, err
}

type PeriodReport struct {
	SavedPeriod
	Rows            []BudgetRow `json:"rows"`
	CycleTotalMinor string      `json:"cycle_total_minor"`
}

func (s *Service) PeriodBudgets(q PeriodQuery) (PeriodReport, error) {
	out := PeriodReport{Rows: []BudgetRow{}}
	err := s.InTx(func(tx *sql.Tx) error {
		var err error
		out.SavedPeriod, err = resolvePeriod(tx, q)
		if err != nil {
			return err
		}
		p := out.SavedPeriod
		rows, err := tx.Query(`SELECT id,name,archived FROM categories WHERE kind='expense' ORDER BY name,id`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r BudgetRow
			r.Versions = []BudgetVersion{}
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
		out.Rows = append(out.Rows, BudgetRow{Name: "Sin categoría", Versions: []BudgetVersion{}})
		indices := map[string]int{}
		totals := make([]big.Int, len(out.Rows))
		for i, r := range out.Rows {
			indices[r.CategoryID] = i
		}
		rows, err = tx.Query(`SELECT COALESCE(e.category_id,''),e.effective_date,l.amount FROM cycle_events ce JOIN events e ON e.id=ce.event_id JOIN legs l ON l.event_id=e.id WHERE ce.cycle_id=? AND e.kind='expense' AND l.currency=?`, p.CycleID, p.Currency)
		if err != nil {
			return err
		}
		var cycleTotal big.Int
		for rows.Next() {
			var id, date string
			var amount int64
			if err := rows.Scan(&id, &date, &amount); err != nil {
				rows.Close()
				return err
			}
			var v big.Int
			v.SetInt64(amount)
			cycleTotal.Sub(&cycleTotal, &v)
			if p.Kind != "cycle" && (date < p.StartDate || date > p.EndDate) {
				continue
			}
			i, ok := indices[id]
			if !ok {
				rows.Close()
				return problem(500, "invalid_category_history", "", "Categoría histórica incompatible.")
			}
			totals[i].Sub(&totals[i], &v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		out.CycleTotalMinor = cycleTotal.String()
		rows, err = tx.Query(`SELECT category_id,id,CAST(amount AS TEXT),created_at FROM period_budget_versions
			WHERE cycle_id=? AND currency=? AND kind=? AND start_date=? AND end_date=? ORDER BY revision`, p.CycleID, p.Currency, p.Kind, p.StartDate, p.EndDate)
		if err != nil {
			return err
		}
		for rows.Next() {
			var category string
			var v BudgetVersion
			if err := rows.Scan(&category, &v.ID, &v.AmountMinor, &v.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			i, ok := indices[category]
			if !ok {
				rows.Close()
				return problem(500, "invalid_category_history", "", "Categoría histórica incompatible.")
			}
			out.Rows[i].Versions = append(out.Rows[i].Versions, v)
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
				remaining, _ := new(big.Int).SetString(limit, 10)
				remaining.Sub(remaining, &totals[i])
				value := remaining.String()
				r.RemainingMinor = &value
			}
		}
		if p.Kind == "cycle" {
			// Storage identity has no end until a new cycle is opened; display its real closure.
			if err := tx.QueryRow(`SELECT COALESCE((SELECT start_date FROM budget_cycles WHERE previous_id=?),'')`, p.CycleID).Scan(&out.EndDate); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}
