# ADR-0002 — Ledger model: typed events with linked legs + allocation ledger

Date: 2026-11-30 · Status: accepted

## Decision

**Actualización MVP-03.2 (2026-12-08):** por decisión aprobada del owner, los
fondos de gasto cierran al iniciar un nuevo ciclo manual, no al cambiar el mes.
Los dos libros se mantienen. El cierre guarda transferencias virtuales
inmutables y su vínculo al nuevo ciclo en la misma transacción/idempotencia.
`cycle_events` conserva atribuciones sin editar eventos ejecutados.
`wallet_order` fija el orden de hechos de igual fecha (incluidos timestamps
iguales); no sustituye la validación física al cierre diario ni afirma
solvencia intradía. Se preserva la proyección calendario legacy hasta la
primera apertura, sin reinterpretar balances históricos. Esta actualización
supersede la regla de cierres mensuales derivados del párrafo siguiente
únicamente desde la primera apertura manual. No hay tarea de fondo.

**Actualización MVP-02:** se conserva la separación de dos libros. La dimensión
virtual pasó del par (fondo, banco) al propósito por moneda. `virtual_operations`
registra ambos extremos de una distribución en una fila o enlaza un gasto
físico único. `allocation_entries` anteriores conservan su procedencia; su saldo
por propósito entra en la misma proyección. Los cierres mensuales son efectos
derivados del calendario, sin tarea de fondo ni escrituras al leer.
Esta decisión sustituye la atribución bancaria del punto 2 original.

Original decision (the bank attribution in point 2 is superseded above):
1. **Events + legs** (real money): every executed movement is an `event` row (kind, timestamps, idempotency key, reversal link) with 1..n `legs` (account, signed integer minor-unit amount, currency, role: main/source/destination/fee). Account balance = SUM(legs). Transfers and conversions are single events with multiple legs inserted in one SQLite transaction → atomicity by construction (I4).
2. **Allocation entries** (virtual money): signed deltas on (fund, account), optionally linked to the event that caused them (expense attribution, income distribution, reversal). Fund balance = SUM(entries); unassigned = account balance − Σ allocations, always derived (I2, I6).

Corrections are new `adjustment`/`reversal` events; rows are never updated or deleted (I7). Rules are versioned rows with effective dates and a shared lineage id; executed distributions snapshot their rule lines.

## Why not full double-entry
Double-entry would force synthetic counter-accounts (Income, Expense, FX gain/loss) and journal semantics the user does not think in. The intended replacement guarantee is multi-leg events written atomically, with invariant tests. Revisit only if a concrete correctness gap appears.

## Why not event sourcing
The event+leg tables already are the source of truth and are append-only; balances are derived by SUM. Formal event sourcing (projections, replay machinery) adds infrastructure without adding auditability at this scale.

## Consequences
- Balances are derived from signed entries; aggregates must preserve exact arithmetic. Caching can be added later without semantic change.
- Invariant checks (overdraft, over-allocation) run inside the same transaction that writes the event, using `BEGIN IMMEDIATE` to serialize writers.

## Transaction boundary

The driver defaults to deferred transactions. `sqlite.Open` configures `_txlock=immediate` on each connection, including migrations and transaction-scoped reads. This can reduce read concurrency; callers supplying another `*sql.DB` must configure equivalent locking. Triggers protect financial history and currency consistency but do not make arbitrary external SQL a financial API.
