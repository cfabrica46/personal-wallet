# Personal Wallet — Sanitized discovery context

Status: initial discovery input; not an approved MVP spec. Derived from the product and engineering seed documents dated 2026-11-30. Web-first supersedes the older iOS-first proposal. No real balances, identities, transactions, financial exports or credentials included.

## Product goal
Replace fragmented spreadsheets and manual conversations with a trustworthy personal financial record. Answer: where is my money, what is reserved, what can I spend, and how do changing circumstances affect my plans? Separate day-to-day PEN liquidity from longer-term USD funds while avoiding duplicate accounting. Manual entry, persistent data, and an understandable responsive interface come first.

## Candidate MVP
Accounts and opening balances; executed movements (income, expense, transfers, conversions, allocations, auditable adjustments); funds and groups; budgets by period; expected vs received income and configurable allocation rules; dashboard and reconciliation; basic commitments and optional goals, subject to prioritization. Safe export and recovery should be planned before replacing the current system. Full what-if simulation, runtime AI, bank access, payment execution, native clients and AWS are out of initial scope unless explicitly revisited.

## Domain vocabulary
Account/asset = real location or financial holding. Fund = logical purpose or allocation, not additional wealth. Group = classification of funds. Movement = recorded financial event. Allocation = internal assignment. Budget = limit/plan, not an asset. Commitment = unpaid obligation. Rule = versioned recurring plan. Reconciliation = comparing records to observed balance, with differences visible. Scenario = hypothetical data, isolated from actual records.

## Representative synthetic examples
- A USD account with 1,000 allocated to funds A (400) and B (600) still represents 1,000 USD in assets. Reassigning 100 from A to B changes allocation only.
- A 100 PEN balance already observed after a purchase must not have that purchase deducted again. An unexplained discrepancy is not automatically a new expense.
- A USD-to-PEN conversion records both actual amounts, effective rate, and fees, without creating a salary or ordinary expense equal to the full transfer.
- A monthly salary change can affect future allocation rules; historical executed contributions stay unchanged. A conditional recurring expense pause has an open-ended duration until confirmed.
- A travel commitment may reserve spending capacity but cannot reduce bank balance until executed. A what-if travel scenario must never write to the actual record.

## Questions for discovery
What is the exact relationship between accounts, investments and virtual allocations? Can funds span accounts, and how are unassigned balances represented? What is the correction/reconciliation workflow and overdraft policy? Which operations are essential for the first usable slice? What does the user need to see before the next income? How should actual vs planned commitments affect available-to-spend? What rules require dates and versioning? What data needs to be imported vs entered as an opening snapshot? Which security and recovery requirements follow from the deployment choice?

## Engineering goals
Learn adaptive planning, spec-anchored financial rules, TDD, reusable agent skills, evidence-based review and later AI/AWS where justified. No language, framework, database, API style, deployment, or accounting representation has been selected. Avoid raw private spreadsheet import into agents or Git.
