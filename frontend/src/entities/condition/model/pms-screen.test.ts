import { describe, expect, it } from 'vitest';

import { type PmsAnswers, pmsNeedsSupport, pmsScreenResult, type PmsScreenItem } from './pms-screen';

const items: PmsScreenItem[] = [
  { code: 'mood_swings', title: 'a', kind: 'core' },
  { code: 'irritability', title: 'b', kind: 'core' },
  { code: 'low_mood', title: 'c', kind: 'core' },
  { code: 'anxiety', title: 'd', kind: 'core' },
  { code: 'interest', title: 'e', kind: 'symptom' },
  { code: 'focus', title: 'f', kind: 'symptom' },
  { code: 'fatigue', title: 'g', kind: 'symptom' },
  { code: 'appetite', title: 'h', kind: 'symptom' },
  { code: 'impact_daily', title: 'i', kind: 'impact' },
  { code: 'impact_social', title: 'j', kind: 'impact' },
];

describe('pmsScreenResult', () => {
  it('is none with no answers or only «none»', () => {
    expect(pmsScreenResult(items, {})).toBe('none');
    expect(pmsScreenResult(items, { mood_swings: 0, impact_daily: 3 })).toBe('none');
  });

  it('is mild with any symptom rated', () => {
    expect(pmsScreenResult(items, { fatigue: 1 })).toBe('mild');
  });

  it('is pms: a core item moderate, four symptom items moderate+, an impact moderate', () => {
    const a: PmsAnswers = { irritability: 2, fatigue: 2, appetite: 3, focus: 2, impact_social: 2 };
    expect(pmsScreenResult(items, a)).toBe('pms');
    // three moderate symptoms only → mild
    expect(pmsScreenResult(items, { irritability: 2, fatigue: 2, appetite: 2, impact_social: 3 })).toBe('mild');
    // no impact → mild
    expect(pmsScreenResult(items, { ...a, impact_social: 1 })).toBe('mild');
    // no core item moderate → mild
    expect(pmsScreenResult(items, { irritability: 1, fatigue: 2, appetite: 2, focus: 2, interest: 2, impact_daily: 2 })).toBe('mild');
  });

  it('is pmdd: a core item severe, five symptom items moderate+, an impact severe', () => {
    const a: PmsAnswers = { low_mood: 3, anxiety: 2, fatigue: 2, appetite: 2, focus: 2, impact_daily: 3 };
    expect(pmsScreenResult(items, a)).toBe('pmdd');
    // impact only moderate → pms
    expect(pmsScreenResult(items, { ...a, impact_daily: 2 })).toBe('pms');
    // no core item severe → pms
    expect(pmsScreenResult(items, { ...a, low_mood: 2 })).toBe('pms');
  });
});

describe('pmsNeedsSupport', () => {
  it('shows the crisis lines for a PMDD result or a moderate+ low mood', () => {
    expect(pmsNeedsSupport('pmdd', {})).toBe(true);
    expect(pmsNeedsSupport('mild', { low_mood: 2 })).toBe(true);
    expect(pmsNeedsSupport('pms', { low_mood: 1 })).toBe(false);
  });
});
