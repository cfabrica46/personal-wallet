# ADR-0001 — Stack and architecture

Date: 2026-11-30 · Status: accepted

## Decision
Target architecture: modular monolith with Go backend (`server/`) exposing a REST JSON API, SQLite persistence, React + TypeScript + Vite frontend (`web/`). Local execution, single user. The Go process serves the built frontend from the same origin.

## Choices and trade-offs
- **SQLite driver: `modernc.org/sqlite`** (pure Go). Avoids CGO toolchain friction for a local app. Recovery pins **v1.40.1** (requires Go 1.24; module/toolchain is Go 1.26.8), with `go.sum` and resolved transitive dependencies. Chosen as an explicit compatible release, not a claim of latest version or benchmark superiority. No ORM or vendored dependencies.
- **Routing: Go stdlib `net/http` (1.22+ method patterns)**. No framework; fewer dependencies, enough for this API surface.
- **No ORM**: hand-written SQL inside explicit transactions. Financial invariants are enforced where the data lives; an ORM would obscure transactional boundaries.
- **Migrations**: embedded ordered SQL files applied at startup with a `schema_migrations` table (~40 lines). No external tool.
- **Frontend**: React (Router optional for a single screen) + hand-rolled fetch client + custom CSS design system. No component library: the UI surface is modest and a library would dominate the dependency tree.
- **IDs**: `crypto/rand` hex strings generated in Go. No uuid dependency.

## Alternatives rejected
- Full double-entry ledger engine or event sourcing: see ADR-0002.
- Postgres: operational overhead for a local single-user app.
- Docker/K8s/AWS: explicitly out of scope.

Implementation guides: [backend](../../server/README.md) and [frontend](../../web/README.md).
