ALTER TABLE funds ADD COLUMN purpose TEXT NOT NULL DEFAULT 'saving'
    CHECK (purpose IN ('saving','monthly','surplus'));
ALTER TABLE funds ADD COLUMN milestone INTEGER CHECK (milestone > 0);
-- Internal names are unique in the legacy schema. Display the system role
-- by its type, independently of any user-created fund named "Sobrante".
INSERT INTO funds(id,name,currency,purpose,created_at)
VALUES ('surplus_PEN','Sobrante · PEN ' || hex(randomblob(8)),'PEN','surplus',datetime('now')),
       ('surplus_USD','Sobrante · USD ' || hex(randomblob(8)),'USD','surplus',datetime('now'));
CREATE UNIQUE INDEX surplus_currency ON funds(currency) WHERE purpose='surplus';

-- A single immutable row describes both sides of an internal transfer.
-- NULL source/destination denotes unassigned; an expense has an event link.
CREATE TABLE virtual_operations (
    id TEXT PRIMARY KEY,
    source TEXT REFERENCES funds(id),
    destination TEXT REFERENCES funds(id),
    amount INTEGER NOT NULL CHECK (amount > 0),
    effective_date TEXT NOT NULL,
    created_at TEXT NOT NULL,
    event_id TEXT UNIQUE REFERENCES events(id),
    CHECK (source IS NOT destination),
    CHECK (event_id IS NULL OR (source IS NOT NULL AND destination IS NULL))
);
CREATE TRIGGER virtual_currency BEFORE INSERT ON virtual_operations
WHEN (SELECT currency FROM funds WHERE id=NEW.source) !=
     (SELECT currency FROM funds WHERE id=NEW.destination)
BEGIN SELECT RAISE(ABORT,'virtual currency mismatch'); END;
CREATE TRIGGER virtual_no_update BEFORE UPDATE ON virtual_operations
BEGIN SELECT RAISE(ABORT,'virtual history is append-only'); END;
CREATE TRIGGER virtual_no_delete BEFORE DELETE ON virtual_operations
BEGIN SELECT RAISE(ABORT,'virtual history is append-only'); END;
ALTER TABLE idempotent_requests ADD COLUMN operation_id TEXT REFERENCES virtual_operations(id);
