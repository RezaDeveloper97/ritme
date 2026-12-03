import { describe, expect, it, vi } from 'vitest';

import type { Lab } from '../model/types';
import { confirmMarkersInOrder } from './confirm';

const lab = (step: number) => ({ id: 1, step }) as unknown as Lab;

describe('confirmMarkersInOrder', () => {
  it('confirms in order and resolves with the last lab, without calling onPartial', async () => {
    const seen: number[] = [];
    const onPartial = vi.fn();
    const out = await confirmMarkersInOrder([4, 5, 6], async (m) => (seen.push(m), lab(m)), onPartial);
    expect(seen).toEqual([4, 5, 6]);
    expect(out).toEqual(lab(6));
    expect(onPartial).not.toHaveBeenCalled();
  });

  it('hands over the lab of the earlier successes when a later one fails, then rethrows', async () => {
    const onPartial = vi.fn();
    const boom = new Error('network');
    const confirmOne = async (m: number) => {
      if (m === 3) throw boom;
      return lab(m);
    };
    await expect(confirmMarkersInOrder([1, 2, 3, 4], confirmOne, onPartial)).rejects.toBe(boom);
    expect(onPartial).toHaveBeenCalledTimes(1);
    expect(onPartial).toHaveBeenCalledWith(lab(2));
  });

  it('does not call onPartial when the first one fails, and refuses an empty list', async () => {
    const onPartial = vi.fn();
    await expect(
      confirmMarkersInOrder([1], () => Promise.reject(new Error('x')), onPartial),
    ).rejects.toThrow('x');
    expect(onPartial).not.toHaveBeenCalled();
    await expect(confirmMarkersInOrder([], async () => lab(0), onPartial)).rejects.toThrow('no marker to confirm');
  });
});
