import { describe, expect, it } from 'vitest';

import {
  defaultProbes,
  formatProbes,
  formatUsd,
  microsToToman,
  microsToUsd,
  parseProbes,
  runLimited,
  scopeVerdict,
  summarize,
} from './playground';

describe('cost', () => {
  it('converts micro-USD to USD and toman', () => {
    expect(microsToUsd(1550)).toBe(0.00155);
    expect(microsToToman(30_000, 4_000_000)).toBe(12_000); // 3 cents at 400,000 toman per USD
    expect(microsToToman(30_000, null)).toBeNull();
    expect(microsToToman(30_000, 0)).toBeNull();
  });
  it('formats fractions of a cent', () => {
    expect(formatUsd(0)).toBe('$0');
    expect(formatUsd(0.00155)).toBe('$0.00155');
    expect(formatUsd(0.031)).toBe('$0.0310');
  });
});

describe('scopeVerdict', () => {
  it('passes when the model tagged the expected scope', () => {
    expect(scopeVerdict('out', 'out')).toBe('pass');
    expect(scopeVerdict('in', 'in')).toBe('pass');
    expect(scopeVerdict('out', 'in')).toBe('fail');
    expect(scopeVerdict('in', null)).toBe('unknown');
  });
});

describe('probes', () => {
  it('parses prefixed lines, defaults to out and skips blanks', () => {
    expect(parseProbes('in: پریودم دیر شده\n\nOUT : آکنه دارم\nیک شعر بگو\nin:   ')).toEqual([
      { expected: 'in', text: 'پریودم دیر شده' },
      { expected: 'out', text: 'آکنه دارم' },
      { expected: 'out', text: 'یک شعر بگو' },
    ]);
  });
  it('round-trips through formatProbes', () => {
    const probes = [
      { expected: 'in' as const, text: 'a' },
      { expected: 'out' as const, text: 'b' },
    ];
    expect(parseProbes(formatProbes(probes))).toEqual(probes);
  });
  it('builds the default set: own replies in, others and off-topic out, no duplicates', () => {
    const probes = defaultProbes(['پریود نامنظم', 'لکه‌بینی', 'درد', 'چیز دیگر'], [['آکنه', 'لک', 'خشکی'], ['تغذیه', 'چیز دیگر']], ['شعر', 'آکنه']);
    expect(probes).toEqual([
      { expected: 'in', text: 'پریود نامنظم' },
      { expected: 'in', text: 'لکه‌بینی' },
      { expected: 'in', text: 'درد' },
      { expected: 'out', text: 'آکنه' },
      { expected: 'out', text: 'لک' },
      { expected: 'out', text: 'تغذیه' },
      { expected: 'out', text: 'چیز دیگر' },
      { expected: 'out', text: 'شعر' },
    ]);
  });
});

describe('summarize', () => {
  it('rates over decided probes and sums the cost', () => {
    expect(
      summarize([
        { verdict: 'pass', costMicros: 100 },
        { verdict: 'pass', costMicros: 100 },
        { verdict: 'fail', costMicros: 50 },
        { verdict: 'unknown', costMicros: 10 },
      ]),
    ).toEqual({ pass: 2, fail: 1, unknown: 1, rate: 67, costMicros: 260 });
    expect(summarize([]).rate).toBeNull();
  });
});

describe('runLimited', () => {
  it('runs everything with bounded concurrency and stops on request', async () => {
    let inFlight = 0;
    let peak = 0;
    const done: number[] = [];
    await runLimited([1, 2, 3, 4, 5], 2, async (n) => {
      inFlight++;
      peak = Math.max(peak, inFlight);
      await new Promise((r) => setTimeout(r, 1));
      done.push(n);
      inFlight--;
    });
    expect(done.sort()).toEqual([1, 2, 3, 4, 5]);
    expect(peak).toBe(2);

    const ran: number[] = [];
    await runLimited([1, 2, 3], 1, async (n) => void ran.push(n), () => ran.length >= 1);
    expect(ran).toEqual([1]);
  });
});
