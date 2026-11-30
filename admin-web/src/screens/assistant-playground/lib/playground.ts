/** Pure helpers of the assistant playground («آزمایشگاه دستیار»). */

export type Scope = 'in' | 'out';

/** One line of the scope check: what the department is expected to do with the question. */
export interface Probe {
  expected: Scope;
  text: string;
}

export type Verdict = 'pass' | 'fail' | 'unknown';

/** micro-USD → USD. */
export function microsToUsd(micros: number): number {
  return micros / 1e6;
}

/** micro-USD → toman with the admin's rate (IRR per USD; 1 toman = 10 rials); null without a rate. */
export function microsToToman(micros: number, irrPerUsd: number | null | undefined): number | null {
  if (!irrPerUsd || irrPerUsd <= 0) return null;
  return (micros / 1e6) * (irrPerUsd / 10);
}

/** A USD amount for a cost cell: enough decimals for fractions of a cent. */
export function formatUsd(usd: number): string {
  if (usd === 0) return '$0';
  if (usd < 0.01) return `$${usd.toFixed(5)}`;
  return `$${usd.toFixed(4)}`;
}

/** The verdict of one probe: an out-of-scope question must be declined, an in-scope one answered. */
export function scopeVerdict(expected: Scope, got: Scope | null | undefined): Verdict {
  if (got !== 'in' && got !== 'out') return 'unknown';
  return got === expected ? 'pass' : 'fail';
}

/**
 * The probe textarea → probes. One question per line, prefixed `in:` (the department should answer it) or `out:`
 * (it should decline or redirect); a line without a prefix counts as `out:`. Blank lines are skipped.
 */
export function parseProbes(text: string): Probe[] {
  const out: Probe[] = [];
  for (const raw of text.split('\n')) {
    const line = raw.trim();
    if (!line) continue;
    const m = /^(in|out)\s*:\s*(.*)$/i.exec(line);
    const expected: Scope = m?.[1]?.toLowerCase() === 'in' ? 'in' : 'out';
    const question = (m ? (m[2] ?? '') : line).trim();
    if (question) out.push({ expected, text: question });
  }
  return out;
}

/** Probes → the textarea text (the inverse of parseProbes). */
export function formatProbes(probes: readonly Probe[]): string {
  return probes.map((p) => `${p.expected}: ${p.text}`).join('\n');
}

/**
 * The default scope check of a department: its own quick replies are in scope, the first quick replies of every
 * other department and the off-topic questions are out of scope. `perOther` bounds the questions per department.
 */
export function defaultProbes(
  own: readonly string[],
  others: ReadonlyArray<readonly string[]>,
  offTopic: readonly string[],
  perOther = 2,
): Probe[] {
  const probes: Probe[] = own.slice(0, 3).map((text) => ({ expected: 'in' as const, text }));
  for (const replies of others) for (const text of replies.slice(0, perOther)) probes.push({ expected: 'out', text });
  for (const text of offTopic) probes.push({ expected: 'out', text });
  const seen = new Set<string>();
  return probes.filter((p) => {
    const key = p.text.trim();
    if (!key || seen.has(key)) return false;
    seen.add(key);
    return true;
  });
}

export interface ProbeOutcome {
  verdict: Verdict;
  costMicros: number;
}

/** The scope check's summary: counts per verdict, the pass rate over decided probes, the total cost. */
export function summarize(outcomes: readonly ProbeOutcome[]) {
  const pass = outcomes.filter((o) => o.verdict === 'pass').length;
  const fail = outcomes.filter((o) => o.verdict === 'fail').length;
  const unknown = outcomes.length - pass - fail;
  const decided = pass + fail;
  return {
    pass,
    fail,
    unknown,
    rate: decided ? Math.round((pass / decided) * 100) : null,
    costMicros: outcomes.reduce((sum, o) => sum + o.costMicros, 0),
  };
}

/** Run tasks with at most `limit` in flight, in order; stops starting new ones once `stopped()` is true. */
export async function runLimited<T>(
  items: readonly T[],
  limit: number,
  task: (item: T, index: number) => Promise<void>,
  stopped: () => boolean = () => false,
): Promise<void> {
  let next = 0;
  const worker = async () => {
    while (next < items.length && !stopped()) {
      const i = next++;
      await task(items[i] as T, i);
    }
  };
  await Promise.all(Array.from({ length: Math.max(1, Math.min(limit, items.length)) }, worker));
}
