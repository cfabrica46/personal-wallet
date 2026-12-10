package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
)

func TestUpgradeFromTenPreservesPlansAndIncomeReplay(t *testing.T) {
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
		if entry.Name() >= "0011" {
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
	s := ledger.NewService(db)
	s.Now = func() time.Time { return time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC) }
	a := ledger.CreateAccountInput{Name: "Caja demo", Currency: "PEN", Kind: "cash", Liquidity: "liquid"}
	a.Opening.AmountMinor, a.Opening.EffectiveDate = "0", "2026-01-01"
	account, err := s.CreateAccount(a, "a")
	if err != nil {
		t.Fatal(err)
	}
	in := ledger.MovementInput{Kind: "income", Currency: "PEN", AmountMinor: "10000", EffectiveDate: "2026-03-01"}
	event, err := s.RecordMovement(account.AccountID, in, "income")
	if err != nil {
		t.Fatal(err)
	}
	p := ledger.PlanInput{Kind: "expected_income", Currency: "PEN", Description: "Esperado demo", AmountMinor: "10000", Date: "2026-03-01"}
	plan, err := s.CreatePlan(p, "plan")
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := db.QueryRow(`SELECT payload_hash FROM idempotent_requests WHERE request_key='income'`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	replay, err := s.RecordMovement(account.AccountID, in, "income")
	if err != nil || replay != event {
		t.Fatal(replay, err)
	}
	var after string
	if err := db.QueryRow(`SELECT payload_hash FROM idempotent_requests WHERE request_key='income'`).Scan(&after); err != nil || hash != after {
		t.Fatal(after, err)
	}
	col, err := s.CollectPlan(plan, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: plan}, EventID: event.EventID}, "link")
	if err != nil || col.EventID != event.EventID {
		t.Fatal(col, err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Fatal("broken foreign key")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatal(integrity, err)
	}
	for _, table := range []string{"plan_collections", "income_rules", "income_rule_versions", "income_distributions", "income_distribution_lines", "plan_collection_reversals"} {
		// Trigger execution, even for empty tables, requires a row; populated
		// coverage is provided by the service-level append-only regression.
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND tbl_name=? AND sql LIKE '%BEFORE UPDATE%'`, table).Scan(&n); err != nil || n != 1 {
			t.Fatal(table, n, err)
		}
	}
}
