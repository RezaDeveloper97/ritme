import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  captureNativeDevice,
  nativeChannelVersion,
  nativeDeviceInitScript,
  nativeDeviceToken,
  nativePayChannel,
  parseDeviceHash,
  parseNativeVersion,
  POKE_GAP_MS,
  POKE_URL,
  pokeNativeChannel,
  stripDeviceHash,
} from './device';

const token = 'a1'.repeat(32);

describe('native device hash', () => {
  it('reads a well-formed secret', () => {
    expect(parseDeviceHash(`#nd=${token}`)).toBe(token);
    expect(parseDeviceHash(`#tab=2&nd=${token}`)).toBe(token);
    expect(parseDeviceHash(`#nd=${token}&nv=2`)).toBe(token);
  });

  it('refuses anything else', () => {
    expect(parseDeviceHash('')).toBeNull();
    expect(parseDeviceHash('#nd=short')).toBeNull();
    expect(parseDeviceHash(`#nd=${token.toUpperCase()}`)).toBeNull();
    expect(parseDeviceHash(`#nd=${token}00`)).toBeNull();
  });

  it('reads the channel version next to the secret', () => {
    expect(parseNativeVersion(`#nd=${token}&nv=2`)).toBe(2);
    expect(parseNativeVersion(`#nv=3&nd=${token}`)).toBe(3);
    // An app from before the flag existed.
    expect(parseNativeVersion(`#nd=${token}`)).toBe(1);
    // An unreadable flag is no reason to drop the channel, only the poke.
    for (const nv of ['', '0', '-2', '2.5', 'abc', '02', '99999']) {
      expect(parseNativeVersion(`#nd=${token}&nv=${nv}`)).toBe(1);
    }
  });

  it('has no version without a secret', () => {
    expect(parseNativeVersion('')).toBe(0);
    expect(parseNativeVersion('#nv=2')).toBe(0);
    expect(parseNativeVersion('#nd=short&nv=2')).toBe(0);
  });

  it('removes only the secret and its version from the hash', () => {
    expect(stripDeviceHash(`#nd=${token}`)).toBe('');
    expect(stripDeviceHash(`#nd=${token}&nv=2`)).toBe('');
    expect(stripDeviceHash(`#tab=2&nd=${token}`)).toBe('#tab=2');
    expect(stripDeviceHash(`#nv=2&tab=2&nd=${token}`)).toBe('#tab=2');
    expect(stripDeviceHash('#section')).toBe('#section');
  });
});

/** A tab as far as device.ts looks at it: an address, a history and a session store. */
function stubTab(hash: string, stored: Record<string, string> = {}) {
  const store = new Map(Object.entries(stored));
  const location = { pathname: '/fa/splash', search: '?x=1', hash, href: `https://beta.ritme.app/fa/splash?x=1${hash}` };
  const sessionStorage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
    removeItem: (key: string) => void store.delete(key),
  };
  const history = {
    state: { kept: true },
    replaceState: vi.fn((_state: unknown, _title: string, url: string) => {
      location.hash = url.includes('#') ? url.slice(url.indexOf('#')) : '';
    }),
  };
  vi.stubGlobal('window', { location, sessionStorage, history });
  vi.stubGlobal('location', location);
  vi.stubGlobal('sessionStorage', sessionStorage);
  vi.stubGlobal('history', history);
  return { store, location, history };
}

