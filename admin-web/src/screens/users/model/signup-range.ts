/** Signup-window helpers for the directory's joined_from / joined_to filters (Tehran calendar days, inclusive). */

const TZ = "Asia/Tehran";
const DAY_MS = 86_400_000;

/** `YYYY-MM-DD` of an instant in Tehran. */
export function tehranDay(d: Date): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit" }).format(d);
}

export interface SolarMonth {
  /** Stable id: Persian year-month, e.g. `1405-07`. */
  key: string;
  label: string;
  from: string;
  to: string;
}

/**
 * The current and previous solar (Jalali) months as Gregorian day ranges, newest first —
 * a quick pick for "signed up in Mehr" without a Jalali date library (Intl's persian calendar).
 */
export function solarMonths(locale: string, count = 12, now: Date = new Date()): SolarMonth[] {
  const keyFmt = new Intl.DateTimeFormat("en-u-ca-persian-nu-latn", { timeZone: TZ, year: "numeric", month: "numeric" });
  const labelFmt = new Intl.DateTimeFormat(`${locale === "fa" ? "fa-IR" : locale}-u-ca-persian`, {
    timeZone: TZ,
    year: "numeric",
    month: "long",
  });
  const keyOf = (d: Date) => {
    const parts = keyFmt.formatToParts(d);
    const y = parts.find((p) => p.type === "year")?.value ?? "";
    const m = parts.find((p) => p.type === "month")?.value ?? "";
    return `${y}-${m.padStart(2, "0")}`;
  };
  // Scan Tehran days backward from a month ahead; a new key = an earlier month. The first month seen is next month
  // (scanned only to find where this one ends) and the last is cut short, so both are dropped.
  const seen: SolarMonth[] = [];
  const noon = Date.parse(`${tehranDay(now)}T12:00:00+03:30`); // midday steps stay on their Tehran day
  for (let i = 32; seen.length <= count + 1; i--) {
    const d = new Date(noon + i * DAY_MS);
    const key = keyOf(d);
    const day = tehranDay(d);
    const last = seen[seen.length - 1];
    if (last?.key === key) last.from = day;
    else seen.push({ key, label: labelFmt.format(d), from: day, to: day });
  }
  return seen.slice(1, count + 1);
}

/** Whether a value is a `YYYY-MM-DD` day. */
export const isDay = (v: string) => /^\d{4}-\d{2}-\d{2}$/.test(v);
