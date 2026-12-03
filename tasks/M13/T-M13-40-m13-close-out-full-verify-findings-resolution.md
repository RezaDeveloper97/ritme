---
id: T-M13-40
title: M13 close-out: full verify, findings Resolution column, decisions list
milestone: M13
type: release
status: done
depends_on: [T-M13-30, T-M13-31, T-M13-22]
parallel_group: M13-REL
touches: [docs/quality-2026-12, tasks]
skills: []
verify: bash tasks/bin/next.sh --check
---

# T-M13-40 — M13 close-out: full verify, findings Resolution column, decisions list
**Model:** opus. Evidence: `docs/quality-2026-12/findings.md`.

## Why
Close the pass with one full run and one list of what waits for the user.

## Scope
1. `/verify-all` plus `admin-web` build.
2. Fill the `Resolution` column of `docs/quality-2026-12/findings.md` from the task reports.
3. `docs/quality-2026-12/decisions.md`: every `decision` row that was confirmed, grouped by area, most severe first.
4. Re-run the tools (go vet, make lint, knip) and record before/after numbers.
5. No deploy.

## Out of scope
- `decision` rows. Android, deploys, commits (queue rules).

## Acceptance
- `verify` green; nothing removed that still has a caller (say how you checked).
