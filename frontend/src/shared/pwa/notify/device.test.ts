import { describe, expect, it } from 'vitest';

import { parseDeviceHash, stripDeviceHash } from './device';

const token = 'a1'.repeat(32);

describe('native device hash', () => {
  it('reads a well-formed secret', () => {
    expect(parseDeviceHash(`#nd=${token}`)).toBe(token);
    expect(parseDeviceHash(`#tab=2&nd=${token}`)).toBe(token);
  });

  it('refuses anything else', () => {
    expect(parseDeviceHash('')).toBeNull();
    expect(parseDeviceHash('#nd=short')).toBeNull();
    expect(parseDeviceHash(`#nd=${token.toUpperCase()}`)).toBeNull();
    expect(parseDeviceHash(`#nd=${token}00`)).toBeNull();
  });

  it('removes only the secret from the hash', () => {
    expect(stripDeviceHash(`#nd=${token}`)).toBe('');
    expect(stripDeviceHash(`#tab=2&nd=${token}`)).toBe('#tab=2');
    expect(stripDeviceHash('#section')).toBe('#section');
  });
});
