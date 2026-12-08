-- Existing categories and uncategorized events keep their identifiers.
ALTER TABLE categories ADD COLUMN archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0,1));
CREATE TRIGGER category_no_delete BEFORE DELETE ON categories
BEGIN SELECT RAISE(ABORT,'archive categories instead'); END;
CREATE TRIGGER category_kind_immutable BEFORE UPDATE OF kind ON categories
WHEN NEW.kind != OLD.kind
BEGIN SELECT RAISE(ABORT,'category kind is immutable'); END;
CREATE TRIGGER category_no_reactivate BEFORE UPDATE OF archived ON categories
WHEN OLD.archived=1 AND NEW.archived=0
BEGIN SELECT RAISE(ABORT,'category is archived'); END;

-- Legacy budgets have no approved month semantics: preserve, never infer dates.
CREATE TABLE monthly_budget_versions (
    revision INTEGER PRIMARY KEY AUTOINCREMENT,
    id TEXT NOT NULL UNIQUE,
    category_id TEXT NOT NULL REFERENCES categories(id),
    currency TEXT NOT NULL CHECK (currency IN ('PEN','USD')),
    month TEXT NOT NULL CHECK (length(month)=7 AND month GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]' AND substr(month,6,2) BETWEEN '01' AND '12' AND substr(month,1,4) != '0000'),
    amount INTEGER NOT NULL CHECK (typeof(amount)='integer' AND amount>0),
    created_at TEXT NOT NULL
);
CREATE INDEX monthly_budget_lookup ON monthly_budget_versions(category_id,currency,month,revision);
CREATE TRIGGER monthly_budget_no_update BEFORE UPDATE ON monthly_budget_versions
BEGIN SELECT RAISE(ABORT,'budget history is append-only'); END;
CREATE TRIGGER monthly_budget_no_delete BEFORE DELETE ON monthly_budget_versions
BEGIN SELECT RAISE(ABORT,'budget history is append-only'); END;
ALTER TABLE idempotent_requests RENAME TO previous_requests;
CREATE TABLE idempotent_requests (
    request_key TEXT PRIMARY KEY,
    payload_hash TEXT NOT NULL,
    account_id TEXT REFERENCES accounts(id),
    event_id TEXT REFERENCES events(id),
    fund_id TEXT REFERENCES funds(id),
    entry_id TEXT REFERENCES allocation_entries(id),
    operation_id TEXT REFERENCES virtual_operations(id),
    category_id TEXT REFERENCES categories(id),
    budget_version_id TEXT REFERENCES monthly_budget_versions(id),
    CHECK (
      (account_id IS NOT NULL AND event_id IS NOT NULL AND fund_id IS NULL AND entry_id IS NULL AND category_id IS NULL AND budget_version_id IS NULL)
      OR (account_id IS NULL AND event_id IS NULL AND fund_id IS NOT NULL AND category_id IS NULL AND budget_version_id IS NULL)
      OR (account_id IS NULL AND event_id IS NULL AND fund_id IS NULL AND entry_id IS NULL AND operation_id IS NULL
          AND ((category_id IS NOT NULL AND budget_version_id IS NULL) OR (category_id IS NULL AND budget_version_id IS NOT NULL)))
    )
);
INSERT INTO idempotent_requests(request_key,payload_hash,account_id,event_id,fund_id,entry_id,operation_id)
SELECT request_key,payload_hash,account_id,event_id,fund_id,entry_id,operation_id FROM previous_requests;
DROP TABLE previous_requests;
