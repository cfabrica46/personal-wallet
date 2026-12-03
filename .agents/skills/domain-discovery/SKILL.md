---
name: domain-discovery
description: Analyze financial domain concepts, scope, assumptions and acceptance cases before planning or changing Personal Wallet financial behavior. Use during MVP discovery, account/fund modeling, movement semantics, budgets, allocation and reconciliation discussions.
---

# Financial domain discovery

1. Read AGENTS.md, docs/STATUS.md and relevant parts of docs/specs/domain.md and ADRs; inspect the actual implementation and Git state without modifying them. Consult docs/PRODUCT_CONTEXT.md only for missing historical context. Do not repeat settled discovery or redesign approved architecture.
2. Identify the approved increment, smallest observable useful outcome, exclusions and acceptance criteria. Classify C/U/R and learning objective; use the increment's A/B/C modality (B by default for relevant functionality). Distinguish approved rules, proposed interpretations and unresolved questions.
3. Define only affected domain terms, transitions, money effects and currency boundaries. In B/C, discuss material alternatives with the owner before implementation; do not silently settle material financial rules. Preserve existing decisions unless evidence identifies a contradiction.
4. Describe synthetic worked examples for the normal flow, boundary cases, failure/retry and duplicate accounting where relevant. Make expected results explicit.
5. Identify decisions that block the next slice vs decisions that can be deferred. Compare alternatives for material ambiguities and explain trade-offs.
6. Produce a proportional report: scope, non-goals, affected invariants, proposed acceptance cases, unresolved decisions and next action, linking existing sources rather than duplicating them. Include learning and owner-validation needs; assess documentation impact before approved edits. Discovery is read-only: no feature code, installs, network actions or file writes unless separately approved. Do not treat a discovery report as implementation or owner acceptance.
