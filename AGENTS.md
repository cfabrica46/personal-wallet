# Personal Wallet — Agent instructions

## Purpose and scope
Build a personal, web-first financial record and planning application. It is not a payment, custody or investment-advice system. Native clients, runtime AI, bank integrations and AWS are future options, not MVP dependencies. Single-user, manual-first, local execution.

## Sources and decisions
- Start with `docs/STATUS.md` and the navigation in `README.md`; read relevant parts of `docs/specs/domain.md` (primary financial spec) and `docs/adr/` (significant decisions). `docs/PRODUCT_CONTEXT.md` is historical discovery input, not a reason to repeat discovery.
- Approved stack: Go backend (modular monolith, REST, `server/`), React + TypeScript + Vite frontend (`web/`), SQLite persistence. Deviations require a compelling technical reason recorded in an ADR.
- Distinguish approved architecture and expected behavior from implemented, automatically verified and owner-accepted capabilities. Code/spec discrepancies are issues to resolve, not permission to weaken requirements.
- Keep actual financial records, personal identifiers and credentials out of the repository, prompts, logs and fixtures. Use synthetic examples only.

## Scoped collaboration
The previous whole-MVP autonomous authorization is superseded. Authorization applies only to the individual approved increment; continue routine implementation and validation within it, but do not expand its scope.

- **A — Autonomous delegation:** agent designs/implements known or mechanical work within approved boundaries.
- **B — Collaborative design (default for relevant functionality):** owner and agent discuss material data, contracts, flows, alternatives, errors and tests before implementation; agent primarily implements.
- **C — Guided implementation:** owner primarily implements with assistance; do not take over the owner's reserved work.
- Choose modality per increment, independently of risk and learning objective. Do not ask approval for routine names or reversible technical details. Stop for material unresolved financial/architectural decisions, unsafe actions or scope changes.
- No staging, commits, push, publication, paid infrastructure, unrelated-directory access, external financial services or real financial data without explicit authorization. Dependency installation and local commands must fit the approved increment. Preserve existing work.

## Financial invariants
The authoritative list with full semantics lives in `docs/specs/domain.md` (I1–I9). Summary:
- Money is integer minor units with explicit currency; never mix currencies without an explicit, dated conversion; rounding policies are documented.
- Real accounts vs virtual funds/allocations are never double-counted; unassigned balance is derived, never stored.
- Only executed events affect balances; each executed event is recorded exactly once; transfers and conversions are atomic linked legs; fees stay separately identifiable.
- History is append-only: corrections are auditable adjustments/reversals; rule changes have effective dates and never rewrite executed contributions.
- Reconciliation shows discrepancies and resolves them explicitly; never infer movements to force a match.
- No hardcoded user amounts, names, goals or dates in business logic; validate unknown inputs.

## Engineering and verification
- Classify **C/U/R (1–3)**: complexity (localized → multi-module), uncertainty (known → unvalidated), risk (reversible → money/data/security). Briefly record the reason when it affects workflow; choose a learning objective alongside A/B/C.
- All 1: direct change and targeted checks. Any 2: scoped task with acceptance criteria. C3: lightweight spec/plan. U3: timeboxed spike with question and exit criterion, then reassess. R3: maintained spec, invariants, relevant tests and human approval before risky actions, including during spikes. Combine these rules; no ceremonial documents.
- Spec-anchored development; selective TDD for financial invariants, state transitions and regressions. Cover edge cases, exact arithmetic, atomic failure, idempotent retry and historical interpretation. Do not weaken test expectations merely to pass.
- Prefer simple, readable code; mature minimal dependencies; no speculative infrastructure.
- Actual commands and their limitations live in `README.md`. Run relevant checks after implementation; never claim validation not performed or equate a package build with an executable app.
- Before closing a relevant increment, provide a **learning checkpoint**: files/symbols, one execution path, decisions, tests and their limits, significant errors/fixes and how to diagnose a change.
- Prepare reproducible synthetic **owner-assisted manual validation** (commands/steps, expected result, investigation hints). The owner supplies observed results; agent execution does not count as owner acceptance.

## Documentation and Definition of Done
- Perform a **Documentation Impact Assessment** at implementation closure: review changed responsibilities, update only affected sources and report the impact (or none). Never copy the playbook into this file.
- Proportional DoD: scope/criteria met or pending explicit; relevant checks executed; diff and risks reviewed; learning checkpoint delivered; owner validation done or recorded pending; affected docs synchronized; status and commit proposal prepared. Do not label pending owner acceptance as complete acceptance.
- Keep financial semantics in `docs/specs/domain.md`, significant choices in ADRs, navigation/setup in README and current progress in STATUS. Deferred-document/skill adoption triggers are in README. No empty templates.

## Git, continuity and efficiency
- Inspect Git at entry and closure. Semi-automatic workflow: propose exact files, exclusions, message, validations and limitations; owner authorizes; execute only approved staging/commit. Never stage indiscriminately, discard work, rewrite history or push without authorization.
- Keep recovery context in the repository, not only chat. Read narrowly from the checkpoint; use deterministic commands and targeted searches instead of repeating broad audits. Historical reports are not fresh evidence.
- Continue related work in the same session when useful; use a new session for an independent increment or excessive stale context, with a handoff. Do not assume model changes preserve cache or quotas. Escalate model effort by C/U/R and observed need; after repeated non-progress diagnose before retrying.
- Load skills only as needed; do not introduce agents, skills or infrastructure without demonstrated need and authorization.

## Handoff
Report approved scope, Git state, files and incomplete work, decisions/spec/ADR links, actual commands/results, risks, owner acceptance status and the next task/exit criteria. Update `docs/STATUS.md` at meaningful checkpoints. Methodology reference: [AI Engineering Playbook v0.1](AI_ENGINEERING_PLAYBOOK_V0.1.md); these project-specific rules are its approved adaptation, not automatic adoption of future revisions.
