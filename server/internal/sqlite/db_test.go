package sqlite

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	driver "modernc.org/sqlite"

	"personal-wallet/server/internal/ledger"
)

func openTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func execSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func scalarInt(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOpenInitializesSchema(t *testing.T) {
	db := openTestDB(t, ":memory:")
	tables := []string{
		"accounts", "events", "legs", "fund_groups", "funds",
		"allocation_entries", "categories", "budgets", "expected_incomes",
		"rules", "distributions", "distribution_lines", "commitments",
		"goals", "reconciliations", "liquidity_buffers", "settings",
		"plans", "plan_versions", "plan_payments", "liquidity_buffer_versions",
		"opening_adjustments", "account_metadata_versions", "plan_payment_reversals",
		"plan_collections", "plan_collection_reversals", "income_rules", "income_rule_versions",
		"income_distributions", "income_distribution_lines",
		"schema_migrations",
	}
	for _, table := range tables {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("missing table %s", table)
		}
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM schema_migrations WHERE name='0001_init.sql'`); n != 1 {
		t.Fatalf("migration registrations = %d, want 1", n)
	}
	if n := scalarInt(t, db, `SELECT week_start FROM settings WHERE id=1`); n != 1 {
		t.Fatalf("default week_start = %d, want 1", n)
	}
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity_check = %q, error = %v", integrity, err)
	}
}

func TestMigrateRepeatedInitialization(t *testing.T) {
	db := openTestDB(t, ":memory:")
	execSQL(t, db, `UPDATE settings SET week_start=4 WHERE id=1`)
	for range 2 {
		if err := migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM schema_migrations`); n != 11 {
		t.Fatalf("migration count = %d, want 11", n)
	}
	if n := scalarInt(t, db, `SELECT week_start FROM settings WHERE id=1`); n != 4 {
		t.Fatalf("repeated migration overwrote settings: %d", n)
	}
}

func TestOpenReopensPersistentDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	db := openTestDB(t, path)
	execSQL(t, db, `UPDATE settings SET week_start=4 WHERE id=1`)
	execSQL(t, db, `INSERT INTO categories(id,name,kind) VALUES ('synthetic-category','Synthetic category','expense')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestDB(t, path)
	if n := scalarInt(t, reopened, `SELECT week_start FROM settings WHERE id=1`); n != 4 {
		t.Fatalf("reopened setting = %d, want 4", n)
	}
	if n := scalarInt(t, reopened, `SELECT COUNT(*) FROM categories WHERE id='synthetic-category'`); n != 1 {
		t.Fatal("synthetic record did not survive close/reopen")
	}
	if n := scalarInt(t, reopened, `SELECT COUNT(*) FROM schema_migrations`); n != 11 {
		t.Fatalf("migration count after reopening = %d, want 11", n)
	}
	var journal string
	if err := reopened.QueryRow(`PRAGMA journal_mode`).Scan(&journal); err != nil || journal != "wal" {
		t.Fatalf("journal_mode = %q, error = %v", journal, err)
	}
}

func TestOpenMemoryDatabasesAreIsolated(t *testing.T) {
	first := openTestDB(t, ":memory:")
	execSQL(t, first, `UPDATE settings SET week_start=4 WHERE id=1`)
	second := openTestDB(t, ":memory:")
	if n := scalarInt(t, second, `SELECT week_start FROM settings WHERE id=1`); n != 1 {
		t.Errorf("second in-memory database inherited first's settings: %d", n)
	}
	execSQL(t, second, `UPDATE settings SET week_start=6 WHERE id=1`)
	if n := scalarInt(t, first, `SELECT week_start FROM settings WHERE id=1`); n != 4 {
		t.Errorf("second database changed first's settings: %d", n)
	}
}

func TestForeignKeysOnReplacementConnections(t *testing.T) {
	db := openTestDB(t, filepath.Join(t.TempDir(), "synthetic.db"))
	// Force fresh physical connections: PRAGMAs must apply to each one,
	// not only to the connection used by migrations.
	db.SetMaxIdleConns(0)
	for range 2 {
		if n := scalarInt(t, db, `PRAGMA foreign_keys`); n != 1 {
			t.Fatalf("foreign_keys = %d, want 1", n)
		}
		_, err := db.Exec(`INSERT INTO legs VALUES ('orphan','missing-event','missing-account',1,'USD','main')`)
		requireConstraint(t, err, "FOREIGN KEY")
	}
}

func requireConstraint(t *testing.T, err error, kind string) {
	t.Helper()
	var sqliteErr *driver.Error
	// SQLITE_CONSTRAINT = 19; mask extended result codes.
	if !errors.As(err, &sqliteErr) || sqliteErr.Code()&255 != 19 || !strings.Contains(err.Error(), kind) {
		t.Fatalf("wanted SQLite %s constraint violation, got %v", kind, err)
	}
}

func TestExistingConstraints(t *testing.T) {
	db := openTestDB(t, ":memory:")
	execSQL(t, db, `INSERT INTO accounts VALUES ('a','Synthetic account','USD','cash','liquid',0,'2026-12-02')`)
	execSQL(t, db, `INSERT INTO events (id,kind,occurred_at,created_at,idempotency_key,effective_date) VALUES ('e','opening','2026-12-02','2026-12-02','key','2026-12-02')`)
	execSQL(t, db, `INSERT INTO categories(id,name,kind) VALUES ('c','Synthetic category','expense')`)
	execSQL(t, db, `INSERT INTO budgets VALUES ('b','c','USD',100,'monthly',1,'2026-12-02')`)
	cases := []struct {
		name, statement, constraint string
	}{
		{"account kind", `INSERT INTO accounts VALUES ('bad','Invalid kind','USD','unsupported','liquid',0,'2026-12-02')`, "CHECK"},
		{"account name", `INSERT INTO accounts VALUES ('dup','Synthetic account','USD','cash','liquid',0,'2026-12-02')`, "UNIQUE"},
		{"event kind", `INSERT INTO events (id,kind,occurred_at,created_at,effective_date) VALUES ('bad','unsupported','2026-12-02','2026-12-02','2026-12-02')`, "CHECK"},
		{"idempotency key", `INSERT INTO events (id,kind,occurred_at,created_at,idempotency_key,effective_date) VALUES ('dup','income','2026-12-02','2026-12-02','key','2026-12-02')`, "UNIQUE"},
		{"leg reference", `INSERT INTO legs VALUES ('bad','missing','a',1,'USD','main')`, "FOREIGN KEY"},
		{"leg account reference", `INSERT INTO legs VALUES ('bad','e','missing',1,'USD','main')`, "FOREIGN KEY"},
		{"leg role", `INSERT INTO legs VALUES ('bad','e','a',1,'USD','unsupported')`, "CHECK"},
		{"positive budget", `INSERT INTO budgets VALUES ('bad','c','USD',0,'monthly',0,'2026-12-02')`, "CHECK"},
		{"active budget overlap", `INSERT INTO budgets VALUES ('dup','c','USD',100,'weekly',1,'2026-12-02')`, "UNIQUE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := db.Exec(tc.statement)
			requireConstraint(t, err, tc.constraint)
		})
	}
	// The partial index intentionally permits inactive budgets.
	execSQL(t, db, `INSERT INTO budgets VALUES ('inactive','c','USD',100,'weekly',0,'2026-12-02')`)
}

func TestMigrationFailureRollsBack(t *testing.T) {
	// Start outside Open to arrange an incompatible synthetic schema.
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execSQL(t, db, `CREATE TABLE legs (synthetic_marker TEXT)`)
	if err := migrate(db); err == nil {
		t.Fatal("expected migration failure on existing legs table")
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='accounts'`); n != 0 {
		t.Fatal("DDL before the failure was not rolled back")
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM schema_migrations`); n != 0 {
		t.Fatal("failed migration was registered")
	}
	// The conflicting preexisting table must be preserved.
	execSQL(t, db, `INSERT INTO legs VALUES ('preserved')`)
}

func TestDriverDefaultTransactionIsDeferred(t *testing.T) {
	// Control case: no _txlock setting. Two BEGINs can coexist until a write.
	path := filepath.Join(t.TempDir(), "synthetic.db")
	first, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	tx1, err := first.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback()
	tx2, err := second.Begin()
	if err != nil {
		t.Fatalf("default BEGIN should be deferred: %v", err)
	}
	defer tx2.Rollback()
}

func TestLedgerTransactionAcquiresImmediateWriteLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	first := openTestDB(t, path)
	second := openTestDB(t, path)
	execSQL(t, second, `PRAGMA busy_timeout=0`)
	svc := ledger.NewService(first)
	if err := svc.InTx(func(_ *sql.Tx) error {
		// No write has occurred yet. BEGIN IMMEDIATE must already exclude
		// a second writer, even through a separate database handle.
		other, err := second.Begin()
		if err == nil {
			other.Rollback()
			t.Error("second BEGIN succeeded: first transaction did not acquire an immediate write lock")
			return nil
		}
		var sqliteErr *driver.Error
		if !errors.As(err, &sqliteErr) || sqliteErr.Code() != 5 { // SQLITE_BUSY
			t.Errorf("expected SQLITE_BUSY, got %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Committing must release the write reservation.
	tx, err := second.Begin()
	if err != nil {
		t.Fatalf("write lock not released after commit: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerTransactionRollbackReleasesLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	first := openTestDB(t, path)
	second := openTestDB(t, path)
	execSQL(t, second, `PRAGMA busy_timeout=0`)
	sentinel := errors.New("synthetic failure")
	err := ledger.NewService(first).InTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE settings SET week_start=4 WHERE id=1`); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected original transaction error, got %v", err)
	}
	if n := scalarInt(t, first, `SELECT week_start FROM settings WHERE id=1`); n != 1 {
		t.Fatal("failed transaction persisted its write")
	}
	tx, err := second.Begin()
	if err != nil {
		t.Fatalf("write lock not released after rollback: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeFromVersionOnePreservesSyntheticHistory(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	body, err := migrationFS.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, string(body))
	execSQL(t, db, `CREATE TABLE schema_migrations (name TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (datetime('now')))`)
	execSQL(t, db, `INSERT INTO schema_migrations (name) VALUES ('0001_init.sql')`)
	execSQL(t, db, `INSERT INTO accounts VALUES ('legacy','Synthetic legacy','PEN','cash','liquid',0,'2026-01-01')`)
	execSQL(t, db, `INSERT INTO events (id,kind,occurred_at,created_at) VALUES ('legacy-event','opening','2026-01-01T00:00:00Z','2026-01-02T00:00:00Z')`)
	execSQL(t, db, `INSERT INTO legs VALUES ('legacy-leg','legacy-event','legacy',100,'PEN','main')`)
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	var effective, occurred, created string
	if err := db.QueryRow(`SELECT effective_date,occurred_at,created_at FROM events WHERE id='legacy-event'`).Scan(&effective, &occurred, &created); err != nil {
		t.Fatal(err)
	}
	if effective != "2026-01-01" || occurred != "2026-01-01T00:00:00Z" || created != "2026-01-02T00:00:00Z" {
		t.Fatalf("%s %s %s", effective, occurred, created)
	}
	if n := scalarInt(t, db, `SELECT amount FROM legs WHERE id='legacy-leg'`); n != 100 {
		t.Fatal(n)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradePreservesVersionTwoOpeningReplay(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execSQL(t, db, `CREATE TABLE schema_migrations(name TEXT PRIMARY KEY,applied_at TEXT DEFAULT CURRENT_TIMESTAMP)`)
	for _, name := range []string{"0001_init.sql", "0002_account_opening.sql"} {
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, string(body))
		execSQL(t, db, `INSERT INTO schema_migrations(name) VALUES(?)`, name)
	}
	const payload = `{"name":"Legacy","currency":"PEN","kind":"cash","liquidity":"liquid","opening":{"amount_minor":"100","effective_date":"2026-01-01"}}`
	execSQL(t, db, `UPDATE settings SET timezone='UTC' WHERE id=1`)
	execSQL(t, db, `INSERT INTO accounts VALUES('a','Legacy','PEN','cash','liquid',0,'2026-01-01')`)
	execSQL(t, db, `INSERT INTO events(id,kind,occurred_at,created_at,idempotency_key,effective_date) VALUES('e','opening','2026-01-01','2026-01-02','old','2026-01-01')`)
	execSQL(t, db, `INSERT INTO legs VALUES('l','e','a',100,'PEN','main')`)
	execSQL(t, db, `INSERT INTO idempotent_requests(request_key,payload_hash,account_id,opening_event_id) VALUES('old',?,'a','e')`, fmt.Sprintf("%x", sha256.Sum256([]byte(payload))))
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	var in ledger.CreateAccountInput
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		t.Fatal(err)
	}
	result, err := ledger.NewService(db).CreateAccount(in, "old")
	if err != nil || result.AccountID != "a" || result.OpeningEventID != "e" || scalarInt(t, db, `SELECT COUNT(*) FROM legs`) != 1 {
		t.Fatalf("replay after upgrade: %+v %v", result, err)
	}
}

func TestUpgradeFromFivePreservesMovementCategoryAndMetadata(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execSQL(t, db, `PRAGMA foreign_keys=ON`)
	execSQL(t, db, `CREATE TABLE schema_migrations(name TEXT PRIMARY KEY,applied_at TEXT DEFAULT CURRENT_TIMESTAMP)`)
	for _, name := range []string{"0001_init.sql", "0002_account_opening.sql", "0003_movement_replay.sql", "0004_fund_reservations.sql", "0005_virtual_wallet.sql"} {
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, string(body))
		execSQL(t, db, `INSERT INTO schema_migrations(name) VALUES(?)`, name)
	}
	execSQL(t, db, `UPDATE settings SET timezone='UTC' WHERE id=1`)
	execSQL(t, db, `INSERT INTO accounts VALUES('a','Demo','PEN','cash','liquid',0,'2026-01-01')`)
	execSQL(t, db, `INSERT INTO categories VALUES('c','Legacy category','expense')`)
	execSQL(t, db, `INSERT INTO budgets VALUES('legacy-budget','c','PEN',300,'monthly',1,'2026-01-01')`)
	execSQL(t, db, `INSERT INTO events(id,kind,occurred_at,created_at,effective_date) VALUES('open','opening','2026-01-01','2026-01-01','2026-01-01')`)
	execSQL(t, db, `INSERT INTO legs VALUES('open-leg','open','a',1000,'PEN','main')`)
	execSQL(t, db, `INSERT INTO events(id,kind,occurred_at,created_at,effective_date,idempotency_key) VALUES('e','expense','2026-01-02','2026-01-02','2026-01-02','old-movement')`)
	execSQL(t, db, `INSERT INTO legs VALUES('l','e','a',-80,'PEN','main')`)
	const payload = `{"account_id":"a","kind":"expense","currency":"PEN","amount_minor":"80","effective_date":"2026-01-02"}`
	execSQL(t, db, `INSERT INTO idempotent_requests(request_key,payload_hash,account_id,event_id) VALUES('old-movement',?,'a','e')`, fmt.Sprintf("%x", sha256.Sum256([]byte(payload))))
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	s := ledger.NewService(db)
	v, err := s.RecordMovement("a", ledger.MovementInput{Kind: "expense", Currency: "PEN", AmountMinor: "80", EffectiveDate: "2026-01-02"}, "old-movement")
	if err != nil || v.EventID != "e" {
		t.Fatalf("%+v %v", v, err)
	}
	report, err := s.MonthlyBudgets("PEN", "2026-01")
	if err != nil || len(report.Rows) != 2 || report.Rows[0].LimitMinor != nil || report.Rows[1].ConsumedMinor != "80" {
		t.Fatalf("%+v %v", report, err)
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM budgets WHERE id='legacy-budget'`); n != 1 {
		t.Fatal(n)
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM events`); n != 2 {
		t.Fatal(n)
	}
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("%s %v", integrity, err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("broken foreign key after migration")
	}
}

