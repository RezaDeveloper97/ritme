/** Same ranges as the cycle-settings screen (B-N1-09); shared by the lengths and last-period steps. */
export const PERIOD = { min: 2, max: 10, fallback: 5 } as const;
export const CYCLE = { min: 20, max: 45, fallback: 28 } as const;

export const clamp = (n: number | null, r: { min: number; max: number; fallback: number }) =>
  n == null ? r.fallback : Math.min(r.max, Math.max(r.min, n));
