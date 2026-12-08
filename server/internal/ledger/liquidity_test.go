package ledger_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
)

func liquiditySetup(t *testing.T, s *ledger.Service, liquid, reserved, funds string) string {
	t.Helper()
	if _, err := s.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 3, 1, 5, 0, 0, 0, time.UTC) }
	for i, amount := range []string{liquid, reserved} {
		in := request()
		in.Name = []string{"Líquida demo", "Reservada demo"}[i]
		in.Liquidity = []string{"liquid", "reserved"}[i]
		in.Opening.AmountMinor, in.Opening.EffectiveDate = amount, "2026-03-01"
		if _, err := s.CreateAccount(in, in.Liquidity); err != nil {
			t.Fatal(err)
		}
	}
	fund, err := s.CreateFund(ledger.FundInput{Name: "Fondo demo", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	if funds != "0" {
		if _, err := s.Allocate(ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: funds, Date: "2026-03-01"}, "allocation"); err != nil {
			t.Fatal(err)
		}
	}
	return fund
}

func addLiquidityPlan(t *testing.T, s *ledger.Service, key, kind, amount, date, fund string) string {
	t.Helper()
	in := planInput()
	in.Kind, in.Description, in.AmountMinor, in.Date, in.FundID = kind, key, amount, date, fund
	id, err := s.CreatePlan(in, key)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLiquiditySharedCoverageHorizonAndConservativeMixedAccounts(t *testing.T) {
	s := service(t, ":memory:")
	fund := liquiditySetup(t, s, "20000", "80000", "30000")
	// Creation order breaks due-date ties, not random IDs.
	a := addLiquidityPlan(t, s, "first", "commitment", "8000", "2026-02-28", fund)
	b := addLiquidityPlan(t, s, "second", "commitment", "27000", "2026-02-28", fund)
	addLiquidityPlan(t, s, "same-day", "commitment", "5000", "2026-03-02", "")
	addLiquidityPlan(t, s, "outside", "commitment", "1000", "2026-03-03", fund)
	addLiquidityPlan(t, s, "late-income", "expected_income", "900000", "2026-02-28", "")
	addLiquidityPlan(t, s, "next-income", "expected_income", "900000", "2026-03-02", "")
	if _, err := s.SetLiquidityBuffer(ledger.LiquidityBufferInput{Currency: "PEN", AmountMinor: "5000"}, "buffer"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Liquidity("PEN")
	if err != nil {
		t.Fatal(err)
	}
	if r.LiquidMinor != "20000" || r.ReservedPhysicalMinor != "80000" || r.ProtectedMinor != "30000" || r.CommitmentsMinor != "40000" || r.CoveredMinor != "30000" || r.UncoveredMinor != "10000" || r.AvailableMinor != "-25000" || r.Today != "2026-03-01" || r.Horizon == nil || *r.Horizon != "2026-03-02" {
		t.Fatalf("%+v", r)
	}
	if r.Commitments[0].ID != a || r.Commitments[0].CoveredMinor != "8000" || r.Commitments[1].ID != b || r.Commitments[1].CoveredMinor != "22000" || len(r.ExpectedIncomes) != 2 || !r.ExpectedIncomes[0].Overdue || r.Commitments[3].Included {
		t.Fatalf("%+v", r)
	}
	usd, err := s.Liquidity("USD")
	if err != nil || usd.AvailableMinor != "0" || usd.Horizon != nil || len(usd.Commitments) != 0 {
		t.Fatal(usd, err)
	}
}

func TestLiquidityExactTotalsAndNoHorizon(t *testing.T) {
	s := service(t, ":memory:")
	liquiditySetup(t, s, "9223372036854775807", "0", "0")
	in := request()
	in.Name = "Otra demo"
	in.Opening.AmountMinor = "9223372036854775807"
	in.Opening.EffectiveDate = "2026-03-01"
	if _, err := s.CreateAccount(in, "huge"); err != nil {
		t.Fatal(err)
	}
	addLiquidityPlan(t, s, "far", "commitment", "1", "2099-12-31", "")
	addLiquidityPlan(t, s, "overdue", "expected_income", "100", "2026-02-28", "")
	r, err := s.Liquidity("PEN")
	if err != nil || r.Horizon != nil || r.AvailableMinor != "18446744073709551613" || !r.Commitments[0].Included {
		t.Fatal(r, err)
	}
	addLiquidityPlan(t, s, "huge-a", "commitment", "9223372036854775807", "2026-03-01", "")
	addLiquidityPlan(t, s, "huge-b", "commitment", "9223372036854775807", "2026-03-01", "")
	r, err = s.Liquidity("PEN")
	if err != nil || r.CommitmentsMinor != "18446744073709551615" || r.AvailableMinor != "-1" {
		t.Fatal(r, err)
	}
	_, err = s.Liquidity("EUR")
	requireProblem(t, err, "unsupported_currency")
}

func TestLiquidityApprovedExamplesAndTimezoneBoundary(t *testing.T) {
	s := service(t, ":memory:")
	fund := liquiditySetup(t, s, "100000", "0", "30000")
	addLiquidityPlan(t, s, "covered", "commitment", "10000", "2026-03-01", fund)
	addLiquidityPlan(t, s, "uncovered", "commitment", "15000", "2026-03-01", "")
	if _, err := s.SetLiquidityBuffer(ledger.LiquidityBufferInput{Currency: "PEN", AmountMinor: "5000"}, "buffer"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Liquidity("PEN")
	if err != nil || r.AvailableMinor != "50000" {
		t.Fatal(r, err)
	}
	// UTC March 2 is still March 1 in the reporting zone. Expected today must
	// remain the horizon; do not use the UTC calendar day.
	addLiquidityPlan(t, s, "today", "expected_income", "1000", "2026-03-01", "")
	s.Now = func() time.Time { return time.Date(2026, 3, 2, 4, 59, 0, 0, time.UTC) }
	r, err = s.Liquidity("PEN")
	if err != nil || r.Today != "2026-03-01" || r.Horizon == nil || *r.Horizon != "2026-03-01" {
		t.Fatal(r, err)
	}
	s.Now = func() time.Time { return time.Date(2026, 3, 2, 5, 0, 0, 0, time.UTC) }
	r, err = s.Liquidity("PEN")
	if err != nil || r.Today != "2026-03-02" || r.Horizon != nil || !r.ExpectedIncomes[0].Overdue {
		t.Fatal(r, err)
	}
	other := service(t, ":memory:")
	fund = liquiditySetup(t, other, "100000", "0", "10000")
	addLiquidityPlan(t, other, "eighty", "commitment", "8000", "2026-03-01", fund)
	addLiquidityPlan(t, other, "seventy", "commitment", "7000", "2026-03-01", fund)
	r, err = other.Liquidity("PEN")
	if err != nil || r.CoveredMinor != "10000" || r.UncoveredMinor != "5000" || r.Commitments[1].CoveredMinor != "2000" {
		t.Fatal(r, err)
	}
}

func TestLiquidityBufferAtomicVersionedRetryAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "liquidity.db")
	s := service(t, path)
	liquiditySetup(t, s, "100000", "0", "30000")
	in := ledger.LiquidityBufferInput{Currency: "PEN", AmountMinor: "5000"}
	id, err := s.SetLiquidityBuffer(in, "buffer")
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{`UPDATE liquidity_buffer_versions SET amount=1`, `DELETE FROM liquidity_buffer_versions`} {
		if _, err := s.DB.Exec(query); err == nil {
			t.Fatal("buffer history mutated")
		}
	}
	for i, amount := range []string{"-1", "01", "1.2", "9223372036854775808", ""} {
		_, err := s.SetLiquidityBuffer(ledger.LiquidityBufferInput{Currency: "PEN", AmountMinor: amount, VersionID: id}, fmt.Sprintf("bad-%d", i))
		requireProblem(t, err, "invalid_amount")
	}
	_, err = s.SetLiquidityBuffer(in, "stale")
	requireProblem(t, err, "stale_buffer")
	in.VersionID = id
	in.AmountMinor = "0"
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_buffer BEFORE INSERT ON liquidity_buffer_versions BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetLiquidityBuffer(in, "rollback"); err == nil {
		t.Fatal("accepted failure")
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM idempotent_requests WHERE request_key='rollback'`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := s.DB.Exec(`DROP TRIGGER fail_buffer`); err != nil {
		t.Fatal(err)
	}
	other := service(t, path)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i, svc := range []*ledger.Service{s, other} {
		wg.Add(1)
		go func(i int, svc *ledger.Service) {
			defer wg.Done()
			_, err := svc.SetLiquidityBuffer(in, []string{"race-a", "race-b"}[i])
			results <- err
		}(i, svc)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else {
			requireProblem(t, err, "stale_buffer")
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := service(t, path)
	got, err := reopened.SetLiquidityBuffer(ledger.LiquidityBufferInput{Currency: "PEN", AmountMinor: "5000"}, "buffer")
	if err != nil || got != id {
		t.Fatal(got, err)
	}
	_, err = reopened.SetLiquidityBuffer(ledger.LiquidityBufferInput{Currency: "PEN", AmountMinor: "1"}, "buffer")
	requireProblem(t, err, "idempotency_conflict")
	r, err := reopened.Liquidity("PEN")
	if err != nil || r.BufferMinor != "0" || len(r.BufferVersions) != 2 || r.AvailableMinor != "70000" {
		t.Fatal(r, err)
	}
}

func TestLiquidityRemaindersCancelledPlansAndCycleSurplus(t *testing.T) {
	s := service(t, ":memory:")
	liquiditySetup(t, s, "100000", "0", "0")
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Inicio demo"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	fund, err := s.CreateFund(ledger.FundInput{Name: "Gasto demo", Currency: "PEN", Purpose: "monthly"}, "monthly")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: "30000", Date: "2026-03-01"}, "monthly-allocation"); err != nil {
		t.Fatal(err)
	}
	id := addLiquidityPlan(t, s, "partial", "commitment", "25000", "2026-03-01", fund)
	accounts, err := s.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	account := ""
	for _, a := range accounts {
		if a.Liquidity == "liquid" {
			account = a.ID
		}
	}
	m := movement("expense", "4000", "2026-03-01")
	m.FundID = fund
	if _, err := s.PayPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: account, Movement: &m}, "partial-pay"); err != nil {
		t.Fatal(err)
	}
	cancel := addLiquidityPlan(t, s, "cancel", "commitment", "1000", "2026-02-28", fund)
	if _, err := s.CancelPlan(cancel, ledger.PlanVersionInput{VersionID: cancel}, "cancel-it"); err != nil {
		t.Fatal(err)
	}
	income := addLiquidityPlan(t, s, "today-income", "expected_income", "900000", "2026-03-01", "")
	addLiquidityPlan(t, s, "later", "commitment", "10000", "2026-03-02", "")
	r, err := s.Liquidity("PEN")
	if err != nil || r.LiquidMinor != "96000" || r.ProtectedMinor != "26000" || r.CommitmentsMinor != "21000" || r.CoveredMinor != "21000" || r.AvailableMinor != "70000" || len(r.Commitments) != 2 || *r.Horizon != "2026-03-01" {
		t.Fatal(r, err)
	}
	if _, err := s.StartCycle(ledger.CycleInput{Name: "Otro demo", PreviousID: cycle}, "next"); err != nil {
		t.Fatal(err)
	}
	r, err = s.Liquidity("PEN")
	// Closing moves the reservation to Surplus, but does not silently retarget
	// the commitment's explicit fund. Its 210 is now uncovered.
	if err != nil || r.ProtectedMinor != "26000" || r.CoveredMinor != "0" || r.AvailableMinor != "49000" {
		t.Fatal(r, err)
	}
	if _, err := s.CancelPlan(income, ledger.PlanVersionInput{VersionID: income}, "cancel-income"); err != nil {
		t.Fatal(err)
	}
	r, err = s.Liquidity("PEN")
	if err != nil || r.Horizon != nil || r.CommitmentsMinor != "31000" || r.AvailableMinor != "39000" {
		t.Fatal(r, err)
	}
}