describe('capturing the launch hash', () => {
  afterEach(() => vi.unstubAllGlobals());

  const captures: Array<[string, () => void]> = [
    ['the module', () => void captureNativeDevice()],
    ['the inline script', () => void new Function(nativeDeviceInitScript)()],
  ];

  for (const [name, capture] of captures) {
    it(`${name} keeps the secret and version for the tab and cleans the address`, () => {
      const tab = stubTab(`#nd=${token}&nv=2`);
      capture();
      expect(nativeDeviceToken()).toBe(token);
      expect(nativeChannelVersion()).toBe(2);
      expect(tab.history.replaceState).toHaveBeenCalledWith({ kept: true }, '', '/fa/splash?x=1');
    });

    it(`${name} keeps the rest of the hash`, () => {
      const tab = stubTab(`#tab=2&nd=${token}`);
      capture();
      expect(tab.history.replaceState).toHaveBeenCalledWith({ kept: true }, '', '/fa/splash?x=1#tab=2');
      expect(nativeChannelVersion()).toBe(1);
    });

    it(`${name} takes an unreadable version as 1`, () => {
      stubTab(`#nd=${token}&nv=two`);
      capture();
      expect(nativeDeviceToken()).toBe(token);
      expect(nativeChannelVersion()).toBe(1);
    });

    it(`${name} leaves a plain browser alone`, () => {
      const tab = stubTab('#section');
      capture();
      expect(tab.history.replaceState).not.toHaveBeenCalled();
      expect(tab.store.size).toBe(0);
      expect(nativeDeviceToken()).toBeNull();
      expect(nativeChannelVersion()).toBe(0);
    });

    it(`${name} survives blocked storage`, () => {
      stubTab(`#nd=${token}&nv=2`);
      const blocked = {
        getItem: () => {
          throw new Error('blocked');
        },
        setItem: () => {
          throw new Error('blocked');
        },
      };
      vi.stubGlobal('sessionStorage', blocked);
      (window as unknown as { sessionStorage: unknown }).sessionStorage = blocked;
      expect(capture).not.toThrow();
      expect(nativeDeviceToken()).toBeNull();
      expect(nativeChannelVersion()).toBe(0);
    });
  }

  for (const [name, capture] of captures) {
    it(`${name} keeps a store build's payment channel and takes it out of the address`, () => {
      const tab = stubTab(`#nd=${token}&nv=2&pc=bazaar`);
      capture();
      expect(nativePayChannel()).toBe('bazaar');
      expect(tab.history.replaceState).toHaveBeenCalledWith({ kept: true }, '', '/fa/splash?x=1');
    });

    it(`${name} has no payment channel for an app that names none, or names a malformed one`, () => {
      stubTab(`#nd=${token}&nv=2`, { ritme_native_pay_channel: 'bazaar' });
      capture();
      expect(nativePayChannel()).toBeNull();
      stubTab(`#nd=${token}&pc=Bazaar!`);
      capture();
      expect(nativePayChannel()).toBeNull();
    });

    it(`${name} never takes a payment channel from a plain browser`, () => {
      stubTab('#pc=bazaar');
      capture();
      expect(nativePayChannel()).toBeNull();
    });
  }

  it('remembers the payment channel after the hash is gone', () => {
    stubTab('', { ritme_native_device: token, ritme_native_version: '2', ritme_native_pay_channel: 'bazaar' });
    expect(nativePayChannel()).toBe('bazaar');
    stubTab('', { ritme_native_pay_channel: 'bazaar' });
    expect(nativePayChannel()).toBeNull();
  });

  it('remembers both after the hash is gone (a later navigation in the same tab)', () => {
    stubTab('', { ritme_native_device: token, ritme_native_version: '2' });
    expect(nativeDeviceToken()).toBe(token);
    expect(nativeChannelVersion()).toBe(2);
  });

  it('reads a secret stored by an older build (no version) as version 1', () => {
    stubTab('', { ritme_native_device: token });
    expect(nativeChannelVersion()).toBe(1);
  });

  it('is nothing on the server', () => {
    expect(captureNativeDevice()).toBeNull();
    expect(nativeChannelVersion()).toBe(0);
    expect(pokeNativeChannel(1e12)).toBe(false);
  });
});

describe('poking the app', () => {
  afterEach(() => vi.unstubAllGlobals());

  // The gate is module state, so every case starts well after the last one's poke.
  let clock = 1_000_000;
  const later = () => (clock += 10 * POKE_GAP_MS);

  it('opens exactly the poll intent on a version 2 app', () => {
    const tab = stubTab('', { ritme_native_device: token, ritme_native_version: '2' });
    expect(pokeNativeChannel(later())).toBe(true);
    expect(tab.location.href).toBe('intent://poll#Intent;scheme=ritme-native;package=web.ritme.app;end');
    expect(POKE_URL).toBe(tab.location.href);
  });

  it('never fires on an older app or in a plain browser (Chrome would open the store)', () => {
    for (const stored of [{ ritme_native_device: token }, { ritme_native_device: token, ritme_native_version: '1' }, {}]) {
      const tab = stubTab('', stored as Record<string, string>);
      const before = tab.location.href;
      expect(pokeNativeChannel(later())).toBe(false);
      expect(tab.location.href).toBe(before);
    }
    // A version alone, without the secret, is not an app.
    const tab = stubTab('', { ritme_native_version: '2' });
    expect(pokeNativeChannel(later())).toBe(false);
    expect(tab.location.href).not.toBe(POKE_URL);
  });

  it('fires once for a burst and again after the gap', () => {
    const tab = stubTab('', { ritme_native_device: token, ritme_native_version: '2' });
    const start = later();
    expect(pokeNativeChannel(start)).toBe(true);
    tab.location.href = 'reset';
    expect(pokeNativeChannel(start + 1)).toBe(false);
    expect(pokeNativeChannel(start + POKE_GAP_MS - 1)).toBe(false);
    expect(tab.location.href).toBe('reset');
    expect(pokeNativeChannel(start + POKE_GAP_MS)).toBe(true);
    expect(tab.location.href).toBe(POKE_URL);
  });

  it('never throws when the browser refuses the navigation', () => {
    const tab = stubTab('', { ritme_native_device: token, ritme_native_version: '2' });
    Object.defineProperty(tab.location, 'href', {
      set: () => {
        throw new Error('refused');
      },
    });
    expect(pokeNativeChannel(later())).toBe(false);
  });
});
