import { describe, expect, it } from 'vitest';

import type { FeedItem } from '@/entities/message';
import type { WeekTip } from '@/entities/pregnancy';

import { MAX_EXTRAS, selectPregnancySmartTip } from './smart-tip';

const week: WeekTip = { week: 12, title: 'هفتهٔ ۱۲', body: 'جنین اندازهٔ یک لیمو است.', readMinutes: 2, link: null };

const item = (over: Partial<FeedItem> = {}): FeedItem => ({
  slot: 'smart_tip', id: 1, alertId: null, ruleKey: 'tip.preg.symptom.nausea', version: 1, variant: 'a',
  kind: 'clinical', level: 'info', title: 'تهوع', body: 'وعده‌های کوچک بخور.', ctaText: null, ctaDeeplink: null,
  dismissible: true, evidence: null, ...over,
});
const advice = (id: number, title: string, body: string): FeedItem =>
  item({ slot: 'daily_advice', id, kind: 'content', ruleKey: `advice.preg.${id}`, title, body });

describe('selectPregnancySmartTip', () => {
  it('shows the week tip on a quiet day, with the trimester advice lines', () => {
    const tip = selectPregnancySmartTip(week, null, [advice(2, 'تغذیه', 'فولات'), advice(3, 'خواب', 'به پهلو بخواب')]);
    expect(tip).toMatchObject({ kind: 'week', title: 'هفتهٔ ۱۲', item: null });
    expect(tip?.extras.map((e) => e.text)).toEqual(['تغذیه: فولات', 'خواب: به پهلو بخواب']);
  });

  it("lets the engine's smart tip take the card", () => {
    const t = item();
    expect(selectPregnancySmartTip(week, t, [])).toMatchObject({ kind: 'message', title: 'تهوع', item: t });
  });

  it('keeps at most three lines, never repeating the body', () => {
    const lines = [1, 2, 3, 4].map((i) => advice(i + 1, `t${i}`, `b${i}`));
    expect(selectPregnancySmartTip(week, null, lines)?.extras).toHaveLength(MAX_EXTRAS);
    expect(selectPregnancySmartTip(week, null, [advice(2, '', week.body)])?.extras).toEqual([]);
  });

  it('renders nothing without a message or a week tip', () => {
    expect(selectPregnancySmartTip(null, null, [advice(2, 'a', 'b')])).toBeNull();
  });
});
