---
id: T-M13-12
title: Menopause, IVF, loss, conditions, contraception, pelvic, emergency, challenges: fix confirmed findings BE12
milestone: M13
type: backend
status: done
depends_on: []
parallel_group: M13-FIX
touches: [backend-go/internal/menopause, backend-go/internal/ivf, backend-go/internal/loss, backend-go/internal/conditions, backend-go/internal/contraception, backend-go/internal/pelvic, backend-go/internal/emergency, backend-go/internal/challenges]
skills: []
verify: cd backend-go && go test ./internal/menopause/... ./internal/ivf/... ./internal/loss/... ./internal/conditions/... ./internal/contraception/... ./internal/pelvic/... ./internal/emergency/... ./internal/challenges/...
---

# T-M13-12 — Menopause, IVF, loss, conditions, contraception, pelvic, emergency, challenges: fix confirmed findings BE12
**Model:** opus. Evidence: `docs/quality-2026-12/findings.md` section(s) BE12.

## Why
The 2026-12 audit (dead code, logic bugs, edge cases, mess) found rows in this area. Rows marked `safe` are bug fixes or
dead-code removals with no behaviour or contract change; rows marked `decision` need the user's OK.

## Scope
1. For every `safe` row of section(s) BE12: first confirm it in the code (trace the failing path; for dead code, search the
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
