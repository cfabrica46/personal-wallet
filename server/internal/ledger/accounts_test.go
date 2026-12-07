package ledger_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/sqlite"
)

func service(t *testing.T, path string) *ledger.Service {
	t.Helper()
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := ledger.NewService(db)
	s.Now = func() time.Time { return time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC) }
	return s
}

func request() ledger.CreateAccountInput {
	var in ledger.CreateAccountInput
	in.Name, in.Currency, in.Kind, in.Liquidity = "Synthetic", "PEN", "cash", "liquid"
	in.Opening.AmountMinor, in.Opening.EffectiveDate = "250000", "2026-12-02"
	return in
}

func TestCreateOpeningAndReplayAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	s := service(t, path)
	if _, err := s.ConfigureTimezone("America/Lima"); err != nil {
		t.Fatal(err)
	}
	got, err := s.CreateAccount(request(), "key-1")
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Account(got.AccountID)
	if err != nil || a.BalanceMinor != "250000" {
		t.Fatalf("account=%+v err=%v", a, err)
	}
	events, err := s.Events(got.AccountID)
	if err != nil || len(events) != 1 || events[0].Kind != "opening" || events[0].EffectiveDate != "2026-12-02" {
		t.Fatalf("events=%+v err=%v", events, err)
	}
	s.DB.Close()
	s = service(t, path)
	replay, err := s.CreateAccount(request(), "key-1")
	if err != nil || replay != got {
		t.Fatalf("replay=%+v err=%v", replay, err)
	}
	in := request()
	in.Opening.AmountMinor = "1"
	if _, err := s.CreateAccount(in, "key-1"); err == nil {
		t.Fatal("different payload accepted")
	}
}

func TestValidationAndZero(t *testing.T) {
	s := service(t, ":memory:")
	if list, err := s.Accounts(); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty accounts=%v err=%v", list, err)
	}
	if _, err := s.CreateAccount(request(), "k"); err == nil {
		t.Fatal("unconfigured timezone accepted")
	}
	if _, err := s.ConfigureTimezone("not/a-zone"); err == nil {
		t.Fatal("bad zone accepted")
	}
	s.ConfigureTimezone("America/Lima")
	for _, change := range []func(*ledger.CreateAccountInput){
		func(in *ledger.CreateAccountInput) { in.Currency = "EUR" },
		func(in *ledger.CreateAccountInput) { in.Kind = "unsupported" },
		func(in *ledger.CreateAccountInput) { in.Liquidity = "unsupported" },
		func(in *ledger.CreateAccountInput) { in.Name = " " },
	} {
		in := request()
		change(&in)
		if _, err := s.CreateAccount(in, "invalid-enum"); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	settings, err := s.Settings()
	if err != nil || settings.Today == nil || *settings.Today != "2026-12-02" {
		t.Fatalf("settings=%+v err=%v", settings, err)
	}
	for _, amount := range []string{"-1", "01", "1.0", "1e3", "", "9223372036854775808"} {
		in := request()
		in.Opening.AmountMinor = amount
		if _, err := s.CreateAccount(in, "invalid-"+amount); err == nil {
			t.Fatalf("accepted %q", amount)
		}
	}
	for _, date := range []string{"2026-12-03", "2026-02-30", "2026-12-02T00:00:00Z"} {
		in := request()
		in.Opening.EffectiveDate = date
		if _, err := s.CreateAccount(in, "date-"+date); err == nil {
			t.Fatalf("accepted %q", date)
		}
	}
	in := request()
	in.Opening.AmountMinor = "0"
	got, err := s.CreateAccount(in, "zero")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.Account(got.AccountID)
	if a.BalanceMinor != "0" {
		t.Fatal(a)
	}
	if _, err := s.ConfigureTimezone("UTC"); err == nil {
		t.Fatal("zone change with accounts accepted")
	}
	if _, err := s.CreateAccount(in, "other-key"); err == nil {
		t.Fatal("duplicate name accepted")
	}
}

func TestCreateRollbackAndConstraints(t *testing.T) {
	s := service(t, ":memory:")
	s.ConfigureTimezone("UTC")
	_, err := s.DB.Exec(`CREATE TRIGGER synthetic_failure BEFORE INSERT ON legs BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(request(), "retry"); err == nil {
		t.Fatal("expected failure")
	}
	for _, table := range []string{"accounts", "events", "legs", "idempotent_requests"} {
		var n int
		if err := s.DB.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s count=%d err=%v", table, n, err)
		}
	}
	s.DB.Exec(`DROP TRIGGER synthetic_failure`)
	got, err := s.CreateAccount(request(), "retry")
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`UPDATE legs SET amount=1`,
		`DELETE FROM legs`,
		`UPDATE events SET description='changed'`,
		`DELETE FROM events`,
		`UPDATE accounts SET currency='USD'`,
	} {
		if _, err := s.DB.Exec(query); err == nil {
			t.Fatalf("accepted %s", query)
		}
	}
	_, err = s.DB.Exec(`INSERT INTO events (id,kind,occurred_at,created_at,effective_date) VALUES ('synthetic-event','income','2026-12-02','2026-12-03','2026-12-02')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB.Exec(`INSERT INTO legs VALUES ('bad','synthetic-event',? ,1,'USD','main')`, got.AccountID)
	if err == nil {
		t.Fatal("currency mismatch accepted")
	}
	_, err = s.DB.Exec(`INSERT INTO events (id,kind,occurred_at,created_at,effective_date) VALUES ('second','opening','2026-12-02','2026-12-03','2026-12-02')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB.Exec(`INSERT INTO legs VALUES ('second-leg','second',?,0,'PEN','main')`, got.AccountID)
	if err == nil {
		t.Fatal("second opening accepted")
	}
}

func TestConcurrentReplayAcrossHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	a, b := service(t, path), service(t, path)
	a.ConfigureTimezone("UTC")
	var wg sync.WaitGroup
	for _, s := range []*ledger.Service{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.CreateAccount(request(), "same"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	accounts, err := a.Accounts()
	if err != nil || len(accounts) != 1 {
		t.Fatalf("%+v %v", accounts, err)
	}
}

func TestTransactionRollbackStillReturnsError(t *testing.T) {
	s := service(t, ":memory:")
	want := errors.New("test")
	if err := s.InTx(func(*sql.Tx) error { return want }); !errors.Is(err, want) {
		t.Fatal(err)
	}
}
