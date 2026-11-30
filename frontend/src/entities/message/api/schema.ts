import { z } from 'zod';

import type { AppMode, UserMode } from '../model/types';

const appModeSchema = z
  .string()
  .transform((m): AppMode => (m === 'pregnancy' ? 'pregnancy' : 'cycle'));

/** Boundary parser for GET /messages/mode (CLAUDE.md §10). */
export const userModeSchema = z
  .object({
    mode: appModeSchema,
    mode_label: z.string().default(''),
    user_goal: z.string().default(''),
    is_ttc: z.boolean().default(false),
    is_premium: z.boolean().default(false),
  })
  .transform(
    (m): UserMode => ({
      mode: m.mode,
      modeLabel: m.mode_label,
      userGoal: m.user_goal,
      isTtc: m.is_ttc,
      isPremium: m.is_premium,
    }),
  );
