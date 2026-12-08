-- Do not reinterpret the unused legacy liquidity_buffers table.
CREATE TABLE liquidity_buffer_versions (
 sequence INTEGER PRIMARY KEY AUTOINCREMENT,
 id TEXT NOT NULL UNIQUE REFERENCES planning_writes(id),
 currency TEXT NOT NULL CHECK(currency IN ('PEN','USD')),
 amount INTEGER NOT NULL CHECK(typeof(amount)='integer' AND amount>=0),
 created_at TEXT NOT NULL
);
CREATE INDEX liquidity_buffer_lookup ON liquidity_buffer_versions(currency,sequence);
CREATE TRIGGER liquidity_buffer_no_update BEFORE UPDATE ON liquidity_buffer_versions BEGIN SELECT RAISE(ABORT,'buffer history is append-only'); END;
CREATE TRIGGER liquidity_buffer_no_delete BEFORE DELETE ON liquidity_buffer_versions BEGIN SELECT RAISE(ABORT,'buffer history is append-only'); END;
