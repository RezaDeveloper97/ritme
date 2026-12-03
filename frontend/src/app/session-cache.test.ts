import 'fake-indexeddb/auto';

import { QueryClient } from '@tanstack/react-query';
import { afterEach, describe, expect, it, vi } from 'vitest';

/**
 * FE21-2: a session that ends by a trusted 401 (or SessionGuard's "flag
 * without token") goes through `clearAuthToken`, not through `useLogout`, so
 * only a session-end hook can wipe the QueryClient before the next account
 * signs in on the same page.
 */
function fakeBrowser() {
  const store = new Map<string, string>([['ritme_token', 'a.b.c']]);
  vi.stubGlobal('window', {
    localStorage: {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    },
    dispatchEvent: vi.fn(),
  });
  vi.stubGlobal('document', { cookie: '', documentElement: { lang: 'fa' } });
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(null, { status: 204 }))));
}

async function load() {
  vi.resetModules();
  const session = await import('@/shared/session');
  const { clearCacheOnSessionEnd } = await import('./session-cache');
  return { ...session, clearCacheOnSessionEnd };
}

function seeded(): QueryClient {
  const client = new QueryClient();
  client.setQueryData(['user', 'current'], { id: 1 });
  client.setQueryData(['cycle', 'today'], { day: 3 });
  return client;
}

describe('clearCacheOnSessionEnd', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('wipes every cached query when the session ends outside an explicit logout', async () => {
    fakeBrowser();
    const { clearAuthToken, clearCacheOnSessionEnd } = await load();
    const client = seeded();
    clearCacheOnSessionEnd(client);

    clearAuthToken();

    expect(client.getQueryCache().getAll()).toHaveLength(0);
    expect(client.getQueryData(['cycle', 'today'])).toBeUndefined();
  });

  it('leaves the cache alone while the session goes on', async () => {
    fakeBrowser();
    const { clearCacheOnSessionEnd } = await load();
    const client = seeded();
    clearCacheOnSessionEnd(client);

    expect(client.getQueryData(['cycle', 'today'])).toEqual({ day: 3 });
  });

  it('an unregistered hook (unmounted provider) no longer touches its client', async () => {
    fakeBrowser();
    const { clearAuthToken, clearCacheOnSessionEnd } = await load();
    const client = seeded();
    const off = clearCacheOnSessionEnd(client);
    off();

    clearAuthToken();

    expect(client.getQueryData(['user', 'current'])).toEqual({ id: 1 });
  });
});
