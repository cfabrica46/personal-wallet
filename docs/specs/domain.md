# Personal Wallet — Domain specification

Status: maintained global financial specification. Core decisions were approved in the 2026-11-30 session; account lifecycle and temporal correction policies below were approved during specification alignment (2026-12-02). Approval of these policies is not implementation evidence or authorization to implement code.

Scope and priorities: [MVP](mvp.md). First vertical delivery: [Financial Tracker](financial-tracker.md). Architecture choices remain in `docs/adr/`. Sections explicitly marked provisional retain earlier interpretations for discussion, not permission to implement unresolved business policy.

## 1. Vocabulary
- **Account**: real location of money (bank, cash). Has exactly one currency (PEN or USD), a kind (checking, savings, cash, other) and a liquidity class (`liquid` | `reserved`).
- **Virtual account / fund**: a purpose for money in one currency, independent of the physical account holding it. Savings persist; spending accounts send their remainder to the currency's virtual surplus account when the next manual budget cycle starts. Calendar rollover is retained only before the first manual cycle, preserving legacy history. See [Patrimonial Wallet](patrimonial-wallet.md).
- **Fund group**: configurable classification of funds.
- **Event (movement)**: executed financial fact. Kinds: `opening`, `income`, `expense`, `transfer`, `conversion`, `adjustment`, `reversal`. Composed of one or more **legs** (account, signed amount, currency, role).
- **Allocation**: change of purpose within one currency. Does not move physical money. Unassigned is a derived amount, not the surplus account.
- **Budget**: spending limit per category and period. Not an asset.
- **Budget cycle**: manually opened planning period, independent of receiving income
  and calendar months. Opening the next closes the previous one; financial dates
  and immutable cycle attribution are distinct dimensions.
- **Commitment**: unpaid obligation. Never affects balances until executed.
- **Expected income**: planned income; becomes an `income` event when received.
- **Rule**: versioned income-distribution instruction with effective dates.
- **Reconciliation**: comparison of recorded balance vs observed balance, with explicit resolution.
- **Goal**: optional target amount/date linked to a fund.

## 2. Money and rounding (I1)
- Amounts are integers in minor units (céntimos / cents). PEN and USD both have exponent 2.
- Every amount carries an explicit currency. Arithmetic across currencies is rejected.
- Derived rates are computed from recorded integer amounts, never the reverse. Rates are display values rounded half-even to 4 decimal places; they are not stored as money.
- Percentage distribution amounts round **down** (floor) to the minor unit; any remainder stays unassigned.

## 3. Invariants
- **I1 — Exact money**: as §2.
- **I2 — Conservation per currency**: `unassigned = Σ physical balances − Σ virtual balances` within one currency. Ordinary operations preserve nonnegative physical balances, virtual balances and unassigned at each daily close. Never add the physical and virtual views together.
- **I3 — Only executed counts**: pending/expected/commitments/goals never change recorded balances.
- **I4 — Uniqueness and atomicity**: each executed event is recorded exactly once (idempotency keys on mutating movement operations). Transfers and conversions are atomic multi-leg events: all legs persist or none.
- **I5 — Conversion correctness**: a conversion debits the source account `amount_src + fee_src` (fee in source currency, recorded as a separate leg) and credits the destination account `amount_dst` in the destination currency. The transaction rate is `amount_dst / amount_src` (e.g., 740.00 PEN / 200.00 USD = 3.7000 PEN/USD) and the all-in effective rate is `amount_dst / (amount_src + fee_src)` (740.00 / 202.00 ≈ 3.6634 PEN/USD). Both are derived for display; no cross-currency addition ever occurs. The credited amount is **not** ordinary income; the fee stays separately identifiable.
- **I6 — Allocations conserve wealth**: allocation and reallocation entries never change any account balance or currency total.
- **I7 — Append-only history**: corrections are `adjustment` or `reversal` events linked to their cause. Executed events are never edited or deleted. Rule changes create new versions with effective dates; executed distributions keep the rule snapshot that produced them.
- **I8 — Honest reconciliation**: discrepancies are displayed, never auto-explained. Resolution is an explicit auditable adjustment or an explicit "explained" note.
- **I9 — No hardcoded user data**: no user amounts, names, priorities or dates in business logic.

