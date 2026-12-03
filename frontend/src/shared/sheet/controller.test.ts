import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

/**
 * FE21-13: a fast double tap on the FAB (the sheet is still sliding up under the finger) must not stack a
 * second copy of the same sheet, which would then take two closes / two Backs to dismiss.
 */
function fakeWindow() {
  const location = { href: 'https://web.ritme.app/fa/home', search: '' };
  const pushState = vi.fn((_state: unknown, _title: string, url: string) => {
    location.href = new URL(url, location.href).href;
    location.search = new URL(location.href).search;
  });
  vi.stubGlobal('window', { location, history: { pushState, replaceState: vi.fn(), go: vi.fn() } });
  return { pushState };
}

async function load() {
  vi.resetModules();
  const controller = await import('./controller');
  const store = await import('./store');
  return { ...controller, ...store };
}

describe('openSheet', () => {
  let env: ReturnType<typeof fakeWindow>;
  beforeEach(() => {
    env = fakeWindow();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('a second open of the sheet already on top is ignored', async () => {
    const { openSheet, useSheetStore } = await load();
    openSheet('log');
    openSheet('log');

    expect(useSheetStore.getState().stack).toEqual([{ id: 'log' }]);
    expect(env.pushState).toHaveBeenCalledTimes(1);
  });

  it('the same sheet with another arg still stacks', async () => {
    const { openSheet, useSheetStore } = await load();
    openSheet('article', 'a');
    openSheet('article', 'b');

    expect(useSheetStore.getState().stack).toEqual([
      { id: 'article', arg: 'a' },
      { id: 'article', arg: 'b' },
    ]);
    expect(env.pushState).toHaveBeenCalledTimes(2);
  });

  it('a sheet that is open but not on top can be opened again over another', async () => {
    const { openSheet, useSheetStore } = await load();
    openSheet('log');
    openSheet('info', 'flow');
    openSheet('log');

    expect(useSheetStore.getState().stack.map((t) => t.id)).toEqual(['log', 'info', 'log']);
  });
});
