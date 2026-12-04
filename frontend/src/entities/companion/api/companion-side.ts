'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { z } from 'zod';

import { type ApiEnvelope, apiClient, getApiErrorStatus } from '@/shared/api';
import { isAuthenticated } from '@/shared/session';

import {
  COMPANION_PHASES,
  type CompanionArticle,
  type CompanionForecast,
  type CompanionHome,
  type CompanionPartner,
  type CompanionSignals,
  type SharedAppointment,
  type SharedCycleView,
  type SharedMedication,
  type ViewerLink,
} from '../model/companion-side';
import {
  ACCESS_LEVELS,
  COMPANION_SECTIONS,
  COMPANION_SIGNALS,
  type CompanionGrants,
  type CompanionSection,
} from '../model/types';
import { actionPrefsSchema, readGoals } from './schema';

/*
 * The companion's routes (B-N4-02 accept / links / leave, B-N4-03 home), Go
 * only. The invite code goes only into the accept body — never logged,
 * persisted or put in a URL. Section views are minimised server-side and
 * validated leniently here: a missing or malformed section reads as "not
 * shared" (null), the most private reading.
 */

export const companionSideKeys = {
  all: ['companion-side'] as const,
  home: () => [...companionSideKeys.all, 'home'] as const,
  links: () => [...companionSideKeys.all, 'links'] as const,
  /** The «یادگیری» blog of one link (null = the server's default, the first partner). */
  articles: (linkId: number | null) => [...companionSideKeys.all, 'articles', linkId] as const,
};

const level = z.enum(ACCESS_LEVELS).catch('none');
const grantsSchema = z.record(z.string(), z.unknown()).transform((raw): CompanionGrants => {
  const out = {} as CompanionGrants;
  for (const s of COMPANION_SECTIONS) out[s] = level.parse(raw[s]);
  return out;
});
const num = z.number().nullable().catch(null);
const str = z.string().nullable().catch(null);

/** v2 link settings as the member sees them (goals + preferred actions); defaults for an older server. */
const settingsSchema = z
  .object({ goal: z.unknown().optional(), goals: z.unknown().optional(), action_prefs: actionPrefsSchema })
  .nullable()
  .catch(null)
  .optional()
  .transform((s) => ({ goals: readGoals(s?.goals, s?.goal), actionPrefs: s?.action_prefs ?? [] }));

/** v2 coarse signals: only a literal boolean is read, anything else is «not shared». */
const signalsSchema = z
  .record(z.string(), z.unknown())
  .nullable()
  .catch(null)
  .optional()
  .transform((raw): CompanionSignals => {
    const out = {} as CompanionSignals;
    for (const s of COMPANION_SIGNALS) {
      const v = raw?.[s];
      out[s] = typeof v === 'boolean' ? v : null;
    }
    return out;
  });

export const viewerLinkSchema = z
  .object({
    id: z.number(),
    type: z.enum(['partner', 'spouse']).catch('partner'),
    owner: z.object({ id: z.number(), name: str }),
    accepted_at: str.optional(),
    grants: grantsSchema,
    can_record_for: z.array(z.string()).nullable().catch([]).optional(),
    family: z
      .object({ id: z.number(), shared_child_ids: z.array(z.number()).nullable().catch([]).optional() })
      .nullable()
      .catch(null)
      .optional(),
    settings: settingsSchema,
  })
  .transform(
    (l): ViewerLink => ({
      id: l.id,
      type: l.type,
      owner: { id: l.owner.id, name: l.owner.name?.trim() || null },
      acceptedAt: l.accepted_at ?? null,
      grants: l.grants,
      canRecordFor: (l.can_record_for ?? []).filter((s): s is CompanionSection =>
        (COMPANION_SECTIONS as readonly string[]).includes(s),
      ),
      family: l.family ? { id: l.family.id, sharedChildIds: l.family.shared_child_ids ?? [] } : null,
      settings: l.settings,
    }),
  );

/*
 * Her cycle as a member sees it. Lateness is never shown on the member side
 * (T-M9-02, SPEC v6 §1.7): the Go API no longer sends `days_late`, and an
 * older payload (Laravel) that still carries it is ignored — the key is not
 * even read. A late owner's cycle day / days-to-period arrive as null.
 */
const cycleSchema = z
  .object({
    date: z.string(),
    has_data: z.boolean().catch(false),
    cycle_day: num.optional(),
    cycle_length: num.optional(),
    main_phase: str.optional(),
    days_to_period: num.optional(),
    predicted_next_period_start: str.optional(),
  })
  .transform(
    (c): SharedCycleView => ({
      date: c.date,
      hasData: c.has_data,
      cycleDay: c.cycle_day ?? null,
      cycleLength: c.cycle_length ?? null,
      mainPhase: c.main_phase ?? null,
      daysToPeriod: c.days_to_period ?? null,
      predictedNextPeriodStart: c.predicted_next_period_start ?? null,
    }),
  );

