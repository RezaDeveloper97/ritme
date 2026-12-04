/*
 * The companion's side of «همدم» (B-N4-05 on B-N4-02/03): the links a companion
 * account holds and the companion panel home (`GET /api/v1/companion/home`).
 * Camel-cased from the payloads; every section view is `null` without a grant.
 */
import type { CompanionAction, CompanionGoal, CompanionGrants, CompanionSection, CompanionSignal, CompanionType } from './types';

/** Length of a companion invite code (backend `internal/companion/code.go`). */
export const COMPANION_CODE_LENGTH = 6;

/** One link as the companion sees it (`POST /companions/accept`, `GET /companions/links`). */
export interface ViewerLink {
  id: number;
  type: CompanionType;
  owner: { id: number; name: string | null };
  acceptedAt: string | null;
  grants: CompanionGrants;
  /** Sections the owner lets the companion record for (edit grants). */
  canRecordFor: CompanionSection[];
  family: { id: number; sharedChildIds: number[] } | null;
  /** v2: what the owner wants from the companionship and which support she prefers (orders the cards). */
  settings: CompanionLinkSettings;
}

export interface CompanionLinkSettings {
  /** The owner's goals in her order; empty = not decided. */
  goals: CompanionGoal[];
  actionPrefs: CompanionAction[];
}

/**
 * Coarse today flags the owner chose to share (v2 «اسکوپ»): `null` = not
 * shared, `true`/`false` = a bare yes/no for today. Never the logged detail.
 */
export type CompanionSignals = Record<CompanionSignal, boolean | null>;

/**
 * Her cycle today, minimised (`companion/shared` cycle view). No lateness:
 * a member never sees how late her period is (T-M9-02).
 */
export interface SharedCycleView {
  date: string;
  hasData: boolean;
  cycleDay: number | null;
  cycleLength: number | null;
  mainPhase: string | null;
  daysToPeriod: number | null;
  predictedNextPeriodStart: string | null;
}

export interface SharedPregnancyView {
  isActive: boolean;
  currentWeek: number | null;
  trimester: number | null;
}

export interface SharedMedication {
  id: number;
  title: string;
  /** «HH:MM» dose times. */
  times: string[];
}

export interface SharedAppointment {
  id: number;
  title: string;
  /** ISO date-time with offset. */
  scheduledAt: string | null;
  daysUntil: number | null;
}

/** Tip phase of `companion/home` tips.go. */
export const COMPANION_PHASES = ['menstrual', 'follicular', 'fertile', 'luteal', 'pregnancy', 'general'] as const;
export type CompanionPhase = (typeof COMPANION_PHASES)[number];

export interface CompanionTip {
  key: string;
  title: string;
  body: string | null;
}

/** A day ahead in her forecast: ISO day (`YYYY-MM-DD`) and how many days from today. */
export interface CompanionForecastDay {
  date: string;
  inDays: number;
}

/**
 * Her forecast as the companion's «امروز» page reads it — each part null unless she turned on its consent for this
 * link (period days / fertile days) and shares her cycle. Predictions only, never her history.
 */
export interface CompanionForecast {
  nextPeriod: CompanionForecastDay | null;
  /** Today falls on one of her likely period days; null = not shared. */
  inPeriod: boolean | null;
  nextOvulation: CompanionForecastDay | null;
  /** Today falls in her likely fertile window; null = not shared. */
  fertileNow: boolean | null;
}

/** One partner card set on the companion home. */
export interface CompanionPartner {
  link: ViewerLink;
  partnerName: string | null;
  cycle: SharedCycleView | null;
  pregnancy: SharedPregnancyView | null;
  /** Number of days with logged symptoms in the last week; null = not shared. */
  symptomDays: number | null;
  meds: SharedMedication[] | null;
  appointments: SharedAppointment[] | null;
  phase: CompanionPhase;
  note: string | null;
  tips: CompanionTip[];
  /** v2 coarse signals; every key null when the server (or the owner) shares none. */
  signals: CompanionSignals;
  /** The shared child card (B-N5); always null for now. */
  child: unknown | null;
  /** Her likely period / ovulation days ahead; null when she shares neither. */
  forecast: CompanionForecast | null;
}

/** A companion article card (`GET /companion/home` articles, `GET /companion/articles`); read with `/articles/{slug}`. */
export interface CompanionArticle {
  id: number;
  slug: string;
  title: string | null;
  /** Plain-text summary (the API strips the editor's markup). */
  excerpt: string | null;
  readTimeMinutes: number | null;
  imageUrl: string | null;
  category: string | null;
  /** ISO day (`YYYY-MM-DD`) it went live. */
  publishedAt: string | null;
}

/** One page of the companion blog «یادگیری» (`GET /companion/articles`). */
export interface CompanionArticlesPage {
  /**
   * The chosen link's phase as the home reads it (`general` without a link or a readable cycle / pregnancy grant).
   * Kept in memory only — never in a URL, a log or the autopilot manifest (CLAUDE.md §11).
   */
  phase: CompanionPhase;
  /** The link the phase was read from; null without links. */
  linkId: number | null;
  partnerName: string | null;
  /** Every partner link, for the switch. */
  partners: { linkId: number; partnerName: string | null }[];
  /** Up to 6 articles written for the phase (for `general`, the ones for any phase). */
  forPhase: CompanionArticle[];
  /** This page of every companion article, phase-matched first. */
  items: CompanionArticle[];
  page: number;
  lastPage: number;
  total: number;
}

export interface CompanionHome {
  viewer: { id: number; name: string | null };
  hasPartners: boolean;
  partners: CompanionPartner[];
  /** Server copy for the no-link state; its action is always the code entry. */
  emptyState: { title: string; body: string; actionLabel: string } | null;
  articles: CompanionArticle[];
}
