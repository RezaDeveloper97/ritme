import { describe, expect, it } from 'vitest';

import type { AnalysisSection, AnalysisSummary } from '@/entities/analysis';

import {
  asksForCycles,
  cardState,
  cyclesMissing,
  hasNoData,
  hubVariant,
  isNudge,
  readsHubSummary,
  shelveCards,
  signedDecimal,
  tracksCard,
  visibleCards,
} from './hub';

const open = <T,>(data: T, ready = true): AnalysisSection<T> => ({ plus: false, locked: false, ready, data });
const locked: AnalysisSection<never> = { plus: true, locked: true, ready: false, data: null };

const summary = (overrides: Partial<AnalysisSummary['sections']> = {}): AnalysisSummary => ({
  range: { key: '6m', from: '2026-04-01', to: '2026-09-30', days: 182 },
  topFinding: { kind: 'not_enough_data', parts: [], text: '', strength: null, score: null, evidenceDate: null, daysNeeded: 56 },
  sections: {
    cycle: open(null as never, false),
    recentCycles: open([], false),
    symptoms: open(null as never, false),
    moodByPhase: locked,
    sleepMood: locked,
    weight: open(null as never, false),
    vitals: open(null as never, false),
    labs: locked,
    ...overrides,
  },
});

describe('analysis hub model', () => {
  it('picks the hub by life-stage mode', () => {
    expect(hubVariant('teen')).toBe('teen');
    expect(hubVariant('menopause')).toBe('menopause');
    expect(hubVariant('pregnancy')).toBe('pregnancy');
    expect(hubVariant('ttc')).toBe('cycle');
    expect(hubVariant('postpartum')).toBe('cycle');
    expect(hubVariant(null)).toBe('cycle');
  });

  it('drops the empty period strip and, for teens, the locked Plus cards', () => {
    expect(visibleCards(summary(), 'cycle')).toEqual([
      'cycle', 'symptoms', 'moodByPhase', 'sleepMood', 'weight', 'vitals', 'labs',
    ]);
    expect(visibleCards(summary(), 'teen')).toEqual(['cycle', 'symptoms', 'weight', 'vitals']);
  });

  it('never asks a menopause user for cycles (B-N3-14b)', () => {
    expect(visibleCards(summary(), 'menopause')).toEqual(['symptoms', 'sleepMood', 'weight', 'vitals', 'labs']);
    expect(visibleCards(summary({ cycle: open(null as never, true) }), 'menopause')).toContain('cycle');
    expect(asksForCycles('menopause')).toBe(false);
    expect(asksForCycles('teen')).toBe(true);
  });

  it('shelves cards by what they have to show: results, then missing data, then Plus', () => {
    const empty = summary();
    expect(shelveCards(visibleCards(empty, 'cycle'), empty)).toEqual({
      ready: [],
      // Weight and vitals were never logged: no «log your weight» chore in the list.
      pending: ['cycle', 'symptoms'],
      locked: ['moodByPhase', 'sleepMood', 'labs'],
    });
    const some = summary({
      cycle: open({ medianCycle: null, bars: [{ start: '2026-08-01', length: 28, inFigoRange: true }] } as never, false),
      symptoms: open({ top: [{ key: 'a', label: 'a', days: 3, cycles: 1 }], highlight: null } as never, false),
      weight: open({ current: 61.2, points: [] } as never),
      labs: open(null as never, false),
    });
    expect(shelveCards(visibleCards(some, 'cycle'), some)).toEqual({
      ready: ['cycle', 'symptoms', 'weight'],
      pending: ['labs'],
      locked: ['moodByPhase', 'sleepMood'],
    });
    // A section the server calls ready but sent empty is still nothing to draw.
    expect(cardState('weight', summary({ weight: open({ current: null, points: [] } as never) }))).toBe('pending');
  });

  it('lists weight and vitals as pending only for someone who logs them', () => {
    const weighed = summary({ weight: open({ current: null, logsInWindow: 1, points: [] } as never, false) });
    expect(tracksCard('weight', weighed)).toBe(true);
    expect(shelveCards(visibleCards(weighed, 'cycle'), weighed).pending).toEqual(['cycle', 'symptoms', 'weight']);
    const pressure = summary({ vitals: open({ bloodPressure: { ready: false }, bloodSugar: null, heartRate: null } as never, false) });
    expect(tracksCard('vitals', pressure)).toBe(true);
    expect(tracksCard('vitals', summary())).toBe(false);
    expect(tracksCard('cycle', summary())).toBe(true);
  });

  it('turns the days nudge into the checklist and counts the missing periods', () => {
    expect(isNudge(summary())).toBe(true);
    const finding = summary();
    finding.topFinding = { ...finding.topFinding, kind: 'cycle_regular', daysNeeded: null, strength: 0.3, score: 0.3 };
    expect(isNudge(finding)).toBe(false);

    expect(cyclesMissing(summary())).toBe(0);
    expect(cyclesMissing(summary({ cycle: open({ basedOnCycles: 0, minCycles: 2 } as never, false) }))).toBe(2);
    expect(cyclesMissing(summary({ cycle: open({ basedOnCycles: 1, minCycles: 2 } as never, false) }))).toBe(1);
    expect(cyclesMissing(summary({ cycle: open({ basedOnCycles: 4, minCycles: 2 } as never, true) }))).toBe(0);
  });

  it('shows the empty hub only when the days nudge has nothing behind it (§4.1)', () => {
    expect(hasNoData(summary())).toBe(true);
    const finding = summary();
    finding.topFinding = { ...finding.topFinding, kind: 'correlation', daysNeeded: null, strength: 0.7, score: 0.7 };
    expect(hasNoData(finding)).toBe(false);
    expect(hasNoData(summary({ recentCycles: open([{ start: '2026-09-01' } as never], false) }))).toBe(false);
  });

  it('formats signed deltas', () => {
    expect(signedDecimal(-0.63)).toEqual({ sign: '−', abs: '0.6' });
    expect(signedDecimal(1)).toEqual({ sign: '+', abs: '1' });
    expect(signedDecimal(0.02)).toEqual({ sign: '', abs: '0' });
  });
});

describe('readsHubSummary', () => {
  it('is true only for the modes this hub serves', () => {
    expect(['cycle', 'teen', 'menopause'].every(readsHubSummary)).toBe(true);
    expect(['ttc', 'pregnancy', 'postpartum'].some(readsHubSummary)).toBe(false);
    expect(readsHubSummary(null)).toBe(false);
  });
});
