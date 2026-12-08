package ledger_test

import (
	"fmt"
	"path/filepath"
	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
	"sync"
	"testing"
	"time"
)

func TestCycleOpeningPreservesSameDaySpendingAndRollsFunds(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "100000")
	s.Now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	first, err := s.StartCycle(ledger.CycleInput{Name: "Marzo demo"}, "march")
	if err != nil {
		t.Fatal(err)
	}
	fund, err := s.CreateFund(ledger.FundInput{Name: "Comida demo", Currency: "PEN", Purpose: "monthly"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Allocate(ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: "30000", Date: "2026-03-01"}, "allocate")
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 4, 2, 12, 0, 0, 0, time.UTC) }
	expense := movement("expense", "8000", "2026-04-02")
	expense.FundID = fund
	ev, err := s.RecordMovement(account, expense, "expense")
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Wallet("PEN")
	if err != nil {
		t.Fatal(err)
	}
	if before.Funds[0].Balance != "22000" {
		t.Fatalf("%+v", before.Funds)
	}
	second, err := s.StartCycle(ledger.CycleInput{Name: "Abril demo", PreviousID: first}, "april")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.StartCycle(ledger.CycleInput{Name: "Abril demo", PreviousID: first}, "april")
	if err != nil || replay != second {
		t.Fatalf("%s %v", replay, err)
	}
	history, err := s.Events(account)
	if err != nil || history[1].ID != ev.EventID || history[1].CycleID != first {
		t.Fatalf("%+v %v", history, err)
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Physical != "92000" || w.Available != "70000" {
		t.Fatalf("%+v %v", w, err)
	}
	for _, f := range w.Funds {
		if f.ID == fund && f.Balance != "0" {
			t.Fatal(f)
		}
		if f.Purpose == "surplus" && f.Balance != "22000" {
			t.Fatal(f)
		}
	}
	expense.FundID = ""
	expense.AmountMinor = "1000"
	if _, err := s.RecordMovement(account, expense, "new-expense"); err != nil {
		t.Fatal(err)
	}
	history, _ = s.Events(account)
	found := false
	for _, e := range history {
		if e.CycleID == second {
			found = true
		}
	}
	if !found {
		t.Fatal(history)
	}
}

