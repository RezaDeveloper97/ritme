import type { ChallengeConditions } from '../api/challenges';

/** The three condition groups, in the order the form and the list show them. */
export const CONDITION_GROUPS = ['modes', 'phases', 'symptoms'] as const;
export type ConditionGroup = (typeof CONDITION_GROUPS)[number];

export const emptyConditions = (): ChallengeConditions => ({ modes: [], phases: [], symptoms: [] });

/** A stored value (null = everyone) as the form's three lists. */
export function toDraft(stored: ChallengeConditions | null | undefined): ChallengeConditions {
  return stored ? { modes: [...stored.modes], phases: [...stored.phases], symptoms: [...stored.symptoms] } : emptyConditions();
}

/** The request body's `conditions`: de-duplicated lists, or null when every group is empty ("everyone"). */
export function toPayload(draft: ChallengeConditions): ChallengeConditions | null {
  const out = {
    modes: [...new Set(draft.modes)],
    phases: [...new Set(draft.phases)],
    symptoms: [...new Set(draft.symptoms)],
  };
  return CONDITION_GROUPS.some((g) => out[g].length > 0) ? out : null;
}

/** How many groups narrow the audience (the picker's specificity: a more specific match wins). */
export function specificity(conditions: ChallengeConditions | null | undefined): number {
  return conditions ? CONDITION_GROUPS.filter((g) => conditions[g].length > 0).length : 0;
}

/** Stored codes the options no longer offer are kept (and shown) so saving does not silently drop them. */
export function withStored(options: readonly string[], stored: readonly string[]): string[] {
  return [...options, ...stored.filter((c) => !options.includes(c))];
}
