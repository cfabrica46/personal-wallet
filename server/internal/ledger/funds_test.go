package ledger_test

import (
	"path/filepath"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
)

func TestReserveConservesBalancesAndHistoricalCloses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	s := service(t, path)
	account := movementAccount(t, s, "30000")
	fund, err := s.CreateFund(ledger.FundInput{Name: "Estudios", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	in := ledger.AllocationInput{Destination: fund, Currency: "PEN", Amount: "10000", Date: "2026-01-02"}
	entry, err := s.Allocate(in, "reserve")
	if err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	s = service(t, path)
	if replay, err := s.Allocate(in, "reserve"); err != nil || replay != entry {
		t.Fatalf("replay %s: %v", replay, err)
	}
	in.Amount = "20001"
	_, err = s.Allocate(in, "reserve")
	requireProblem(t, err, "idempotency_conflict")
	_, err = s.Allocate(in, "other")
	requireProblem(t, err, "insufficient_unassigned")
	in.Currency = "USD"
	_, err = s.Allocate(in, "other")
	requireProblem(t, err, "currency_mismatch")
	if _, err := s.RecordMovement(account, movement("income", "30000", "2026-01-04"), "later"); err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordMovement(account, movement("expense", "20001", "2026-01-01"), "early")
	requireProblem(t, err, "insufficient_unassigned")
	a, err := s.Account(account)
	if err != nil || a.BalanceMinor != "60000" {
		t.Fatalf("account %+v: %v", a, err)
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Available != "50000" || len(w.History) != 1 || w.History[0].Destination != fund {
		t.Fatalf("wallet %+v: %v", w, err)
	}
}

func TestMonthlySpendingFromAnotherBankAndSurplus(t *testing.T) {
	s := service(t, ":memory:")
	bankA := movementAccount(t, s, "20000")
	second := request()
	second.Name = "Banco B"
	second.Opening.AmountMinor = "15000"
	second.Opening.EffectiveDate = "2026-01-01"
	b, err := s.CreateAccount(second, "second")
	if err != nil {
		t.Fatal(err)
	}
	food, err := s.CreateFund(ledger.FundInput{Name: "Comida", Currency: "PEN", Purpose: "monthly"}, "food")
	if err != nil {
		t.Fatal(err)
	}
	allocate := func(from, to, amount, date, key string) error {
		_, err := s.Allocate(ledger.AllocationInput{Source: from, Destination: to, Currency: "PEN", Amount: amount, Date: date}, key)
		return err
	}
	if err = allocate("", food, "20000", "2026-01-02", "reserve"); err != nil {
		t.Fatal(err)
	}
	expense := movement("expense", "15000", "2026-01-03")
	expense.FundID = food
	if _, err = s.RecordMovement(b.AccountID, expense, "pay"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordMovement(b.AccountID, expense, "pay"); err != nil {
		t.Fatal(err)
	}
	if err = allocate("surplus_PEN", food, "5000", "2026-02-01", "reuse"); err != nil {
		t.Fatal(err)
	}
	late := movement("expense", "1", "2026-01-31")
	late.FundID = food
	_, err = s.RecordMovement(bankA, late, "late")
	requireProblem(t, err, "insufficient_fund")
	if err = allocate("surplus_PEN", food, "1", "2026-02-01", "no-more"); err == nil {
		t.Fatal("spent February surplus twice")
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Physical != "20000" || w.Available != "15000" || len(w.History) != 5 || w.History[2].Amount != "5000" || w.History[2].Date != "2026-02-01" || w.History[4].Kind != "rollover" {
		t.Fatalf("%+v %v", w, err)
	}
}

func TestMonthBoundaryUsesReportingZoneAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.db")
	s := service(t, path)
	if _, err := s.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	in := request()
	in.Opening.EffectiveDate = "2026-01-01"
	if _, err := s.CreateAccount(in, "bank"); err != nil {
		t.Fatal(err)
	}
	f, err := s.CreateFund(ledger.FundInput{Name: "Mensual", Purpose: "monthly", Currency: "PEN"}, "monthly")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Allocate(ledger.AllocationInput{Destination: f, Amount: "20000", Date: "2026-01-31", Currency: "PEN"}, "allocate"); err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	s = service(t, path)
	for _, tc := range []struct{ hour, count int }{{4, 1}, {5, 2}, {8, 2}} {
		s.Now = func() time.Time { return time.Date(2026, 2, 1, tc.hour, 0, 0, 0, time.UTC) }
		w, err := s.Wallet("PEN")
		if err != nil || len(w.History) != tc.count || w.Available != "230000" {
			t.Fatalf("%d: %+v %v", tc.hour, w, err)
		}
	}
}

func TestLegacyReservationAndConcurrentRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s := service(t, path)
	bank := movementAccount(t, s, "30000")
	// The original v4 facts keep their IDs, currency and bank attribution.
	_, err := s.DB.Exec(`INSERT INTO funds(id,name,currency,created_at) VALUES('old','Legacy','PEN','2026-01-02')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB.Exec(`INSERT INTO allocation_entries(id,fund_id,account_id,amount,kind,occurred_at,created_at) VALUES('old-entry','old',?,10000,'manual','2026-01-02','2026-01-02')`, bank)
	if err != nil {
		t.Fatal(err)
	}
	second := service(t, path)
	results := make(chan error, 2)
	for key, svc := range map[string]*ledger.Service{"first": s, "second": second} {
		go func() {
			_, err := svc.Allocate(ledger.AllocationInput{Source: "old", Amount: "8000", Currency: "PEN", Date: "2026-01-03"}, key)
			results <- err
		}()
	}
	success := 0
	for range 2 {
		if err := <-results; err != nil {
			requireProblem(t, err, "insufficient_fund")
		} else {
			success++
		}
	}
	w, err := s.Wallet("PEN")
	if success != 1 || err != nil || w.Available != "28000" || w.Physical != "30000" || len(w.History) != 2 {
		t.Fatalf("%d %+v %v", success, w, err)
	}
}
