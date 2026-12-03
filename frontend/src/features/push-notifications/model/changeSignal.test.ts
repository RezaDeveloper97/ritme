import { describe, expect, it, vi } from 'vitest';

import { ivfKeys } from '@/entities/ivf';

import { CHANGE_WINDOW_MS, createChangeSignal, isScheduleSave } from './changeSignal';

describe('schedule change signal', () => {
  it('fires when a save invalidates a schedule query (onSuccess runs before the success is reported)', () => {
    const fire = vi.fn();
    const signal = createChangeSignal(fire);
    signal.scheduleInvalidated(1000);
    expect(fire).not.toHaveBeenCalled();
    signal.mutationSucceeded(1003);
    expect(fire).toHaveBeenCalledTimes(1);
  });

  it('fires in the other order too (a caller invalidating after the save)', () => {
    const fire = vi.fn();
    const signal = createChangeSignal(fire);
    signal.mutationSucceeded(1000);
    signal.scheduleInvalidated(1000 + CHANGE_WINDOW_MS);
    expect(fire).toHaveBeenCalledTimes(1);
  });

  it('stays quiet for a refetch or an invalidation on its own', () => {
    const fire = vi.fn();
    const signal = createChangeSignal(fire);
    signal.scheduleInvalidated(1000);
    signal.scheduleInvalidated(1500);
    expect(fire).not.toHaveBeenCalled();
  });

  it('stays quiet for a save that touches no schedule query', () => {
    const fire = vi.fn();
    const signal = createChangeSignal(fire);
    signal.mutationSucceeded(1000);
    signal.mutationSucceeded(1200);
    expect(fire).not.toHaveBeenCalled();
  });

  it('does not pair halves that are too far apart', () => {
    const fire = vi.fn();
    const signal = createChangeSignal(fire);
    signal.scheduleInvalidated(1000);
    signal.mutationSucceeded(1001 + CHANGE_WINDOW_MS);
    expect(fire).not.toHaveBeenCalled();
  });

  it('fires once for the several queries one save invalidates, and again for the next save', () => {
    const fire = vi.fn();
    const signal = createChangeSignal(fire);
    signal.scheduleInvalidated(1000);
    signal.scheduleInvalidated(1000);
    signal.scheduleInvalidated(1001);
    signal.mutationSucceeded(1002);
    expect(fire).toHaveBeenCalledTimes(1);
    // A late invalidation of the same save has no success left to pair with.
    signal.scheduleInvalidated(1010);
    expect(fire).toHaveBeenCalledTimes(1);
    signal.mutationSucceeded(1011);
    expect(fire).toHaveBeenCalledTimes(2);
  });
});

describe('keyed schedule saves', () => {
  it('knows the settings screen saves', () => {
    expect(isScheduleSave(['notification-settings', 'update'])).toBe(true);
    expect(isScheduleSave(['cycle-settings', 'reminders', 'update'])).toBe(true);
  });

  it('knows an IVF write that moves a care reminder', () => {
    expect(isScheduleSave(ivfKeys.reminderWrite())).toBe(true);
  });

  it('leaves every other save to the invalidation pairing', () => {
    expect(isScheduleSave(undefined)).toBe(false);
    expect(isScheduleSave([])).toBe(false);
    expect(isScheduleSave(['cycle-settings', 'update'])).toBe(false);
    expect(isScheduleSave(['privacy-consents', 'update'])).toBe(false);
    expect(isScheduleSave(ivfKeys.home())).toBe(false);
  });
});
