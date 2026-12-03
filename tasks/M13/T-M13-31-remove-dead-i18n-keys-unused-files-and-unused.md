---
id: T-M13-31
title: Remove dead i18n keys, unused files and unused exports in the web app
milestone: M13
type: frontend
status: done
depends_on: [T-M13-14, T-M13-15, T-M13-16, T-M13-17, T-M13-18, T-M13-19, T-M13-20, T-M13-21]
parallel_group: M13-CLEAN
touches: [frontend/messages, frontend/src, frontend/public, frontend/package.json]
skills: []
verify: cd frontend && npm run typecheck && npm run lint && npm run fsd:lint && npm run copy:check && npm run test && npm run build
---

# T-M13-31 — Remove dead i18n keys, unused files and unused exports in the web app
**Model:** opus. Evidence: `docs/quality-2026-12/findings.md`.

## Why
FE21-8 lists 34 unreferenced i18n keys; knip lists unused files and over-exported internals; earlier tasks delete dead components whose keys then become dead too. One serial pass avoids parallel edits to the message files.

## Scope
1. Remove the 34 keys of FE21-8 and keys orphaned by components deleted in T-M13-14..21, in every locale file; keys reached through template strings (FE21-9) stay.
2. Remove files knip still reports unused after the earlier tasks (not e2e, config or sample files that are run by scripts).
3. Regenerate the autopilot catalog if a named control was removed (`npm run autopilot:catalog`).

## Out of scope
- `decision` rows. Android, deploys, commits (queue rules).

## Acceptance
- `verify` green; nothing removed that still has a caller (say how you checked).
