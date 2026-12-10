package sqlite

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
)

func TestUpgradeFromNinePreservesFinancialHistoryAndReplay(t *testing.T) {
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
		if entry.Name() >= "0010" {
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
	s.Now = func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) }
	in := ledger.CreateAccountInput{Name: "A", Currency: "PEN", Kind: "cash", Liquidity: "liquid"}
	in.Opening.AmountMinor, in.Opening.EffectiveDate = "10000", "2026-01-01"
	a, err := s.CreateAccount(in, "a")
	if err != nil {
		t.Fatal(err)
	}
	in.Name = "B"
	in.Opening.AmountMinor = "0"
	b, err := s.CreateAccount(in, "b")
	if err != nil {
		t.Fatal(err)
	}
	ti := ledger.TransferInput{SourceAccountID: a.AccountID, DestinationAccountID: b.AccountID, Currency: "PEN", AmountMinor: "100", EffectiveDate: "2026-01-02"}
	tr, err := s.Transfer(ti, "transfer")
	if err != nil {
		t.Fatal(err)
	}
	mi := ledger.MovementInput{Kind: "income", Currency: "PEN", AmountMinor: "10", EffectiveDate: "2026-01-03"}
	mv, err := s.RecordMovement(a.AccountID, mi, "income")
	if err != nil {
		t.Fatal(err)
	}
	var originalHash string
	if err := db.QueryRow(`SELECT payload_hash FROM idempotent_requests WHERE request_key='income'`).Scan(&originalHash); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	got, err := s.Transfer(ti, "transfer")
	if err != nil || got != tr {
		t.Fatal(got, err)
	}
	got, err = s.RecordMovement(a.AccountID, mi, "income")
	if err != nil || got != mv {
		t.Fatal(got, err)
	}
	var hash string
	if err := db.QueryRow(`SELECT payload_hash FROM idempotent_requests WHERE request_key='income'`).Scan(&hash); err != nil || hash != originalHash {
		t.Fatal(hash, err)
	}
	h, err := s.GlobalEvents(ledger.EventFilter{})
	if err != nil || len(h) != 4 {
		t.Fatal(h, err)
	}
	if _, err := s.Reverse(tr.EventID, ledger.CorrectionInput{Reason: "Error demo", EffectiveDate: "2026-01-02"}, "reverse"); err != nil {
		t.Fatal(err)
	}
	if n := scalarInt(t, db, `SELECT COUNT(*) FROM schema_migrations`); n != 11 {
		t.Fatal(n)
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
}

func TestTrackerDatabaseConstraintsAndAppendOnly(t *testing.T) {
	db := openTestDB(t, ":memory:")
	s := ledger.NewService(db)
	if _, err := s.ConfigureTimezone("UTC"); err != nil {
		t.Fatal(err)
	}
	in := ledger.CreateAccountInput{Name: "Caja", Currency: "PEN", Kind: "cash", Liquidity: "liquid"}
	in.Opening.AmountMinor, in.Opening.EffectiveDate = "100", "2026-01-01"
	a, err := s.CreateAccount(in, "account")
	if err != nil {
		t.Fatal(err)
	}
	adjusted, err := s.AdjustOpening(a.OpeningEventID, ledger.OpeningAdjustmentInput{CorrectionInput: ledger.CorrectionInput{Reason: "Error", EffectiveDate: "2026-01-01"}, Currency: "PEN", DeltaMinor: "20"}, "adjust")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateAccount(a.AccountID, ledger.AccountUpdate{Name: "Caja demo", Kind: "cash", Liquidity: "reserved"}, "edit"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"opening_adjustments", "account_metadata_versions"} {
		for _, query := range []string{`UPDATE ` + table + ` SET `, `DELETE FROM ` + table} {
			if strings.HasPrefix(query, "UPDATE") {
				if table == "opening_adjustments" {
					query += "event_id=event_id"
				} else {
					query += "name=name"
				}
			}
			requireConstraint(t, execError(db, query), "append-only")
		}
	}
	requireConstraint(t, execError(db, `INSERT INTO events(id,kind,occurred_at,created_at,effective_date,reason,reverses_event_id)
		VALUES('bad','reversal','2026-01-02','2026-01-02','2026-01-02','reason','`+a.OpeningEventID+`')`), "invalid reversal")
	requireConstraint(t, execError(db, `INSERT INTO events(id,kind,occurred_at,created_at,effective_date) VALUES('bad-adjust','adjustment','2026-01-02','2026-01-02','2026-01-02')`), "reason required")
	requireConstraint(t, execError(db, `INSERT INTO opening_adjustments VALUES('`+a.OpeningEventID+`','`+adjusted.EventID+`')`), "invalid opening correction")
	requireConstraint(t, execError(db, `INSERT INTO legs VALUES('fraction','`+adjusted.EventID+`','`+a.AccountID+`',0.5,'PEN','main')`), "integer money")
}

func execError(db *sql.DB, query string) error { _, err := db.Exec(query); return err }
