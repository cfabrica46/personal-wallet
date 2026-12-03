# Personal Wallet — Domain specification

Status: maintained spec. Approved decisions from 2026-11-30 session. Amend here when semantics change; record material alternatives in `docs/adr/`.

## 1. Vocabulary
- **Account**: real location of money (bank, cash). Has exactly one currency (PEN or USD), a kind (checking, savings, cash, other) and a liquidity class (`liquid` | `reserved`).
- **Fund**: virtual purpose bucket. Single currency; may hold allocations from multiple accounts of that currency. Never additional wealth.
- **Fund group**: configurable classification of funds.
- **Event (movement)**: executed financial fact. Kinds: `opening`, `income`, `expense`, `transfer`, `conversion`, `adjustment`, `reversal`. Composed of one or more **legs** (account, signed amount, currency, role).
- **Allocation entry**: signed delta in the (fund, account) relation. Not a money movement; never changes account balances.
- **Budget**: spending limit per category and period. Not an asset.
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
- **I2 — Conservation per account**: for every account, `unassigned = balance − Σ fund allocations` is derived, never stored. Ordinary operations must keep `unassigned ≥ 0` and `balance ≥ 0`.
- **I3 — Only executed counts**: pending/expected/commitments/goals never change recorded balances.
- **I4 — Uniqueness and atomicity**: each executed event is recorded exactly once (idempotency keys on mutating movement operations). Transfers and conversions are atomic multi-leg events: all legs persist or none.
- **I5 — Conversion correctness**: a conversion debits the source account `amount_src + fee_src` (fee in source currency, recorded as a separate leg) and credits the destination account `amount_dst` in the destination currency. The transaction rate is `amount_dst / amount_src` (e.g., 740.00 PEN / 200.00 USD = 3.7000 PEN/USD) and the all-in effective rate is `amount_dst / (amount_src + fee_src)` (740.00 / 202.00 ≈ 3.6634 PEN/USD). Both are derived for display; no cross-currency addition ever occurs. The credited amount is **not** ordinary income; the fee stays separately identifiable.
- **I6 — Allocations conserve wealth**: allocation and reallocation entries never change any account balance or currency total.
- **I7 — Append-only history**: corrections are `adjustment` or `reversal` events linked to their cause. Executed events are never edited or deleted. Rule changes create new versions with effective dates; executed distributions keep the rule snapshot that produced them.
- **I8 — Honest reconciliation**: discrepancies are displayed, never auto-explained. Resolution is an explicit auditable adjustment or an explicit "explained" note.
- **I9 — No hardcoded user data**: no user amounts, names, priorities or dates in business logic.

## 4. Operation semantics
- **Opening balance**: special `opening` event with one positive leg. One per account.
- **Income**: one positive leg into an account. Optional category.
- **Expense**: one negative leg. Funding source is explicit: a fund (reduces that fund's allocation on the same account via a linked allocation entry) or unassigned (default). Rejected if it would make the funding source negative.
- **Transfer**: two legs, same currency, different accounts. Draws from the source account's **unassigned** balance (allocations do not move automatically; reallocate explicitly). Rejected on insufficient unassigned balance.
- **Conversion**: per I5. Source amount and fee draw from unassigned balance of the source account.
- **Adjustment**: single signed leg created from reconciliation (or manual correction) with mandatory reason. Adjustments may expose an over-allocated state (`unassigned < 0`), which the UI must surface as a warning — hiding reality is worse than a red flag. Negative adjustments may not overdraw the account below zero.
- **Reversal**: new event with mirrored legs (and mirrored linked allocation entries), linked via `reverses_event_id`. An event can be reversed at most once; reversals cannot be reversed. Rejected if it would overdraw an account or a fund (resolve via reallocation first).
- **Allocation / reallocation**: entries in the (fund, account) ledger. Allocation rejected if it exceeds the account's unassigned balance; deallocation/reallocation rejected if it exceeds the fund's allocated amount on that account.

## 5. Income distribution
- Received income generates a **proposed** distribution from rules effective on the received date; nothing executes without confirmation.
- Semantics: rules sorted by priority (ascending). `fixed` rules take their amount in order while income remains (partially funded when insufficient). `percent` rules then apply their percentage (basis points) **of the amount remaining after fixed rules**, in priority order, floor-rounded. Whatever remains stays unassigned on the receiving account.
- The confirmed distribution stores lines with the rule version that produced each amount (I7) and creates allocation entries on the receiving account.
- Editing a rule ends its current version (`effective_to`) and creates a new version sharing a lineage id.

## 6. Budgets and liquidity
- A budget limits spending for one category in one currency over a period kind: `monthly` (calendar month), `weekly` (week starting on the configurable week-start day), or `weekend` (Saturday–Sunday of the current week). One active budget per (category, currency) to avoid overlap/double counting.
- Spent = sum of non-reversed expense events in that category/currency within the period window.
- **Operational liquidity** (per currency) = Σ unassigned balances of non-archived `liquid` accounts.
- **Available to spend** (per currency) = operational liquidity − pending commitments in that currency due before the next expected income date (or all pending commitments if none is expected) − configured liquidity buffer. Negative result = potential shortfall. Commitments linked to a funded fund are excluded (money already reserved) to avoid double counting.

## 7. Reconciliation workflow
1. Record the observed balance of an account at a timestamp; the system snapshots the recorded balance and shows the difference.
2. An open reconciliation is resolved explicitly: either an auditable `adjustment` event for the difference (with reason) or marking it `explained` with a note (e.g., the missing expense was then recorded manually).
3. Double-count protection: if an observed balance already includes a purchase, resolving via adjustment aligns the record; the UI warns that subsequently recording that same purchase would deduct it twice. No movement is ever inferred automatically.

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

## 9. Documented conservative interpretations (made autonomously)
- Conversion fees are charged in the **source currency** on the source account (typical bank behavior). Destination-side fees are out of MVP scope.
- Transfers/conversions draw only from unassigned balance; moving reserved money requires an explicit reallocation first.
- Credit accounts / overdrafts are out of MVP scope: account balances must stay ≥ 0.
- `weekend` period = Saturday 00:00 through Sunday 23:59:59 of the week containing the reference date.
- Next-income horizon and commitments are evaluated per currency.
- Import is allowed only into an empty database (recovery scenario), to protect I4.
