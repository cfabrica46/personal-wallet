-- New contracts leave the unused legacy rules/distributions/expected_incomes intact.
CREATE TABLE plan_collections (
 event_id TEXT PRIMARY KEY REFERENCES events(id),
 plan_id TEXT NOT NULL REFERENCES plans(id),
 version_id TEXT NOT NULL UNIQUE REFERENCES plan_versions(id),
 created_at TEXT NOT NULL
);
CREATE TABLE plan_collection_reversals (
 event_id TEXT PRIMARY KEY REFERENCES plan_collections(event_id),
 reversal_event_id TEXT NOT NULL UNIQUE REFERENCES events(id),
 version_id TEXT NOT NULL UNIQUE REFERENCES plan_versions(id)
);
CREATE INDEX plan_collection_lookup ON plan_collections(plan_id);
CREATE TRIGGER collection_no_update BEFORE UPDATE ON plan_collections BEGIN SELECT RAISE(ABORT,'collection is immutable'); END;
CREATE TRIGGER collection_no_delete BEFORE DELETE ON plan_collections BEGIN SELECT RAISE(ABORT,'collection is immutable'); END;
CREATE TRIGGER collection_reversal_no_update BEFORE UPDATE ON plan_collection_reversals BEGIN SELECT RAISE(ABORT,'collection correction is immutable'); END;
CREATE TRIGGER collection_reversal_no_delete BEFORE DELETE ON plan_collection_reversals BEGIN SELECT RAISE(ABORT,'collection correction is immutable'); END;

CREATE TABLE income_rules (
 id TEXT PRIMARY KEY REFERENCES planning_writes(id),
 currency TEXT NOT NULL CHECK(currency IN ('PEN','USD'))
);
CREATE TABLE income_rule_versions (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT NOT NULL UNIQUE REFERENCES planning_writes(id),
 rule_id TEXT NOT NULL REFERENCES income_rules(id),
 name TEXT NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 200),
 fund_id TEXT NOT NULL REFERENCES funds(id),
 kind TEXT NOT NULL CHECK(kind IN ('fixed','percent')),
 amount INTEGER,
 percent_bp INTEGER NOT NULL CHECK(percent_bp BETWEEN 0 AND 10000),
 priority INTEGER NOT NULL CHECK(typeof(priority)='integer' AND priority>=0),
 effective_from TEXT NOT NULL,
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
 created_at TEXT NOT NULL,
 UNIQUE(rule_id,effective_from),
 CHECK((kind='fixed' AND typeof(amount)='integer' AND amount>0 AND percent_bp=0)
    OR (kind='percent' AND amount IS NULL AND percent_bp>0))
);
CREATE INDEX income_rule_lookup ON income_rule_versions(rule_id,effective_from);
CREATE TRIGGER income_rule_no_update BEFORE UPDATE ON income_rules BEGIN SELECT RAISE(ABORT,'rule identity is immutable'); END;
CREATE TRIGGER income_rule_no_delete BEFORE DELETE ON income_rules BEGIN SELECT RAISE(ABORT,'rule identity is immutable'); END;
CREATE TRIGGER income_rule_version_no_update BEFORE UPDATE ON income_rule_versions BEGIN SELECT RAISE(ABORT,'rule history is immutable'); END;
CREATE TRIGGER income_rule_version_no_delete BEFORE DELETE ON income_rule_versions BEGIN SELECT RAISE(ABORT,'rule history is immutable'); END;

CREATE TABLE income_distributions (
 id TEXT PRIMARY KEY REFERENCES planning_writes(id),
 income_event_id TEXT NOT NULL UNIQUE REFERENCES events(id),
 snapshot TEXT NOT NULL CHECK(json_valid(snapshot)),
 created_at TEXT NOT NULL
);
CREATE TABLE income_distribution_lines (
 id TEXT PRIMARY KEY,
 distribution_id TEXT NOT NULL REFERENCES income_distributions(id),
 rule_version_id TEXT NOT NULL REFERENCES income_rule_versions(id),
 operation_id TEXT NOT NULL UNIQUE REFERENCES virtual_operations(id),
 fund_id TEXT NOT NULL REFERENCES funds(id),
 amount INTEGER NOT NULL CHECK(typeof(amount)='integer' AND amount>0),
 UNIQUE(distribution_id,rule_version_id)
);
CREATE TRIGGER income_distribution_no_update BEFORE UPDATE ON income_distributions BEGIN SELECT RAISE(ABORT,'distribution is immutable'); END;
CREATE TRIGGER income_distribution_no_delete BEFORE DELETE ON income_distributions BEGIN SELECT RAISE(ABORT,'distribution is immutable'); END;
CREATE TRIGGER income_distribution_line_no_update BEFORE UPDATE ON income_distribution_lines BEGIN SELECT RAISE(ABORT,'distribution line is immutable'); END;
CREATE TRIGGER income_distribution_line_no_delete BEFORE DELETE ON income_distribution_lines BEGIN SELECT RAISE(ABORT,'distribution line is immutable'); END;
