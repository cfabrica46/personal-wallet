package ledger_test

import (
	"path/filepath"
	"testing"

	"personal-wallet/server/internal/ledger"
)

func TestReserveConservesBalancesAndHistoricalCloses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	s := service(t, path)
	account := movementAccount(t, s, "30000")
	fund, err := s.CreateFund(ledger.FundInput{Name: "Estudios", Currency: "PEN"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	in := ledger.ReserveInput{AccountID: account, Currency: "PEN", AmountMinor: "10000", EffectiveDate: "2026-01-02"}
	entry, err := s.Reserve(fund, in, "reserve")
	if err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	s = service(t, path)
	if replay, err := s.Reserve(fund, in, "reserve"); err != nil || replay != entry {
		t.Fatalf("replay %s: %v", replay, err)
	}
	in.AmountMinor = "20001"
	_, err = s.Reserve(fund, in, "reserve")
	requireProblem(t, err, "idempotency_conflict")
	_, err = s.Reserve(fund, in, "other")
	requireProblem(t, err, "insufficient_unassigned")
	in.Currency = "USD"
	_, err = s.Reserve(fund, in, "other")
	requireProblem(t, err, "currency_mismatch")
	if _, err := s.RecordMovement(account, movement("income", "30000", "2026-01-04"), "later"); err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordMovement(account, movement("expense", "20001", "2026-01-01"), "early")
	requireProblem(t, err, "insufficient_unassigned")
	a, err := s.Account(account)
	if err != nil || a.BalanceMinor != "60000" || a.UnassignedMinor != "50000" {
		t.Fatalf("account %+v: %v", a, err)
	}
	funds, err := s.Funds()
	if err != nil || len(funds) != 1 || len(funds[0].Entries) != 1 || funds[0].Entries[0].ID != entry {
		t.Fatalf("funds %+v: %v", funds, err)
	}
}
