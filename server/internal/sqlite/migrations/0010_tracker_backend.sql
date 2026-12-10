-- Extend, never rewrite, financial history or prior idempotency fingerprints.
CREATE TABLE opening_adjustments (
 event_id TEXT PRIMARY KEY REFERENCES events(id),
 opening_event_id TEXT NOT NULL REFERENCES events(id)
);
CREATE TRIGGER opening_adjustment_valid BEFORE INSERT ON opening_adjustments
WHEN (SELECT kind FROM events WHERE id=NEW.event_id)!='adjustment'
 OR (SELECT kind FROM events WHERE id=NEW.opening_event_id)!='opening'
BEGIN SELECT RAISE(ABORT,'invalid opening correction'); END;
CREATE TRIGGER opening_adjustment_no_update BEFORE UPDATE ON opening_adjustments BEGIN SELECT RAISE(ABORT,'correction history is append-only'); END;
CREATE TRIGGER opening_adjustment_no_delete BEFORE DELETE ON opening_adjustments BEGIN SELECT RAISE(ABORT,'correction history is append-only'); END;

CREATE TABLE account_metadata_versions (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT NOT NULL UNIQUE REFERENCES planning_writes(id),
 account_id TEXT NOT NULL REFERENCES accounts(id),
 name TEXT NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('checking','savings','cash','other')),
 liquidity TEXT NOT NULL CHECK(liquidity IN ('liquid','reserved')),
 archived INTEGER NOT NULL CHECK(archived IN (0,1)),
 created_at TEXT NOT NULL
);
CREATE TRIGGER account_metadata_no_update BEFORE UPDATE ON account_metadata_versions BEGIN SELECT RAISE(ABORT,'metadata history is append-only'); END;
CREATE TRIGGER account_metadata_no_delete BEFORE DELETE ON account_metadata_versions BEGIN SELECT RAISE(ABORT,'metadata history is append-only'); END;

-- The original payment remains immutable. The correction advances the plan
-- revision using the existing edit action; reads identify it as correction.
CREATE TABLE plan_payment_reversals (
 event_id TEXT PRIMARY KEY REFERENCES plan_payments(event_id),
 reversal_event_id TEXT NOT NULL UNIQUE REFERENCES events(id),
 version_id TEXT NOT NULL UNIQUE REFERENCES plan_versions(id)
);
CREATE TRIGGER payment_reversal_no_update BEFORE UPDATE ON plan_payment_reversals BEGIN SELECT RAISE(ABORT,'payment correction is append-only'); END;
CREATE TRIGGER payment_reversal_no_delete BEFORE DELETE ON plan_payment_reversals BEGIN SELECT RAISE(ABORT,'payment correction is append-only'); END;
CREATE TRIGGER reversal_valid BEFORE INSERT ON events
WHEN NEW.kind='reversal' AND (
 NEW.reverses_event_id IS NULL OR length(trim(NEW.reason))=0
 OR NOT EXISTS(SELECT 1 FROM events o WHERE o.id=NEW.reverses_event_id
  AND o.kind IN ('income','expense','transfer','conversion') AND o.effective_date<=NEW.effective_date))
BEGIN SELECT RAISE(ABORT,'invalid reversal'); END;
CREATE TRIGGER adjustment_reason BEFORE INSERT ON events
WHEN NEW.kind='adjustment' AND length(trim(NEW.reason))=0
BEGIN SELECT RAISE(ABORT,'adjustment reason required'); END;
CREATE TRIGGER leg_integer BEFORE INSERT ON legs
WHEN typeof(NEW.amount)!='integer'
BEGIN SELECT RAISE(ABORT,'integer money required'); END;

CREATE INDEX events_effective_lookup ON events(effective_date,id);
CREATE INDEX events_category_lookup ON events(category_id,effective_date);
CREATE INDEX opening_adjustment_lookup ON opening_adjustments(opening_event_id);
CREATE INDEX plan_account_lookup ON plan_versions(account_id,plan_id,sequence);
CREATE VIEW financial_effects AS
 SELECT e.id event_id,e.kind,e.effective_date,e.category_id,
        COALESCE(o.kind,e.kind) original_kind,l.account_id,l.currency,l.amount,l.role
 FROM events e JOIN legs l ON l.event_id=e.id
 LEFT JOIN events o ON o.id=e.reverses_event_id;
