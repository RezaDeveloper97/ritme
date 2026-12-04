import { describe, expect, it } from 'vitest';

import { planPeriodReconcile } from './reconcile';

const p = (id: number, start: string, end: string | null) => ({
  id,
  period_start_date: start,
  period_end_date: end,
});
const TODAY = '2026-10-20';

describe('planPeriodReconcile', () => {
  it('splits one period: the first part moves the period, the second part is created', () => {
    const plan = planPeriodReconcile(
      [
        { start: '2026-10-01', end: '2026-10-03' },
        { start: '2026-10-05', end: '2026-10-07' },
      ],
      [p(7, '2026-10-01', '2026-10-07')],
      5,
      TODAY,
    );
    expect(plan.deletes).toEqual([]);
    expect(plan.updates).toEqual([{ id: 7, start: '2026-10-01', end: '2026-10-03' }]);
    expect(plan.creates).toEqual([{ start: '2026-10-05', end: '2026-10-07' }]);
  });

  it('merges two periods into one segment: keeps the first, deletes the second', () => {
    const plan = planPeriodReconcile(
      [{ start: '2026-10-01', end: '2026-10-09' }],
      [p(1, '2026-10-01', '2026-10-03'), p(2, '2026-10-06', '2026-10-09')],
      5,
      TODAY,
    );
    expect(plan.deletes).toEqual([2]);
    expect(plan.updates).toEqual([{ id: 1, start: '2026-10-01', end: '2026-10-09' }]);
    expect(plan.creates).toEqual([]);
  });

  it('leaves an untouched period alone and deletes an uncovered one', () => {
    const plan = planPeriodReconcile(
      [{ start: '2026-09-01', end: '2026-09-04' }],
      [p(1, '2026-09-01', '2026-09-04'), p(2, '2026-10-01', '2026-10-03')],
      5,
      TODAY,
    );
    expect(plan).toEqual({ deletes: [2], updates: [], creates: [] });
  });

  it('keeps a run reaching today ongoing (no end date)', () => {
    const plan = planPeriodReconcile([{ start: '2026-10-18', end: TODAY }], [], 5, TODAY);
    expect(plan.creates).toEqual([{ start: '2026-10-18', end: null }]);
  });

  it('never stores a future end: a run into the coming days is saved ongoing (they stay a prediction)', () => {
    const plan = planPeriodReconcile([{ start: TODAY, end: '2026-10-24' }], [], 5, TODAY);
    expect(plan.creates).toEqual([{ start: TODAY, end: null }]);
  });

  it('does not save a run that starts in the future', () => {
    const plan = planPeriodReconcile([{ start: '2026-10-25', end: '2026-10-27' }], [], 5, TODAY);
    expect(plan).toEqual({ deletes: [], updates: [], creates: [] });
  });
});
