import { describe, expect, it } from 'vitest';

import { focusRun, preselectDay, runStarts, seedSelection, toggleDay, toSegments, type PeriodSelection } from './selection';

const sorted = (s: Set<string>) => [...s].sort();
const empty = (): PeriodSelection => ({ selected: new Set(), suggested: new Set() });
const period = (start: string, end: string | null) =>
  ({ id: 1, period_start_date: start, period_end_date: end }) as unknown as Parameters<typeof seedSelection>[0][number];

describe('seedSelection', () => {
  it('fills closed periods solid and open ones solid up to today, suggested after', () => {
    const s = seedSelection([period('2026-09-01', '2026-09-03'), period('2026-10-04', null)], 5, '2026-10-05');
    expect(sorted(s.selected)).toEqual(['2026-09-01', '2026-09-02', '2026-09-03', '2026-10-04', '2026-10-05']);
    expect(sorted(s.suggested)).toEqual(['2026-10-06', '2026-10-07', '2026-10-08']);
  });
});

describe('toggleDay', () => {
  const TODAY = '2026-10-20';
  const tap = (prev: PeriodSelection, iso: string, len = 5) => toggleDay(prev, iso, len, TODAY);

  it('fills the usual length solid for a past start — no dashed days in the past', () => {
    const s = tap(empty(), '2026-10-08', 6);
    expect(sorted(s.selected)).toEqual(['2026-10-08', '2026-10-09', '2026-10-10', '2026-10-11', '2026-10-12', '2026-10-13']);
    expect(s.suggested.size).toBe(0);
  });

  it('fills solid up to today and dashed only after it', () => {
    const s = tap(empty(), '2026-10-19', 5);
    expect(sorted(s.selected)).toEqual(['2026-10-19', '2026-10-20']);
    expect(sorted(s.suggested)).toEqual(['2026-10-21', '2026-10-22', '2026-10-23']);
  });

  it('tapping the start again undoes the whole period, dashed days included', () => {
    const once = tap(empty(), '2026-10-20', 5);
    expect(once.suggested.size).toBe(4);
    const twice = tap(once, '2026-10-20', 5);
    expect(twice.selected.size).toBe(0);
    expect(twice.suggested.size).toBe(0);

    const past = tap(tap(empty(), '2026-10-08', 6), '2026-10-08', 6);
    expect(past.selected.size).toBe(0);
  });

  it('clearing a logged start that is today drops its now-orphaned dashed days', () => {
    const logged: PeriodSelection = { selected: new Set(['2026-10-20']), suggested: new Set(['2026-10-21', '2026-10-22']) };
    const s = tap(logged, '2026-10-20');
    expect(s.selected.size).toBe(0);
    expect(s.suggested.size).toBe(0);
  });

  it('only clears the first day of a logged period (start moved a day later)', () => {
    const logged: PeriodSelection = { selected: new Set(['2026-10-08', '2026-10-09', '2026-10-10']), suggested: new Set() };
    expect(sorted(tap(logged, '2026-10-08').selected)).toEqual(['2026-10-09', '2026-10-10']);
  });

  it('the last day shortens the period by one, the day after lengthens it', () => {
    const base = tap(empty(), '2026-10-08', 6);
    expect(sorted(tap(base, '2026-10-13', 6).selected).at(-1)).toBe('2026-10-12');
    expect(sorted(tap(base, '2026-10-14', 6).selected).at(-1)).toBe('2026-10-14');
    expect(sorted(tap(base, '2026-10-07', 6).selected)[0]).toBe('2026-10-07');
  });

  it('a middle day ends the period there', () => {
    const s = tap(tap(empty(), '2026-10-08', 6), '2026-10-10', 6);
    expect(sorted(s.selected)).toEqual(['2026-10-08', '2026-10-09', '2026-10-10']);
  });

  it('ending an ongoing period today drops its dashed days', () => {
    const s = tap(tap(empty(), '2026-10-18', 5), '2026-10-20', 5);
    expect(sorted(s.selected)).toEqual(['2026-10-18', '2026-10-19', '2026-10-20']);
    expect(s.suggested.size).toBe(0);
  });

  it('a tap a few days after a period marks where it ended (start + end)', () => {
    const s = tap(tap(empty(), '2026-10-08', 3), '2026-10-13', 3);
    expect(sorted(s.selected)).toEqual(['2026-10-08', '2026-10-09', '2026-10-10', '2026-10-11', '2026-10-12', '2026-10-13']);
  });

  it('a tap far after a period starts a new one', () => {
    const s = tap(tap(empty(), '2026-09-20', 3), '2026-10-08', 3);
    expect(toSegments(s.selected)).toEqual([
      { start: '2026-09-20', end: '2026-09-22' },
      { start: '2026-10-08', end: '2026-10-10' },
    ]);
  });

  it('moving the start of the ongoing period earlier moves its dashed days back with it', () => {
    // Today (13th) preselected with a 7-day length → dashed to the 19th; tapping the 11th («began two days ago»)
    // makes 11–13 solid and the prediction now ends on the 17th.
    const today = '2026-10-13';
    const s = toggleDay(preselectDay(empty(), today, 7, today), '2026-10-11', 7, today);
    expect(sorted(s.selected)).toEqual(['2026-10-11', '2026-10-12', '2026-10-13']);
    expect(sorted(s.suggested)).toEqual(['2026-10-14', '2026-10-15', '2026-10-16', '2026-10-17']);
    // Adjacent tap: one day earlier → one dashed day fewer.
    const t = toggleDay(s, '2026-10-10', 7, today);
    expect(sorted(t.suggested)).toEqual(['2026-10-14', '2026-10-15', '2026-10-16']);
    // Clearing that first day moves the start (and the prediction) a day later again.
    expect(sorted(toggleDay(t, '2026-10-10', 7, today).suggested)).toEqual(sorted(s.suggested));
  });

  it('a start moved past the usual length leaves no dashed days', () => {
    const today = '2026-10-13';
    const s = toggleDay(preselectDay(empty(), today, 3, today), '2026-10-10', 3, today);
    expect(sorted(s.selected)).toEqual(['2026-10-10', '2026-10-11', '2026-10-12', '2026-10-13']);
    expect(s.suggested.size).toBe(0);
  });

  it('stops the fill at another period and does not undo it with the start', () => {
    const base: PeriodSelection = { selected: new Set(['2026-10-15']), suggested: new Set() };
    const s = tap(base, '2026-10-12', 5);
    expect(sorted(s.selected)).toEqual(['2026-10-12', '2026-10-13', '2026-10-14', '2026-10-15']);
    expect(sorted(tap(s, '2026-10-12', 5).selected)).toEqual(['2026-10-13', '2026-10-14', '2026-10-15']);
  });
});

