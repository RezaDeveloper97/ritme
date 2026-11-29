/** Which experience the user is currently in (CLAUDE.md §1). */
export type AppMode = 'cycle' | 'pregnancy';

/** The user's current mode plus the flags that shape her messages. */
export interface UserMode {
  mode: AppMode;
  modeLabel: string;
  /** Trying-to-conceive vs. not; drives message tone. Informational (§11). */
  userGoal: string;
  isTtc: boolean;
  isPremium: boolean;
}