func day(v int) *int { return &v }
func TestPeriodControlsCountOnceAcrossCalendarAndCycle(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "100000")
	s.Now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Marzo demo"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	category, err := s.CreateCategory(ledger.CategoryInput{Name: "Comida demo", Kind: "expense"}, "category")
	if err != nil {
		t.Fatal(err)
	}
	calendar, err := s.SetCalendar(ledger.CalendarInput{WeekStart: day(1), WeekendStart: day(5), WeekendEnd: day(0)}, "calendar")
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 4, 3, 12, 0, 0, 0, time.UTC) }
	m := movement("expense", "2000", "2026-04-03")
	m.CategoryID = category
	if _, err := s.RecordMovement(account, m, "expense"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"cycle", "weekly", "weekend"} {
		q := ledger.PeriodQuery{CycleID: cycle, Currency: "PEN", Kind: kind, ReferenceDate: "2026-04-03", CalendarID: calendar}
		_, err := s.SetPeriodBudget(ledger.PeriodBudgetInput{PeriodQuery: q, CategoryID: category, AmountMinor: "3000"}, "limit-"+kind)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.PeriodBudgets(q)
		if err != nil || r.CycleTotalMinor != "2000" || r.Rows[0].ConsumedMinor != "2000" || *r.Rows[0].RemainingMinor != "1000" {
			t.Fatalf("%+v %v", r, err)
		}
		if kind == "weekly" && (r.StartDate != "2026-03-30" || r.EndDate != "2026-04-05") {
			t.Fatal(r)
		}
		if kind == "weekend" && (r.StartDate != "2026-04-03" || r.EndDate != "2026-04-05") {
			t.Fatal(r)
		}
		q.Currency = "USD"
		r, err = s.PeriodBudgets(q)
		if err != nil || r.CycleTotalMinor != "0" || r.Rows[0].LimitMinor != nil {
			t.Fatalf("%+v %v", r, err)
		}
	}
	march, _ := s.MonthlyBudgets("PEN", "2026-03")
	april, _ := s.MonthlyBudgets("PEN", "2026-04")
	if march.Rows[0].ConsumedMinor != "0" || april.Rows[0].ConsumedMinor != "2000" {
		t.Fatal(march, april)
	}
	state, err := s.Planning()
	if err != nil {
		t.Fatal(err)
	}
	var weekly string
	for _, p := range state.Periods {
		if p.Kind == "weekly" {
			weekly = p.ID
		}
	}
	if weekly == "" {
		t.Fatal(state)
	}
	otherCalendar, err := s.SetCalendar(ledger.CalendarInput{WeekStart: day(2), WeekendStart: day(6), WeekendEnd: day(0)}, "change-calendar")
	if err != nil {
		t.Fatal(err)
	}
	q := ledger.PeriodQuery{CycleID: cycle, Currency: "PEN", Kind: "weekly", ReferenceDate: "2026-04-03", CalendarID: otherCalendar}
	_, err = s.SetPeriodBudget(ledger.PeriodBudgetInput{PeriodQuery: q, CategoryID: category, AmountMinor: "4000"}, "overlap")
	requireProblem(t, err, "overlapping_period")
	q.PeriodID = weekly
	r, err := s.PeriodBudgets(q)
	if err != nil || r.StartDate != "2026-03-30" || r.CalendarID != calendar {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := s.SetPeriodBudget(ledger.PeriodBudgetInput{PeriodQuery: q, CategoryID: category, AmountMinor: "4000"}, "old-period-update"); err != nil {
		t.Fatal(err)
	}
	r, _ = s.PeriodBudgets(q)
	if len(r.Rows[0].Versions) != 2 || *r.Rows[0].RemainingMinor != "2000" {
		t.Fatal(r)
	}
	q.PeriodID = ""
	q.CalendarID = calendar
	_, err = s.SetPeriodBudget(ledger.PeriodBudgetInput{PeriodQuery: q, CategoryID: category, AmountMinor: "4000"}, "stale-calendar")
	requireProblem(t, err, "stale_calendar")
	q.CalendarID = otherCalendar
	q.ReferenceDate = "2026-02-30"
	_, err = s.PeriodBudgets(q)
	requireProblem(t, err, "invalid_date")
}

