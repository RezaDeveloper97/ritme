import { flowOf, type FlowId } from '@/shared/config';

import { SHEET_ARG_PARAM, SHEET_PARAM } from '../sheet/url';

/**
 * Where each flow (`shared/config/back-nav.ts` FLOWS) was entered from, so its
 * last step — a success page after a payment gateway, a × on the first step —
 * can return the user exactly there instead of to a fixed screen.
 *
 * Kept in sessionStorage, not memory: a bank gateway is a different site, so
 * the app's page is unloaded while the user pays and loaded again on return.
 * Holds a locale-free in-app path (+ query, sheets stripped) — no form data.
 */

const KEY = (flow: FlowId) => `ritme.flowOrigin.${flow}`;
/** An origin older than this is from another visit and no longer where the user "was". */
const MAX_AGE_MS = 2 * 60 * 60 * 1000;

/** `/fa/assistant/3?x=1` → `/assistant/3?x=1` (every route sits under its locale segment). */
export function stripLocaleSegment(pathname: string): string {
  return pathname.replace(/^\/[^/]+/, '') || '/';
}

/** The in-app place behind `href`, locale stripped, sheet parameters dropped. */
export function placeOf(href: string): string | null {
  let url: URL;
  try {
    url = new URL(href);
  } catch {
    return null;
  }
  url.searchParams.delete(SHEET_PARAM);
  url.searchParams.delete(SHEET_ARG_PARAM);
  const query = url.searchParams.toString();
  return `${stripLocaleSegment(url.pathname)}${query ? `?${query}` : ''}`;
}

const storage = (): Storage | null => {
  try {
    return typeof window === 'undefined' ? null : window.sessionStorage;
  } catch {
    return null;
  }
};

/** Screen-change listener: entering a flow from outside it remembers where from. */
export function noteFlowEntry(fromHref: string, toHref: string, now = Date.now()): void {
  const from = placeOf(fromHref);
  const to = placeOf(toHref);
  if (!from || !to) return;
  const flow = flowOf(to.split('?')[0]);
  if (!flow || flowOf(from.split('?')[0]) === flow) return;
  try {
    storage()?.setItem(KEY(flow), JSON.stringify({ href: from, at: now }));
  } catch {
    // Private mode / quota: the flow falls back to its default exit.
  }
}

/** Where `flow` was entered from (locale-free, for `router.backTo`), or null. */
export function flowOrigin(flow: FlowId, now = Date.now()): string | null {
  try {
    const raw = storage()?.getItem(KEY(flow));
    if (!raw) return null;
    const saved = JSON.parse(raw) as { href?: unknown; at?: unknown };
    if (typeof saved.href !== 'string' || !saved.href.startsWith('/') || saved.href.startsWith('//')) return null;
    if (typeof saved.at !== 'number' || now - saved.at > MAX_AGE_MS) return null;
    return saved.href;
  } catch {
    return null;
  }
}

/** The flow is over (left through its exit): forget its origin. */
export function endFlow(flow: FlowId): void {
  try {
    storage()?.removeItem(KEY(flow));
  } catch {
    // Nothing to forget.
  }
}
