import { describe, expect, it } from 'vitest';

import {
  fetalMovementSchema,
  onboardingDatingSchema,
  pregnancyActivationSchema,
  symptomLogSchema,
  weeklyLogSchema,
} from './schema';

describe('onboardingDatingSchema (POST /pregnancy/onboarding `dating`, D-169)', () => {
  it('keeps the server block as is', () => {
    const block = { basis: 'lmp', replaced: false, discrepancy_days: 2, band_until_days: 97, limit_days: 7 };
    expect(onboardingDatingSchema.parse(block)).toEqual(block);
  });

  it('reads a missing or malformed block as null (no result line)', () => {
    expect(onboardingDatingSchema.parse(null)).toBeNull();
    expect(onboardingDatingSchema.parse('x')).toBeNull();
  });

  it('nulls a malformed field instead of failing the whole save', () => {
    expect(onboardingDatingSchema.parse({ basis: 'ultrasound', replaced: true, discrepancy_days: '12' })).toEqual({
      basis: 'ultrasound',
      replaced: true,
      discrepancy_days: null,
      band_until_days: null,
      limit_days: null,
    });
  });
});

describe('v1 log reads (form prefill, FE18-10)', () => {
  it('symptom log keeps only the form keys and reads null as unset', () => {
    const row = {
      id: 7,
      user_id: 3,
      log_date: '2026-12-01',
      has_bleeding: true,
      bleeding_severity: 'mild',
      has_nausea: false,
      nausea_severity: null,
      notes: null,
      created_at: '2026-12-01T08:00:00Z',
    };
    expect(symptomLogSchema.parse(row)).toEqual({
      log_date: '2026-12-01',
      has_bleeding: true,
      bleeding_severity: 'mild',
      has_nausea: false,
    });
  });

  it('symptom log drops wrongly typed values instead of prefilling them', () => {
    expect(symptomLogSchema.parse({ log_date: '2026-12-01', has_bleeding: 'yes', bleeding_severity: 2 })).toEqual({
      log_date: '2026-12-01',
    });
  });

  it('weekly log coerces decimal strings and drops unparsable numbers', () => {
    const parsed = weeklyLogSchema.parse({
      id: 1,
      log_date: '2026-11-30',
      pregnancy_week: 20,
      weight: '65.50',
      fasting_blood_sugar: 'abc',
      post_meal_blood_sugar: null,
      swelling_locations: ['feet'],
      has_swelling: true,
      overall_mood: 'good',
    });
    expect(parsed).toEqual({
      log_date: '2026-11-30',
      pregnancy_week: 20,
      weight: 65.5,
      swelling_locations: ['feet'],
      has_swelling: true,
      overall_mood: 'good',
    });
  });

  it('fetal movement keeps the save fields and drops the rest', () => {
    expect(
      fetalMovementSchema.parse({
        id: 4,
        log_date: '2026-12-01',
        pregnancy_week: 30,
        movement_status: 'reduced',
        movement_count: 6,
        first_movement_time: null,
        notes: 'x',
      }),
    ).toEqual({ log_date: '2026-12-01', pregnancy_week: 30, movement_status: 'reduced', movement_count: 6, notes: 'x' });
  });
});

describe('pregnancyActivationSchema (POST /pregnancy/activate)', () => {
  it('maps the server body', () => {
    expect(pregnancyActivationSchema.parse({ pregnancy_mode: true, cycle_mode: false, onboarding_required: false })).toEqual({
      pregnancyMode: true,
      cycleMode: false,
      onboardingRequired: false,
    });
  });

  it('does not throw on a null or malformed body (the switch already happened)', () => {
    const fallback = { pregnancyMode: true, cycleMode: false, onboardingRequired: true };
    expect(pregnancyActivationSchema.parse(null)).toEqual(fallback);
    expect(pregnancyActivationSchema.parse(undefined)).toEqual(fallback);
    expect(pregnancyActivationSchema.parse('x')).toEqual(fallback);
    expect(pregnancyActivationSchema.parse({ onboarding_required: 'no' })).toEqual(fallback);
  });
});
