import { describe, expect, it } from 'vitest';

import type { AnalysisSection, AnalysisSummary } from '@/entities/analysis';

import {
  asksForCycles,
  cardState,
  cyclesMissing,
  hasFinding,
  hubVariant,
  layoutCards,
  readsHubSummary,
  signedDecimal,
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

  it('lists every analysis; teens without the locked Plus cards', () => {
    expect(visibleCards(summary(), 'cycle')).toEqual([
      'cycle', 'recentCycles', 'symptoms', 'moodByPhase', 'sleepMood', 'weight', 'vitals', 'labs',
    ]);
    expect(visibleCards(summary(), 'teen')).toEqual(['cycle', 'recentCycles', 'symptoms', 'weight', 'vitals']);
  });

  it('never asks a menopause user for cycles (B-N3-14b)', () => {
    expect(visibleCards(summary(), 'menopause')).toEqual(['symptoms', 'sleepMood', 'weight', 'vitals', 'labs']);
    expect(visibleCards(summary({ cycle: open(null as never, true) }), 'menopause')).toContain('cycle');
    expect(asksForCycles('menopause')).toBe(false);
    expect(asksForCycles('teen')).toBe(true);
  });

  it('draws every free analysis as a card, ready or not; Plus ones a free user lacks go to one shelf', () => {
    const empty = summary();
    expect(layoutCards(visibleCards(empty, 'cycle'), empty)).toEqual({
      cards: ['cycle', 'recentCycles', 'symptoms', 'weight', 'vitals'],
      pending: [],
      locked: ['moodByPhase', 'sleepMood', 'labs'],
    });
    // Plus: mood and sleep become cards too (with «N more days» until ready); lab trends have no hub body yet.
    const plus = summary({ moodByPhase: open(null as never, false), sleepMood: open(null as never, false), labs: open(null as never, false) });
    expect(layoutCards(visibleCards(plus, 'cycle'), plus)).toEqual({
      cards: ['cycle', 'recentCycles', 'symptoms', 'moodByPhase', 'sleepMood', 'weight', 'vitals'],
      pending: ['labs'],
      locked: [],
    });
    // A section the server calls ready but sent empty is still nothing to draw (the card shows its note).
    expect(cardState('weight', summary({ weight: open({ current: null, points: [] } as never) }))).toBe('pending');
  });

  it('shows «مهم‌ترین یافته» only for a real finding, never for the days nudge', () => {
    expect(hasFinding(summary())).toBe(false);
    const keep = summary();
    keep.topFinding = { ...keep.topFinding, kind: 'keep_logging', daysNeeded: null };
    expect(hasFinding(keep)).toBe(false);
    const finding = summary();
    finding.topFinding = { ...finding.topFinding, kind: 'cycle_regular', daysNeeded: null, strength: 0.3, score: 0.3 };
    expect(hasFinding(finding)).toBe(true);
  });

  it('counts the periods still missing for the cycle analysis', () => {
    expect(cyclesMissing(summary())).toBe(0);
    expect(cyclesMissing(summary({ cycle: open({ basedOnCycles: 0, minCycles: 2 } as never, false) }))).toBe(2);
    expect(cyclesMissing(summary({ cycle: open({ basedOnCycles: 1, minCycles: 2 } as never, false) }))).toBe(1);
    expect(cyclesMissing(summary({ cycle: open({ basedOnCycles: 4, minCycles: 2 } as never, true) }))).toBe(0);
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
