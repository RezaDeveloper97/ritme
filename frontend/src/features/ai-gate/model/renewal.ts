/** Iran has kept a fixed +03:30 since it dropped daylight saving (2022). */
const TEHRAN_OFFSET_MS = 210 * 60_000;

/**
 * The Tehran calendar day (`YYYY-MM-DD`) of a period end the API sent as an instant. The 402 body may
 * carry it in any offset (`…Z` from a DB-loaded value, `+03:30` from GET /ai/credits), so slicing the
 * string would date a period ending 00:00–03:30 Tehran one day early. Null when it isn't a timestamp.
 */
export function renewalDay(periodEndsAt: string | null): string | null {
  if (!periodEndsAt) return null;
  // A bare date already is the day.
  if (/^\d{4}-\d{2}-\d{2}$/.test(periodEndsAt)) return periodEndsAt;
  const ms = Date.parse(periodEndsAt);
  if (Number.isNaN(ms)) return null;
  return new Date(ms + TEHRAN_OFFSET_MS).toISOString().slice(0, 10);
}
