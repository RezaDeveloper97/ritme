/*
 * The companion calendar overlay (GET /companion/calendar, Go only): per partner link, the days her period is likely
 * to fall on and the days of her likely fertile window and ovulation — today onwards only, each only when she turned
 * on its consent for this link («روزهای احتمالی پریود» / «روزهای احتمالی تخمک‌گذاری») and shares the cycle section.
 * Predictions, never her logged history or cycle numbers.
 */

export interface CompanionCalendarPartner {
  linkId: number;
  partnerName: string | null;
  /** `Y-m-d` days; `null` = she does not share them (≠ `[]`: shared, nothing predicted in the window, or she is late). */
  periodDays: string[] | null;
  /** Her likely fertile window (`Y-m-d`), ovulation day included; `null` = not shared. */
  fertileDays: string[] | null;
  /** Her likely ovulation day(s) (`Y-m-d`); `null` = not shared. */
  ovulationDays: string[] | null;
}

export interface CompanionCalendar {
  from: string;
  to: string;
  partners: CompanionCalendarPartner[];
}
