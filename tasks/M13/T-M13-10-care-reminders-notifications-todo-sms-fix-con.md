---
id: T-M13-10
title: Care, reminders, notifications, todo, sms: fix confirmed findings BE10
milestone: M13
type: backend
status: done
depends_on: []
parallel_group: M13-FIX
touches: [backend-go/internal/reminder, backend-go/internal/reminders, backend-go/internal/remindersms, backend-go/internal/notifications, backend-go/internal/notify, backend-go/internal/todo, backend-go/internal/sms, backend-go/internal/care/today.go, backend-go/internal/care/medication.go, backend-go/internal/care/push.go]
skills: []
verify: cd backend-go && go test ./internal/care/... ./internal/reminder/... ./internal/reminders/... ./internal/remindersms/... ./internal/notifications/... ./internal/todo/... ./internal/sms/...
---

# T-M13-10 — Care, reminders, notifications, todo, sms: fix confirmed findings BE10
**Model:** opus. Evidence: `docs/quality-2026-12/findings.md` section(s) BE10.

## Why
The 2026-12 audit (dead code, logic bugs, edge cases, mess) found rows in this area. Rows marked `safe` are bug fixes or
dead-code removals with no behaviour or contract change; rows marked `decision` need the user's OK.

## Scope
1. For every `safe` row of section(s) BE10: first confirm it in the code (trace the failing path; for dead code, search the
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
