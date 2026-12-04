import { describe, expect, it } from 'vitest';

import { bmiBand, bmiOf, checkWeightGain, gainRangeAt, weightGainGuide } from './weight-gain';

describe('weightGainGuide', () => {
  it('derives the IOM band and total range from pre-pregnancy BMI', () => {
    expect(bmiOf(60, 165)).toBe(22);
    expect(bmiBand(18.4)).toBe('underweight');
    expect(bmiBand(18.5)).toBe('normal');
    expect(bmiBand(25)).toBe('overweight');
    expect(bmiBand(30)).toBe('obese');
    expect(weightGainGuide(60, 165)).toEqual({
      band: 'normal',
      bmi: 22,
      total: { min: 11.5, max: 16 },
      weekly: { min: 0.35, max: 0.5 },
    });
    expect(weightGainGuide(95, 160)?.total).toEqual({ min: 5, max: 9 });
  });

  it('uses the twin ranges (normal band for underweight) without a weekly rate', () => {
    expect(weightGainGuide(45, 165, true)).toMatchObject({ band: 'underweight', total: { min: 17, max: 25 }, weekly: null });
    expect(weightGainGuide(75, 165, true)?.total).toEqual({ min: 14, max: 23 });
  });

  it('rejects out-of-range inputs', () => {
    expect(weightGainGuide(60, 90)).toBeNull();
    expect(weightGainGuide(10, 165)).toBeNull();
    expect(weightGainGuide(Number.NaN, 165)).toBeNull();
  });
});

describe('gainRangeAt / checkWeightGain', () => {
  const guide = weightGainGuide(60, 165)!;

  it('follows 0.5–2 kg to week 13, then a straight line to the total at 40', () => {
    expect(gainRangeAt(guide, 0)).toEqual({ min: 0, max: 0 });
    expect(gainRangeAt(guide, 13)).toEqual({ min: 0.5, max: 2 });
    expect(gainRangeAt(guide, 40)).toEqual({ min: 11.5, max: 16 });
    expect(gainRangeAt(guide, 42)).toEqual({ min: 11.5, max: 16 });
    expect(gainRangeAt(guide, 26.5)).toEqual({ min: 6, max: 9 });
  });

  it('places the current weight below, within or above the range', () => {
    expect(checkWeightGain(guide, 60, 64, 20)).toMatchObject({ gained: 4, range: { min: 3.4, max: 5.6 }, status: 'within' });
    expect(checkWeightGain(guide, 60, 61, 30).status).toBe('below');
    expect(checkWeightGain(guide, 60, 75, 30).status).toBe('above');
  });
});
