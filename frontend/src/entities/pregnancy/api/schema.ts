import { z } from 'zod';

import type {
  EstimatedDueDate,
  FetalMovementInput,
  GestationalAge,
  OnboardingDating,
  PregnancyActivation,
  PregnancyAlert,
  PregnancyEnums,
  PregnancyProfile,
  PregnancyStatus,
  SymptomEnums,
  SymptomLogInput,
  WeeklyEnums,
  WeeklyLogInput,
} from '../model/types';

/**
 * Boundary validation for the `pregnancy` endpoints (CLAUDE.md §10). The backend
 * returns raw Eloquent models (snake_case, decimals-as-strings), so every read
 * is parsed here and mapped to the camelCase domain types. Nothing logs the
 * payload — it is sensitive health data (§11).
 */

// ── Small reusable pieces ──────────────────────────────────────
const bilingual = z.object({ en: z.string().default(''), fa: z.string().default('') });
/** Enum endpoints return `[{ value, label }]`; we keep only the values and label
 *  everything through our own i18n (`pregnancy.enums.*`). */
const enumValues = z
  .array(z.object({ value: z.union([z.string(), z.number()]).transform(String) }))
  .default([])
  .transform((rows) => rows.map((r) => r.value));

const gestationalAgeSchema = z
  .object({
    weeks: z.number().nullable().default(null),
    days: z.number().nullable().default(null),
    total_days: z.number().nullable().default(null),
    trimester: z.number().nullable().default(null),
    confidence_level: z.string().nullable().default(null),
    confidence_label: z.string().nullable().default(null),
    uncertainty_days: z.number().nullable().default(null),
    formatted: bilingual.nullable().default(null),
  })
  .transform(
    (g): GestationalAge => ({
      weeks: g.weeks,
      days: g.days,
      totalDays: g.total_days,
      trimester: g.trimester,
      confidenceLevel: g.confidence_level,
      confidenceLabel: g.confidence_label,
      uncertaintyDays: g.uncertainty_days,
      formatted: g.formatted,
    }),
  );

const estimatedDueDateSchema = z
  .object({
    date: z.string(),
    days_remaining: z.number().default(0),
    weeks_remaining: z.number().default(0),
    formatted: bilingual.default({ en: '', fa: '' }),
  })
  .transform(
    (d): EstimatedDueDate => ({
      date: d.date,
      daysRemaining: d.days_remaining,
      weeksRemaining: d.weeks_remaining,
      formatted: d.formatted,
    }),
  );

// ── Status ─────────────────────────────────────────────────────
export const pregnancyStatusSchema = z
  .object({
    is_active: z.boolean().default(false),
    gestational_age: gestationalAgeSchema.nullish(),
    estimated_due_date: estimatedDueDateSchema.nullish(),
    current_week: z.number().nullable().default(null),
    trimester: z.number().nullable().default(null),
    age_source: z.string().nullable().default(null),
    confidence_level: z.string().nullable().default(null),
    is_high_risk: z.boolean().default(false),
    fetal_movement_tracking_active: z.boolean().default(false),
    fetal_movement_required: z.boolean().default(false),
    flags: z.record(z.string(), z.union([bilingual, z.string()])).prefault({}),
  })
  .transform(
    (s): PregnancyStatus => ({
      isActive: s.is_active,
      gestationalAge: s.gestational_age ?? null,
      estimatedDueDate: s.estimated_due_date ?? null,
      currentWeek: s.current_week,
      trimester: s.trimester,
      ageSource: s.age_source,
      confidenceLevel: s.confidence_level,
      isHighRisk: s.is_high_risk,
      fetalMovementTrackingActive: s.fetal_movement_tracking_active,
      fetalMovementRequired: s.fetal_movement_required,
      flags: s.flags,
    }),
  );

