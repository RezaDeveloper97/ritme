'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type ApiEnvelope,
  apiClient,
  getApiErrorStatus,
  invalidateAlertReaders,
  invalidateMessages,
} from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import type {
  FetalMovementInput,
  OnboardingInput,
  OnboardingResult,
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
import {
  fetalMovementSchema,
  onboardingDatingSchema,
  pregnancyActivationSchema,
  pregnancyAlertSchema,
  pregnancyEnumsSchema,
  pregnancyProfileEnvelopeSchema,
  pregnancyProfileSchema,
  pregnancyStatusSchema,
  symptomEnumsSchema,
  symptomLogSchema,
  weeklyEnumsSchema,
  weeklyLogSchema,
} from './schema';
import { pregnancyKeys } from './keys';

export { pregnancyKeys };

/** Drop `undefined` values so a body only carries fields the user actually set. */
function compact<T extends object>(input: T): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(input)) {
    if (v !== undefined) out[k] = v;
  }
  return out;
}

// ── Status & profile ───────────────────────────────────────────
export async function fetchPregnancyStatus(): Promise<PregnancyStatus> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/pregnancy/status');
  return pregnancyStatusSchema.parse(data.data);
}

/** Reads pregnancy status — the tracker's single source of truth (§8). */
export function usePregnancyStatus() {
  return useQuery({
    queryKey: pregnancyKeys.status(),
    queryFn: fetchPregnancyStatus,
    enabled: isAuthenticated(),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

/** GET /pregnancy/profile → `{ profile, status }`, or `null` before onboarding. */
export async function fetchPregnancyProfile(): Promise<{
  profile: PregnancyProfile;
  status: PregnancyStatus;
} | null> {
  try {
    const { data } = await apiClient.get<ApiEnvelope<unknown>>('/pregnancy/profile');
    return pregnancyProfileEnvelopeSchema.parse(data.data);
  } catch (error) {
    if (getApiErrorStatus(error) === 404) return null;
    throw error;
  }
}

export function usePregnancyProfile() {
  return useQuery({
    queryKey: pregnancyKeys.profile(),
    queryFn: fetchPregnancyProfile,
    enabled: isAuthenticated(),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

// ── Enums ──────────────────────────────────────────────────────
function enumsQuery<T>(key: readonly unknown[], fetcher: () => Promise<T>) {
  return {
    queryKey: key,
    queryFn: fetcher,
    enabled: isAuthenticated(),
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
  } as const;
}

export async function fetchPregnancyEnums(): Promise<PregnancyEnums> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/pregnancy/enums');
  return pregnancyEnumsSchema.parse(data.data);
}
export function usePregnancyEnums() {
  return useQuery(enumsQuery(pregnancyKeys.enums(), fetchPregnancyEnums));
}

export async function fetchSymptomEnums(): Promise<SymptomEnums> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/pregnancy/symptoms/enums');
  return symptomEnumsSchema.parse(data.data);
}
export function useSymptomEnums() {
  return useQuery(enumsQuery(pregnancyKeys.symptomEnums(), fetchSymptomEnums));
}

export async function fetchWeeklyEnums(): Promise<WeeklyEnums> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/pregnancy/weekly/enums');
  return weeklyEnumsSchema.parse(data.data);
}
export function useWeeklyEnums() {
  return useQuery(enumsQuery(pregnancyKeys.weeklyEnums(), fetchWeeklyEnums));
}

// ── Daily symptom log ──────────────────────────────────────────
export async function fetchSymptomLog(date: string): Promise<SymptomLogInput | null> {
  try {
    const { data } = await apiClient.get<ApiEnvelope<{ log?: unknown }>>(
      `/pregnancy/symptoms/${date}`,
    );
    // The endpoint wraps the row as `{ log, pregnancy_week }`.
    const raw = data.data?.log;
    return raw == null ? null : symptomLogSchema.parse(raw);
  } catch (error) {
    if (getApiErrorStatus(error) === 404) return null;
    throw error;
  }
}

export function useSymptomLog(date: string) {
  return useQuery({
    queryKey: pregnancyKeys.symptom(date),
    queryFn: () => fetchSymptomLog(date),
    enabled: isAuthenticated() && date.length > 0,
    staleTime: 60_000,
    retry: false,
  });
}

/** POST /pregnancy/symptoms — upserts the day's symptoms; may return alerts. */
export function useSaveSymptomLog() {
  const queryClient = useQueryClient();
  return useMutation<PregnancyAlert[], unknown, SymptomLogInput>({
    mutationFn: async (input) => {
      const { data } = await apiClient.post<ApiEnvelope<{ alerts?: unknown[] }>>(
        '/pregnancy/symptoms',
        compact(input),
      );
      const alerts = (data.data as { alerts?: unknown[] } | undefined)?.alerts ?? [];
      return alerts.map((a) => pregnancyAlertSchema.parse(a));
    },
    onSuccess: (_alerts, input) => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.symptom(input.log_date) });
      // A save can raise an alert, which the server writes as an inbox row: refresh the inbox and the home bell.
      invalidateAlertReaders(queryClient);
      // v1 logs feed the v2 Today card, day log and alert list (M7).
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.v2.all() });
    },
  });
}

// ── Weekly checkup log ─────────────────────────────────────────
export async function fetchWeeklyLog(week: number): Promise<WeeklyLogInput | null> {
  try {
    const { data } = await apiClient.get<ApiEnvelope<{ log?: unknown }>>(`/pregnancy/weekly/${week}`);
    const raw = data.data?.log;
    return raw == null ? null : weeklyLogSchema.parse(raw);
  } catch (error) {
    if (getApiErrorStatus(error) === 404) return null;
    throw error;
  }
}