describe('runs', () => {
  const days = ['2026-10-12', '2026-10-13', '2026-10-20', '2026-09-01'];
  it('groups contiguous days', () => {
    expect(toSegments(days)).toEqual([
      { start: '2026-09-01', end: '2026-09-01' },
      { start: '2026-10-12', end: '2026-10-13' },
      { start: '2026-10-20', end: '2026-10-20' },
    ]);
    expect(sorted(runStarts(days))).toEqual(['2026-09-01', '2026-10-12', '2026-10-20']);
  });
  it('focuses the run containing today, else the latest started one', () => {
    expect(focusRun(days, '2026-10-13')).toEqual({ start: '2026-10-12', end: '2026-10-13' });
    expect(focusRun(days, '2026-10-16')).toEqual({ start: '2026-10-12', end: '2026-10-13' });
    expect(focusRun([], '2026-10-16')).toBeNull();
  });
});

describe('preselectDay', () => {
  it('taps an empty today: today solid, the rest of the usual length suggested', () => {
    const s = preselectDay(empty(), '2026-12-01', 5, '2026-12-01');
    expect(sorted(s.selected)).toEqual(['2026-12-01']);
    expect(sorted(s.suggested)).toEqual(['2026-12-02', '2026-12-03', '2026-12-04', '2026-12-05']);
    const undone = toggleDay(s, '2026-12-01', 5, '2026-12-01');
    expect(undone.selected.size + undone.suggested.size).toBe(0);
  });

  it('leaves a today that is already part of a period alone (a tap would clear or trim it)', () => {
    const logged: PeriodSelection = { selected: new Set(['2026-11-30', '2026-12-01']), suggested: new Set(['2026-12-02']) };
    expect(preselectDay(logged, '2026-12-01', 5, '2026-12-01')).toBe(logged);
    const suggested: PeriodSelection = { selected: new Set(['2026-11-30']), suggested: new Set(['2026-12-01']) };
    expect(preselectDay(suggested, '2026-12-01', 5, '2026-12-01')).toBe(suggested);
  });
});

describe('seedSelection — future days', () => {
  it('shows the coming days of a period recorded with a future end as suggested, not logged', () => {
    const s = seedSelection([period('2026-10-04', '2026-10-08')], 5, '2026-10-05');
    expect(sorted(s.selected)).toEqual(['2026-10-04', '2026-10-05']);
    expect(sorted(s.suggested)).toEqual(['2026-10-06', '2026-10-07', '2026-10-08']);
  });
});
