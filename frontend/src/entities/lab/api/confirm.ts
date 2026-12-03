import type { Lab } from '../model/types';

/**
 * Confirms markers one after another (the server sees each confirmation in order) and resolves with the lab after
 * the last one. When a later confirmation fails, the lab returned by the earlier ones is handed to `onPartial`
 * before the error is rethrown, so the screen does not keep showing already-confirmed rows as unconfirmed.
 */
export async function confirmMarkersInOrder(
  markerIds: readonly number[],
  confirmOne: (markerId: number) => Promise<Lab>,
  onPartial: (lab: Lab) => void,
): Promise<Lab> {
  let lab: Lab | null = null;
  try {
    for (const markerId of markerIds) lab = await confirmOne(markerId);
  } catch (error) {
    if (lab !== null) onPartial(lab);
    throw error;
  }
  if (lab === null) throw new Error('no marker to confirm');
  return lab;
}
