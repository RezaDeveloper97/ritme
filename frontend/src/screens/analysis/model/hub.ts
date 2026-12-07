import type { AnalysisSummary } from '@/entities/analysis';

/** Hub cards, in reading order. */
export const HUB_CARDS = ['cycle', 'recentCycles', 'symptoms', 'moodByPhase', 'sleepMood', 'weight', 'vitals', 'labs'] as const;
export type HubCard = (typeof HUB_CARDS)[number];

/**
 * Which life-stage hub `/analysis` shows. cycle / teen / menopause use this
 * hub (An_Hub); ttc gets An_Hub_TTC through AnalysisPage's `ttcHub` slot
 * (B-N3-11), postpartum and the companion fall back to this one until B-N5-07
 * (An_Hub_Post); pregnancy has no
 * cycle data, so it gets a placeholder until B-N3-12 (An_Hub_Preg).
 */
export type HubVariant = 'cycle' | 'teen' | 'menopause' | 'pregnancy';

export function hubVariant(mode: string | null): HubVariant {
  if (mode === 'teen' || mode === 'menopause' || mode === 'pregnancy') return mode;
  return 'cycle';
}

/**
 * Whether a life mode lands on this hub (and so reads `/analysis/summary`): ttc, pregnancy and postpartum have hubs
 * of their own. Used with the device's last-seen mode to start the summary read before the life-stage read answers.
 */
export function readsHubSummary(mode: string | null): boolean {
  return mode === 'cycle' || mode === 'teen' || mode === 'menopause';
}

/**
 * Cards a variant shows. Teens get no Plus upsell (B-N2-03 hides the Plus card
 * for them), so locked Plus cards are dropped; menopause drops the cycle cards
 * that only ask for cycles; the rest always render — a card without enough data
 * explains what is missing instead of disappearing.
 */
export function visibleCards(summary: AnalysisSummary, variant: HubVariant): HubCard[] {
  return HUB_CARDS.filter((card) => {
    const section = summary.sections[card];
    if (card === 'recentCycles' && !section.ready) return false;
    if (variant === 'teen' && section.locked) return false;
    // Menopause tracks no cycles (B-N3-14b): no «۲ سیکل کامل لازم است» card, no mood-by-phase.
    if (variant === 'menopause' && (card === 'moodByPhase' || (card === 'cycle' && !section.ready))) return false;
    return true;
  });
}

/** Whether a card's empty state may ask for more cycles (not in a mode without cycle tracking). */
export function asksForCycles(variant: HubVariant): boolean {
  return variant !== 'menopause';
}

/**
 * What a card has to show: `ready` = a real result (drawn in full), `pending` = not enough logged yet (one
 * line saying what is missing), `locked` = a Plus analysis the user isn't entitled to.
 */
export type CardState = 'ready' | 'pending' | 'locked';

export function cardState(card: HubCard, summary: AnalysisSummary): CardState {
  const s = summary.sections;
  if (s[card].locked) return 'locked';
  switch (card) {
    case 'cycle':
      // The bars are worth showing even before a median exists.
      return (s.cycle.ready && s.cycle.data?.medianCycle != null) || (s.cycle.data?.bars.length ?? 0) > 0 ? 'ready' : 'pending';
    case 'recentCycles':
      return s.recentCycles.ready && (s.recentCycles.data?.length ?? 0) > 0 ? 'ready' : 'pending';
    case 'symptoms':
      return (s.symptoms.data?.top.length ?? 0) > 0 || s.symptoms.data?.highlight ? 'ready' : 'pending';
    case 'moodByPhase':
      return s.moodByPhase.ready && (s.moodByPhase.data?.phases.length ?? 0) > 0 ? 'ready' : 'pending';
    case 'sleepMood':
      return s.sleepMood.ready && s.sleepMood.data ? 'ready' : 'pending';
    case 'weight':
      return s.weight.ready && s.weight.data?.current != null ? 'ready' : 'pending';
    case 'vitals':
      return s.vitals.ready && s.vitals.data ? 'ready' : 'pending';
    case 'labs':
      // Lab trends have no hub body yet (B-N6-06): the card only points at the labs screen.
      return 'pending';
  }
}

/**
 * The hub's three shelves, each in card order: results first, then what more logging would open, then what
 * Plus would — so a screen is never mostly empty cards.
 */
export function shelveCards(cards: readonly HubCard[], summary: AnalysisSummary): Record<CardState, HubCard[]> {
  const shelves: Record<CardState, HubCard[]> = { ready: [], pending: [], locked: [] };
  for (const card of cards) {
    const state = cardState(card, summary);
    // A «what is missing» row for weight or vitals only for someone who logs them: for everyone else it is
    // a chore the hub would be inventing.
    if (state === 'pending' && !tracksCard(card, summary)) continue;
    shelves[state].push(card);
  }
  return shelves;
}

/** Whether the user logs what a card reads: weight and vitals need one entry in the range; the rest always count. */
export function tracksCard(card: HubCard, summary: AnalysisSummary): boolean {
  const s = summary.sections;
  if (card === 'weight') {
    const w = s.weight.data;
    return (w?.logsInWindow ?? 0) > 0 || (w?.points ?? []).some((p) => p.value != null);
  }
  if (card === 'vitals') {
    const v = s.vitals.data;
    return Boolean(v?.bloodPressure || v?.bloodSugar || v?.heartRate);
  }
  return true;
}

/**
 * The top finding is only the «not enough data yet» nudge: the hub then shows its checklist (what each analysis
 * still needs, in its own unit — periods, logged days, weigh-ins) in place of one «N more days» sentence.
 */
export function isNudge(summary: AnalysisSummary): boolean {
  const { kind } = summary.topFinding;
  return kind === 'not_enough_data' || kind === 'no_data';
}

/** Periods still missing for the cycle-length minimum (0 once met or without cycle data). */
export function cyclesMissing(summary: AnalysisSummary): number {
  const c = summary.sections.cycle.data;
  return c ? Math.max(0, c.minCycles - c.basedOnCycles) : 0;
}

/** «−۰٫۶» style signed delta, one decimal (U+2212 minus, as the artboards print it). */
export function signedDecimal(value: number): { sign: '−' | '+' | ''; abs: string } {
  const rounded = Math.round(value * 10) / 10;
  const abs = Math.abs(rounded).toFixed(1).replace(/\.0$/, '');
  if (rounded === 0) return { sign: '', abs: '0' };
  return { sign: rounded < 0 ? '−' : '+', abs };
}

/**
 * A brand-new user's hub (the empty state): the top finding is a nudge and no
 * card has anything to show yet. §4.1 retired the `no_data` kind (no data is
 * the «N more days» nudge), so this reads the cards too.
 */
export function hasNoData(summary: AnalysisSummary): boolean {
  const { kind } = summary.topFinding;
  if (kind === 'no_data') return true;
  if (kind !== 'not_enough_data' && kind !== 'keep_logging') return false;
  const s = summary.sections;
  return (
    !Object.values(s).some((sec) => sec.ready) &&
    (s.cycle.data?.basedOnCycles ?? 0) === 0 &&
    (s.recentCycles.data?.length ?? 0) === 0 &&
    (s.symptoms.data?.top.length ?? 0) === 0 &&
    (s.weight.data?.points.length ?? 0) === 0 &&
    !s.vitals.data?.bloodPressure &&
    !s.vitals.data?.bloodSugar
  );
}
