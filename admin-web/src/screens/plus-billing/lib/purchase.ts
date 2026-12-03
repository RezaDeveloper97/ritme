type Translations = Record<string, string>;

interface Purchased {
  kind: string;
  plan: { code: string; title: Translations } | null;
  pack: { code: string | null; title: Translations; credits: number | null } | null;
}

/**
 * What an invoice bought (BE01-2): a credit pack is «title · N credits» (its code when the title is empty, e.g. the
 * pack row was deleted), a plan period its title; null when neither is known (the caller shows its own fallback).
 */
export function purchaseLabel(
  p: Purchased,
  localize: (t: Translations) => string,
  packCredits: (title: string, count: number) => string,
): string | null {
  if (p.kind === 'credit_pack' && p.pack) {
    const title = localize(p.pack.title) || p.pack.code || '';
    return p.pack.credits !== null ? packCredits(title, p.pack.credits) : title || null;
  }
  return p.plan ? localize(p.plan.title) || p.plan.code : null;
}
