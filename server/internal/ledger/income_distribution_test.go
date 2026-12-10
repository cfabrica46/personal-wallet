package ledger_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
)

func TestIncomeCollectionAndCommonBaseDistribution(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "0")
	p := planInput()
	p.Kind, p.AmountMinor, p.AccountID = "expected_income", "10000", a
	id, err := s.CreatePlan(p, "expected")
	if err != nil {
		t.Fatal(err)
	}
	m := movement("income", "4000", "2026-03-01")
	col := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: a, Movement: &m}
	result, err := s.CollectPlan(id, col, "collect")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.CollectPlan(id, col, "collect")
	if err != nil || replay != result {
		t.Fatal(replay, result, err)
	}
	plans, err := s.Plans()
	if err != nil || plans[0].ExecutedMinor != "4000" || plans[0].RemainingMinor != "6000" || len(plans[0].Collections) != 1 || len(plans[0].Payments) != 0 {
		t.Fatal(plans, err)
	}
	f, err := s.CreateFund(ledger.FundInput{Name: "Ahorro demo", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	for i, rule := range []ledger.IncomeRuleInput{
		{Name: "Fijo", Currency: "PEN", FundID: f, Kind: "fixed", AmountMinor: "800", Priority: 1, EffectiveFrom: "2026-01-01", Enabled: true},
		{Name: "Porcentaje A", Currency: "PEN", FundID: f, Kind: "percent", PercentBP: 5000, Priority: 2, EffectiveFrom: "2026-01-01", Enabled: true},
		{Name: "Porcentaje B", Currency: "PEN", FundID: f, Kind: "percent", PercentBP: 5000, Priority: 3, EffectiveFrom: "2026-01-01", Enabled: true},
	} {
		if _, err := s.CreateIncomeRule(rule, []string{"r1", "r2", "r3"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	preview, err := s.PreviewDistribution(result.EventID)
	if err != nil || !preview.Executable || preview.Lines[0].AmountMinor != "800" || preview.Lines[1].AmountMinor != "1600" || preview.Lines[2].AmountMinor != "1600" || preview.UnassignedMinor != "0" {
		t.Fatal(preview, err)
	}
	countIs(t, s, `SELECT COUNT(*) FROM income_distributions`, 0)
	w, err := s.Wallet("PEN")
	if err != nil || w.Available != "4000" {
		t.Fatal(w, err)
	}
	dist, err := s.ConfirmDistribution(result.EventID, ledger.DistributionConfirmation{PreviewToken: preview.Token}, "confirm")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.ConfirmDistribution(result.EventID, ledger.DistributionConfirmation{PreviewToken: preview.Token}, "confirm")
	if err != nil || again != dist {
		t.Fatal(again, dist, err)
	}
	w, err = s.Wallet("PEN")
	if err != nil || w.Available != "0" || w.Physical != "4000" {
		t.Fatal(w, err)
	}
	_, err = s.Reverse(result.EventID, ledger.CorrectionInput{Reason: "Demo", EffectiveDate: "2026-03-01"}, "reverse")
	requireProblem(t, err, "distributed_income")
}

func incomeFixture(t *testing.T, path, amount string) (*ledger.Service, string, string, string) {
	t.Helper()
	s := service(t, path)
	a := movementAccount(t, s, "0")
	e, err := s.RecordMovement(a, movement("income", amount, "2026-03-01"), "income")
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.CreateFund(ledger.FundInput{Name: "Reserva demo", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	return s, a, e.EventID, f
}
func fixedRule(f, amount string) ledger.IncomeRuleInput {
	return ledger.IncomeRuleInput{Name: "Regla demo", Currency: "PEN", FundID: f, Kind: "fixed", AmountMinor: amount, Priority: 1, EffectiveFrom: "2026-01-01", Enabled: true}
}
func TestIncomeCollectionLinksCorrectionsAndClosedGuards(t *testing.T) {
	for _, closed := range []string{"open", "completed", "cancelled"} {
		t.Run(closed, func(t *testing.T) {
			s, a, e, _ := incomeFixture(t, ":memory:", "4000")
			in := planInput()
			in.Kind, in.AccountID = "expected_income", a
			if closed == "completed" {
				in.AmountMinor = "4000"
			}
			id, err := s.CreatePlan(in, "expected")
			if err != nil {
				t.Fatal(err)
			}
			req := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, EventID: e}
			r, err := s.CollectPlan(id, req, "link")
			if err != nil || r.EventID != e {
				t.Fatal(r, err)
			}
			countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='income'`, 1)
			if closed == "cancelled" {
				if _, err := s.CancelPlan(id, ledger.PlanVersionInput{VersionID: r.VersionID}, "cancel"); err != nil {
					t.Fatal(err)
				}
			}
			reversal, err := s.Reverse(e, ledger.CorrectionInput{Reason: "Demo", EffectiveDate: "2026-03-01"}, "reverse")
			if closed != "open" {
				requireProblem(t, err, "plan_closed")
			} else {
				if err != nil {
					t.Fatal(err)
				}
				plans, err := s.Plans()
				if err != nil || plans[0].ExecutedMinor != "0" || plans[0].RemainingMinor != "10000" || plans[0].Collections[0].ReversalEventID != reversal.EventID || plans[0].Versions[2].Action != "correction" {
					t.Fatal(plans, err)
				}
				_, err = s.CollectPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: plans[0].VersionID}, EventID: e}, "relink")
				requireProblem(t, err, "event_reversed")
			}
			replay, err := s.CollectPlan(id, req, "link")
			if err != nil || replay != r {
				t.Fatal(replay, err)
			}
		})
	}
}
func TestIncomeCollectionValidationAtomicityAndLiquidity(t *testing.T) {
	s, a, e, _ := incomeFixture(t, ":memory:", "4000")
	in := planInput()
	in.Kind, in.AccountID = "expected_income", a
	id, err := s.CreatePlan(in, "expected")
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Liquidity("PEN")
	if err != nil || len(before.ExpectedIncomes) != 1 {
		t.Fatal(before, err)
	}
	m := movement("income", "10001", "2026-03-01")
	req := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: a, Movement: &m}
	_, err = s.CollectPlan(id, req, "too-much")
	requireProblem(t, err, "overcollection")
	countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='income'`, 1)
	for i, mutate := range []func(*ledger.MovementInput){
		func(m *ledger.MovementInput) { m.Kind = "expense" },
		func(m *ledger.MovementInput) { m.Currency = "USD" },
		func(m *ledger.MovementInput) { m.AmountMinor = "01" },
		func(m *ledger.MovementInput) { m.EffectiveDate = "2027-01-01" },
		func(m *ledger.MovementInput) { m.EffectiveDate = "2025-01-01" },
	} {
		m = movement("income", "100", "2026-03-01")
		mutate(&m)
		if _, err := s.CollectPlan(id, req, fmt.Sprintf("invalid-%d", i)); err == nil {
			t.Fatal("accepted invalid", m)
		}
	}
	req = ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, EventID: e}
	r, err := s.CollectPlan(id, req, "link")
	if err != nil {
		t.Fatal(err)
	}
	in.AmountMinor = "1000"
	_, err = s.UpdatePlan(id, ledger.PlanUpdate{PlanInput: in, PlanVersionInput: ledger.PlanVersionInput{VersionID: r.VersionID}}, "lower")
	requireProblem(t, err, "below_executed")
	_, err = s.CollectPlan(id, req, "stale")
	requireProblem(t, err, "stale_plan")
	second, err := s.CreatePlan(in, "second")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CollectPlan(second, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: second}, EventID: e}, "duplicate")
	requireProblem(t, err, "event_already_linked")
	m = movement("income", "6000", "2026-03-01")
	_, err = s.CollectPlan(id, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: r.VersionID}, AccountID: a, Movement: &m}, "finish")
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.Liquidity("PEN")
	if err != nil || len(after.ExpectedIncomes) != 1 {
		t.Fatal(after, err)
	} // second remains open
	countIs(t, s, `SELECT COUNT(*) FROM plan_collections`, 2)
}
func TestIncomeRuleTimelineAndImmutableSnapshots(t *testing.T) {
	s, a, e, f := incomeFixture(t, ":memory:", "10000")
	rule := fixedRule(f, "2000")
	id, err := s.CreateIncomeRule(rule, "rule")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(e)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm")
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.Distribution(d)
	if err != nil {
		t.Fatal(err)
	}
	oldJSON, _ := json.Marshal(old)
	rule.AmountMinor, rule.EffectiveFrom = "3000", "2026-03-02"
	v, err := s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: rule, VersionID: id}, "rule-edit")
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.IncomeRules()
	if err != nil || len(all) != 2 || all[0].EffectiveTo != "2026-03-02" || all[1].ID != v {
		t.Fatal(all, err)
	}
	future, err := s.RecordMovement(a, movement("income", "10000", "2026-03-02"), "next-income")
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.PreviewDistribution(future.EventID)
	if err != nil || next.Lines[0].AmountMinor != "3000" || next.Lines[0].Rule.ID != v {
		t.Fatal(next, err)
	}
	history, err := s.Distribution(d)
	changedJSON, _ := json.Marshal(history)
	if err != nil || string(oldJSON) != string(changedJSON) {
		t.Fatal(history, err)
	}
	_, err = s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: rule, VersionID: id}, "stale")
	requireProblem(t, err, "stale_rule")
	_, err = s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: rule, VersionID: v}, "same-date")
	requireProblem(t, err, "invalid_rule")
	rule.Enabled, rule.EffectiveFrom = false, "2026-03-03"
	if _, err = s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: rule, VersionID: v}, "disable"); err != nil {
		t.Fatal(err)
	}
	third, err := s.RecordMovement(a, movement("income", "100", "2026-03-03"), "third")
	if err != nil {
		t.Fatal(err)
	}
	empty, err := s.PreviewDistribution(third.EventID)
	if err != nil || len(empty.Lines) != 0 || empty.UnassignedMinor != "100" {
		t.Fatal(empty, err)
	}
}
func TestIncomeRulesRejectConflictsAcrossFutureBoundaries(t *testing.T) {
	s, _, _, f := incomeFixture(t, ":memory:", "1")
	r := fixedRule(f, "1")
	r.Kind, r.AmountMinor, r.PercentBP = "percent", "", 6000
	id, err := s.CreateIncomeRule(r, "r")
	if err != nil {
		t.Fatal(err)
	}
	r.Priority = 2
	_, err = s.CreateIncomeRule(r, "excess")
	requireProblem(t, err, "rule_conflict")
	r.PercentBP, r.Priority = 4000, 1
	_, err = s.CreateIncomeRule(r, "tie")
	requireProblem(t, err, "rule_conflict")
	r.Priority = 2
	second, err := s.CreateIncomeRule(r, "second")
	if err != nil {
		t.Fatal(err)
	}
	r.EffectiveFrom, r.PercentBP = "2026-04-01", 3000
	_, err = s.UpdateIncomeRule(second, ledger.IncomeRuleUpdate{IncomeRuleInput: r, VersionID: second}, "future")
	if err != nil {
		t.Fatal(err)
	}
	// A retroactive new 20% rule conflicts before April even though April is valid.
	r.Priority, r.PercentBP, r.EffectiveFrom = 3, 2000, "2026-03-01"
	_, err = s.CreateIncomeRule(r, "boundary")
	requireProblem(t, err, "rule_conflict")
	countIs(t, s, `SELECT COUNT(*) FROM income_rules`, 2)
	r.Currency = "USD"
	_, err = s.CreateIncomeRule(r, "currency")
	if err == nil {
		t.Fatal("cross-currency rule")
	}
	_ = id
}
func TestIncomeDistributionStaleAndHistoricalCoverage(t *testing.T) {
	s, a, e, f := incomeFixture(t, ":memory:", "10000")
	r := fixedRule(f, "8000")
	id, err := s.CreateIncomeRule(r, "r")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordMovement(a, movement("expense", "3000", "2026-03-02"), "spent"); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "stale")
	requireProblem(t, err, "stale_preview")
	blocked, err := s.PreviewDistribution(e)
	if err != nil || blocked.Executable || blocked.BlockCode != "insufficient_unassigned" {
		t.Fatal(blocked, err)
	}
	_, err = s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: blocked.Token}, "blocked")
	requireProblem(t, err, "insufficient_unassigned")
	// Later income cannot repair the earlier uncovered close.
	if _, err = s.RecordMovement(a, movement("income", "9000", "2026-03-03"), "later"); err != nil {
		t.Fatal(err)
	}
	blocked, err = s.PreviewDistribution(e)
	if err != nil || blocked.Executable {
		t.Fatal(blocked, err)
	}
	r.AmountMinor, r.EffectiveFrom = "1", "2026-02-01" // retroactive relative to today, after prior start
	if _, err = s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: r, VersionID: id}, "edit"); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: blocked.Token}, "rule-stale")
	requireProblem(t, err, "stale_preview")
	fresh, err := s.PreviewDistribution(e)
	if err != nil || !fresh.Executable {
		t.Fatal(fresh, err)
	}
	if _, err = s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: fresh.Token}, "confirm"); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: fresh.Token}, "duplicate")
	requireProblem(t, err, "already_distributed")
}
func TestIncomeDistributionAtomicFailures(t *testing.T) {
	for _, target := range []string{"income_distributions", "income_distribution_lines", "virtual_operations", "idempotent_requests"} {
		t.Run(target, func(t *testing.T) {
			s, _, e, f := incomeFixture(t, ":memory:", "100")
			if _, err := s.CreateIncomeRule(fixedRule(f, "100"), "r"); err != nil {
				t.Fatal(err)
			}
			p, err := s.PreviewDistribution(e)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON ` + target + ` BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm"); err == nil {
				t.Fatal("missing failure")
			}
			countIs(t, s, `SELECT COUNT(*) FROM income_distributions`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM income_distribution_lines`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM virtual_operations`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM idempotent_requests WHERE request_key='confirm'`, 0)
			if _, err := s.DB.Exec(`DROP TRIGGER synthetic_failure`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestIncomeCollectionAtomicFailures(t *testing.T) {
	for _, target := range []string{"plan_collections", "plan_versions", "idempotent_requests"} {
		t.Run(target, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "0")
			p := planInput()
			p.Kind = "expected_income"
			id, err := s.CreatePlan(p, "p")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON ` + target + ` BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); err != nil {
				t.Fatal(err)
			}
			m := movement("income", "40", "2026-03-01")
			req := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: a, Movement: &m}
			if _, err := s.CollectPlan(id, req, "collect"); err == nil {
				t.Fatal("missing failure")
			}
			countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='income'`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM plan_collections`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM plan_versions`, 1)
			if _, err = s.DB.Exec(`DROP TRIGGER synthetic_failure`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.CollectPlan(id, req, "collect"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestIncomeDistributionConcurrentAndRestartReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "income.db")
	s, _, e, f := incomeFixture(t, path, "9223372036854775807")
	r := fixedRule(f, "1")
	r.Kind, r.AmountMinor, r.PercentBP = "percent", "", 10000
	if _, err := s.CreateIncomeRule(r, "r"); err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(e)
	if err != nil || p.Lines[0].AmountMinor != "9223372036854775807" {
		t.Fatal(p, err)
	}
	other := service(t, path)
	var wg sync.WaitGroup
	ids := make(chan string, 2)
	errs := make(chan error, 2)
	for _, svc := range []*ledger.Service{s, other} {
		wg.Add(1)
		go func(svc *ledger.Service) {
			defer wg.Done()
			id, err := svc.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm")
			ids <- id
			errs <- err
		}(svc)
	}
	wg.Wait()
	close(ids)
	close(errs)
	var expected string
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for id := range ids {
		if expected != "" && id != expected {
			t.Fatal("different IDs")
		}
		expected = id
	}
	countIs(t, s, `SELECT COUNT(*) FROM income_distributions`, 1)
	if err := s.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := other.DB.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := service(t, path)
	id, err := reopened.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm")
	if err != nil || id != expected {
		t.Fatal(id, err)
	}
	_, err = reopened.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: "changed"}, "confirm")
	requireProblem(t, err, "idempotency_conflict")
}
func TestIncomeDistributionRoundingFixedInsufficiencyAndUSD(t *testing.T) {
	for _, amount := range []string{"1", "101"} {
		t.Run(amount, func(t *testing.T) {
			s, _, e, f := incomeFixture(t, ":memory:", amount)
			r := fixedRule(f, "1")
			r.Kind, r.AmountMinor, r.PercentBP = "percent", "", 3333
			if _, err := s.CreateIncomeRule(r, "r"); err != nil {
				t.Fatal(err)
			}
			p, err := s.PreviewDistribution(e)
			want, rest := "0", "1"
			if amount == "101" {
				want, rest = "33", "68"
			}
			if err != nil || p.Lines[0].AmountMinor != want || p.UnassignedMinor != rest {
				t.Fatal(p, err)
			}
			if _, err := s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm"); err != nil {
				t.Fatal(err)
			}
		})
	}
	s, _, e, f := incomeFixture(t, ":memory:", "100")
	for i := int64(1); i <= 2; i++ {
		r := fixedRule(f, "150")
		r.Priority = i
		if _, err := s.CreateIncomeRule(r, fmt.Sprintf("r%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.PreviewDistribution(e)
	if err != nil || p.Lines[0].AmountMinor != "100" || p.Lines[1].AmountMinor != "0" {
		t.Fatal(p, err)
	}
	accountInput := ledger.CreateAccountInput{Name: "USD demo", Currency: "USD", Kind: "cash", Liquidity: "liquid"}
	accountInput.Opening.AmountMinor, accountInput.Opening.EffectiveDate = "0", "2026-01-01"
	usd, err := s.CreateAccount(accountInput, "usd")
	if err != nil {
		t.Fatal(err)
	}
	in := movement("income", "100", "2026-03-01")
	in.Currency = "USD"
	dollar, err := s.RecordMovement(usd.AccountID, in, "dollars")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.PreviewDistribution(dollar.EventID)
	if err != nil || len(u.Lines) != 0 || u.UnassignedMinor != "100" {
		t.Fatal(u, err)
	}
}
func TestIncomeCollectionFinancialTimezone(t *testing.T) {
	s := service(t, ":memory:")
	if _, err := s.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	accountInput := request()
	accountInput.Opening.AmountMinor, accountInput.Opening.EffectiveDate = "0", "2026-01-01"
	a, err := s.CreateAccount(accountInput, "opening")
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 3, 2, 1, 0, 0, 0, time.UTC) }
	in := planInput()
	in.Kind = "expected_income"
	id, err := s.CreatePlan(in, "p")
	if err != nil {
		t.Fatal(err)
	}
	m := movement("income", "1", "2026-03-02")
	req := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: a.AccountID, Movement: &m}
	_, err = s.CollectPlan(id, req, "future")
	requireProblem(t, err, "invalid_date")
	m.EffectiveDate = "2026-03-01"
	if _, err = s.CollectPlan(id, req, "today"); err != nil {
		t.Fatal(err)
	}
}