// ── Profile ────────────────────────────────────────────────────
const bool = z.boolean().nullish();
export const pregnancyProfileSchema = z
  .object({
    pregnancy_mode: z.boolean().default(true),
    onboarding_completed: z.boolean().default(false),
    is_locked: z.boolean().default(false),
    age_source: z.string().nullish(),
    confidence_level: z.string().nullish(),
    lmp_date: z.string().nullish(),
    ultrasound_date: z.string().nullish(),
    ultrasound_weeks: z.number().nullish(),
    ultrasound_days: z.number().nullish(),
    manual_weeks: z.number().nullish(),
    manual_days: z.number().nullish(),
    estimated_due_date: z.string().nullish(),
    uncertainty_days: z.number().nullish(),
    has_miscarriage_history: bool,
    has_high_risk_history: bool,
    pre_existing_conditions: z.array(z.string()).nullish(),
    blood_type: z.string().nullish(),
    rh_factor: z.string().nullish(),
    rh_negative_care_flag: z.boolean().default(false),
    fetal_movement_felt: z.boolean().default(false),
    first_fetal_movement_date: z.string().nullish(),
  })
  .transform(
    (p): PregnancyProfile => ({
      pregnancyMode: p.pregnancy_mode,
      onboardingCompleted: p.onboarding_completed,
      isLocked: p.is_locked,
      ageSource: p.age_source ?? null,
      confidenceLevel: p.confidence_level ?? null,
      lmpDate: p.lmp_date ?? null,
      ultrasoundDate: p.ultrasound_date ?? null,
      ultrasoundWeeks: p.ultrasound_weeks ?? null,
      ultrasoundDays: p.ultrasound_days ?? null,
      manualWeeks: p.manual_weeks ?? null,
      manualDays: p.manual_days ?? null,
      estimatedDueDate: p.estimated_due_date ?? null,
      uncertaintyDays: p.uncertainty_days ?? null,
      hasMiscarriageHistory: p.has_miscarriage_history ?? null,
      hasHighRiskHistory: p.has_high_risk_history ?? null,
      preExistingConditions: p.pre_existing_conditions ?? [],
      bloodType: p.blood_type ?? null,
      rhFactor: p.rh_factor ?? null,
      rhNegativeCareFlag: p.rh_negative_care_flag,
      fetalMovementFelt: p.fetal_movement_felt,
      firstFetalMovementDate: p.first_fetal_movement_date ?? null,
    }),
  );

/** GET /pregnancy/profile → `{ profile, status }`. */
export const pregnancyProfileEnvelopeSchema = z.object({
  profile: pregnancyProfileSchema,
  status: pregnancyStatusSchema,
});

// ── Enums ──────────────────────────────────────────────────────
export const pregnancyEnumsSchema = z
  .object({
    age_sources: enumValues,
    confidence_levels: enumValues,
    blood_types: enumValues,
    rh_factors: enumValues,
    pre_existing_conditions: enumValues,
    alert_levels: enumValues,
  })
  .transform(
    (e): PregnancyEnums => ({
      ageSources: e.age_sources,
      confidenceLevels: e.confidence_levels,
      bloodTypes: e.blood_types,
      rhFactors: e.rh_factors,
      preExistingConditions: e.pre_existing_conditions,
      alertLevels: e.alert_levels,
    }),
  );

export const symptomEnumsSchema = z
  .object({ severity: enumValues })
  .transform((e): SymptomEnums => ({ severity: e.severity }));

export const weeklyEnumsSchema = z
  .object({
    swelling_locations: enumValues,
    overall_mood: enumValues,
    severity: enumValues,
    fetal_movement_status: enumValues,
  })
  .transform(
    (e): WeeklyEnums => ({
      swellingLocations: e.swelling_locations,
      overallMood: e.overall_mood,
      severity: e.severity,
      fetalMovementStatus: e.fetal_movement_status,
    }),
  );

// ── Alerts ─────────────────────────────────────────────────────
export const pregnancyAlertSchema = z
  .object({
    id: z.number(),
    alert_level: z.enum(['info', 'warning', 'emergency']).catch('info'),
    alert_type: z.string().default(''),
    title: z.string().default(''),
    message: z.string().default(''),
    pregnancy_week: z.number().nullish(),
    recommended_actions: z.array(z.string()).nullish(),
    is_read: z.boolean().default(false),
    is_dismissed: z.boolean().default(false),
    created_at: z.string().nullish(),
  })
  .transform(
    (a): PregnancyAlert => ({
      id: a.id,
      alertLevel: a.alert_level,
      alertType: a.alert_type,
      title: a.title,
      message: a.message,
      pregnancyWeek: a.pregnancy_week ?? null,
      recommendedActions: a.recommended_actions ?? [],
      isRead: a.is_read,
      isDismissed: a.is_dismissed,
      createdAt: a.created_at ?? null,
    }),
  );

// ── v1 log reads (prefill for the log forms) ──────────────────
/** A nullable column: `null`, a missing key or a wrong type all read as «not set» (`undefined`), so a malformed
 *  row prefills an empty field instead of a wrong one, and `compact()` leaves it out of the next save. */
