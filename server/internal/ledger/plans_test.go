package ledger_test

import (
	"fmt"
	"path/filepath"
	"personal-wallet/server/internal/ledger"
	"sync"
	"testing"
	"time"
)

func planInput() ledger.PlanInput {
	return ledger.PlanInput{Kind: "commitment", Currency: "PEN", Description: "Servicio demo", AmountMinor: "10000", Date: "2026-03-01"}
}

func TestPlanPaymentPreservesFundAndCycleChecks(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "100000")
	s.Now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Primer ciclo demo"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	fund, err := s.CreateFund(ledger.FundInput{Name: "Servicio fondo demo", Currency: "PEN", Purpose: "monthly"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Allocate(ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: "4000", Date: "2026-03-01"}, "allocate")
	if err != nil {
		t.Fatal(err)
	}
	in := planInput()
	in.FundID = fund
	id, err := s.CreatePlan(in, "plan")
	if err != nil {
		t.Fatal(err)
	}
	m := movement("expense", "4000", "2026-03-01")
	pay := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: account, Movement: &m}
	_, err = s.PayPlan(id, pay, "no-fund")
	requireProblem(t, err, "incompatible_expense")
	history, _ := s.Events(account)
	if len(history) != 1 {
		t.Fatal(history)
	}
	m.FundID = fund
	m.AmountMinor = "4001"
	if _, err := s.PayPlan(id, pay, "insufficient-fund"); err == nil {
		t.Fatal("accepted insufficient fund")
	}
	m.AmountMinor = "4000"
	version, err := s.PayPlan(id, pay, "paid")
	if err != nil {
		t.Fatal(err)
	}
	history, _ = s.Events(account)
	if len(history) != 2 || history[1].CycleID != cycle {
		t.Fatal(history)
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Physical != "96000" || w.Available != "96000" {
		t.Fatal(w, err)
	}
	for _, f := range w.Funds {
		if f.ID == fund && f.Balance != "0" {
			t.Fatal(f)
		}
	}
	_, err = s.StartCycle(ledger.CycleInput{Name: "Segundo ciclo demo", PreviousID: cycle}, "next-cycle")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.PayPlan(id, pay, "paid")
	if err != nil || replay != version {
		t.Fatal(replay, err)
	}
	history, _ = s.Events(account)
	if history[1].CycleID != cycle {
		t.Fatal(history)
	}
	// Editing a total down to exactly what was paid closes the plan auditably.
	in.AmountMinor = "4000"
	closed, err := s.UpdatePlan(id, ledger.PlanUpdate{PlanInput: in, PlanVersionInput: ledger.PlanVersionInput{VersionID: version}}, "close-via-edit")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CancelPlan(id, ledger.PlanVersionInput{VersionID: closed}, "closed")
	requireProblem(t, err, "plan_closed")
}

func TestPlanConcurrentLinkCannotReuseEventAndWrongCurrencyDoesNotLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.db")
	s := service(t, path)
	account := movementAccount(t, s, "100000")
	other := service(t, path)
	in := planInput()
	first, err := s.CreatePlan(in, "one")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreatePlan(in, "two")
	if err != nil {
		t.Fatal(err)
	}
	in.Currency = "USD"
	usd, err := s.CreatePlan(in, "usd")
	if err != nil {
		t.Fatal(err)
	}
	ev, err := s.RecordMovement(account, movement("expense", "4000", "2026-01-02"), "expense")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPlan(usd, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: usd}, EventID: ev.EventID}, "wrong-currency")
	requireProblem(t, err, "incompatible_expense")
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i, id := range []string{first, second} {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			svc := s
			if i == 1 {
				svc = other
			}
			_, err := svc.PayPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, EventID: ev.EventID}, fmt.Sprintf("link-%d", i))
			results <- err
		}(i, id)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else {
			requireProblem(t, err, "event_already_linked")
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
	history, _ := s.Events(account)
	if len(history) != 2 {
		t.Fatal(history)
	}
}