func TestCycleAtomicConcurrentRestartAndBackdatedRejection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	s, other := service(t, path), service(t, path)
	account := movementAccount(t, s, "100000")
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Primero demo"}, "first")
	if err != nil {
		t.Fatal(err)
	}
	fund, err := s.CreateFund(ledger.FundInput{Name: "Gasto demo", Currency: "PEN", Purpose: "monthly"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: "10000", Date: "2026-12-03"}, "allocate"); err != nil {
		t.Fatal(err)
	}
	in := ledger.CycleInput{Name: "Segundo demo", PreviousID: cycle}
	if _, err := s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON idempotent_requests BEGIN SELECT RAISE(ABORT,'synthetic'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCycle(in, "next"); err == nil {
		t.Fatal("expected failure")
	}
	cs, _ := s.Cycles()
	if len(cs) != 1 {
		t.Fatal(cs)
	}
	w, _ := s.Wallet("PEN")
	for _, f := range w.Funds {
		if f.ID == fund && f.Balance != "10000" {
			t.Fatal(f)
		}
	}
	if _, err := s.DB.Exec(`DROP TRIGGER synthetic_failure`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var ids [2]string
	for i, svc := range []*ledger.Service{s, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			ids[i], err = svc.StartCycle(in, "next")
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ids[0] == "" || ids[0] != ids[1] {
		t.Fatal(ids)
	}
	_, err = s.StartCycle(in, "stale")
	requireProblem(t, err, "stale_cycle")
	m := movement("expense", "1", "2026-12-03")
	m.CycleID = cycle
	m.FundID = fund
	_, err = s.RecordMovement(account, m, "old-fund-expense")
	requireProblem(t, err, "insufficient_fund")
	m.FundID = ""
	m.CycleID = "missing"
	_, err = s.RecordMovement(account, m, "bad-cycle")
	requireProblem(t, err, "invalid_cycle")
	m.CycleID = cycle
	if _, err := s.RecordMovement(account, m, "same-day-old-cycle"); err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	other.DB.Close()
	s = service(t, path)
	id, err := s.StartCycle(in, "next")
	if err != nil || id != ids[0] {
		t.Fatalf("%s %v", id, err)
	}
	cs, _ = s.Cycles()
	if len(cs) != 2 {
		t.Fatal(cs)
	}
	history, _ := s.Events(account)
	if len(history) != 2 || history[1].CycleID != cycle {
		t.Fatal(history)
	}
	for _, query := range []string{`UPDATE budget_cycles SET name='bad'`, `DELETE FROM cycle_events`, `UPDATE cycle_rollovers SET cycle_id=cycle_id`} {
		if _, err := s.DB.Exec(query); err == nil {
			t.Fatal(query)
		}
	}
}

func TestCycleConservesBothCurrenciesAndDoesNotFollowIncomeOrMonth(t *testing.T) {
	s := service(t, ":memory:")
	pen := movementAccount(t, s, "100000")
	open := request()
	open.Name = "USD demo"
	open.Currency = "USD"
	open.Opening.AmountMinor = "50000"
	open.Opening.EffectiveDate = "2026-01-01"
	usd, err := s.CreateAccount(open, "usd")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.StartCycle(ledger.CycleInput{Name: "Primero demo"}, "first")
	if err != nil {
		t.Fatal(err)
	}
	funds := map[string]string{}
	for _, currency := range []string{"PEN", "USD"} {
		f, err := s.CreateFund(ledger.FundInput{Name: "Gasto " + currency, Currency: money.Currency(currency), Purpose: "monthly"}, "fund-"+currency)
		if err != nil {
			t.Fatal(err)
		}
		funds[currency] = f
		if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: money.Currency(currency), Amount: "20000", Date: "2026-12-03"}, "allocate-"+currency); err != nil {
			t.Fatal(err)
		}
	}
	saving, err := s.CreateFund(ledger.FundInput{Name: "Ahorro demo", Currency: "USD", Purpose: "saving"}, "saving")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: saving, Currency: "USD", Amount: "10000", Date: "2026-12-03"}, "save"); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC) }
	if _, err := s.RecordMovement(pen, movement("income", "1000", "2026-12-28"), "income"); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.Cycles()
	if len(cs) != 1 {
		t.Fatal(cs)
	}
	for _, currency := range []string{"PEN", "USD"} {
		w, err := s.Wallet(money.Currency(currency))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range w.Funds {
			if f.ID == funds[currency] && f.Balance != "20000" {
				t.Fatal(f)
			}
		}
	}
	m := movement("expense", "5000", "2027-01-02")
	m.Currency = "USD"
	m.FundID = funds["USD"]
	if _, err := s.RecordMovement(usd.AccountID, m, "usd-expense"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCycle(ledger.CycleInput{Name: "Segundo demo", PreviousID: first}, "second"); err != nil {
		t.Fatal(err)
	}
	for _, currency := range []string{"PEN", "USD"} {
		w, err := s.Wallet(money.Currency(currency))
		if err != nil {
			t.Fatal(err)
		}
		if currency == "PEN" && (w.Physical != "101000" || w.Available != "81000") {
			t.Fatal(w)
		}
		if currency == "USD" && (w.Physical != "45000" || w.Available != "20000") {
			t.Fatal(w)
		}
		for _, f := range w.Funds {
			if f.ID == funds[currency] && f.Balance != "0" {
				t.Fatal(f)
			}
			if f.ID == saving && f.Balance != "10000" {
				t.Fatal(f)
			}
			if f.Purpose == "surplus" && currency == "PEN" && f.Balance != "20000" {
				t.Fatal(f)
			}
			if f.Purpose == "surplus" && currency == "USD" && f.Balance != "15000" {
				t.Fatal(f)
			}
		}
	}
}

