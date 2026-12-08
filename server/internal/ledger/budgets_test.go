package ledger_test

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
)

func TestMonthlyBudgetAndCategoryLifecycle(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "100000")
	category, err := s.CreateCategory(ledger.CategoryInput{Name: "Comida demo", Kind: "expense"}, "category")
	if err != nil {
		t.Fatal(err)
	}
	in := ledger.BudgetInput{CategoryID: category, Currency: "PEN", Month: "2026-01", AmountMinor: "30000"}
	version, err := s.SetBudget(in, "limit")
	if err != nil {
		t.Fatal(err)
	}
	expense := movement("expense", "8000", "2026-01-02")
	expense.CategoryID = category
	event, err := s.RecordMovement(account, expense, "expense")
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.MonthlyBudgets("PEN", "2026-01")
	if err != nil || len(report.Rows) != 2 {
		t.Fatalf("%+v %v", report, err)
	}
	row := report.Rows[0]
	if row.ConsumedMinor != "8000" || row.RemainingMinor == nil || *row.RemainingMinor != "22000" {
		t.Fatalf("%+v", row)
	}
	expense.AmountMinor = "24000"
	if _, err := s.RecordMovement(account, expense, "excess"); err != nil {
		t.Fatal(err)
	}
	report, _ = s.MonthlyBudgets("PEN", "2026-01")
	if *report.Rows[0].RemainingMinor != "-2000" {
		t.Fatal(report)
	}
	for _, query := range []struct{ currency, month string }{{"USD", "2026-01"}, {"PEN", "2026-02"}} {
		r, err := s.MonthlyBudgets(money.Currency(query.currency), query.month)
		if err != nil || r.Rows[0].LimitMinor != nil || r.Rows[0].RemainingMinor != nil || r.Rows[0].ConsumedMinor != "0" {
			t.Fatalf("%+v %v", r, err)
		}
	}
	in.AmountMinor = "35000"
	if _, err := s.SetBudget(in, "new-limit"); err != nil {
		t.Fatal(err)
	}
	report, _ = s.MonthlyBudgets("PEN", "2026-01")
	if len(report.Rows[0].Versions) != 2 || *report.Rows[0].RemainingMinor != "3000" {
		t.Fatal(report)
	}
	if _, err := s.UpdateCategory(category, ledger.CategoryUpdate{Name: "Alimentos demo", Archived: true}, "archive"); err != nil {
		t.Fatal(err)
	}
	expense.AmountMinor = "8000"
	replay, err := s.RecordMovement(account, expense, "expense")
	if err != nil || replay.EventID != event.EventID {
		t.Fatalf("%+v %v", replay, err)
	}
	in.AmountMinor = "30000"
	v, err := s.SetBudget(in, "limit")
	if err != nil || v != version {
		t.Fatalf("%s %v", v, err)
	}
	_, err = s.RecordMovement(account, expense, "archived-expense")
	requireProblem(t, err, "category_archived")
	_, err = s.SetBudget(in, "archived-limit")
	requireProblem(t, err, "category_archived")
	history, err := s.Events(account)
	if err != nil || len(history) != 3 || history[1].CategoryName != "Alimentos demo" {
		t.Fatalf("%+v %v", history, err)
	}
	a, _ := s.Account(account)
	if a.BalanceMinor != "68000" {
		t.Fatal(a)
	}
}

func TestBudgetRejectionsAndAtomicRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	s, other := service(t, path), service(t, path)
	account := movementAccount(t, s, "100000")
	c, err := s.CreateCategory(ledger.CategoryInput{Name: "Demo", Kind: "expense"}, "cat")
	if err != nil {
		t.Fatal(err)
	}
	income, err := s.CreateCategory(ledger.CategoryInput{Name: "Ingreso demo", Kind: "income"}, "income-cat")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ id, code string }{{"missing", "invalid_category"}, {income, "category_kind_mismatch"}} {
		in := movement("expense", "1", "2026-01-01")
		in.CategoryID = tc.id
		_, err := s.RecordMovement(account, in, "invalid-expense")
		requireProblem(t, err, tc.code)
	}
	in := ledger.BudgetInput{CategoryID: c, Currency: "PEN", Month: "2026-01", AmountMinor: "300"}
	for _, tc := range []struct{ month, amount, code string }{
		{"2026-13", "300", "invalid_month"}, {"0000-01", "300", "invalid_month"}, {"2026-1", "300", "invalid_month"},
		{"2026-01", "0", "invalid_amount"}, {"2026-01", "01", "invalid_amount"}, {"2026-01", "9223372036854775808", "invalid_amount"},
	} {
		bad := in
		bad.Month, bad.AmountMinor = tc.month, tc.amount
		_, err := s.SetBudget(bad, "invalid")
		requireProblem(t, err, tc.code)
	}
	bad := in
	bad.Currency = "EUR"
	_, err = s.SetBudget(bad, "invalid")
	requireProblem(t, err, "unsupported_currency")
	_, err = s.CreateCategory(ledger.CategoryInput{Name: "Demo", Kind: "expense"}, "duplicate")
	requireProblem(t, err, "name_taken")
	_, err = s.CreateCategory(ledger.CategoryInput{Name: " ", Kind: "expense"}, "blank")
	requireProblem(t, err, "invalid_name")
	if _, err := s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON idempotent_requests BEGIN SELECT RAISE(ABORT,'synthetic'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetBudget(in, "same"); err == nil {
		t.Fatal("expected rollback")
	}
	var count int
	s.DB.QueryRow(`SELECT COUNT(*) FROM monthly_budget_versions`).Scan(&count)
	if count != 0 {
		t.Fatal("partial budget", count)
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
			ids[i], err = svc.SetBudget(in, "same")
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ids[0] == "" || ids[0] != ids[1] {
		t.Fatal(ids)
	}
	in.AmountMinor = "301"
	_, err = s.SetBudget(in, "same")
	requireProblem(t, err, "idempotency_conflict")
	in.AmountMinor = "300"
	s.DB.Close()
	other.DB.Close()
	s = service(t, path)
	id, err := s.SetBudget(in, "same")
	if err != nil || id != ids[0] {
		t.Fatalf("%s %v", id, err)
	}
	id, err = s.CreateCategory(ledger.CategoryInput{Name: "Demo", Kind: "expense"}, "cat")
	if err != nil || id != c {
		t.Fatalf("%s %v", id, err)
	}
	history, _ := s.Events(account)
	if len(history) != 1 {
		t.Fatal(history)
	}
	for _, sql := range []string{`UPDATE monthly_budget_versions SET amount=1`, `DELETE FROM monthly_budget_versions`, `DELETE FROM categories`} {
		if _, err := s.DB.Exec(sql); err == nil {
			t.Fatalf("allowed %s", sql)
		}
	}
}

func TestBudgetExactTotalsAndEffectiveMonth(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "9223372036854775807")
	c, err := s.CreateCategory(ledger.CategoryInput{Name: "Demo", Kind: "expense"}, "cat")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"first", "second"} {
		id := account
		if i > 0 {
			in := request()
			in.Name = "Other demo"
			in.Opening.AmountMinor = "9223372036854775807"
			in.Opening.EffectiveDate = "2026-01-01"
			a, err := s.CreateAccount(in, "other")
			if err != nil {
				t.Fatal(err)
			}
			id = a.AccountID
		}
		m := movement("expense", "9223372036854775807", "2026-01-31")
		m.CategoryID = c
		if _, err := s.RecordMovement(id, m, name); err != nil {
			t.Fatal(err)
		}
	}
	r, err := s.MonthlyBudgets("PEN", "2026-01")
	if err != nil || r.Rows[0].ConsumedMinor != "18446744073709551614" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := s.SetBudget(ledger.BudgetInput{CategoryID: c, Currency: "PEN", Month: "2026-01", AmountMinor: "1"}, "limit"); err != nil {
		t.Fatal(err)
	}
	r, err = s.MonthlyBudgets("PEN", "2026-01")
	if err != nil || *r.Rows[0].RemainingMinor != "-18446744073709551613" {
		t.Fatalf("%+v %v", r, err)
	}
	// Registration is February in UTC but still January in Lima.
	s2 := service(t, ":memory:")
	s2.Now = func() time.Time { return time.Date(2026, 2, 1, 1, 0, 0, 0, time.UTC) }
	if _, err := s2.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	open := request()
	open.Opening.AmountMinor = "10000"
	open.Opening.EffectiveDate = "2026-01-01"
	a, err := s2.CreateAccount(open, "open")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.RecordMovement(a.AccountID, movement("expense", "8000", "2026-01-31"), "january"); err != nil {
		t.Fatal(err)
	}
	r, err = s2.MonthlyBudgets("PEN", "2026-01")
	if err != nil || r.Rows[0].ConsumedMinor != "8000" {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = s2.MonthlyBudgets("PEN", "2026-02")
	if err != nil || r.Rows[0].ConsumedMinor != "0" {
		t.Fatalf("%+v %v", r, err)
	}
}
