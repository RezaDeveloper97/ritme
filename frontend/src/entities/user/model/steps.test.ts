import { describe, expect, it } from 'vitest';

import { isOnboardingStep, onboardingRoute } from './steps';

describe('onboardingRoute', () => {
  it('maps a step key to its route', () => {
    expect(onboardingRoute('name')).toBe('/onboarding/name');
    expect(onboardingRoute('periodLen')).toBe('/onboarding/period-len');
    expect(onboardingRoute('pregnancyBasis')).toBe('/onboarding/pregnancy-basis');
  });
});

describe('isOnboardingStep', () => {
  it('accepts known keys and rejects anything else read back from the cookie', () => {
    expect(isOnboardingStep('name')).toBe(true);
    expect(isOnboardingStep('cycleLen')).toBe(true);
    expect(isOnboardingStep('')).toBe(false);
    expect(isOnboardingStep('settingUp')).toBe(false);
    expect(isOnboardingStep('toString')).toBe(false);
  });
});
