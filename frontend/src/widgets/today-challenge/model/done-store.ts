/*
 * «انجام شد» of today's suggestion lives on this device only (user decision 2026-11-29): nothing about doing a
 * suggestion is sent to the server. One small localStorage entry holds the ids ticked on one day; a new day starts
 * empty. Storage can be missing or throw (private mode, blocked site data), so every access is guarded and the card
 * then just works for the session.
 */

const KEY = 'ritme_suggestion_done';

export interface DoneState {
  /** API date (YYYY-MM-DD) the ids belong to. */
  date: string;
  ids: number[];
}

/** The ids ticked on `date` from a stored value; anything malformed or from another day is empty. */
export function parseDone(raw: string | null, date: string): number[] {
  if (!raw) return [];
  try {
    const v = JSON.parse(raw) as Partial<DoneState>;
    if (v.date !== date || !Array.isArray(v.ids)) return [];
    return v.ids.filter((id): id is number => typeof id === 'number' && Number.isInteger(id));
  } catch {
    return [];
  }
}

/** The stored value after flipping `id` on `date` (a previous day's ids are dropped). */
export function toggleDone(raw: string | null, date: string, id: number): DoneState {
  const ids = parseDone(raw, date);
  return { date, ids: ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id] };
}

// In-memory fallback + listeners, so the tick works even when storage is unavailable.
let memory: string | null = null;
const listeners = new Set<() => void>();

function read(): string | null {
  try {
    return window.localStorage.getItem(KEY);
  } catch {
    return memory;
  }
}

function write(value: string): void {
  memory = value;
  try {
    window.localStorage.setItem(KEY, value);
  } catch {
    // Storage blocked: the in-memory copy keeps the tick for this session.
  }
  listeners.forEach((l) => l());
}

export function subscribeDone(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** The raw stored value (the `useSyncExternalStore` snapshot: a string, so it compares by value). */
export function readDoneRaw(): string | null {
  return typeof window === 'undefined' ? null : read();
}

export function flipDone(date: string, id: number): void {
  write(JSON.stringify(toggleDone(read(), date, id)));
}