func TestUpgradeFromSixPreservesMonthlyBudgetReplay(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execSQL(t, db, `PRAGMA foreign_keys=ON`)
	execSQL(t, db, `CREATE TABLE schema_migrations(name TEXT PRIMARY KEY,applied_at TEXT DEFAULT CURRENT_TIMESTAMP)`)
	for _, name := range []string{"0001_init.sql", "0002_account_opening.sql", "0003_movement_replay.sql", "0004_fund_reservations.sql", "0005_virtual_wallet.sql", "0006_monthly_budgets.sql"} {
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, string(body))
		execSQL(t, db, `INSERT INTO schema_migrations(name) VALUES(?)`, name)
	}
	execSQL(t, db, `INSERT INTO categories(id,name,kind) VALUES('c','Demo','expense')`)
	execSQL(t, db, `INSERT INTO monthly_budget_versions(id,category_id,currency,month,amount,created_at) VALUES('b','c','PEN','2026-03',30000,'2026-03-01')`)
	const payload = `{"Operation":"set-monthly-budget","category_id":"c","currency":"PEN","month":"2026-03","amount_minor":"30000"}`
	execSQL(t, db, `INSERT INTO idempotent_requests(request_key,payload_hash,budget_version_id) VALUES('old',?,'b')`, fmt.Sprintf("%x", sha256.Sum256([]byte(payload))))
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	id, err := ledger.NewService(db).SetBudget(ledger.BudgetInput{CategoryID: "c", Currency: "PEN", Month: "2026-03", AmountMinor: "30000"}, "old")
	if err != nil || id != "b" {
		t.Fatalf("%s %v", id, err)
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM monthly_budget_versions`); n != 1 {
		t.Fatal(n)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("broken foreign key after upgrade")
	}
}

func TestUpgradeFromSevenPreservesPlanningReplayAndLegacyPlans(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execSQL(t, db, `PRAGMA foreign_keys=ON`)
	execSQL(t, db, `CREATE TABLE schema_migrations(name TEXT PRIMARY KEY,applied_at TEXT DEFAULT CURRENT_TIMESTAMP)`)
	for _, name := range []string{"0001_init.sql", "0002_account_opening.sql", "0003_movement_replay.sql", "0004_fund_reservations.sql", "0005_virtual_wallet.sql", "0006_monthly_budgets.sql", "0007_planning_cycles.sql"} {
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, string(body))
		execSQL(t, db, `INSERT INTO schema_migrations(name) VALUES(?)`, name)
	}
	execSQL(t, db, `UPDATE settings SET timezone='UTC' WHERE id=1`)
	s := ledger.NewService(db)
	id, err := s.StartCycle(ledger.CycleInput{Name: "Demo"}, "old-cycle")
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, `INSERT INTO commitments(id,description,amount,currency,due_date,status,created_at) VALUES('legacy','Legacy demo',100,'PEN','2026-01-01','pending','2026-01-01')`)
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	again, err := s.StartCycle(ledger.CycleInput{Name: "Demo"}, "old-cycle")
	if err != nil || id != again {
		t.Fatal(again, err)
	}
	plans, err := s.Plans()
	if err != nil || len(plans) != 0 {
		t.Fatal(plans, err)
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM commitments WHERE id='legacy'`); n != 1 {
		t.Fatal(n)
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM budget_cycles`); n != 1 {
		t.Fatal(n)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("broken foreign key after upgrade")
	}
}

func TestUpgradeFromEightPreservesPlansReplayAndLegacyBuffer(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execSQL(t, db, `PRAGMA foreign_keys=ON`)
	execSQL(t, db, `CREATE TABLE schema_migrations(name TEXT PRIMARY KEY,applied_at TEXT DEFAULT CURRENT_TIMESTAMP)`)
	names, err := migrationFS.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range names {
		if entry.Name() >= "0009" {
			continue
		}
		body, err := migrationFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		execSQL(t, db, string(body))
		execSQL(t, db, `INSERT INTO schema_migrations(name) VALUES(?)`, entry.Name())
	}
	execSQL(t, db, `UPDATE settings SET timezone='UTC' WHERE id=1`)
	execSQL(t, db, `INSERT INTO liquidity_buffers(currency,amount) VALUES('PEN',999)`)
	s := ledger.NewService(db)
	in := ledger.PlanInput{Kind: "commitment", Currency: "PEN", Description: "Demo", AmountMinor: "100", Date: "2026-01-01"}
	id, err := s.CreatePlan(in, "old-plan")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	got, err := s.CreatePlan(in, "old-plan")
	if err != nil || got != id {
		t.Fatal(got, err)
	}
	r, err := s.Liquidity("PEN")
	if err != nil || r.BufferMinor != "0" || len(r.BufferVersions) != 0 || r.AvailableMinor != "-100" {
		t.Fatal(r, err)
	}
	if n := scalarInt(t, db, `SELECT amount FROM liquidity_buffers WHERE currency='PEN'`); n != 999 {
		t.Fatal(n)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("broken foreign key after upgrade")
	}
}
