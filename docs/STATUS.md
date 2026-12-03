# Current status

## Checkpoint — 2026-12-02

- **Milestone:** foundation recovery and approved playbook adoption; not MVP completion.
- **Approved scope:** harness/docs, explicit SQLite dependency, Go migration/constraint integration tests, localized memory isolation and transaction-lock corrections. No new financial operations.
- **Modality / C/U/R:** B design approved by owner, autonomous execution inside that increment; C2/U2/R2 (documentation + persistence configuration and integration). Learning objective: understand package boundaries, migrations and transaction/connection behavior.
- **Git:** `main`, no commits; repository files remain untracked, nothing staged. Initial commit proposed below, not authorized/executed.
- **Methodology adopted:** AGENTS supersedes whole-MVP autonomy with approved increments, A/B/C (B default), C/U/R, collaborative material decisions, learning/manual checkpoints, Documentation Impact Assessment, proportional DoD, semi-automatic Git and targeted context recovery. Playbook remains in root; financial spec remains primary.

## Verified baseline

- Go 1.26.8; `modernc.org/sqlite v1.40.1` explicitly pinned, transitive versions recorded in `go.mod`/`go.sum`. No vendoring.
- `money`: existing seven tests pass, including corrected AC4 rates. No financial code or expectations changed.
- `ledger`: existing helpers compile; no implemented financial mutations or package-local tests. SQLite integration tests exercise its real `InTx` helper.
- `sqlite`: embedded schema and Go migration mechanism verified with real driver, temporary files/private memory only. Ten integration test functions plus nine constraint subtests.
- No executable, API, frontend, financial workflows, export/import or backup mechanism. `go build ./...` verifies packages, not application readiness.

### Confirmed defects and localized corrections

- Red/green `TestOpenMemoryDatabasesAreIsolated`: original shared-memory DSN leaked settings between two `Open` calls. Removed shared cache; memory is private per physical connection. Pool retains one connection; closing/replacing it loses memory data by SQLite design.
- Red/green `TestLedgerTransactionAcquiresImmediateWriteLock`: original default BEGIN allowed a second handle to begin before any write. Driver documentation + deferred control test confirm the mismatch with ADR-0002. Added `_txlock=immediate` to both DSNs; second BEGIN now reports SQLITE_BUSY, commit/rollback release the reservation.
- Migration initialization/repetition, schema presence, failure rollback, close/reopen persistence, WAL on file databases, FK on replacement connections and representative CHECK/UNIQUE/FK constraints verified. No schema or financial policy changes.

## Actual commands and results

Executed from `server/` in this checkpoint:

| Command | Result |
|---|---|
| `go version` | `go1.26.8 darwin/arm64` |
| `go list -m -json modernc.org/sqlite@v1.40.1` | Version exists, Go requirement 1.24.0, compatible with current toolchain |
| `go get modernc.org/sqlite@v1.40.1` / `go mod tidy` | Success; dependency and checksums recorded |
| `go doc modernc.org/sqlite.Driver.Open` | Confirms deferred default and supported `_txlock=immediate` |
| `go test -count=1 -v ./internal/sqlite` | Initially failed the two regression tests above; passed after DSN corrections (before addition of rollback-release test) |
| `go test ./...` | PASS; ledger reports no package-local tests |
| `go build ./...` | PASS (packages only) |
| `go vet ./...` | PASS |
| `go test -race -count=1 -v ./...` | PASS: seven money tests + ten SQLite tests and nine constraint subtests; no races detected |
| `go test -count=10 ./internal/sqlite` | PASS over ten consecutive runs |
| `go mod verify` | All modules verified |
| `gofmt -w internal/sqlite/db.go internal/sqlite/db_test.go` | Applied formatting |
| `gofmt -l internal` | No output |

Git closure review: 18 untracked files, no staged/tracked changes, no ignored
artifacts reported. Whitespace checks against `/dev/null` passed for all 18
files (initial repository has no tracked diff); no staging or commit performed.

Tests do not prove financial operation atomicity/idempotent replay, crash durability,
process restart, backup/restore, production readiness or security completeness.

## Actionable pending work — not fixed in recovery

| Area / file | Existing evidence and next action |
|---|---|
| `money/money.go`: `Add`, `Sub`, `Neg` | Direct int64 arithmetic without overflow checks; agree error/range policy and add boundary regression tests before fixing. |
| `money/money.go`: `Format` | Negates signed minimum, which cannot become positive int64; add MinInt64 regression and choose safe formatting implementation. |
| `money/money.go`: `Parse` | Unconditionally removes commas (`"1,2"` becomes `"12"`); agree accepted input grammar, test invalid grouping/limits. |
| `money/money.go`: `PercentFloor`, `Rate` | Inputs not range/sign validated; negative rate half-even not covered by existing tests. Agree domains, rejection and rounding semantics before changes. |
| `ledger/ledger.go` + `sqlite/migrations/0001_init.sql` | Schema permits currency mismatch between leg/account and does not block history UPDATE/DELETE. Design enforcement and invariant tests collaboratively; no currency/immutability fix authorized here. |
| Accounts/opening, income/expenses/transfers/conversions, funds/allocations | Only schema/helpers exist. Require separately approved financial increments, not baseline-recovery completion. |

Paths above are relative to `server/internal/`. Evidence for money issues is source
inspection and recovery findings, not newly added failing financial tests.

## Owner validation, documentation and next increment

- **Automated verification:** complete for this foundation scope.
- **Learning / owner manual validation:** overview and reproducible scenarios prepared in README; owner execution, interactive onboarding and acceptance **pending**. Do not infer acceptance from agent tests.
- **Documentation Impact Assessment:** AGENTS, README, STATUS, ADR-0001/0002 and existing domain-discovery skill updated. No new domain spec, skills, agents or architecture/map templates; `docs/specs/domain.md` and root playbook unchanged. Adoption triggers are in README.
- **Next learning checkpoint:** walk `money` → ledger helpers → `sqlite.Open`/migrate, inspect lock/isolation tests and execute README commands together. Exit: owner can explain responsibility boundaries and observed test guarantees/limits.
- **Next development proposal, not authorization:** harden money in modality B (optionally owner-written regression test in C), C1/U2/R3. Agree overflow, input grammar and percentage/rate domains; selective TDD; preserve AC4. Accounts/opening come only after a separate approved design.

## Initial commit proposal — awaiting authorization

- Message: `chore: establish verified Go SQLite baseline and collaborative harness`
- Intended files: `.gitignore`, `AGENTS.md`, `AI_ENGINEERING_PLAYBOOK_V0.1.md`, `README.md`, `.agents/skills/domain-discovery/SKILL.md`, `docs/PRODUCT_CONTEXT.md`, `docs/STATUS.md`, `docs/specs/domain.md`, `docs/adr/0001-stack-and-architecture.md`, `docs/adr/0002-ledger-model.md`, `server/go.mod`, `server/go.sum`, `server/internal/money/money.go`, `server/internal/money/money_test.go`, `server/internal/ledger/ledger.go`, `server/internal/sqlite/db.go`, `server/internal/sqlite/db_test.go`, `server/internal/sqlite/migrations/0001_init.sql`.
- Exclusions: local databases/WAL/SHM, secrets, real data, logs, binaries, dependency caches/vendor/node_modules, empty directories. `go.mod`/`go.sum` are required manifests, not vendored dependency code.
- Validation: commands above; limitations and owner acceptance remain explicit. This commit would preserve a partial but compiling foundation, not an accepted financial application.
- No `git add`, commit or push executed.
