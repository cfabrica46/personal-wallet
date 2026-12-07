-- Keep one key namespace for both ledgers, with a typed, durable result.
ALTER TABLE idempotent_requests RENAME TO event_requests;
CREATE TABLE idempotent_requests (
    request_key TEXT PRIMARY KEY,
    payload_hash TEXT NOT NULL,
    account_id TEXT REFERENCES accounts(id),
    event_id TEXT REFERENCES events(id),
    fund_id TEXT REFERENCES funds(id),
    entry_id TEXT REFERENCES allocation_entries(id),
    CHECK (
        (account_id IS NOT NULL AND event_id IS NOT NULL AND fund_id IS NULL AND entry_id IS NULL)
        OR (account_id IS NULL AND event_id IS NULL AND fund_id IS NOT NULL)
    )
);
INSERT INTO idempotent_requests(request_key,payload_hash,account_id,event_id)
SELECT request_key,payload_hash,account_id,event_id FROM event_requests;
DROP TABLE event_requests;

CREATE TRIGGER allocation_currency BEFORE INSERT ON allocation_entries
WHEN (SELECT currency FROM accounts WHERE id=NEW.account_id)
  != (SELECT currency FROM funds WHERE id=NEW.fund_id)
BEGIN SELECT RAISE(ABORT, 'allocation currency mismatch'); END;
CREATE TRIGGER allocation_no_update BEFORE UPDATE ON allocation_entries
BEGIN SELECT RAISE(ABORT, 'allocation history is append-only'); END;
CREATE TRIGGER allocation_no_delete BEFORE DELETE ON allocation_entries
BEGIN SELECT RAISE(ABORT, 'allocation history is append-only'); END;
