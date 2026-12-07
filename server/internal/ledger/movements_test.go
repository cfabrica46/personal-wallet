package ledger_test

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"personal-wallet/server/internal/ledger"
)

func movementAccount(t *testing.T, s *ledger.Service, amount string) string {
	t.Helper()
	if _, err := s.ConfigureTimezone("UTC"); err != nil {
		t.Fatal(err)
	}
	in := request()
	in.Opening.AmountMinor, in.Opening.EffectiveDate = amount, "2026-01-01"
	a, err := s.CreateAccount(in, "opening")
	if err != nil {
		t.Fatal(err)
	}
	return a.AccountID
}

func movement(kind, units, date string) ledger.MovementInput {
	return ledger.MovementInput{Kind: kind, AmountMinor: units, Currency: "PEN", EffectiveDate: date}
}

func requireProblem(t *testing.T, err error, code string) *ledger.Problem {
	t.Helper()
	var p *ledger.Problem
	if !errors.As(err, &p) || p.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
	return p
}

func TestMovementDailyCloses(t *testing.T) {
	s := service(t, ":memory:")
	id := movementAccount(t, s, "10000")
	post := func(kind, units, day, key string) error {
		_, err := s.RecordMovement(id, movement(kind, units, day), key)
		return err
	}
	if err := post("income", "20000", "2026-01-03", "income"); err != nil {
		t.Fatal(err)
	}
	requireProblem(t, post("expense", "15000", "2026-01-02", "expense"), "negative_close")
	if err := post("expense", "15000", "2026-01-03", "expense"); err != nil {
		t.Fatal(err)
	}
	if err := post("expense", "15000", "2026-01-04", "later"); err != nil {
		t.Fatal(err)
	}
	p := requireProblem(t, post("expense", "1", "2026-01-02", "backdated"), "negative_close")
	if !strings.Contains(p.Message, "2026-01-04") {
		t.Fatal(p)
	}
	for _, tc := range []struct{ kind, units, date, code string }{
		{"opening", "1", "2026-01-01", "invalid_kind"},
		{"income", "0", "2026-01-01", "invalid_amount"},
		{"expense", "-1", "2026-01-01", "invalid_amount"},
		{"income", "1", "2025-12-31", "invalid_date"},
		{"income", "1", "2026-12-04", "invalid_date"},
		{"income", "9223372036854775808", "2026-01-01", "invalid_amount"},
	} {
		requireProblem(t, post(tc.kind, tc.units, tc.date, "invalid"), tc.code)
	}
	in := movement("income", "1", "2026-01-01")
	in.Currency = "USD"
	_, err := s.RecordMovement(id, in, "mismatch")
	requireProblem(t, err, "currency_mismatch")
	requireProblem(t, post("income", "1", "2026-01-01", "opening"), "idempotency_conflict")
	a, err := s.Account(id)
	if err != nil || a.BalanceMinor != "0" {
		t.Fatalf("%+v %v", a, err)
	}
	ev, err := s.Events(id)
	if err != nil || len(ev) != 4 {
		t.Fatalf("%+v %v", ev, err)
	}
}

func TestMovementOverflowAtLaterClose(t *testing.T) {
	s := service(t, ":memory:")
	id := movementAccount(t, s, "9223372036854775806")
	if _, err := s.RecordMovement(id, movement("income", "1", "2026-01-03"), "later"); err != nil {
		t.Fatal(err)
	}
	_, err := s.RecordMovement(id, movement("income", "1", "2026-01-02"), "earlier")
	p := requireProblem(t, err, "balance_overflow")
	if !strings.Contains(p.Message, "2026-01-03") {
		t.Fatal(p)
	}
}

func TestConcurrentDistinctExpenses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	a, b := service(t, path), service(t, path)
	id := movementAccount(t, a, "100")
	results := make(chan error, 2)
	for i, svc := range []*ledger.Service{a, b} {
		go func() {
			_, err := svc.RecordMovement(id, movement("expense", "80", "2026-01-01"), []string{"first", "second"}[i])
			results <- err
		}()
	}
	accepted := 0
	for range 2 {
		if err := <-results; err == nil {
			accepted++
		} else {
			requireProblem(t, err, "negative_close")
		}
	}
	if accepted != 1 {
		t.Fatalf("%d debits accepted", accepted)
	}
	balance, err := a.Account(id)
	if err != nil || balance.BalanceMinor != "20" {
		t.Fatalf("%+v %v", balance, err)
	}
}

func TestMovementRollbackConcurrentAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	s, second := service(t, path), service(t, path)
	id := movementAccount(t, s, "100")
	exp := movement("expense", "100", "2026-01-01")
	if _, err := s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON idempotent_requests BEGIN SELECT RAISE(ABORT,'synthetic'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordMovement(id, exp, "same"); err == nil {
		t.Fatal("expected rollback")
	}
	if _, err := s.DB.Exec(`DROP TRIGGER synthetic_failure`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var ids [2]string
	for i, svc := range []*ledger.Service{s, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := svc.RecordMovement(id, exp, "same")
			if err != nil {
				t.Error(err)
			}
			ids[i] = result.EventID
		}()
	}
	wg.Wait()
	if ids[0] == "" || ids[0] != ids[1] {
		t.Fatal(ids)
	}
	_, err := s.RecordMovement(id, exp, "another")
	requireProblem(t, err, "negative_close")
	s.DB.Close()
	second.DB.Close()
	s = service(t, path)
	replay, err := s.RecordMovement(id, exp, "same")
	if err != nil || replay.EventID != ids[0] {
		t.Fatalf("%+v %v", replay, err)
	}
	exp.AmountMinor = "1"
	_, err = s.RecordMovement(id, exp, "same")
	requireProblem(t, err, "idempotency_conflict")
	ev, err := s.Events(id)
	if err != nil || len(ev) != 2 {
		t.Fatalf("%+v %v", ev, err)
	}
}
