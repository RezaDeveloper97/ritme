---
id: T-M13-19
title: Entities B: fix confirmed findings FE19
milestone: M13
type: frontend
status: done
depends_on: []
parallel_group: M13-FIX
touches: [frontend/src/entities/notification, frontend/src/entities/health-record, frontend/src/entities/assistant, frontend/src/entities/lab, frontend/src/entities/language, frontend/src/entities/plus, frontend/src/entities/doctor, frontend/src/entities/shop, frontend/src/entities/insurance, frontend/src/entities/user, frontend/src/entities/wellbeing, frontend/src/entities/companion, frontend/src/entities/care-reminder, frontend/src/entities/city-service, frontend/src/entities/alert, frontend/src/entities/vital, frontend/src/entities/course, frontend/src/entities/article, frontend/src/entities/challenge]
skills: []
verify: cd frontend && npm run typecheck && npm run lint && npm run fsd:lint && npm run test
---

# T-M13-19 — Entities B: fix confirmed findings FE19
**Model:** opus. Evidence: `docs/quality-2026-12/findings.md` section(s) FE19.

## Why
The 2026-12 audit (dead code, logic bugs, edge cases, mess) found rows in this area. Rows marked `safe` are bug fixes or
dead-code removals with no behaviour or contract change; rows marked `decision` need the user's OK.

## Scope
1. For every `safe` row of section(s) FE19: first confirm it in the code (trace the failing path; for dead code, search the
   whole repo incl. `admin-web/`, `frontend/`, tests, route registration, string registries, `application/`, `twa-native/`).
   If it does not hold, do not change anything and record `rejected: why`.
2. Fix each confirmed row with the smallest change. A logic or edge-case fix gets a test that fails without the fix.
3. For every High/Medium `decision` row: confirm or reject it read-only and record the verdict; do not change behaviour.
4. Report per row: `fixed` / `rejected: why` / `deferred: why` / `needs decision (confirmed|not confirmed)`.

## Out of scope
- `decision` rows (product behaviour, API contract, schema/migrations, clinical rules, large refactors).
- Removing sqlc queries or regenerating sqlc (`make sqlc`) — collected in T-M13-30. Removing i18n keys — T-M13-31.
- Files outside `touches`, except a single file a row names explicitly; the user's uncommitted WIP files (rows marked `(WIP file)`).
- Android, deploys, commits (queue rules).

## Acceptance
- `verify` green.
- Every row of the section(s) has a verdict, written to the `Resolution` column by the coordinating session.
- Test cases reviewed: every new test has at least one negative/boundary case and fails when the fix is reverted (say how you checked).