func TestPlanPaymentAtomicChecksAndCompletion(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "10000")
	in := planInput()
	id, err := s.CreatePlan(in, "plan")
	if err != nil {
		t.Fatal(err)
	}
	payment := func(version, amount string) ledger.PlanPaymentInput {
		m := movement("expense", amount, "2026-01-02")
		return ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: version}, AccountID: account, Movement: &m}
	}
	_, err = s.PayPlan(id, payment(id, "10001"), "too-much")
	requireProblem(t, err, "negative_close")
	// Overpayment rejected even when the physical account can cover it.
	in.AmountMinor = "8000"
	v, err := s.UpdatePlan(id, ledger.PlanUpdate{PlanInput: in, PlanVersionInput: ledger.PlanVersionInput{VersionID: id}}, "reduce")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPlan(id, payment(v, "9000"), "overpay")
	requireProblem(t, err, "overpayment")
	history, _ := s.Events(account)
	if len(history) != 1 {
		t.Fatal(history)
	}
	// Inject failure after the financial event and plan revision have been written.
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_payment BEFORE INSERT ON plan_payments BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayPlan(id, payment(v, "3000"), "pay"); err == nil {
		t.Fatal("expected rollback")
	}
	history, _ = s.Events(account)
	plans, _ := s.Plans()
	if len(history) != 1 || len(plans[0].Versions) != 2 {
		t.Fatal(history, plans)
	}
	if _, err := s.DB.Exec(`DROP TRIGGER fail_payment`); err != nil {
		t.Fatal(err)
	}
	paid, err := s.PayPlan(id, payment(v, "3000"), "pay")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CancelPlan(id, ledger.PlanVersionInput{VersionID: v}, "stale")
	requireProblem(t, err, "stale_plan")
	in.AmountMinor = "2999"
	_, err = s.UpdatePlan(id, ledger.PlanUpdate{PlanInput: in, PlanVersionInput: ledger.PlanVersionInput{VersionID: paid}}, "below")
	requireProblem(t, err, "below_executed")
	_, err = s.PayPlan(id, payment(paid, "5000"), "finish")
	if err != nil {
		t.Fatal(err)
	}
	plans, err = s.Plans()
	if err != nil || plans[0].Status != "completed" || plans[0].RemainingMinor != "0" || plans[0].ExecutedMinor != "8000" {
		t.Fatal(plans, err)
	}
	a, _ := s.Account(account)
	if a.BalanceMinor != "2000" {
		t.Fatal(a)
	}
	for _, query := range []string{`UPDATE plans SET currency='USD'`, `DELETE FROM plans`, `UPDATE plan_versions SET amount=1`, `DELETE FROM plan_versions`, `UPDATE plan_payments SET created_at='other'`, `DELETE FROM plan_payments`} {
		if _, err := s.DB.Exec(query); err == nil {
			t.Fatal(query)
		}
	}
}

func TestPlanCompatibilityArchivesAndExpectedIncome(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "100000")
	category, err := s.CreateCategory(ledger.CategoryInput{Name: "Servicio demo", Kind: "expense"}, "cat")
	if err != nil {
		t.Fatal(err)
	}
	in := planInput()
	in.CategoryID = category
	id, err := s.CreatePlan(in, "plan")
	if err != nil {
		t.Fatal(err)
	}
	ev, err := s.RecordMovement(account, movement("expense", "4000", "2026-01-02"), "uncategorized")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, EventID: ev.EventID}, "mismatch")
	requireProblem(t, err, "incompatible_expense")
	m := movement("expense", "4000", "2026-01-02")
	m.CategoryID = category
	ev, err = s.RecordMovement(account, m, "categorized")
	if err != nil {
		t.Fatal(err)
	}
	pay := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, EventID: ev.EventID}
	version, err := s.PayPlan(id, pay, "link")
	if err != nil {
		t.Fatal(err)
	}
	other := planInput()
	otherID, err := s.CreatePlan(other, "other")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPlan(otherID, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: otherID}, EventID: ev.EventID}, "twice")
	requireProblem(t, err, "event_already_linked")
	if _, err := s.UpdateCategory(category, ledger.CategoryUpdate{Name: "Servicio demo", Archived: true}, "archive"); err != nil {
		t.Fatal(err)
	}
	if replay, err := s.PayPlan(id, pay, "link"); err != nil || replay != version {
		t.Fatal(replay, err)
	}
	m.AmountMinor = "1000"
	_, err = s.PayPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: version}, AccountID: account, Movement: &m}, "archived")
	requireProblem(t, err, "category_archived")
	if _, err := s.CancelPlan(id, ledger.PlanVersionInput{VersionID: version}, "cancel"); err != nil {
		t.Fatal(err)
	}
	other.Kind = "expected_income"
	other.AccountID = account
	other.Date = "2027-01-01"
	expected, err := s.CreatePlan(other, "expected")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayPlan(expected, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: expected}, EventID: ev.EventID}, "no-collection")
	requireProblem(t, err, "invalid_kind")
	if _, err := s.CancelPlan(expected, ledger.PlanVersionInput{VersionID: expected}, "cancel-expected"); err != nil {
		t.Fatal(err)
	}
	a, _ := s.Account(account)
	if a.BalanceMinor != "92000" {
		t.Fatal(a)
	}
	other.Currency = "USD"
	_, err = s.CreatePlan(other, "wrong-account")
	requireProblem(t, err, "invalid_account")
}

func TestPlanConcurrentPaymentAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.db")
	s := service(t, path)
	account := movementAccount(t, s, "100000")
	id, err := s.CreatePlan(planInput(), "plan")
	if err != nil {
		t.Fatal(err)
	}
	other := service(t, path)
	m := movement("expense", "6000", "2026-01-02")
	pay := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: account, Movement: &m}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i, svc := range []*ledger.Service{s, other} {
		wg.Add(1)
		go func(i int, svc *ledger.Service) {
			defer wg.Done()
			_, err := svc.PayPlan(id, pay, fmt.Sprintf("pay-%d", i))
			results <- err
		}(i, svc)
	}
	wg.Wait()
	close(results)
	ok, stale := 0, 0
	for err := range results {
		if err == nil {
			ok++
		} else {
			requireProblem(t, err, "stale_plan")
			stale++
		}
	}
	if ok != 1 || stale != 1 {
		t.Fatal(ok, stale)
	}
	plans, _ := s.Plans()
	if plans[0].ExecutedMinor != "6000" || len(plans[0].Payments) != 1 {
		t.Fatal(plans)
	}
	var successfulKey string
	if err := s.DB.QueryRow(`SELECT request_key FROM idempotent_requests WHERE request_key LIKE 'pay-%'`).Scan(&successfulKey); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := other.DB.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := service(t, path)
	if v, err := reopened.PayPlan(id, pay, successfulKey); err != nil || v != plans[0].VersionID {
		t.Fatal(v, err)
	}
	history, _ := reopened.Events(account)
	if len(history) != 2 {
		t.Fatal(history)
	}
	m.AmountMinor = "1"
	_, err = reopened.PayPlan(id, pay, successfulKey)
	requireProblem(t, err, "idempotency_conflict")
}

func TestPlanExactRangeAndValidation(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "9223372036854775807")
	in := planInput()
	in.AmountMinor = "9223372036854775807"
	id, err := s.CreatePlan(in, "max")
	if err != nil {
		t.Fatal(err)
	}
	m := movement("expense", "9223372036854775806", "2026-01-02")
	v, err := s.PayPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: account, Movement: &m}, "large")
	if err != nil {
		t.Fatal(err)
	}
	plans, _ := s.Plans()
	if plans[0].RemainingMinor != "1" {
		t.Fatal(plans)
	}
	m.AmountMinor = "1"
	if _, err := s.PayPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: v}, AccountID: account, Movement: &m}, "last"); err != nil {
		t.Fatal(err)
	}
	for i, amount := range []string{"0", "-1", "01", "1.0", "9223372036854775808"} {
		in.AmountMinor = amount
		_, err := s.CreatePlan(in, fmt.Sprintf("invalid-%d", i))
		requireProblem(t, err, "invalid_amount")
	}
	in = planInput()
	in.Date = "2026-02-30"
	_, err = s.CreatePlan(in, "bad-date")
	requireProblem(t, err, "invalid_date")
	in = planInput()
	in.Currency = "USD"
	usd, err := s.CreatePlan(in, "usd")
	if err != nil {
		t.Fatal(err)
	}
	history, _ := s.Events(account)
	_, err = s.PayPlan(usd, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: usd}, EventID: history[1].ID}, "currency")
	// Already used events are rejected regardless of their currency.
	requireProblem(t, err, "event_already_linked")
}

func TestPlanPartialLinkCancelAndReplay(t *testing.T) {
	s := service(t, ":memory:")
	account := movementAccount(t, s, "100000")
	in := planInput()
	id, err := s.CreatePlan(in, "plan")
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plans()
	if err != nil || len(plans) != 1 || plans[0].RemainingMinor != "10000" {
		t.Fatalf("%+v %v", plans, err)
	}
	ev, err := s.RecordMovement(account, movement("expense", "4000", "2026-01-02"), "existing")
	if err != nil {
		t.Fatal(err)
	}
	pay := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, EventID: ev.EventID}
	version, err := s.PayPlan(id, pay, "link")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.PayPlan(id, pay, "link"); err != nil || again != version {
		t.Fatal(again, err)
	}
	plans, err = s.Plans()
	if err != nil || plans[0].ExecutedMinor != "4000" || plans[0].RemainingMinor != "6000" || plans[0].Status != "partial" {
		t.Fatalf("%+v %v", plans, err)
	}
	a, _ := s.Account(account)
	if a.BalanceMinor != "96000" {
		t.Fatal(a)
	}
	if _, err := s.CancelPlan(id, ledger.PlanVersionInput{VersionID: version}, "cancel"); err != nil {
		t.Fatal(err)
	}
	plans, err = s.Plans()
	if err != nil || plans[0].RemainingMinor != "0" || plans[0].CancelledMinor != "6000" || plans[0].ExecutedMinor != "4000" {
		t.Fatalf("%+v %v", plans, err)
	}
	if _, err := s.PayPlan(id, pay, "link"); err != nil {
		t.Fatal(err)
	}
	history, _ := s.Events(account)
	if len(history) != 2 {
		t.Fatal(history)
	}
}
