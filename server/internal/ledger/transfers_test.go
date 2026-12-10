package ledger_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
)

func transferAccount(t *testing.T, s *ledger.Service, name, amount string, currency money.Currency) string {
	t.Helper()
	in := request()
	in.Name, in.Currency = name, currency
	in.Opening.AmountMinor, in.Opening.EffectiveDate = amount, "2026-01-01"
	result, err := s.CreateAccount(in, name)
	if err != nil {
		t.Fatal(err)
	}
	return result.AccountID
}

func transfer(from, to, amount string) ledger.TransferInput {
	return ledger.TransferInput{SourceAccountID: from, DestinationAccountID: to, Currency: "PEN", AmountMinor: amount, EffectiveDate: "2026-01-02"}
}

func TestTransferConservesPurposesAndShowsCounterpart(t *testing.T) {
	for _, currency := range []money.Currency{"PEN", "USD"} {
		t.Run(string(currency), func(t *testing.T) {
			s := service(t, ":memory:")
			if _, err := s.ConfigureTimezone("UTC"); err != nil {
				t.Fatal(err)
			}
			a := transferAccount(t, s, "A", "100000", currency)
			b := transferAccount(t, s, "B", "50000", currency)
			f, err := s.CreateFund(ledger.FundInput{Name: "Ahorro", Currency: currency, Purpose: "saving"}, "fund")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: currency, Amount: "150000", Date: "2026-01-01"}, "allocate"); err != nil {
				t.Fatal(err)
			}
			before, err := s.Wallet(currency)
			if err != nil {
				t.Fatal(err)
			}
			in := transfer(a, b, "30000")
			in.Currency = currency
			result, err := s.Transfer(in, "transfer")
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct{ id, balance, amount, other, name string }{
				{a, "70000", "-30000", b, "B"}, {b, "80000", "30000", a, "A"},
			} {
				account, err := s.Account(tc.id)
				if err != nil || account.BalanceMinor != tc.balance {
					t.Fatalf("%+v %v", account, err)
				}
				events, err := s.Events(tc.id)
				if err != nil || len(events) != 2 {
					t.Fatalf("%+v %v", events, err)
				}
				e := events[1]
				if e.ID != result.EventID || e.Kind != "transfer" || e.AmountMinor != tc.amount || e.CounterpartyAccountID != tc.other || e.CounterpartyName != tc.name || e.CategoryID != "" {
					t.Fatalf("%+v", e)
				}
			}
			after, err := s.Wallet(currency)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("before %+v after %+v: %v", before, after, err)
			}
		})
	}
}