export function useWeeklyLog(week: number | null) {
  return useQuery({
    queryKey: pregnancyKeys.weeklyLog(week ?? 0),
    queryFn: () => fetchWeeklyLog(week as number),
    enabled: isAuthenticated() && week != null && week >= 1 && week <= 42,
    staleTime: 60_000,
    retry: false,
  });
}

export function useSaveWeeklyLog() {
  const queryClient = useQueryClient();
  return useMutation<PregnancyAlert[], unknown, WeeklyLogInput>({
    mutationFn: async (input) => {
      const { data } = await apiClient.post<ApiEnvelope<{ alerts?: unknown[] }>>(
        '/pregnancy/weekly',
        compact(input),
      );
      const alerts = (data.data as { alerts?: unknown[] } | undefined)?.alerts ?? [];
      return alerts.map((a) => pregnancyAlertSchema.parse(a));
    },
    onSuccess: (_alerts, input) => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.weeklyLog(input.pregnancy_week) });
      // A save can raise an alert, which the server writes as an inbox row: refresh the inbox and the home bell.
      invalidateAlertReaders(queryClient);
      // v1 logs feed the v2 Today card, day log and alert list (M7).
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.v2.all() });
    },
  });
}

// ── Fetal movement ─────────────────────────────────────────────
export async function fetchFetalMovement(date: string): Promise<FetalMovementInput | null> {
  try {
    const { data } = await apiClient.get<ApiEnvelope<{ logs?: unknown[] }>>(
      '/pregnancy/fetal-movement',
      { params: { from: date, to: date } },
    );
    const first = data.data?.logs?.[0];
    return first == null ? null : fetalMovementSchema.parse(first);
  } catch (error) {
    if (getApiErrorStatus(error) === 404) return null;
    throw error;
  }
}

export function useFetalMovement(date: string) {
  return useQuery({
    queryKey: pregnancyKeys.fetalMovement(date),
    queryFn: () => fetchFetalMovement(date),
    enabled: isAuthenticated() && date.length > 0,
    staleTime: 60_000,
    retry: false,
  });
}

export function useSaveFetalMovement() {
  const queryClient = useQueryClient();
  return useMutation<PregnancyAlert[], unknown, FetalMovementInput>({
    mutationFn: async (input) => {
      const { data } = await apiClient.post<ApiEnvelope<{ alerts?: unknown[] }>>(
        '/pregnancy/fetal-movement',
        compact(input),
      );
      const alerts = (data.data as { alerts?: unknown[] } | undefined)?.alerts ?? [];
      return alerts.map((a) => pregnancyAlertSchema.parse(a));
    },
    onSuccess: (_alerts, input) => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.fetalMovement(input.log_date) });
      // A save can raise an alert, which the server writes as an inbox row: refresh the inbox and the home bell.
      invalidateAlertReaders(queryClient);
      // v1 logs feed the v2 Today card, day log and alert list (M7).
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.v2.all() });
    },
  });
}

// ── Mode & onboarding mutations ────────────────────────────────
/** POST /pregnancy/activate — switch the user into pregnancy mode. */
export function useActivatePregnancy() {
  const queryClient = useQueryClient();
  return useMutation<PregnancyActivation, unknown, void>({
    mutationFn: async () => {
      const { data } = await apiClient.post<ApiEnvelope<unknown>>('/pregnancy/activate');
      return pregnancyActivationSchema.parse(data.data);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.all });
      invalidateMessages(queryClient);
    },
  });
}

/**
 * POST /pregnancy/confirm — the user reviewed the dating and confirmed it
 * (sets `is_locked`; the profile stays editable). Sent last by the setup.
 */
export function useConfirmPregnancy() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, void>({
    mutationFn: async () => {
      await apiClient.post('/pregnancy/confirm');
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.all });
    },
  });
}

/** POST /pregnancy/deactivate — return to cycle mode. */
export function useDeactivatePregnancy() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, void>({
    mutationFn: async () => {
      await apiClient.post('/pregnancy/deactivate');
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.all });
      invalidateMessages(queryClient);
    },
  });
}

/**
 * PUT /pregnancy/profile — re-date a running pregnancy (the «edit dates» screen). The server recomputes the
 * confidence, the due date and the engine revision; every pregnancy read and the daily messages depend on them.
 */
export function useUpdatePregnancyProfile() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, Partial<OnboardingInput>>({
    mutationFn: async (input) => {
      await apiClient.put('/pregnancy/profile', compact(input));
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.all });
      invalidateMessages(queryClient);
    },
  });
}

/**
 * POST /pregnancy/onboarding — supply dating + history; returns the profile and
 * the server's `dating` decision (the ACOG re-dating comparison when the profile
 * holds both an LMP and a scan, D-169).
 */
export function useCompleteOnboarding() {
  const queryClient = useQueryClient();
  return useMutation<OnboardingResult, unknown, OnboardingInput>({
    mutationFn: async (input) => {
      const { data } = await apiClient.post<ApiEnvelope<{ profile: unknown; dating?: unknown }>>(
        '/pregnancy/onboarding',
        compact(input),
      );
      const body = data.data as { profile: unknown; dating?: unknown };
      return {
        profile: pregnancyProfileSchema.parse(body.profile),
        dating: onboardingDatingSchema.parse(body.dating ?? null),
      };
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.all });
      invalidateMessages(queryClient);
    },
  });
}
