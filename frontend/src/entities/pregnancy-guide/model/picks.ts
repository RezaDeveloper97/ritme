'use client';

import { create } from 'zustand';
import { persist } from 'zustand/middleware';

/*
 * The user's own picks in the pregnancy tools — favourite names and packed hospital-bag items — kept on this device
 * only (no API for them; nothing is sent). Keyed by user id, so two people sharing a phone keep their own lists and
 * nothing needs wiping at sign-out. Only catalog codes are stored.
 */
type ListKey = 'names' | 'bag';

interface PicksStore {
  byUser: Record<string, Partial<Record<ListKey, string[]>>>;
  toggle: (userId: number, list: ListKey, code: string) => void;
}

export const usePicksStore = create<PicksStore>()(
  persist(
    (set) => ({
      byUser: {},
      toggle: (userId, list, code) =>
        set((s) => {
          const key = String(userId);
          const mine = s.byUser[key] ?? {};
          const cur = mine[list] ?? [];
          const next = cur.includes(code) ? cur.filter((c) => c !== code) : [...cur, code];
          return { byUser: { ...s.byUser, [key]: { ...mine, [list]: next } } };
        }),
    }),
    { name: 'ritme-pregnancy-picks', version: 1 },
  ),
);

const EMPTY: readonly string[] = [];

/** The picked codes of one list for `userId` (empty while the id is unknown). */
export function usePicks(userId: number | null | undefined, list: ListKey): { picked: ReadonlySet<string>; toggle: (code: string) => void } {
  const codes = usePicksStore((s) => (userId == null ? EMPTY : (s.byUser[String(userId)]?.[list] ?? EMPTY)));
  const toggle = usePicksStore((s) => s.toggle);
  return {
    picked: new Set(codes),
    toggle: (code: string) => {
      if (userId != null) toggle(userId, list, code);
    },
  };
}
