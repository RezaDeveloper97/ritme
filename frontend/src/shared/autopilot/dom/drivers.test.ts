import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { PILOT_EMPTY_ATTR, PILOT_KIND_ATTR } from '@/shared/pilot';

import type { ActContext } from '../core/runner';
import { operate, type Hand } from './drivers';

/**
 * FE21-1: the log sheet's weight/BBT stepper shows a placeholder number (last reading or a default) while its
 * value is still null, and its first press only adopts that number. The node test env has no DOM library, so
 * the stepper is a minimal fake with the same surface the driver reads: the group's attributes, its
 * `<output>` text and its two buttons, behaving like `BigStepper`.
 */
function fakeStepper(opts: { value: number | null; placeholder: number; step: number; markEmpty: boolean }) {
  let value = opts.value;
  const attrs = new Map<string, string>([[PILOT_KIND_ATTR, 'stepper']]);
  const sync = () => {
    if (opts.markEmpty && value === null) attrs.set(PILOT_EMPTY_ATTR, '');
    else attrs.delete(PILOT_EMPTY_ATTR);
  };
  sync();
  const output = {
    get textContent() {
      return String(value ?? opts.placeholder);
    },
  };
  const down = { disabled: false, dir: -1 };
  const up = { disabled: false, dir: 1 };
  const group = {
    getAttribute: (name: string) => attrs.get(name) ?? null,
    hasAttribute: (name: string) => attrs.has(name),
    querySelector: (sel: string) => (sel === 'output' ? output : null),
    querySelectorAll: (sel: string) => (sel === 'button' ? [down, up] : []),
  };
  const nudge = (button: unknown) => {
    const { dir } = button as typeof up;
    // BigStepper: the first press on an empty value adopts the placeholder, later presses step.
    value = value === null ? opts.placeholder : Math.round((value + dir * opts.step) * 10) / 10;
    sync();
  };
  const hand: Hand = {
    press: async (el) => nudge(el),
    pressAgain: async (el) => nudge(el),
    reach: async () => undefined,
  };
  return { el: group as unknown as HTMLElement, hand, value: () => value };
}

const ctx = { config: { timeouts: { verifyMs: 50 } } } as unknown as ActContext;

describe('stepper driver', () => {
  beforeEach(() => {
    vi.stubGlobal('requestAnimationFrame', (cb: () => void) => setTimeout(cb, 0));
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('sets a value on an empty stepper: adopts the placeholder, then steps to the target', async () => {
    const s = fakeStepper({ value: null, placeholder: 60, step: 0.1, markEmpty: true });
    const result = await operate('set', s.el, 62, ctx, s.hand);
    expect(result.ok).toBe(true);
    expect(s.value()).toBe(62);
  });

  it('a target equal to the placeholder is really set, not reported as already there', async () => {
    const s = fakeStepper({ value: null, placeholder: 60, step: 0.1, markEmpty: true });
    const result = await operate('set', s.el, 60, ctx, s.hand);
    expect(result.ok).toBe(true);
    expect(s.value()).toBe(60);
  });

  it('steps down from the placeholder too', async () => {
    const s = fakeStepper({ value: null, placeholder: 36.5, step: 0.1, markEmpty: true });
    const result = await operate('set', s.el, 36.2, ctx, s.hand);
    expect(result.ok).toBe(true);
    expect(s.value()).toBe(36.2);
  });

  it('a committed value equal to the target needs no press', async () => {
    const s = fakeStepper({ value: 60, placeholder: 60, step: 0.1, markEmpty: true });
    const press = vi.spyOn(s.hand, 'press');
    const result = await operate('set', s.el, 60, ctx, s.hand);
    expect(result.ok).toBe(true);
    expect(press).not.toHaveBeenCalled();
  });

  it('a stepper that does not mark itself empty keeps the old reading (placeholder counts as the value)', async () => {
    const s = fakeStepper({ value: null, placeholder: 60, step: 0.1, markEmpty: false });
    const result = await operate('set', s.el, 60, ctx, s.hand);
    expect(result.ok).toBe(true);
    expect(s.value()).toBeNull();
  });
});
