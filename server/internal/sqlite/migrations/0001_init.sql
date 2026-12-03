-- Personal Wallet schema v1. Append-only financial ledgers (ADR-0002).

CREATE TABLE accounts (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    currency   TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('checking','savings','cash','other')),
    liquidity  TEXT NOT NULL CHECK (liquidity IN ('liquid','reserved')),
    archived   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE events (
    id                TEXT PRIMARY KEY,
    kind              TEXT NOT NULL CHECK (kind IN ('opening','income','expense','transfer','conversion','adjustment','reversal')),
    occurred_at       TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    category_id       TEXT REFERENCES categories(id),
    idempotency_key   TEXT UNIQUE,
    reverses_event_id TEXT UNIQUE REFERENCES events(id),
    reason            TEXT NOT NULL DEFAULT ''
);

CREATE TABLE legs (
    id         TEXT PRIMARY KEY,
    event_id   TEXT NOT NULL REFERENCES events(id),
    account_id TEXT NOT NULL REFERENCES accounts(id),
    amount     INTEGER NOT NULL,
    currency   TEXT NOT NULL,
    role       TEXT NOT NULL CHECK (role IN ('main','source','destination','fee'))
);
CREATE INDEX idx_legs_account ON legs(account_id);
CREATE INDEX idx_legs_event ON legs(event_id);

CREATE TABLE fund_groups (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE funds (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL UNIQUE,
    currency             TEXT NOT NULL,
    group_id             TEXT REFERENCES fund_groups(id),
    monthly_contribution INTEGER,
    archived             INTEGER NOT NULL DEFAULT 0,
    created_at           TEXT NOT NULL
);

CREATE TABLE allocation_entries (
    id                  TEXT PRIMARY KEY,
    fund_id             TEXT NOT NULL REFERENCES funds(id),
    account_id          TEXT NOT NULL REFERENCES accounts(id),
    amount              INTEGER NOT NULL,
    kind                TEXT NOT NULL CHECK (kind IN ('manual','reallocation','expense','income_distribution','reversal')),
    event_id            TEXT REFERENCES events(id),
    counterpart_fund_id TEXT REFERENCES funds(id),
    note                TEXT NOT NULL DEFAULT '',
    occurred_at         TEXT NOT NULL,
    created_at          TEXT NOT NULL
);
CREATE INDEX idx_alloc_fund ON allocation_entries(fund_id);
CREATE INDEX idx_alloc_account ON allocation_entries(account_id);

CREATE TABLE categories (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    kind TEXT NOT NULL CHECK (kind IN ('expense','income'))
);

CREATE TABLE budgets (
    id          TEXT PRIMARY KEY,
    category_id TEXT NOT NULL REFERENCES categories(id),
    currency    TEXT NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    period_kind TEXT NOT NULL CHECK (period_kind IN ('monthly','weekly','weekend')),
    active      INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT NOT NULL
);
-- One active budget per (category, currency): avoids overlapping budgets.
CREATE UNIQUE INDEX idx_budget_unique_active ON budgets(category_id, currency) WHERE active = 1;

CREATE TABLE expected_incomes (
    id                TEXT PRIMARY KEY,
    description       TEXT NOT NULL,
    amount            INTEGER NOT NULL CHECK (amount > 0),
    currency          TEXT NOT NULL,
    account_id        TEXT NOT NULL REFERENCES accounts(id),
    expected_date     TEXT NOT NULL,
    status            TEXT NOT NULL CHECK (status IN ('expected','received','cancelled')),
    received_event_id TEXT REFERENCES events(id),
    created_at        TEXT NOT NULL
);

CREATE TABLE rules (
    id             TEXT PRIMARY KEY,
    lineage_id     TEXT NOT NULL,
    name           TEXT NOT NULL,
    fund_id        TEXT NOT NULL REFERENCES funds(id),
    kind           TEXT NOT NULL CHECK (kind IN ('fixed','percent')),
    amount         INTEGER,
    percent_bp     INTEGER,
    priority       INTEGER NOT NULL DEFAULT 100,
    currency       TEXT NOT NULL,
    effective_from TEXT NOT NULL,
    effective_to   TEXT,
    created_at     TEXT NOT NULL,
    CHECK ((kind = 'fixed' AND amount > 0 AND percent_bp IS NULL)
        OR (kind = 'percent' AND percent_bp > 0 AND percent_bp <= 10000 AND amount IS NULL))
);
CREATE INDEX idx_rules_lineage ON rules(lineage_id);

CREATE TABLE distributions (
    id              TEXT PRIMARY KEY,
    income_event_id TEXT NOT NULL UNIQUE REFERENCES events(id),
    created_at      TEXT NOT NULL
);

CREATE TABLE distribution_lines (
    id              TEXT PRIMARY KEY,
    distribution_id TEXT NOT NULL REFERENCES distributions(id),
    rule_id         TEXT REFERENCES rules(id),
    fund_id         TEXT NOT NULL REFERENCES funds(id),
    amount          INTEGER NOT NULL CHECK (amount > 0)
);

CREATE TABLE commitments (
    id                 TEXT PRIMARY KEY,
    description        TEXT NOT NULL,
    amount             INTEGER NOT NULL CHECK (amount > 0),
    currency           TEXT NOT NULL,
    due_date           TEXT NOT NULL,
    category_id        TEXT REFERENCES categories(id),
    fund_id            TEXT REFERENCES funds(id),
    status             TEXT NOT NULL CHECK (status IN ('pending','completed','cancelled')),
    completed_event_id TEXT REFERENCES events(id),
    note               TEXT NOT NULL DEFAULT '',
    created_at         TEXT NOT NULL
);

CREATE TABLE goals (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    fund_id       TEXT NOT NULL REFERENCES funds(id),
    target_amount INTEGER CHECK (target_amount IS NULL OR target_amount > 0),
    target_date   TEXT,
    status        TEXT NOT NULL CHECK (status IN ('active','completed','cancelled')),
    created_at    TEXT NOT NULL
);

CREATE TABLE reconciliations (
    id                  TEXT PRIMARY KEY,
    account_id          TEXT NOT NULL REFERENCES accounts(id),
    observed_balance    INTEGER NOT NULL,
    recorded_balance    INTEGER NOT NULL,
    observed_at         TEXT NOT NULL,
    status              TEXT NOT NULL CHECK (status IN ('open','resolved')),
    resolution          TEXT CHECK (resolution IN ('adjusted','explained')),
    adjustment_event_id TEXT REFERENCES events(id),
    note                TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL,
    resolved_at         TEXT
);

CREATE TABLE liquidity_buffers (
    currency TEXT PRIMARY KEY,
    amount   INTEGER NOT NULL DEFAULT 0 CHECK (amount >= 0)
);

CREATE TABLE settings (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    week_start INTEGER NOT NULL DEFAULT 1 CHECK (week_start BETWEEN 0 AND 6)
);
INSERT INTO settings (id, week_start) VALUES (1, 1);
