import { describe, expect, it } from 'vitest';

import { avatarOf } from './avatar';

describe('avatarOf', () => {
  it('returns the pick of that user', () => {
    expect(avatarOf({ '7': 'curly', '8': 'bob' }, 7)).toBe('curly');
  });
  it('falls back to the default for an unknown user, a missing id or a stale code', () => {
    expect(avatarOf({ '7': 'curly' }, 9)).toBe('classic');
    expect(avatarOf({ '7': 'curly' }, null)).toBe('classic');
    expect(avatarOf({ '7': 'gone' }, 7)).toBe('classic');
  });
});
