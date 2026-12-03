/** Which part of the day a `HH:MM` slot falls in (`care.slotPeriod.*`). */
export type SlotPeriod = 'morning' | 'noon' | 'evening' | 'night';

/** `HH:MM` → clamped numbers; anything unparsable reads as 0. */
export function parseSlot(slot: string): { hour: number; minute: number } {
  const [h, m] = slot.split(':').map(Number);
  return {
    hour: Number.isFinite(h) ? Math.min(23, Math.max(0, h)) : 0,
    minute: Number.isFinite(m) ? Math.min(59, Math.max(0, m)) : 0,
  };
}

/** 05–11 morning, 12–14 noon, 15–18 evening, 19–04 night (one rule for the list, the form and the home card). */
export function slotPeriod(slot: string): SlotPeriod {
  const { hour } = parseSlot(slot);
  if (hour >= 5 && hour < 12) return 'morning';
  if (hour >= 12 && hour < 15) return 'noon';
  if (hour >= 15 && hour < 19) return 'evening';
  return 'night';
}
