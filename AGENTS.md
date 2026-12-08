# Personal Wallet — Agent instructions

## Purpose and scope
Build a personal, web-first financial record and planning application. It is not a payment, custody or investment-advice system. Native clients, runtime AI, bank integrations and AWS are future options, not MVP dependencies. Single-user, manual-first, local execution.

## Sources and decisions
- Start with `docs/STATUS.md` and the navigation in `README.md`; use `docs/specs/mvp.md` for scope/priorities, `docs/specs/domain.md` for shared financial rules, the relevant feature spec for flows/acceptance, and `docs/adr/` for technical decisions. `docs/PRODUCT_CONTEXT.md` and `CONTEXTO_MASTERO.md` are historical discovery inputs, not a reason to repeat discovery or override later decisions.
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
- Physical and virtual accounts are two views of the same wealth. Unassigned is derived per currency, never per bank. Monthly virtual balances roll into that currency’s surplus account.
- Only executed events affect balances; each executed event is recorded exactly once; transfers and conversions are atomic linked legs; fees stay separately identifiable.
- History is append-only: corrections are auditable adjustments/reversals; rule changes have effective dates and never rewrite executed contributions.
- Reconciliation shows discrepancies and resolves them explicitly; never infer movements to force a match.
- No hardcoded user amounts, names, goals or dates in business logic; validate unknown inputs.

## Engineering and verification
- **Skill check before work:** at the start of each task, and when a new prompt materially changes its scope, compare the requested work with the descriptions of the skills currently available. Load the smallest applicable set before the relevant analysis, design, implementation or review; honor explicit skill requests. Do not assume a skill's name or an earlier summary replaces reading its instructions. Reuse instructions already loaded in the session unless they changed.
  - Financial concepts, rules or acceptance cases → `domain-discovery`; do not repeat settled discovery for mechanical implementation.
  - Visual direction, hierarchy, palette or composition → `frontend-design`.
  - Exploring UI/UX alternatives, typography, colors, responsive patterns or stack-specific interface guidance → `ui-ux-pro-max`.
  - UI/UX or accessibility review, including review of changed UI before handoff → `web-design-guidelines`; this does not replace real browser E2E.
  - OpenCode configuration, agents, skills, tools or troubleshooting → `opencode`; preparing an OpenCode bug report → `report`.
  - These mappings are a starting point, not an exhaustive catalog. Combine skills only for distinct needs; ordinary backend, documentation or mechanical work may require none. Briefly state the selected skills and purpose when relevant; if none apply, do not load one just to satisfy the check. If a required skill is unavailable, disclose the limitation rather than claiming it was used.
- **Skill boundaries and closure:** apply only instructions relevant to the approved increment. Skills do not expand authorization, override repository/domain rules, permit installations or external actions, or make generated recommendations approved decisions. Before closing, verify that the applicable skill guidance was used and report material omissions or blockers alongside actual validation.
- Classify **C/U/R (1–3)**: complexity (localized → multi-module), uncertainty (known → unvalidated), risk (reversible → money/data/security). Briefly record the reason when it affects workflow; choose a learning objective alongside A/B/C.
- All 1: direct change and targeted checks. Any 2: scoped task with acceptance criteria. C3: lightweight spec/plan. U3: timeboxed spike with question and exit criterion, then reassess. R3: maintained spec, invariants, relevant tests and human approval before risky actions, including during spikes. Combine these rules; no ceremonial documents.
- Spec-anchored development; selective TDD for financial invariants, state transitions and regressions. Cover edge cases, exact arithmetic, atomic failure, idempotent retry and historical interpretation. Do not weaken test expectations merely to pass.
- Prefer simple, readable code; mature minimal dependencies; no speculative infrastructure.
- Actual commands and their limitations live in `README.md`. Run relevant checks after implementation; never claim validation not performed or equate a package build with an executable app.
- Before closing a relevant increment, provide a **learning checkpoint**: files/symbols, one execution path, decisions, tests and their limits, significant errors/fixes and how to diagnose a change.
- Prepare reproducible synthetic **owner-assisted manual validation** (commands/steps, expected result, investigation hints). The owner supplies observed results; agent execution does not count as owner acceptance.
- **Before handing a UI flow to the owner:** run real browser E2E for the affected behavior and the startup modes/URLs advertised in README (built frontend and Vite/proxy, relevant loopback aliases). Keep financial boundary/negative-security tests. Add a regression for a reported failure and reproduce it before fixing when feasible; unit/API tests or a build alone are not an E2E substitute.
- Do not use the owner's manual session as the first end-to-end check. If E2E fails or is blocked, report the blocker and unverified paths instead of saying the application is ready to test.
- **Manual handoff checklist is mandatory before inviting the owner to test:** list added/changed functionality, other available behaviors included in the test scope, exact run commands and URL, synthetic steps with expected results, actual automated commands/results, exclusions and known limits. State which behavior is merely fixed versus newly added, and distinguish verified paths from pending owner acceptance.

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