func TestTransferValidationAndLaterCloses(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "10000")
	b := transferAccount(t, s, "B", "0", "PEN")
	usd := transferAccount(t, s, "USD", "0", "USD")
	base := transfer(a, b, "100")
	for _, tc := range []struct {
		name, code string
		change     func(*ledger.TransferInput)
	}{
		{"same", "same_account", func(in *ledger.TransferInput) { in.DestinationAccountID = a }},
		{"missing", "account_not_found", func(in *ledger.TransferInput) { in.SourceAccountID = "absent" }},
		{"currency", "currency_mismatch", func(in *ledger.TransferInput) { in.DestinationAccountID = usd }},
		{"unsupported", "currency_mismatch", func(in *ledger.TransferInput) { in.Currency = "EUR" }},
		{"zero", "invalid_amount", func(in *ledger.TransferInput) { in.AmountMinor = "0" }},
		{"negative", "invalid_amount", func(in *ledger.TransferInput) { in.AmountMinor = "-1" }},
		{"canonical", "invalid_amount", func(in *ledger.TransferInput) { in.AmountMinor = "01" }},
		{"overflow", "invalid_amount", func(in *ledger.TransferInput) { in.AmountMinor = "9223372036854775808" }},
		{"before", "invalid_date", func(in *ledger.TransferInput) { in.EffectiveDate = "2025-12-31" }},
		{"future", "invalid_date", func(in *ledger.TransferInput) { in.EffectiveDate = "2026-12-04" }},
		{"invalid", "invalid_date", func(in *ledger.TransferInput) { in.EffectiveDate = "2026-02-30" }},
		{"insufficient", "negative_close", func(in *ledger.TransferInput) { in.AmountMinor = "10001" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.change(&in)
			_, err := s.Transfer(in, tc.name)
			requireProblem(t, err, tc.code)
		})
	}
	if _, err := s.DB.Exec(`UPDATE accounts SET archived=1 WHERE id=?`, b); err != nil {
		t.Fatal(err)
	}
	_, err := s.Transfer(base, "archived")
	requireProblem(t, err, "account_archived")
	if _, err := s.DB.Exec(`UPDATE accounts SET archived=0 WHERE id=?`, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordMovement(a, movement("expense", "10000", "2026-01-03"), "expense"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Transfer(base, "later")
	p := requireProblem(t, err, "negative_close")
	if !strings.Contains(p.Message, "2026-01-03") {
		t.Fatal(p)
	}
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE kind='transfer'`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestTransferDestinationOpeningOverflowAndTimezone(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "100")
	b := transferAccount(t, s, "B", "9223372036854775806", "PEN")
	if _, err := s.RecordMovement(b, movement("income", "1", "2026-01-03"), "income"); err != nil {
		t.Fatal(err)
	}
	_, err := s.Transfer(transfer(a, b, "1"), "overflow")
	p := requireProblem(t, err, "balance_overflow")
	if !strings.Contains(p.Message, "2026-01-03") || !strings.Contains(p.Message, "B") {
		t.Fatal(p)
	}
	in := request()
	in.Name = "Later"
	in.Opening.AmountMinor = "0"
	in.Opening.EffectiveDate = "2026-01-03"
	c, err := s.CreateAccount(in, "later-opening")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Transfer(transfer(a, c.AccountID, "1"), "before-destination")
	requireProblem(t, err, "invalid_date")
	// Financial today is still December 2 in Lima at 01:00 UTC.
	z := service(t, ":memory:")
	if _, err := z.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	from := transferAccount(t, z, "From", "100", "PEN")
	to := transferAccount(t, z, "To", "0", "PEN")
	z.Now = func() time.Time { return time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC) }
	input := transfer(from, to, "100")
	input.EffectiveDate = "2026-12-03"
	_, err = z.Transfer(input, "tomorrow")
	requireProblem(t, err, "invalid_date")
	input.EffectiveDate = "2026-12-02"
	if _, err = z.Transfer(input, "today"); err != nil {
		t.Fatal(err)
	}
}

func TestTransferAtomicFailureConcurrentReplayAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	s, other := service(t, path), service(t, path)
	a := movementAccount(t, s, "100")
	b := transferAccount(t, s, "B", "0", "PEN")
	in := transfer(a, b, "100")
	for _, trigger := range []string{
		`CREATE TRIGGER synthetic_failure BEFORE INSERT ON legs WHEN NEW.role='destination' BEGIN SELECT RAISE(ABORT,'synthetic'); END`,
		`CREATE TRIGGER synthetic_failure BEFORE INSERT ON idempotent_requests BEGIN SELECT RAISE(ABORT,'synthetic'); END`,
	} {
		if _, err := s.DB.Exec(trigger); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Transfer(in, "same"); err == nil {
			t.Fatal("expected induced failure")
		}
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE kind='transfer'`).Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		account, err := s.Account(a)
		if err != nil || account.BalanceMinor != "100" {
			t.Fatal(account, err)
		}
		if _, err := s.DB.Exec(`DROP TRIGGER synthetic_failure`); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var ids [2]string
	for i, svc := range []*ledger.Service{s, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := svc.Transfer(in, "same")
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
	s.DB.Close()
	other.DB.Close()
	s = service(t, path)
	// Replay precedes mutable archived-account validation.
	if _, err := s.DB.Exec(`UPDATE accounts SET archived=1 WHERE id=?`, a); err != nil {
		t.Fatal(err)
	}
	replay, err := s.Transfer(in, "same")
	if err != nil || replay.EventID != ids[0] {
		t.Fatal(replay, err)
	}
	in.AmountMinor = "1"
	_, err = s.Transfer(in, "same")
	requireProblem(t, err, "idempotency_conflict")
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM legs WHERE event_id=?`, ids[0]).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func TestTransferConcurrentDistinctKeysCannotOverspend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	s, other := service(t, path), service(t, path)
	a := movementAccount(t, s, "100")
	b := transferAccount(t, s, "B", "0", "PEN")
	results := make(chan error, 2)
	for i, svc := range []*ledger.Service{s, other} {
		go func() { _, err := svc.Transfer(transfer(a, b, "80"), fmt.Sprintf("transfer-%d", i)); results <- err }()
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
		t.Fatal(accepted)
	}
	for id, want := range map[string]string{a: "20", b: "80"} {
		got, err := s.Account(id)
		if err != nil || got.BalanceMinor != want {
			t.Fatal(got, err)
		}
	}
}

func TestTransferExactLimitCycleAttributionAndNoConsumption(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "9223372036854775807")
	b := transferAccount(t, s, "B", "0", "PEN")
	cycle, err := s.StartCycle(ledger.CycleInput{Name: "Primero"}, "cycle")
	if err != nil {
		t.Fatal(err)
	}
	input := transfer(a, b, "9223372036854775807")
	input.EffectiveDate = "2026-12-03"
	got, err := s.Transfer(input, "limit")
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.Events(a)
	if err != nil || len(events) != 2 || events[1].CycleID != cycle || events[1].ID != got.EventID {
		t.Fatal(events, err)
	}
	report, err := s.PeriodBudgets(ledger.PeriodQuery{CycleID: cycle, Currency: "PEN", Kind: "cycle"})
	if err != nil || report.CycleTotalMinor != "0" {
		t.Fatal(report, err)
	}
	monthly, err := s.MonthlyBudgets("PEN", "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range monthly.Rows {
		if r.ConsumedMinor != "0" {
			t.Fatal(monthly)
		}
	}
	for id, want := range map[string]string{a: "0", b: "9223372036854775807"} {
		account, err := s.Account(id)
		if err != nil || account.BalanceMinor != want {
			t.Fatal(account, err)
		}
	}
	_, err = s.Transfer(input, "opening")
	requireProblem(t, err, "idempotency_conflict")
	if _, err := s.StartCycle(ledger.CycleInput{Name: "Segundo", PreviousID: cycle}, "next-cycle"); err != nil {
		t.Fatal(err)
	}
	events, err = s.Events(a)
	if err != nil || events[1].CycleID != cycle {
		t.Fatal(events, err)
	}
}
