import { describe, expect, it } from 'vitest';

import { cityServiceKeys } from './keys';

describe('cityServiceKeys.allSlots', () => {
  it('is a prefix of every slot list key, so a booking write refreshes them all', () => {
    const prefix = cityServiceKeys.allSlots();
    for (const key of [cityServiceKeys.slots(3, 9), cityServiceKeys.slots(4, null)]) {
      expect(key.slice(0, prefix.length)).toEqual([...prefix]);
    }
  });

  it('does not reach the bookings or listing keys', () => {
    const prefix = JSON.stringify(cityServiceKeys.allSlots()).slice(0, -1);
    expect(JSON.stringify(cityServiceKeys.bookings()).startsWith(prefix)).toBe(false);
    expect(JSON.stringify(cityServiceKeys.listing(3)).startsWith(prefix)).toBe(false);
  });
});