const pregnancySchema = z
  .object({ is_active: z.boolean().catch(false), current_week: num.optional(), trimester: num.optional() })
  .transform((p) => ({ isActive: p.is_active, currentWeek: p.current_week ?? null, trimester: p.trimester ?? null }));

/*
 * Meds and appointments: the member projection is an allow-list server-side
 * (no notes, topic, result note, prep or other free text). Only the fields
 * the card shows are read here, so an older, fuller payload changes nothing.
 */
const medSchema = z
  .object({ id: z.number(), title: z.string().catch(''), times: z.array(z.string()).nullable().catch([]).optional() })
  .transform((m): SharedMedication => ({ id: m.id, title: m.title, times: m.times ?? [] }));

const appointmentSchema = z
  .object({ id: z.number(), title: z.string().catch(''), scheduled_at: str.optional(), days_until: num.optional() })
  .transform(
    (a): SharedAppointment => ({
      id: a.id,
      title: a.title,
      scheduledAt: a.scheduled_at ?? null,
      daysUntil: a.days_until ?? null,
    }),
  );

const symptomsSchema = z
  .object({ days: z.array(z.unknown()).catch([]) })
  .transform((s) => s.days.length);

/** A section view: null when not shared (or unreadable). */
function section<T extends z.ZodType>(schema: T) {
  return schema.nullable().catch(null).optional();
}

const forecastDaySchema = z
  .object({ date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/), in_days: z.number().int().min(0) })
  .transform((d) => ({ date: d.date, inDays: d.in_days }))
  .nullable()
  .catch(null);

/** Her forecast, read leniently: a malformed part reads as "not shared". */
const forecastSchema = z
  .object({
    next_period: forecastDaySchema.optional(),
    in_period: z.boolean().nullable().catch(null).optional(),
    next_ovulation: forecastDaySchema.optional(),
    fertile_now: z.boolean().nullable().catch(null).optional(),
  })
  .transform(
    (f): CompanionForecast => ({
      nextPeriod: f.next_period ?? null,
      inPeriod: f.in_period ?? null,
      nextOvulation: f.next_ovulation ?? null,
      fertileNow: f.fertile_now ?? null,
    }),
  )
  .nullable()
  .catch(null);

const partnerSchema = z
  .object({
    link: viewerLinkSchema,
    partner_name: str.optional(),
    cycle: section(cycleSchema),
    pregnancy: section(pregnancySchema),
    symptoms: section(symptomsSchema),
    meds: section(z.array(medSchema)),
    appointments: section(z.array(appointmentSchema)),
    phase: z.enum(COMPANION_PHASES).catch('general'),
    note: str.optional(),
    tips: z
      .array(z.object({ key: z.string(), title: z.string(), body: str.optional() }))
      .catch([]),
    child: z.unknown().optional(),
    signals: signalsSchema,
    forecast: forecastSchema.optional(),
  })
  .transform(
    (p): CompanionPartner => ({
      link: p.link,
      partnerName: p.partner_name?.trim() || p.link.owner.name,
      cycle: p.cycle ?? null,
      pregnancy: p.pregnancy ?? null,
      symptomDays: p.symptoms ?? null,
      meds: p.meds ?? null,
      appointments: p.appointments ?? null,
      phase: p.phase,
      note: p.note ?? null,
      tips: p.tips.map((t) => ({ key: t.key, title: t.title, body: t.body ?? null })),
      child: p.child ?? null,
      signals: p.signals,
      forecast: p.forecast ?? null,
    }),
  );

/** A companion article card; every optional field reads as null when absent or malformed. */
export const companionArticleSchema = z
  .object({
    id: z.number(),
    slug: z.string(),
    title: str.optional(),
    excerpt: str.optional(),
    read_time_minutes: num.optional(),
    image_url: str.optional(),
    category: str.optional(),
    published_at: str.optional(),
  })
  .transform(
    (a): CompanionArticle => ({
      id: a.id,
      slug: a.slug,
      title: a.title ?? null,
      excerpt: a.excerpt ?? null,
      readTimeMinutes: a.read_time_minutes ?? null,
      imageUrl: a.image_url ?? null,
      category: a.category ?? null,
      publishedAt: a.published_at ?? null,
    }),
  );

export const companionHomeSchema = z
  .object({
    viewer: z.object({ id: z.number(), name: str.optional() }),
    has_partners: z.boolean().catch(false),
    partners: z.array(partnerSchema).catch([]),
    empty_state: z
      .object({ title: z.string(), body: z.string(), action_label: z.string() })
      .nullable()
      .catch(null)
      .optional(),
    articles: z.array(companionArticleSchema).catch([]),
  })
  .transform(
    (h): CompanionHome => ({
      viewer: { id: h.viewer.id, name: h.viewer.name?.trim() || null },
      hasPartners: h.has_partners && h.partners.length > 0,
      partners: h.partners,
      emptyState: h.empty_state
        ? { title: h.empty_state.title, body: h.empty_state.body, actionLabel: h.empty_state.action_label }
        : null,
      articles: h.articles,
    }),
  );

