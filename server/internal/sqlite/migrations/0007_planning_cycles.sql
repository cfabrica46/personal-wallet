CREATE TABLE planning_writes(id TEXT PRIMARY KEY);
CREATE TABLE budget_cycles (
 id TEXT PRIMARY KEY REFERENCES planning_writes(id),
 name TEXT NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100),
 start_date TEXT NOT NULL,
 started_at TEXT NOT NULL,
 previous_id TEXT UNIQUE REFERENCES budget_cycles(id)
);
CREATE UNIQUE INDEX first_budget_cycle ON budget_cycles((1)) WHERE previous_id IS NULL;
CREATE TABLE cycle_events (
 event_id TEXT PRIMARY KEY REFERENCES events(id),
 cycle_id TEXT NOT NULL REFERENCES budget_cycles(id)
);
CREATE TABLE planning_calendars (
 revision INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT NOT NULL UNIQUE REFERENCES planning_writes(id),
 week_start INTEGER NOT NULL CHECK(week_start BETWEEN 0 AND 6),
 weekend_start INTEGER NOT NULL CHECK(weekend_start BETWEEN 0 AND 6),
 weekend_end INTEGER NOT NULL CHECK(weekend_end BETWEEN 0 AND 6)
);
CREATE TABLE period_budget_versions (
 revision INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT NOT NULL UNIQUE REFERENCES planning_writes(id),
 cycle_id TEXT NOT NULL REFERENCES budget_cycles(id),
 category_id TEXT NOT NULL REFERENCES categories(id),
 currency TEXT NOT NULL CHECK(currency IN ('PEN','USD')),
 kind TEXT NOT NULL CHECK(kind IN ('cycle','weekly','weekend')),
 start_date TEXT NOT NULL,
 end_date TEXT NOT NULL,
 calendar_id TEXT REFERENCES planning_calendars(id),
 amount INTEGER NOT NULL CHECK(typeof(amount)='integer' AND amount>0),
 created_at TEXT NOT NULL
);
CREATE INDEX period_budget_lookup ON period_budget_versions(cycle_id,currency,kind,start_date,end_date);
CREATE TABLE cycle_rollovers (
 operation_id TEXT PRIMARY KEY REFERENCES virtual_operations(id),
 cycle_id TEXT NOT NULL REFERENCES budget_cycles(id)
);
-- Stable ordering for same-date virtual operations, including equal timestamps.
CREATE TABLE wallet_order (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 kind TEXT NOT NULL,
 item_id TEXT NOT NULL,
 UNIQUE(kind,item_id)
);
INSERT INTO wallet_order(kind,item_id)
SELECT kind,id FROM (
 SELECT 'physical' kind,l.id,e.created_at stamp FROM legs l JOIN events e ON e.id=l.event_id
 UNION ALL SELECT 'virtual',id,created_at FROM virtual_operations
 UNION ALL SELECT 'legacy',id,created_at FROM allocation_entries
) ORDER BY stamp,id;
CREATE TRIGGER wallet_order_physical AFTER INSERT ON legs
BEGIN INSERT INTO wallet_order(kind,item_id) VALUES('physical',NEW.id); END;
CREATE TRIGGER wallet_order_virtual AFTER INSERT ON virtual_operations
BEGIN INSERT INTO wallet_order(kind,item_id) VALUES('virtual',NEW.id); END;
CREATE TRIGGER wallet_order_legacy AFTER INSERT ON allocation_entries
BEGIN INSERT INTO wallet_order(kind,item_id) VALUES('legacy',NEW.id); END;
CREATE TRIGGER wallet_order_no_update BEFORE UPDATE ON wallet_order BEGIN SELECT RAISE(ABORT,'wallet order is immutable'); END;
CREATE TRIGGER wallet_order_no_delete BEFORE DELETE ON wallet_order BEGIN SELECT RAISE(ABORT,'wallet order is immutable'); END;
CREATE TRIGGER cycle_no_update BEFORE UPDATE ON budget_cycles BEGIN SELECT RAISE(ABORT,'cycle history is append-only'); END;
CREATE TRIGGER cycle_no_delete BEFORE DELETE ON budget_cycles BEGIN SELECT RAISE(ABORT,'cycle history is append-only'); END;
CREATE TRIGGER cycle_event_no_update BEFORE UPDATE ON cycle_events BEGIN SELECT RAISE(ABORT,'cycle attribution is immutable'); END;
CREATE TRIGGER cycle_event_no_delete BEFORE DELETE ON cycle_events BEGIN SELECT RAISE(ABORT,'cycle attribution is immutable'); END;
CREATE TRIGGER calendar_no_update BEFORE UPDATE ON planning_calendars BEGIN SELECT RAISE(ABORT,'calendar history is append-only'); END;
CREATE TRIGGER calendar_no_delete BEFORE DELETE ON planning_calendars BEGIN SELECT RAISE(ABORT,'calendar history is append-only'); END;
CREATE TRIGGER period_budget_no_update BEFORE UPDATE ON period_budget_versions BEGIN SELECT RAISE(ABORT,'budget history is append-only'); END;
CREATE TRIGGER period_budget_no_delete BEFORE DELETE ON period_budget_versions BEGIN SELECT RAISE(ABORT,'budget history is append-only'); END;
CREATE TRIGGER rollover_no_update BEFORE UPDATE ON cycle_rollovers BEGIN SELECT RAISE(ABORT,'rollover history is append-only'); END;
CREATE TRIGGER rollover_no_delete BEFORE DELETE ON cycle_rollovers BEGIN SELECT RAISE(ABORT,'rollover history is append-only'); END;
ALTER TABLE idempotent_requests RENAME TO previous_requests;
CREATE TABLE idempotent_requests (
 request_key TEXT PRIMARY KEY, payload_hash TEXT NOT NULL,
 account_id TEXT REFERENCES accounts(id), event_id TEXT REFERENCES events(id),
 fund_id TEXT REFERENCES funds(id), entry_id TEXT REFERENCES allocation_entries(id),
 operation_id TEXT REFERENCES virtual_operations(id), category_id TEXT REFERENCES categories(id),
 budget_version_id TEXT REFERENCES monthly_budget_versions(id),
 planning_id TEXT REFERENCES planning_writes(id),
 CHECK (
  (planning_id IS NULL AND (
   (account_id IS NOT NULL AND event_id IS NOT NULL AND fund_id IS NULL AND entry_id IS NULL AND category_id IS NULL AND budget_version_id IS NULL)
   OR (account_id IS NULL AND event_id IS NULL AND fund_id IS NOT NULL AND category_id IS NULL AND budget_version_id IS NULL)
   OR (account_id IS NULL AND event_id IS NULL AND fund_id IS NULL AND entry_id IS NULL AND operation_id IS NULL
    AND ((category_id IS NOT NULL AND budget_version_id IS NULL) OR (category_id IS NULL AND budget_version_id IS NOT NULL)))))
  OR (planning_id IS NOT NULL AND account_id IS NULL AND event_id IS NULL AND fund_id IS NULL AND entry_id IS NULL AND operation_id IS NULL AND category_id IS NULL AND budget_version_id IS NULL)
 )
);
INSERT INTO idempotent_requests(request_key,payload_hash,account_id,event_id,fund_id,entry_id,operation_id,category_id,budget_version_id)
SELECT request_key,payload_hash,account_id,event_id,fund_id,entry_id,operation_id,category_id,budget_version_id FROM previous_requests;
DROP TABLE previous_requests;
