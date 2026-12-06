/**
 * The onboarding step keys and their routes. The v2 flow (`screens/onboarding-flow`) drives the screens; this map
 * is what the middleware and the OTP screen still read to resume an interrupted signup from the step stored in the
 * resume cookie.
 *
 * Pure and framework-free (CLAUDE.md §7/§10) — unit-tested in `steps.test.ts`.
 */
export type OnboardingStepKey =
  | 'name'
  | 'birthday'
  | 'weight'
  | 'height'
  | 'intention'
  | 'pregnancyBasis'
  | 'periodLen'
  | 'cycleDuration'
  | 'cycleLen'
  | 'lastPeriod'
  | 'conditions';

/** Route mounted by the App Router for each step. */
const STEP_ROUTES: Record<OnboardingStepKey, string> = {
  name: '/onboarding/name',
  birthday: '/onboarding/birthday',
  weight: '/onboarding/weight',
  height: '/onboarding/height',
  intention: '/onboarding/intention',
  pregnancyBasis: '/onboarding/pregnancy-basis',
  periodLen: '/onboarding/period-len',
  cycleDuration: '/onboarding/cycle-duration',
  cycleLen: '/onboarding/cycle-len',
  lastPeriod: '/onboarding/cycle',
  conditions: '/onboarding/conditions',
};

/** The route for a step key. */
export function onboardingRoute(key: OnboardingStepKey): string {
  return STEP_ROUTES[key];
}

/** Is `key` a known step? Guards values read back out of the resume cookie. */
export function isOnboardingStep(key: string): key is OnboardingStepKey {
  // `in` would also accept inherited keys ('toString', 'constructor'), and this
  // value arrives from a cookie the user can edit.
  return Object.hasOwn(STEP_ROUTES, key);
}
