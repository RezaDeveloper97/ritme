import { describe, expect, it } from 'vitest';

import { isOnboardingStep, onboardingRoute } from '@/entities/user';

import { FLOW_ROUTES, flowStepFromPath, landingRoute, nextStep, previousRoute, RESUME_KEYS } from './flow';
import { toggleListItem } from './state';

describe('onboarding v2 flow', () => {
  it('walks the women path through each goal branch', () => {
    expect(nextStep('name', {})).toBe('gender');
    expect(nextStep('gender', { gender: 'female' })).toBe('goal');
    expect(nextStep('goal', { goal: 'cycle' })).toBe('cycleLength');
    expect(nextStep('goal', { goal: 'ttc' })).toBe('cycleLength');
    expect(nextStep('cycleLength', {})).toBe('cycle');
    expect(nextStep('goal', { goal: 'pregnancy' })).toBe('pregnancy');
    expect(nextStep('goal', { goal: 'menopause' })).toBe('menopause');
    for (const branch of ['cycle', 'pregnancy', 'menopause'] as const) expect(nextStep(branch, {})).toBe('health');
    expect(nextStep('health', {})).toBe('conditions');
    expect(nextStep('conditions', {})).toBe('ready');
  });

  it('routes «ترجیح می‌دهم نگویم» like a woman (full experience)', () => {
    expect(nextStep('gender', { gender: 'unspecified' })).toBe('goal');
    expect(landingRoute('cycle', false, 'unspecified')).toBe('/home');
    expect(landingRoute('pregnancy', true, 'unspecified')).toBe('/pregnancy');
  });

  it('sends a man to the partner-code stub, then Ready', () => {
    expect(nextStep('gender', { gender: 'male' })).toBe('partner');
    expect(nextStep('partner', { gender: 'male' })).toBe('ready');
    expect(previousRoute('partner', null)).toBe(FLOW_ROUTES.gender);
  });

  it('skips the gender question while the companion module is off', () => {
    expect(nextStep('name', { companion: false })).toBe('goal');
    expect(nextStep('name', { companion: true })).toBe('gender');
    expect(previousRoute('goal', null, false)).toBe(FLOW_ROUTES.name);
    expect(previousRoute('goal', null)).toBe(FLOW_ROUTES.gender);
  });

  it('backs out to known routes, branch-aware', () => {
    expect(previousRoute('name', null)).toBe('/signup');
    expect(previousRoute('cycleLength', 'cycle')).toBe(FLOW_ROUTES.goal);
    expect(previousRoute('cycle', 'ttc')).toBe(FLOW_ROUTES.cycleLength);
    expect(previousRoute('health', 'pregnancy')).toBe(FLOW_ROUTES.pregnancy);
    expect(previousRoute('health', 'menopause')).toBe(FLOW_ROUTES.menopause);
    expect(previousRoute('health', null)).toBe(FLOW_ROUTES.cycle);
    expect(previousRoute('conditions', 'ttc')).toBe(FLOW_ROUTES.health);
    expect(previousRoute('ready', 'cycle')).toBe(FLOW_ROUTES.conditions);
  });

  it('lands each goal on its home', () => {
    expect(landingRoute('cycle', false)).toBe('/home');
    expect(landingRoute('ttc', false)).toBe('/home');
    expect(landingRoute('menopause', false)).toBe('/home');
    expect(landingRoute('pregnancy', true)).toBe('/pregnancy');
    expect(landingRoute('pregnancy', false)).toBe('/pregnancy/onboarding');
    expect(landingRoute(null, false)).toBe('/home');
    expect(landingRoute(null, false, 'male')).toBe('/companion');
    expect(landingRoute('cycle', false, 'male')).toBe('/companion');
    expect(landingRoute('cycle', false, 'female')).toBe('/home');
  });

  it('maps every screen to a resume key the middleware understands', () => {
    for (const key of Object.values(RESUME_KEYS)) expect(isOnboardingStep(key)).toBe(true);
    // The resume key leads back to the screen itself, or to a legacy route that redirects to it.
    expect(onboardingRoute(RESUME_KEYS.name as never)).toBe(FLOW_ROUTES.name);
    expect(onboardingRoute(RESUME_KEYS.goal as never)).toBe(FLOW_ROUTES.goal);
    expect(onboardingRoute(RESUME_KEYS.pregnancy as never)).toBe(FLOW_ROUTES.pregnancy);
    expect(onboardingRoute(RESUME_KEYS.conditions as never)).toBe(FLOW_ROUTES.conditions);
    expect(onboardingRoute(RESUME_KEYS.cycleLength as never)).toBe(FLOW_ROUTES.cycleLength);
    expect(onboardingRoute(RESUME_KEYS.cycle as never)).toBe(FLOW_ROUTES.cycle);
  });

  it('reads the step from a locale-prefixed path', () => {
    expect(flowStepFromPath('/fa/onboarding/cycle')).toBe('cycle');
    expect(flowStepFromPath('/fa/onboarding/cycle-len')).toBe('cycleLength');
    expect(flowStepFromPath('/en/onboarding/intention')).toBe('goal');
    expect(flowStepFromPath('/fa/onboarding/setting-up')).toBe('ready');
    expect(flowStepFromPath('/fa/onboarding/weight')).toBeNull();
    expect(flowStepFromPath('/fa/home')).toBeNull();
  });
});

describe('toggleListItem', () => {
  it('keeps «none» exclusive', () => {
    expect(toggleListItem(null, 'none')).toEqual([]);
    expect(toggleListItem([], 'pcos')).toEqual(['pcos']);
    expect(toggleListItem(['pcos', 'other'], 'pcos')).toEqual(['other']);
    expect(toggleListItem(['pcos'], 'none')).toEqual([]);
    expect(toggleListItem(null, 'iud')).toEqual(['iud']);
  });
});
