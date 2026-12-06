import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { endFlow, flowOrigin, noteFlowEntry, placeOf } from './flow-origin';

const O = 'https://web.ritme.app';

/** The unit tests run in node: a Map stands in for the tab's sessionStorage. */
function stubSessionStorage() {
  const data = new Map<string, string>();
  const sessionStorage = {
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
    removeItem: (k: string) => void data.delete(k),
    clear: () => data.clear(),
  };
  vi.stubGlobal('window', { sessionStorage });
  return sessionStorage;
}

describe('flow origin', () => {
  let storage: ReturnType<typeof stubSessionStorage>;
  beforeEach(() => {
    storage = stubSessionStorage();
  });
  afterEach(() => vi.unstubAllGlobals());

  it('remembers where the Plus flow was entered from, without locale or sheets', () => {
    noteFlowEntry(`${O}/fa/assistant/3?sheet=x&tab=a`, `${O}/fa/plus`, 1000);
    expect(flowOrigin('plus', 2000)).toBe('/assistant/3?tab=a');
  });

  it('ignores moves inside the flow and outside any flow', () => {
    noteFlowEntry(`${O}/fa/assistant/3`, `${O}/fa/plus`, 1000);
    noteFlowEntry(`${O}/fa/plus`, `${O}/fa/plus/plans`, 1000);
    noteFlowEntry(`${O}/fa/home`, `${O}/fa/cycle`, 1000);
    expect(flowOrigin('plus', 2000)).toBe('/assistant/3');
  });

  it('forgets an origin from another visit, and on endFlow', () => {
    noteFlowEntry(`${O}/fa/home`, `${O}/fa/plus/credits`, 0);
    expect(flowOrigin('plus', 3 * 60 * 60 * 1000)).toBeNull();
    noteFlowEntry(`${O}/fa/home`, `${O}/fa/plus`, 1000);
    endFlow('plus');
    expect(flowOrigin('plus', 2000)).toBeNull();
  });

  it('never returns a path that leaves the app', () => {
    storage.setItem('ritme.flowOrigin.plus', JSON.stringify({ href: '//evil.example', at: 1 }));
    expect(flowOrigin('plus', 2)).toBeNull();
    expect(placeOf('not a url')).toBeNull();
  });
});