## 4. Operation semantics
- **Opening balance**: special `opening` event with one zero-or-positive leg and an explicit effective date. Exactly one per account, including accounts opened at zero. It establishes the starting snapshot, not income. Corrections append a linked adjustment with a mandatory reason; never overwrite the opening event.
- **Income**: one positive leg into an account. Optional category.
- **Expense**: one negative physical leg, funded by global unassigned (default) or a linked debit to a same-currency virtual account. Both the paying account and funding source must cover it.
- **Transfer**: two physical legs, same currency, different accounts. Requires sufficient physical balance at source; no virtual purpose changes.
- **Conversion**: per I5. Source amount and fee require physical coverage and sufficient unassigned in the source currency.
- **Adjustment**: single signed leg created from reconciliation (or manual correction) with mandatory reason. Adjustments may expose an over-allocated state (`unassigned < 0`), which the UI must surface as a warning — hiding reality is worse than a red flag. Negative adjustments may not overdraw the account below zero.
- **Reversal**: new corrective event with mirrored legs (and mirrored linked allocation entries), linked via `reverses_event_id`, mandatory reason and explicit effective date. An event can be reversed at most once; reversals cannot be reversed. Rejected if it would overdraw an account or a fund (resolve via reallocation first). Temporal reporting follows §4b; a real refund is not a corrective reversal.
- **MVP-01 backend correction contract, approved 2026-12-08:** full reversals
  cover income/expense/transfer/conversion, including source fees; opening uses
  a linked nonzero signed adjustment instead. No reversal of adjustments.
  Reasons are free text, trimmed, 1–500 characters; correction effective date
  cannot precede its original or exceed financial today. All affected openings
  and subsequent physical daily closes still apply.
- A linked payment in an open commitment can be corrected atomically: retain
  original payment and reversal, decrease execution, restore remaining and advance
  revision. Reversals of payments in completed/cancelled commitments are blocked;
  reopening these plans is not approved. A reversed expense cannot be newly linked.
  See [backend contract](tracker-backend.md).
- **Allocation / reallocation**: use the currency's unassigned or a virtual account. Reject insufficient source balance. Cycle remainder stays reserved in Sobrante until spent or explicitly redistributed.

### 4a. Account lifecycle — approved
- An account's currency is immutable. Editing metadata must not rewrite executed amounts, dates or references.
- Archive a physical account only when its current balance is zero and there are no pending references (including planned operations). Virtual balances are independent of the archived bank. Archiving preserves all history and blocks new financial movements.
- Archived accounts remain represented in historical reports; archiving must never remove wealth or past activity from totals.
- Archived physical accounts also reject new corrective events in MVP-01.

### 4b. Effective dates, backdating and corrections — approved
- Keep the financial **effective date** distinct from the immutable **registration timestamp**. Financial day/period boundaries use an explicit configurable reporting timezone; do not infer it from currency.
- Executed events cannot have future effective dates relative to the reporting timezone. Future plans belong to expected/planned data, not the executed ledger.
- Backdating is permitted from the account's opening effective date. Ordinary operations must preserve non-negative balances at every affected **daily close**, not only at the current balance. Check all affected accounts atomically. With date-only input, do not invent an intraday order or claim intraday solvency.
- Opening corrections and reversals must also respect the supported account-balance policy; auditable corrections are not an overdraft bypass. Reconciliation observations remain distinct from executed adjustments.
- Corrective reversals use an explicit effective date and retain their actual registration timestamp. Period reporting applies both the original and its corrective effect by their respective effective dates, rather than silently excluding every reversed original.
- A backdated correction may restate an earlier period. The original, correction, link, reason and registration timestamps remain inspectable; append-only history does not mean reports can never be recalculated.
- A **real refund** represents newly received money on its actual effective date, linked to the expense. It does not invalidate the original expense and must not be classified as ordinary income. Refund execution is outside the first delivery; its feature contract remains deferred.

## 5. Income distribution — backend contract approved 2026-12-08
- Expected incomes remain plans. Partial collection creates one ordinary income
  and link atomically, or links an existing whole income to one expected plan.
  No overcollection: explicitly edit the planned total first. The remainder
  retains its planned date; explicit expected account must match. Currency/type
  are immutable. Cancellation closes only the remainder, preserving execution.
- Any ordinary, unreversed income, planned or extraordinary, can have one
  confirmed distribution. Openings/conversions are not income. Collection does
  not allocate purpose or open a cycle.
- Use rules effective on the income's financial date, same currency only.
  Fixed rules consume the income first, ascending priority, partially funded
  if insufficient. Percent rules all use the **same base remaining after all
  fixed rules**, never a successive base. Priorities must be unique among active
  rules of a currency; active percentages sum to at most 10000 basis points.
  Floor each amount; residual stays unassigned. 100/20/50%/50% = 20/40/40.
- Versions are append-only with strictly increasing start dates per lineage;
  ranges are derived [from,next from). Explicit backdating relative to today
  is supported, insertion before an existing version is not. Deactivation is
  an inactive version. Observed revisions prevent lost updates.