func TestIncomeConcurrentCollectionAndDistinctDistributionKeys(t *testing.T) {
	for _, sameKey := range []bool{false, true} {
		t.Run(fmt.Sprint(sameKey), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "concurrent.db")
			s, a, e, f := incomeFixture(t, path, "10000")
			other := service(t, path)
			in := planInput()
			in.Kind = "expected_income"
			id, err := s.CreatePlan(in, "expected")
			if err != nil {
				t.Fatal(err)
			}
			m := movement("income", "4000", "2026-03-01")
			req := ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: id}, AccountID: a, Movement: &m}
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			for i, svc := range []*ledger.Service{s, other} {
				wg.Add(1)
				go func(i int, svc *ledger.Service) {
					defer wg.Done()
					key := "collection"
					if !sameKey {
						key = fmt.Sprintf("collection-%d", i)
					}
					_, err := svc.CollectPlan(id, req, key)
					errs <- err
				}(i, svc)
			}
			wg.Wait()
			close(errs)
			success := 0
			for err := range errs {
				if err == nil {
					success++
				} else {
					requireProblem(t, err, "stale_plan")
				}
			}
			want := 1
			if sameKey {
				want = 2
			}
			if success != want {
				t.Fatal(success)
			}
			countIs(t, s, `SELECT COUNT(*) FROM plan_collections`, 1)
			countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='income'`, 2)
			if _, err := s.CreateIncomeRule(fixedRule(f, "100"), "r"); err != nil {
				t.Fatal(err)
			}
			p, err := s.PreviewDistribution(e)
			if err != nil {
				t.Fatal(err)
			}
			errs = make(chan error, 2)
			for i, svc := range []*ledger.Service{s, other} {
				wg.Add(1)
				go func(i int, svc *ledger.Service) {
					defer wg.Done()
					_, err := svc.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, fmt.Sprintf("dist-%d", i))
					errs <- err
				}(i, svc)
			}
			wg.Wait()
			close(errs)
			success = 0
			for err := range errs {
				if err == nil {
					success++
				} else {
					requireProblem(t, err, "already_distributed")
				}
			}
			if success != 1 {
				t.Fatal(success)
			}
		})
	}
}
func TestIncomeHistoryAppendOnlyAndCorrectionRollback(t *testing.T) {
	s, _, e, f := incomeFixture(t, ":memory:", "100")
	in := planInput()
	in.Kind = "expected_income"
	plan, err := s.CreatePlan(in, "plan")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CollectPlan(plan, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: plan}, EventID: e}, "link")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_collection_correction BEFORE INSERT ON plan_collection_reversals BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); err != nil {
		t.Fatal(err)
	}
	correction := ledger.CorrectionInput{Reason: "Demo", EffectiveDate: "2026-03-01"}
	if _, err := s.Reverse(e, correction, "reverse"); err == nil {
		t.Fatal("missing failure")
	}
	countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='reversal'`, 0)
	countIs(t, s, `SELECT COUNT(*) FROM plan_versions`, 2)
	if _, err := s.DB.Exec(`DROP TRIGGER fail_collection_correction`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reverse(e, correction, "reverse"); err != nil {
		t.Fatal(err)
	}
	// Use another income to populate the independent distribution history.
	accounts, err := s.Plans()
	if err != nil {
		t.Fatal(err)
	}
	if accounts[0].RemainingMinor != "10000" {
		t.Fatal(accounts)
	}
	var accountID string
	if err := s.DB.QueryRow(`SELECT account_id FROM legs WHERE event_id=?`, e).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	evt, err := s.RecordMovement(accountID, movement("income", "100", "2026-03-01"), "second")
	if err != nil {
		t.Fatal(err)
	}
	rule, err := s.CreateIncomeRule(fixedRule(f, "100"), "r")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(evt.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDistribution(evt.EventID, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm"); err != nil {
		t.Fatal(err)
	}
	_ = rule
	for _, table := range []string{"plan_collections", "plan_collection_reversals", "income_rules", "income_rule_versions", "income_distributions", "income_distribution_lines"} {
		for _, sql := range []string{`UPDATE ` + table + ` SET id=id`, `DELETE FROM ` + table} {
			if table == "plan_collections" || table == "plan_collection_reversals" {
				if strings.HasPrefix(sql, "UPDATE") {
					sql = `UPDATE ` + table + ` SET event_id=event_id`
				}
			}
			if _, err := s.DB.Exec(sql); err == nil {
				t.Fatal("mutable history", sql)
			}
		}
	}
}
func TestIncomeMonthlyCycleClosuresAreNotRewritten(t *testing.T) {
	s, a, e, _ := incomeFixture(t, ":memory:", "10000")
	s.Now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Primero"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.CreateFund(ledger.FundInput{Name: "Gasto demo", Currency: "PEN", Purpose: "monthly"}, "monthly")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateIncomeRule(fixedRule(f, "6000"), "r"); err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(e)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm")
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC) }
	if _, err := s.StartCycle(ledger.CycleInput{Name: "Segundo", PreviousID: cycle}, "next"); err != nil {
		t.Fatal(err)
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Available != "4000" {
		t.Fatal(w, err)
	}
	for _, fund := range w.Funds {
		if fund.ID == f && fund.Balance != "0" {
			t.Fatal(fund)
		}
		if fund.Purpose == "surplus" && fund.Balance != "6000" {
			t.Fatal(fund)
		}
	}
	h, err := s.Distribution(d)
	if err != nil || h.Preview.Lines[0].AmountMinor != "6000" {
		t.Fatal(h, err)
	}
	// Distribution and rollover add no physical events.
	events, err := s.Events(a)
	if err != nil || len(events) != 2 {
		t.Fatal(events, err)
	}
	countIs(t, s, `SELECT COUNT(*) FROM cycle_rollovers`, 1)
}

