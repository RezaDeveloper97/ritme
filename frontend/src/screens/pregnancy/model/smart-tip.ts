import type { FeedItem } from '@/entities/message';
import type { WeekTip } from '@/entities/pregnancy';

/**
 * The pregnancy home's «نکتهٔ هوشمند» (D-216): the message engine decides. The `smart_tip` winner (a symptom logged
 * today or a combination of them — rules tip.preg.*) takes the card for the day; otherwise the card shows the week's
 * tip, which is weekly content, not a message. The engine's `daily_advice` lines of the trimester (advice.preg.*)
 * follow under it. All text is server-written; with neither a message nor a week tip the card renders nothing (§11).
 */
export interface PregnancySmartTip {
  /** `message`: the engine's smart tip of today; `week`: the week's tip. */
  kind: 'message' | 'week';
  title: string;
  body: string;
  /** The engine item behind a `message` card (for its button and its click event). */
  item: FeedItem | null;
  /** Up to {@link MAX_EXTRAS} advice lines: «title: body». */
  extras: Array<{ id: number; text: string }>;
}

export const MAX_EXTRAS = 3;

const clean = (v: string | null | undefined): string => (v ?? '').trim();

export function selectPregnancySmartTip(
  week: WeekTip | null | undefined,
  tip: FeedItem | null | undefined,
  advice: readonly FeedItem[],
): PregnancySmartTip | null {
  let head: Omit<PregnancySmartTip, 'extras'> | null = null;
  if (tip && (clean(tip.title) || clean(tip.body))) {
    head = { kind: 'message', title: clean(tip.title), body: clean(tip.body), item: tip };
  } else if (week && (clean(week.title) || clean(week.body))) {
    head = { kind: 'week', title: clean(week.title), body: clean(week.body), item: null };
  }
  if (!head) return null;
  const seen = new Set([head.body]);
  const extras: PregnancySmartTip['extras'] = [];
  for (const a of advice) {
    const body = clean(a.body);
    if (!body || seen.has(body)) continue;
    seen.add(body);
    extras.push({ id: a.id, text: clean(a.title) ? `${clean(a.title)}: ${body}` : body });
    if (extras.length === MAX_EXTRAS) break;
  }
  return { ...head, extras };
}
