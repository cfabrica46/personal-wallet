-- Date-only financial semantics; existing timestamps remain audit evidence.
ALTER TABLE settings ADD COLUMN timezone TEXT;
ALTER TABLE events ADD COLUMN effective_date TEXT;
UPDATE events SET effective_date = substr(occurred_at, 1, 10);

CREATE TABLE idempotent_requests (
    request_key TEXT PRIMARY KEY,
    payload_hash TEXT NOT NULL,
    account_id TEXT NOT NULL REFERENCES accounts(id),
    opening_event_id TEXT NOT NULL REFERENCES events(id)
);

CREATE TRIGGER event_date_required BEFORE INSERT ON events
WHEN NEW.effective_date IS NULL OR length(NEW.effective_date) != 10
BEGIN SELECT RAISE(ABORT, 'effective_date required'); END;

CREATE TRIGGER leg_currency BEFORE INSERT ON legs
WHEN NEW.currency != (SELECT currency FROM accounts WHERE id=NEW.account_id)
BEGIN SELECT RAISE(ABORT, 'account currency mismatch'); END;

CREATE TRIGGER one_opening_per_account BEFORE INSERT ON legs
WHEN (SELECT kind FROM events WHERE id=NEW.event_id)='opening'
AND EXISTS (SELECT 1 FROM legs l JOIN events e ON e.id=l.event_id
            WHERE l.account_id=NEW.account_id AND e.kind='opening')
BEGIN SELECT RAISE(ABORT, 'opening already exists'); END;

CREATE TRIGGER events_no_update BEFORE UPDATE ON events
BEGIN SELECT RAISE(ABORT, 'financial history is append-only'); END;
CREATE TRIGGER events_no_delete BEFORE DELETE ON events
BEGIN SELECT RAISE(ABORT, 'financial history is append-only'); END;
CREATE TRIGGER legs_no_update BEFORE UPDATE ON legs
BEGIN SELECT RAISE(ABORT, 'financial history is append-only'); END;
CREATE TRIGGER legs_no_delete BEFORE DELETE ON legs
BEGIN SELECT RAISE(ABORT, 'financial history is append-only'); END;
CREATE TRIGGER account_currency_immutable BEFORE UPDATE OF currency ON accounts
WHEN NEW.currency != OLD.currency
BEGIN SELECT RAISE(ABORT, 'account currency is immutable'); END;
