/**
 * The stretch of the cycle a challenge was authored for, in cycle days. Both
 * bounds are independent: `{from: null, to: null}` means "any day", and a
 * single open bound means "from day N on" / "up to day N".
 */
export interface ChallengeCycleDayRange {
  from: number | null;
  to: number | null;
}

/**
 * Today's suggestion («پیشنهاد امروز»): one small thing to do today that an
 * admin authored and the backend picked for her situation (mode, cycle phase,
 * what she logged today). The app only renders it; the «انجام شد» tick is kept
 * on the device, so `isCompleted` from the API is always false.
 */
export interface TodayChallenge {
  id: number;
  /** Already localized by the API. */
  title: string;
  description: string | null;
  category: string | null;
  /**
   * The user's day of cycle the pick was made for, or null when her cycle
   * isn't known yet (no period logged / pregnancy mode).
   */
  cycleDay: number | null;
  /** The day range this challenge is targeted at. */
  cycleDayRange: ChallengeCycleDayRange;
  isCompleted: boolean;
}
