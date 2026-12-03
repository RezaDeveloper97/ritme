import { describe, expect, it } from 'vitest';

import { purchaseLabel } from './purchase';

const localize = (t: Record<string, string>) => t.en ?? '';
const packCredits = (title: string, count: number) => `${title} · ${count} credits`;

describe('purchaseLabel', () => {
  it('names the credit pack and its credits', () => {
    const p = { kind: 'credit_pack', plan: null, pack: { code: 'credits_150', title: { en: '150 pack' }, credits: 150 } };
    expect(purchaseLabel(p, localize, packCredits)).toBe('150 pack · 150 credits');
  });
  it('falls back to the pack code when the title is gone', () => {
    const p = { kind: 'credit_pack', plan: null, pack: { code: 'credits_50', title: {}, credits: 50 } };
    expect(purchaseLabel(p, localize, packCredits)).toBe('credits_50 · 50 credits');
  });
  it('names the plan of a plan invoice', () => {
    const p = { kind: 'plan', plan: { code: 'plus_1m', title: { en: 'Plus monthly' } }, pack: null };
    expect(purchaseLabel(p, localize, packCredits)).toBe('Plus monthly');
  });
  it('is null when nothing is known', () => {
    expect(purchaseLabel({ kind: 'plan', plan: null, pack: null }, localize, packCredits)).toBeNull();
  });
});