func TestIncomeRuleValidationAndAtomicVersionFailures(t *testing.T) {
	s, _, _, f := incomeFixture(t, ":memory:", "100")
	for i, mutate := range []func(*ledger.IncomeRuleInput){
		func(r *ledger.IncomeRuleInput) { r.Name = " " },
		func(r *ledger.IncomeRuleInput) { r.Currency = "EUR" },
		func(r *ledger.IncomeRuleInput) { r.FundID = "" },
		func(r *ledger.IncomeRuleInput) { r.Kind = "unknown" },
		func(r *ledger.IncomeRuleInput) { r.AmountMinor = "0" },
		func(r *ledger.IncomeRuleInput) { r.AmountMinor = "9223372036854775808" },
		func(r *ledger.IncomeRuleInput) { r.PercentBP = 1 },
		func(r *ledger.IncomeRuleInput) { r.Priority = -1 },
		func(r *ledger.IncomeRuleInput) { r.EffectiveFrom = "2026-02-30" },
		func(r *ledger.IncomeRuleInput) { r.Kind, r.AmountMinor, r.PercentBP = "percent", "", 10001 },
		func(r *ledger.IncomeRuleInput) { r.Kind, r.AmountMinor, r.PercentBP = "percent", "", -1 },
		func(r *ledger.IncomeRuleInput) { r.Kind, r.PercentBP = "percent", 100 },
	} {
		r := fixedRule(f, "100")
		mutate(&r)
		if _, err := s.CreateIncomeRule(r, fmt.Sprintf("invalid-rule-%d", i)); err == nil {
			t.Fatal("accepted invalid rule", r)
		}
	}
	countIs(t, s, `SELECT COUNT(*) FROM income_rules`, 0)
	r := fixedRule(f, "100")
	id, err := s.CreateIncomeRule(r, "rule")
	if err != nil {
		t.Fatal(err)
	}
	r.EffectiveFrom = "2026-02-01"
	for _, table := range []string{"income_rule_versions", "idempotent_requests"} {
		if _, err := s.DB.Exec(`CREATE TRIGGER fail_rule BEFORE INSERT ON ` + table + ` BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: r, VersionID: id}, "edit"); err == nil {
			t.Fatal("missing failure")
		}
		countIs(t, s, `SELECT COUNT(*) FROM income_rule_versions`, 1)
		if _, err := s.DB.Exec(`DROP TRIGGER fail_rule`); err != nil {
			t.Fatal(err)
		}
	}
	v, err := s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: r, VersionID: id}, "edit")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: r, VersionID: id}, "edit")
	if err != nil || replay != v {
		t.Fatal(replay, err)
	}
}

func TestIncomePreviewIsSelectOnlyAndRevalidatesIncome(t *testing.T) {
	s, a, e, f := incomeFixture(t, ":memory:", "100")
	cat, err := s.CreateCategory(ledger.CategoryInput{Name: "Ingreso demo", Kind: "income"}, "category")
	if err != nil {
		t.Fatal(err)
	}
	m := movement("income", "100", "2026-03-01")
	m.CategoryID = cat
	categorized, err := s.RecordMovement(a, m, "categorized")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateIncomeRule(fixedRule(f, "50"), "r"); err != nil {
		t.Fatal(err)
	}
	var before, after int64
	if err := s.DB.QueryRow(`SELECT total_changes()`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(categorized.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`SELECT total_changes()`).Scan(&after); err != nil || after != before {
		t.Fatal("preview wrote data", before, after, err)
	}
	// Archiving an income category preserves history but blocks its new use.
	if _, err := s.UpdateCategory(cat, ledger.CategoryUpdate{Name: "Ingreso demo", Archived: true}, "archive-category"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDistribution(categorized.EventID, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm"); err == nil {
		t.Fatal("archived category accepted")
	}
	ordinary, err := s.PreviewDistribution(e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reverse(e, ledger.CorrectionInput{Reason: "Demo", EffectiveDate: "2026-03-01"}, "reverse"); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: ordinary.Token}, "reversed")
	requireProblem(t, err, "event_reversed")
	// A separate empty account can be archived after its income has been spent.
	n := ledger.CreateAccountInput{Name: "Archivo demo", Currency: "PEN", Kind: "cash", Liquidity: "liquid"}
	n.Opening.AmountMinor, n.Opening.EffectiveDate = "0", "2026-01-01"
	account, err := s.CreateAccount(n, "archivable")
	if err != nil {
		t.Fatal(err)
	}
	event, err := s.RecordMovement(account.AccountID, movement("income", "100", "2026-03-01"), "archivable-income")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordMovement(account.AccountID, movement("expense", "100", "2026-03-01"), "archivable-expense"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArchiveAccount(account.AccountID, "archive-account"); err != nil {
		t.Fatal(err)
	}
	_, err = s.PreviewDistribution(event.EventID)
	requireProblem(t, err, "account_archived")
}

func TestIncomePercentageVersionAC10(t *testing.T) {
	s, a, e, f := incomeFixture(t, ":memory:", "10000")
	r := fixedRule(f, "1")
	r.Kind, r.AmountMinor, r.PercentBP = "percent", "", 3000
	id, err := s.CreateIncomeRule(r, "rule")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.PreviewDistribution(e)
	if err != nil || p.Lines[0].AmountMinor != "3000" {
		t.Fatal(p, err)
	}
	d, err := s.ConfirmDistribution(e, ledger.DistributionConfirmation{PreviewToken: p.Token}, "confirm")
	if err != nil {
		t.Fatal(err)
	}
	r.PercentBP, r.EffectiveFrom = 4000, "2026-04-01"
	v, err := s.UpdateIncomeRule(id, ledger.IncomeRuleUpdate{IncomeRuleInput: r, VersionID: id}, "edit")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.RecordMovement(a, movement("income", "10000", "2026-04-01"), "second")
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.PreviewDistribution(second.EventID)
	if err != nil || next.Lines[0].AmountMinor != "4000" || next.Lines[0].Rule.ID != v {
		t.Fatal(next, err)
	}
	old, err := s.Distribution(d)
	if err != nil || old.Preview.Lines[0].AmountMinor != "3000" || old.Preview.Lines[0].Rule.ID != id {
		t.Fatal(old, err)
	}
}
