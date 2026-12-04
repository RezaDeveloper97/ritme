'use client';

import { create } from 'zustand';
import { persist } from 'zustand/middleware';

import { DEFAULT_WOMAN_AVATAR, isWomanAvatarKind, type WomanAvatarKind } from '@/shared/ui/illustrations';

/*
 * The avatar each account picked, kept on this device only (there is no API
 * field for it yet). Keyed by user id, so two people sharing a phone keep their
 * own picks and nothing needs wiping at sign-out. Only a style code is stored —
 * nothing personal.
 */
interface AvatarStore {
  byUser: Record<string, WomanAvatarKind>;
  setAvatar: (userId: number, kind: WomanAvatarKind) => void;
}

export const useAvatarStore = create<AvatarStore>()(
  persist(
    (set) => ({
      byUser: {},
      setAvatar: (userId, kind) => set((s) => ({ byUser: { ...s.byUser, [String(userId)]: kind } })),
    }),
    { name: 'ritme-avatar', version: 1 },
  ),
);

/** The picked avatar for `userId`, or the default (also while the id is unknown). */
export function avatarOf(byUser: Record<string, unknown>, userId: number | null | undefined): WomanAvatarKind {
  const kind = userId == null ? undefined : byUser[String(userId)];
  return isWomanAvatarKind(kind) ? kind : DEFAULT_WOMAN_AVATAR;
}

export function useUserAvatar(userId: number | null | undefined): WomanAvatarKind {
  return useAvatarStore((s) => avatarOf(s.byUser, userId));
}
