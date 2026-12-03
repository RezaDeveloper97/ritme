---
id: T-M13-30
title: Remove dead sqlc queries found by the 2026-12 audit and regenerate
milestone: M13
type: backend
status: done
depends_on: [T-M13-01, T-M13-02, T-M13-03, T-M13-04, T-M13-05, T-M13-06, T-M13-07, T-M13-08, T-M13-09, T-M13-10, T-M13-11, T-M13-12, T-M13-13]
parallel_group: M13-CLEAN
touches: [backend-go/db/queries, backend-go/internal]
skills: []
verify: cd backend-go && make sqlc && go build ./... && go vet ./... && go test ./...
---

# T-M13-30 — Remove dead sqlc queries found by the 2026-12 audit and regenerate
**Model:** opus. Evidence: `docs/quality-2026-12/findings.md`.

## Why
Dead sqlc queries are listed in BE01-11, BE02 (dead queries row), BE03-12, BE04-10, BE05-18, BE06-18, BE07-10, BE08-11, BE09 (v1 and Part B rows), BE12-16, BE13-11 and BE13-12. Removing them needs one serial `make sqlc`, so it is one task after the parallel fixes.

## Scope
1. Re-check each listed query has no caller outside generated code (queries staged for open tasks T-M11-09..14 stay).
2. Delete them from `db/queries/**`, run `make sqlc`, build, vet, test.
3. `make lint` green (also fixes the one gofmt issue found by the audit).

## Out of scope
- `decision` rows. Android, deploys, commits (queue rules).

## Acceptance
- `verify` green; nothing removed that still has a caller (say how you checked).