func TestCycleRolloverAboveInt64AndImmutableHistory(t *testing.T) {
	s := service(t, ":memory:")
	movementAccount(t, s, "9223372036854775807")
	open := request()
	open.Name = "Other demo"
	open.Opening.AmountMinor = "9223372036854775807"
	open.Opening.EffectiveDate = "2026-01-01"
	if _, err := s.CreateAccount(open, "other"); err != nil {
		t.Fatal(err)
	}
	first, err := s.StartCycle(ledger.CycleInput{Name: "Primero demo"}, "first")
	if err != nil {
		t.Fatal(err)
	}
	fund, err := s.CreateFund(ledger.FundInput{Name: "Gasto demo", Currency: "PEN", Purpose: "monthly"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"one", "two"} {
		if _, err := s.Allocate(ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: "9223372036854775807", Date: "2026-12-03"}, key); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.StartCycle(ledger.CycleInput{Name: "Segundo demo", PreviousID: first}, "second"); err != nil {
		t.Fatal(err)
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Available != "0" || w.Physical != "18446744073709551614" {
		t.Fatalf("%+v %v", w, err)
	}
	for _, f := range w.Funds {
		if f.Purpose == "surplus" && f.Balance != "18446744073709551614" {
			t.Fatal(f)
		}
	}
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM cycle_rollovers`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("%d %v", count, err)
	}
}

func TestPeriodYearBoundaryAndCalendarValidation(t *testing.T) {
	s := service(t, ":memory:")
	if _, err := s.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC) }
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Año demo"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := s.Cycles()
	if cs[0].StartDate != "2026-12-31" {
		t.Fatal(cs)
	}
	q := ledger.PeriodQuery{CycleID: cycle, Currency: "PEN", Kind: "weekly", ReferenceDate: "2027-01-01"}
	r, err := s.PeriodBudgets(q)
	if err != nil || r.StartDate != "2026-12-28" || r.EndDate != "2027-01-03" {
		t.Fatalf("%+v %v", r, err)
	}
	q.Kind = "weekend"
	r, err = s.PeriodBudgets(q)
	if err != nil || r.StartDate != "2027-01-02" || r.EndDate != "2027-01-03" {
		t.Fatalf("%+v %v", r, err)
	}
	for _, in := range []ledger.CalendarInput{{}, {WeekStart: day(1), WeekendStart: day(7), WeekendEnd: day(0)}} {
		_, err := s.SetCalendar(in, "bad")
		requireProblem(t, err, "invalid_calendar")
	}
}

func TestPeriodBudgetAtomicReplayAndStableSavedIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	s, other := service(t, path), service(t, path)
	if _, err := s.ConfigureTimezone("UTC"); err != nil {
		t.Fatal(err)
	}
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Demo"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	category, err := s.CreateCategory(ledger.CategoryInput{Name: "Demo", Kind: "expense"}, "category")
	if err != nil {
		t.Fatal(err)
	}
	q := ledger.PeriodQuery{CycleID: cycle, Currency: "PEN", Kind: "weekly", ReferenceDate: "2026-12-03"}
	in := ledger.PeriodBudgetInput{PeriodQuery: q, CategoryID: category, AmountMinor: "3000"}
	if _, err := s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON idempotent_requests BEGIN SELECT RAISE(ABORT,'synthetic'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPeriodBudget(in, "limit"); err == nil {
		t.Fatal("expected rollback")
	}
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM period_budget_versions`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("%d %v", count, err)
	}
	if _, err := s.DB.Exec(`DROP TRIGGER synthetic_failure`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var ids [2]string
	for i, svc := range []*ledger.Service{s, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			ids[i], err = svc.SetPeriodBudget(in, "limit")
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ids[0] == "" || ids[0] != ids[1] {
		t.Fatal(ids)
	}
	for i := range 5 {
		changed := in
		changed.AmountMinor = "4000"
		if _, err := s.SetPeriodBudget(changed, fmt.Sprintf("version-%d", i)); err != nil {
			t.Fatal(err)
		}
		state, err := s.Planning()
		if err != nil || len(state.Periods) != 1 || state.Periods[0].ID != ids[0] {
			t.Fatalf("%+v %v", state, err)
		}
	}
	s.DB.Close()
	other.DB.Close()
	s = service(t, path)
	id, err := s.SetPeriodBudget(in, "limit")
	if err != nil || id != ids[0] {
		t.Fatalf("%s %v", id, err)
	}
	r, err := s.PeriodBudgets(q)
	if err != nil || len(r.Rows[0].Versions) != 6 || *r.Rows[0].LimitMinor != "4000" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := s.StartCycle(ledger.CycleInput{Name: "Next", PreviousID: cycle}, "next"); err != nil {
		t.Fatal(err)
	}
	q.Kind = "cycle"
	r, err = s.PeriodBudgets(q)
	if err != nil || r.EndDate != "2026-12-03" {
		t.Fatalf("%+v %v", r, err)
	}
}
