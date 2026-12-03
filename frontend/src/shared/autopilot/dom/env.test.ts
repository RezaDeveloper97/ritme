import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { EMPTY_CATALOG, type PilotCatalog } from '@/shared/pilot';

import type { ActContext } from '../core/runner';

/**
 * FE21-14: `open` must not report success before the screen really shows what was asked for. The node test
 * env has no DOM library, so the browser is a small fake: a location, a history, and the sheet panels
 * `SheetHost` renders (`.osheet[data-sheet]`).
 */
class FakeElement {
  constructor(private attrs: Record<string, string>) {}
  getAttribute(name: string): string | null {
    return this.attrs[name] ?? null;
  }
  closest(): null {
    return null;
  }
  getClientRects(): unknown[] {
    return [{}];
  }
}

function fakeBrowser() {
  const location = { href: 'https://web.ritme.app/fa/analysis', search: '', origin: 'https://web.ritme.app' };
  const panels: FakeElement[] = [];
  vi.stubGlobal('HTMLElement', FakeElement);
  vi.stubGlobal('requestAnimationFrame', (cb: () => void) => setTimeout(cb, 0));
  vi.stubGlobal('window', {
    location,
    history: {
      pushState: (_s: unknown, _t: string, url: string) => {
        location.href = new URL(url, location.href).href;
        location.search = new URL(location.href).search;
      },
      replaceState: vi.fn(),
      go: vi.fn(),
    },
    setTimeout,
  });
  vi.stubGlobal('document', {
    documentElement: { hasAttribute: () => false },
    querySelectorAll: (sel: string) => (sel === '.osheet[data-sheet]' ? panels : []),
    querySelector: () => null,
  });
  return { location, panels };
}

const ctx = {
  config: { timeouts: { navigationMs: 40 } },
  timing: { afterSheetMs: 0, afterNavigateMs: 0 },
  wait: async () => undefined,
} as unknown as ActContext;

const catalog: PilotCatalog = {
  ...EMPTY_CATALOG,
  sheets: [{ sheet: 'log' }, { sheet: 'info' }] as unknown as PilotCatalog['sheets'],
};

async function load() {
  vi.resetModules();
  const env = await import('./env');
  const sheet = await import('@/shared/sheet');
  return { ...env, ...sheet };
}

describe('browser env open', () => {
  let b: ReturnType<typeof fakeBrowser>;
  beforeEach(() => {
    b = fakeBrowser();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  describe('route + query on the same path', () => {
    it('waits for the router to apply the query', async () => {
      const { createBrowserEnv } = await load();
      const push = vi.fn((href: string) => {
        // The router applies the query a little later.
        setTimeout(() => (b.location.search = `?${href.split('?')[1]}`), 5);
      });
      const env = createBrowserEnv({ push, path: () => '/analysis', catalog });

      const result = await env.open({ route: '/analysis', query: { tab: 'history' } }, ctx);

      expect(result.ok).toBe(true);
      expect(push).toHaveBeenCalledWith('/analysis?tab=history');
      expect(b.location.search).toBe('?tab=history');
    });

    it('fails when the query never lands', async () => {
      const { createBrowserEnv } = await load();
      const env = createBrowserEnv({ push: vi.fn(), path: () => '/analysis', catalog });

      const result = await env.open({ route: '/analysis', query: { tab: 'history' } }, ctx);

      expect(result).toEqual({ ok: false, code: 'navigation_failed' });
    });

    it('the same path without a query is already there', async () => {
      const { createBrowserEnv } = await load();
      const push = vi.fn();
      const env = createBrowserEnv({ push, path: () => '/analysis', catalog });

      expect((await env.open({ route: '/analysis' }, ctx)).ok).toBe(true);
      expect(push).not.toHaveBeenCalled();
    });
  });

  describe('sheet over another sheet', () => {
    it('is not shown while the panel still holds the sheet underneath', async () => {
      const { createBrowserEnv, useSheetStore } = await load();
      useSheetStore.getState().setStack([{ id: 'info', arg: 'flow' }]);
      b.panels.push(new FakeElement({ 'data-sheet': 'info', 'data-sheet-arg': 'flow' }));
      const env = createBrowserEnv({ push: vi.fn(), path: () => '/home', catalog });

      const result = await env.open({ sheet: 'log' }, ctx);

      expect(result).toEqual({ ok: false, code: 'navigation_failed' });
    });

    it('is shown once the panel holds the new sheet', async () => {
      const { createBrowserEnv, useSheetStore } = await load();
      useSheetStore.getState().setStack([{ id: 'info', arg: 'flow' }]);
      b.panels.push(new FakeElement({ 'data-sheet': 'info', 'data-sheet-arg': 'flow' }));
      setTimeout(() => (b.panels[0] = new FakeElement({ 'data-sheet': 'log' })), 5);
      const env = createBrowserEnv({ push: vi.fn(), path: () => '/home', catalog });

      const result = await env.open({ sheet: 'log' }, ctx);

      expect(result.ok).toBe(true);
      expect(useSheetStore.getState().stack.map((t) => t.id)).toEqual(['info', 'log']);
    });
  });
});
