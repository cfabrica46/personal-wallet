-- Legacy planning tables remain untouched; they never exposed these contracts.
CREATE TABLE plans (
 id TEXT PRIMARY KEY REFERENCES planning_writes(id),
 kind TEXT NOT NULL CHECK(kind IN ('commitment','expected_income')),
 currency TEXT NOT NULL CHECK(currency IN ('PEN','USD'))
);
CREATE TABLE plan_versions (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT NOT NULL UNIQUE REFERENCES planning_writes(id),
 plan_id TEXT NOT NULL REFERENCES plans(id),
 description TEXT NOT NULL CHECK(length(trim(description)) BETWEEN 1 AND 200),
 amount INTEGER NOT NULL CHECK(typeof(amount)='integer' AND amount>0),
 date TEXT NOT NULL,
 category_id TEXT REFERENCES categories(id),
 fund_id TEXT REFERENCES funds(id),
 account_id TEXT REFERENCES accounts(id),
 cancelled INTEGER NOT NULL CHECK(cancelled IN (0,1)),
 action TEXT NOT NULL CHECK(action IN ('create','edit','cancel','payment')),
 created_at TEXT NOT NULL
);
CREATE INDEX plan_version_lookup ON plan_versions(plan_id,sequence);
CREATE TABLE plan_payments (
 event_id TEXT PRIMARY KEY REFERENCES events(id),
 plan_id TEXT NOT NULL REFERENCES plans(id),
 version_id TEXT NOT NULL UNIQUE REFERENCES plan_versions(id),
 created_at TEXT NOT NULL
);
CREATE TRIGGER plan_no_update BEFORE UPDATE ON plans BEGIN SELECT RAISE(ABORT,'plan identity is immutable'); END;
CREATE TRIGGER plan_no_delete BEFORE DELETE ON plans BEGIN SELECT RAISE(ABORT,'plan history is append-only'); END;
CREATE TRIGGER plan_version_no_update BEFORE UPDATE ON plan_versions BEGIN SELECT RAISE(ABORT,'plan history is append-only'); END;
CREATE TRIGGER plan_version_no_delete BEFORE DELETE ON plan_versions BEGIN SELECT RAISE(ABORT,'plan history is append-only'); END;
CREATE TRIGGER plan_payment_no_update BEFORE UPDATE ON plan_payments BEGIN SELECT RAISE(ABORT,'payment link is immutable'); END;
CREATE TRIGGER plan_payment_no_delete BEFORE DELETE ON plan_payments BEGIN SELECT RAISE(ABORT,'payment link is immutable'); END;