- Preview is read-only, including simulated contributions through the existing
  daily-close projection. It shows zero-funded lines, bases, versions, rounding
  remainder and coverage status. A digest binds its financial snapshot, not
  authentication or idempotency. Confirm recalculates under the transaction
  lock; changes require a fresh preview, never silent alteration.
- Contributions use the income date and existing virtual operations. All
  historical closes must remain covered, not just today's unassigned balance.
  No automatic scaling to available funds or second distribution of a remainder.
  Wealth remains physical only; purposes stay global per currency.
- Confirmed snapshot and positive lines/operation links persist atomically with
  the durable result. Zero lines stay in the snapshot, not as zero operations.
  Rule changes never recalculate executed distributions.
- Open partial collections can be reversed atomically with their plan revision;
  closed expected plans cannot reopen. Income with a confirmed distribution
  (including legacy distributions) cannot be reversed in this increment.
  No automatic release or deletion of contributions. See the
  [feature contract](income-distribution.md).

## 6. Budgets and liquidity — feature details provisional
- **03.3 approved, 2026-12-08:** commitments and expected-income plans never
  reserve money or affect balances. Open plans have auditable revisions;
  currency/type are immutable. Commitment payments may be partial and link a
  whole expense to exactly one commitment, or create and link it atomically.
  Linking an existing expense never changes financial history or balances.
  Payments cannot exceed the remaining obligation; changing the total cannot
  reduce it below execution. Each mutation checks the observed revision.
  Cancelling closes only the remainder and preserves executed payments.
  Completed/cancelled plans cannot reopen in this increment. Expected-income
  collection uses MVP-04.1 on the same plan identity (§5). See the
  [03.3 contract](budget-liquidity.md#033--contrato-aprobado-2026-12-08).
- **03.1 approved, 2026-12-08:** monthly budgets are explicit per category,
  currency and calendar month, without automatic recurrence. Limit changes append
  inspectable versions; the latest version applies to the selected month only.
  No limit means unbudgeted consumption, not zero. Excess is a warning with
  negative remaining, never a budget-based execution block; solvency still applies.
  Categories are optional for new expenses, shared across currencies; renaming
  changes display metadata, never executed references. Archiving preserves
  history/reports and blocks new uses; no deletion or reactivation in 03.1.
  See [feature contract](budget-liquidity.md#031--contrato-aprobado-2026-12-08).
- **03.2 approved, 2026-12-08:** a manual cycle is global, with amounts and reports
  always separate by currency. Income never opens it. Starting another cycle
  atomically transfers remaining spending-fund balances to each currency's
  surplus; savings, physical wealth and unassigned are preserved. There is no
  separate close action or automatic conversion/distribution.
- Movements keep their cycle attribution when another opens, even on the same
  day. Date-only backdated input can explicitly choose a compatible cycle;
  otherwise use the latest cycle whose start day is not after the effective day.
  Pre-cycle history is not retroactively attributed. Manual closure entries are
  immutable; reject backdating that would invalidate their coverage.
- Cycle, weekly and weekend controls may coexist, without adding their
  consumption together. Weeks start on a configured weekday; weekends are
  configured consecutive inclusive weekdays. Saved controls retain full date
  intervals and calendar versions across month/year boundaries. Limits are
  explicit and versioned, not recurring. Distinct overlapping intervals of the
  same kind/category/currency/cycle are rejected.
- Calendar-month reporting/budgets from 03.1 remain separate. A new cycle is
  opened today in the reporting timezone; initial activation preserves earlier
  legacy calendar closures and current balances. See the [03.2 contract](budget-liquidity.md).
- Spending reports must preserve original expenses and apply corrective effects by their effective dates (§4b). The previous blanket exclusion of reversed expenses is superseded; precise budget-period behavior belongs in its feature spec.
- **BL-04 backend approved, 2026-12-08:** month/week/weekend apply each effect
  on its own effective date; a reversal takes the automatically compatible cycle
  for that date, without changing original cycle attribution. Negative corrective
  consumption remains visible; no fee or conversion principal is ordinary spending.
- **03.4 approved, 2026-12-08:** per currency, available = liquid physical
  balances − all virtual balances − (included pending obligations − fund
  coverage) − buffer. Negative results remain deficits. Reserved physical
  accounts are excluded; all purposes, including surplus, remain protected.
  This conservative mixed-account estimate can understate capacity; never
  attribute global purposes or unassigned to a bank.
- Horizon is the earliest open expected-income date today or later, inclusive;
  include overdue commitments. Without one include all pending commitments.
  Overdue expected incomes warn but do not set the horizon; expected amounts
  never enter recorded liquidity. Only open plan remainders participate.
- Fund coverage is consumed once across commitments explicitly referencing it,
  oldest due first then persisted creation order. Partial coverage never excludes
  an entire obligation. Purpose coverage does not guarantee physical solvency.
  Buffer is nonnegative, per currency, initially zero, versioned and not a real
  allocation. See [03.4 contract](budget-liquidity.md#034--contrato-aprobado-2026-12-08).

## 7. Reconciliation workflow
1. Record the observed balance of an account at a timestamp; the system snapshots the recorded balance and shows the difference.
2. An open reconciliation is resolved explicitly: either an auditable `adjustment` event for the difference (with reason) or marking it `explained` with a note (e.g., the missing expense was then recorded manually).
3. Double-count protection: if an observed balance already includes a purchase, resolving via adjustment aligns the record; the UI warns that subsequently recording that same purchase would deduct it twice. No movement is ever inferred automatically.

Checkpoint/as-of comparison, stale observations, evidence required for explained resolution and negative observations remain pending collaborative design. AC9 describes explicit workflow/warning, not automatic recognition of the same purchase.

## 8. Acceptance cases (synthetic)
| # | Given | When | Then |
|---|---|---|---|
| AC1 | New account "Banco-PEN" | Opening balance 2,500.00 PEN | Balance = 2,500.00 PEN; exactly one opening event |
| AC2 | Balance 2,500.00 PEN | Expense 180.50 PEN "groceries" | Balance = 2,319.50 PEN; system PEN total drops exactly 180.50 |
| AC3 | Accounts A (1,000 PEN), B (500 PEN) | Transfer 300 PEN A→B fails mid-write | No leg persists; A=1,000, B=500; successful retry creates exactly one linked pair |
| AC4 | USD account 1,000.00; PEN account 0 | Conversion: 200.00 USD out, 740.00 PEN in, fee 2.00 USD | USD = 798.00 (202.00 debited incl. fee); PEN = 740.00; tx rate 3.7000 PEN/USD; all-in rate ≈ 3.6634 PEN/USD; fee visible as separate leg; no income recorded |
| AC5 | USD account 1,000 with fund A=400, fund B=600 | Reallocate 100 A→B | A=300, B=700, unassigned=0, account still 1,000 |
| AC6 | Recorded 2,319.50 PEN | Observed 2,300.00 PEN | Difference −19.50 shown; no expense created; explicit adjustment with reason resolves it |
| AC7 | Account 1,000 USD fully allocated | Allocate 50 more | Rejected with explicit error |
| AC8 | Expense 180.50 PEN submitted with idempotency key | Client retries same request | Exactly one event exists |
| AC9 | Purchase already reflected in observed balance | Reconciliation resolved via adjustment | Recording the purchase again is warned against; nothing is deducted twice automatically |
| AC10 | Rule "30% of salary → fund A" executed in month 1 | Rule changed to 40% effective month 2 | Month-1 contribution unchanged; month 2 uses 40%; both versions queryable |
| AC11 | New PEN account | Open at zero on explicit date D | Exactly one zero opening event; balance and ordinary income both zero |
| AC12 | Account balance positive, or pending references exist | Attempt archive | Rejected; balance and history unchanged. With zero balance and no pending references, archive succeeds and new movements are blocked |
| AC13 | Opening 100 PEN on D1; income 200 on D3 | Record expense 150 effective D2 | Rejected: D2 close would be −50 despite a sufficient current balance. No partial event persists |
| AC14 | Expense 100 PEN effective in period M1 | Record corrective reversal now, effective in M1 | M1 net expense becomes zero; both events remain, with distinct registration timestamps and a correction reason |
| AC15 | Expense 100 PEN effective in M1 | Record corrective reversal effective in M2 | M1 expense remains 100; M2 contains a −100 corrective expense effect. Do not erase M1 by filtering out the original |

The feature spec maps acceptance cases to planned automatic and owner verification. Cases are expected behavior, not claims that tests or features exist.

## 9. Earlier conservative interpretations and their status
- Conversion fees are charged in the **source currency** on the source account (typical bank behavior). Destination-side fees are out of MVP scope.
- Physical transfers preserve purpose; a conversion consumes unassigned in its source currency (§4).
- Credit accounts / overdrafts are out of MVP scope: account balances must stay ≥ 0.
- Earlier `weekend` interpretation = Saturday–Sunday. Configurability is required by the product; exact supported boundaries remain pending (§6), not silently fixed by this interpretation.
- Next-income horizon and commitments are evaluated per currency.
- Import is allowed only into an empty database (recovery scenario), to protect I4.
