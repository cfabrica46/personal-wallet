# ADR-0001 — Stack and architecture

Date: 2026-11-30 · Status: accepted

## Decision
Target architecture: modular monolith with Go backend (`server/`) exposing a REST JSON API, SQLite persistence, React + TypeScript + Vite frontend (`web/`). Local execution, single user. Serving a built frontend from the Go binary is planned, not implemented.

## Choices and trade-offs
- **SQLite driver: `modernc.org/sqlite`** (pure Go). Avoids CGO toolchain friction for a local app. Recovery pins **v1.40.1** (requires Go 1.24; module/toolchain is Go 1.26.8), with `go.sum` and resolved transitive dependencies. Chosen as an explicit compatible release, not a claim of latest version or benchmark superiority. No ORM or vendored dependencies.
- **Routing: Go stdlib `net/http` (1.22+ method patterns)**. No framework; fewer dependencies, enough for this API surface.
- **No ORM**: hand-written SQL inside explicit transactions. Financial invariants are enforced where the data lives; an ORM would obscure transactional boundaries.
- **Migrations**: embedded ordered SQL files applied at startup with a `schema_migrations` table (~40 lines). No external tool.
- **Frontend**: React Router + hand-rolled fetch client + custom CSS design system. No component library: the UI surface is modest and a library would dominate the dependency tree.
- **IDs**: `crypto/rand` hex strings generated in Go. No uuid dependency.

## Alternatives rejected
- Full double-entry ledger engine or event sourcing: see ADR-0002.
- Postgres: operational overhead for a local single-user app.
- Docker/K8s/AWS: explicitly out of scope.

## Implementation evidence — 2026-12-02
- Implemented: partial `money` and `ledger` packages, embedded SQL schema and Go migration mechanism. Integration tests use the real Go driver with private memory or temporary files.
- Verified by `internal/sqlite/db_test.go`: schema initialization, repeated migration, close/reopen persistence, migration rollback on failure, representative existing constraints, foreign keys on replacement connections and transaction lock behavior.
- `:memory:` uses private connection-local storage with one retained pooled connection. Separate `Open` calls are isolated. Closing/replacing that physical connection loses its in-memory data; do not change pool lifetime settings for memory databases.
- At the recovery checkpoint REST API/routing, executable, frontend and static serving were not implemented. Schema tables do not imply implemented modules. Recovery tests are not financial operation acceptance tests, backup/restore tests, or proof of crash durability.

## First executable path — 2026-12-03
- Implemented: stdlib REST handlers, `cmd/wallet`, React 19/Vite 8 frontend and same-origin production static serving. TypeScript 5.9, CSS without UI framework; no router dependency needed for this single-screen path. React Router remains an option, not a prerequisite.
- JSON money uses canonical minor-unit strings; SQLite/Go retain int64. Frontend conversion/display use BigInt; no floating arithmetic or user amounts in business constants.
- Real-browser tests use Playwright/Chromium with an actual temporary Go process/SQLite DB; restart and lost-response replay are exercised. Versions are pinned/resolved by package-lock; no global frontend tooling is required.
- [Implemented architecture](../ARCHITECTURE.md) documents this path, not future Tracker capabilities.