/** GET /companion/home — 403 `not_companion_account` for a woman's account. */
export async function fetchCompanionHome(): Promise<CompanionHome> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/companion/home');
  return companionHomeSchema.parse(data.data);
}

/** GET /companions/links — the owners who made this account their companion. */
export async function fetchCompanionLinks(): Promise<ViewerLink[]> {
  const { data } = await apiClient.get<ApiEnvelope<unknown>>('/companions/links');
  return z.array(viewerLinkSchema).parse(data.data ?? []);
}

export function useCompanionHome(enabled = true) {
  return useQuery({
    queryKey: companionSideKeys.home(),
    queryFn: fetchCompanionHome,
    enabled: enabled && isAuthenticated(),
    staleTime: 60_000,
    // 403 (not a companion account) is an answer, not a blip.
    retry: (count, error) => getApiErrorStatus(error) !== 403 && count < 2,
  });
}

export function useCompanionLinks(enabled = true) {
  return useQuery({
    queryKey: companionSideKeys.links(),
    queryFn: fetchCompanionLinks,
    enabled: enabled && isAuthenticated(),
    staleTime: 30_000,
  });
}

/**
 * POST /companions/accept {code} — one-time; a wrong, used or expired code is a
 * uniform 422 `invite_invalid`, throttled (429) after a few tries.
 */
export function useAcceptCompanion() {
  const queryClient = useQueryClient();
  return useMutation<ViewerLink, unknown, string>({
    mutationFn: async (code) => {
      const { data } = await apiClient.post<ApiEnvelope<unknown>>('/companions/accept', { code });
      return viewerLinkSchema.parse(data.data);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: companionSideKeys.all });
    },
  });
}

/** DELETE /companions/links/{id} — the companion leaves; access ends at once. */
export function useLeaveCompanionLink() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, number>({
    mutationFn: async (id) => {
      await apiClient.delete(`/companions/links/${id}`);
    },
    onSuccess: (_, id) => {
      queryClient.setQueryData<ViewerLink[]>(companionSideKeys.links(), (rows) => rows?.filter((l) => l.id !== id));
      void queryClient.invalidateQueries({ queryKey: companionSideKeys.all });
    },
  });
}

export type AcceptErrorKind = 'invalid' | 'taken' | 'throttled' | 'generic';

/**
 * Which message a failed accept shows: wrong/used/expired (422), already someone's companion (409
 * `companion_member_taken` — a man links to one partner only), too many tries (429), or anything else.
 */
export function acceptErrorKind(error: unknown): AcceptErrorKind {
  const status = getApiErrorStatus(error);
  if (status === 409) return 'taken';
  if (status === 422 || status === 404) return 'invalid';
  if (status === 429) return 'throttled';
  return 'generic';
}

/**
 * What accepting a code would share (`POST /family/invites/preview`, Go only, T-M11-08). Only the fields the
 * «تایید اتصال» screen needs are kept; the code itself is never stored.
 */
export interface InvitePreview {
  /** The owner's first name (`owner.first_name`); null when hidden or missing. */
  ownerFirstName: string | null;
  role: string | null;
  /** Shared domain codes (levels dropped — the member screen shows none of them). */
  domains: string[];
  expiresAt: string | null;
}

const invitePreviewSchema = z
  .object({
    owner: z.object({ first_name: str.optional() }).nullable().catch(null).optional(),
    // The v2 contract named it flat; read either shape.
    owner_first_name: str.optional(),
    role: str.optional(),
    domains: z
      .array(z.union([z.object({ domain: z.string() }).transform((d) => d.domain), z.string()]))
      .catch([])
      .optional(),
    expires_at: str.optional(),
  })
  .transform(
    (p): InvitePreview => ({
      ownerFirstName: (p.owner?.first_name ?? p.owner_first_name ?? '').trim() || null,
      role: p.role ?? null,
      domains: p.domains ?? [],
      expiresAt: p.expires_at ?? null,
    }),
  );

/** POST /family/invites/preview {code} — throttled and refused (422) exactly like accept; nothing is written. */
export async function fetchInvitePreview(code: string): Promise<InvitePreview> {
  const { data } = await apiClient.post<ApiEnvelope<unknown>>('/family/invites/preview', { code });
  return invitePreviewSchema.parse(data.data ?? {});
}

/** The preview as a mutation: it is a POST answered per typed code, never cached. */
export function useInvitePreview() {
  return useMutation<InvitePreview, unknown, string>({ mutationFn: fetchInvitePreview });
}

/** A preview the server does not have (Laravel production: 404 / 405) — skip straight to accept. */
export function isPreviewUnsupported(error: unknown): boolean {
  const status = getApiErrorStatus(error);
  return status === 404 || status === 405;
}