const optString = z.string().nullish().catch(undefined).transform((v) => v ?? undefined);
const optBool = z.boolean().nullish().catch(undefined).transform((v) => v ?? undefined);
/** Decimal columns arrive as strings (`"65.50"`); anything that is not a finite number reads as unset. */
const optNumber = z
  .union([z.number(), z.string()])
  .nullish()
  .catch(undefined)
  .transform((v) => {
    if (v == null || v === '') return undefined;
    const n = Number(v);
    return Number.isFinite(n) ? n : undefined;
  });

/** Drop the keys whose value is `undefined`, so a prefill spread never overwrites a draft field with nothing. */
function defined<T extends object>(obj: T): T {
  return Object.fromEntries(Object.entries(obj).filter(([, v]) => v !== undefined)) as T;
}

/**
 * GET /pregnancy/symptoms/{date} `log` → the form's `{ log_date, notes, has_<x>, <x>_severity }`. Only those keys are
 * kept (the row also carries `id`, `user_id` and timestamps, which are not part of the save body).
 */
export const symptomLogSchema = z
  .record(z.string(), z.unknown())
  .transform((row): SymptomLogInput => {
    const out: SymptomLogInput = { log_date: optString.parse(row.log_date) ?? '' };
    const notes = optString.parse(row.notes);
    if (notes !== undefined) out.notes = notes;
    for (const [key, value] of Object.entries(row)) {
      if (key.startsWith('has_')) {
        const v = optBool.parse(value);
        if (v !== undefined) out[key] = v;
      } else if (key.endsWith('_severity')) {
        const v = optString.parse(value);
        if (v !== undefined) out[key] = v;
      }
    }
    return out;
  });

/** GET /pregnancy/weekly/{week} `log` → `WeeklyLogInput` (decimals coerced to numbers). */
export const weeklyLogSchema = z
  .object({
    log_date: optString,
    pregnancy_week: optNumber,
    weight: optNumber,
    has_swelling: optBool,
    swelling_locations: z.array(z.string()).nullish().catch(undefined).transform((v) => v ?? undefined),
    has_shortness_of_breath: optBool,
    has_blood_pressure_device: optBool,
    systolic_pressure: optNumber,
    diastolic_pressure: optNumber,
    fasting_blood_sugar: optNumber,
    post_meal_blood_sugar: optNumber,
    overall_mood: optString,
    has_anxiety: optBool,
    anxiety_severity: optString,
    has_mood_swings: optBool,
    mood_swings_severity: optString,
    has_depression_feelings: optBool,
    depression_severity: optString,
    notes: optString,
  })
  .transform(
    ({ log_date, pregnancy_week, ...rest }): WeeklyLogInput =>
      defined({ ...rest, log_date: log_date ?? '', pregnancy_week: pregnancy_week ?? 0 }),
  );

/** One row of GET /pregnancy/fetal-movement `logs` → `FetalMovementInput`. */
export const fetalMovementSchema = z
  .object({
    log_date: optString,
    pregnancy_week: optNumber,
    movement_status: optString,
    movement_count: optNumber,
    first_movement_time: optString,
    last_movement_time: optString,
    notes: optString,
  })
  .transform(
    ({ log_date, pregnancy_week, movement_status, ...rest }): FetalMovementInput =>
      defined({
        ...rest,
        log_date: log_date ?? '',
        pregnancy_week: pregnancy_week ?? 0,
        movement_status: movement_status ?? '',
      }),
  );

/**
 * POST /pregnancy/activate → the new mode. The call already succeeded when this runs, so a missing or malformed body
 * reads as «pregnancy mode on, onboarding still needed» (what the server answers for a fresh activation) instead of
 * throwing and showing an error for a switch that happened.
 */
export const pregnancyActivationSchema = z
  .object({
    pregnancy_mode: z.boolean().catch(true),
    cycle_mode: z.boolean().catch(false),
    onboarding_required: z.boolean().catch(true),
  })
  .nullish()
  .catch(null)
  .transform(
    (d): PregnancyActivation => ({
      pregnancyMode: d?.pregnancy_mode ?? true,
      cycleMode: d?.cycle_mode ?? false,
      onboardingRequired: d?.onboarding_required ?? true,
    }),
  );

// ── POST /pregnancy/onboarding `dating` (T-M10-18b, D-169) ─────
const intOrNull = z.number().int().nullable().catch(null);
/** The server's dating decision; anything malformed reads as «no comparison» (no result line). */
export const onboardingDatingSchema = z
  .object({
    basis: z.string().nullable().catch(null),
    replaced: z.boolean().catch(false),
    discrepancy_days: intOrNull,
    band_until_days: intOrNull,
    limit_days: intOrNull,
  })
  .transform((d): OnboardingDating => d)
  .nullable()
  .catch(null);
