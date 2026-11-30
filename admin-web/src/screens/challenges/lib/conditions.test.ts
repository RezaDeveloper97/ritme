import { describe, expect, it } from 'vitest';

import { conditionsSchema } from '../api/challenges';
import { specificity, toDraft, toPayload, withStored } from './conditions';

describe('daily suggestion conditions', () => {
  it('reads null, a partial object and junk lists', () => {
    expect(conditionsSchema.parse(null)).toBeNull();
    expect(conditionsSchema.parse(undefined)).toBeNull();
    expect(conditionsSchema.parse({ modes: ['cycle'], phases: null })).toEqual({ modes: ['cycle'], phases: [], symptoms: [] });
    expect(conditionsSchema.parse({ modes: ['ttc', 3], phases: ['pms'], symptoms: ['cramps'] })).toEqual({
      modes: ['ttc'],
      phases: ['pms'],
      symptoms: ['cramps'],
    });
  });

  it('null is "everyone" both ways', () => {
    expect(toDraft(null)).toEqual({ modes: [], phases: [], symptoms: [] });
    expect(toPayload({ modes: [], phases: [], symptoms: [] })).toBeNull();
  });

  it('sends de-duplicated lists and keeps empty groups as []', () => {
    expect(toPayload({ modes: ['cycle', 'cycle'], phases: [], symptoms: ['fatigue'] })).toEqual({
      modes: ['cycle'],
      phases: [],
      symptoms: ['fatigue'],
    });
  });

  it('specificity counts the non-empty groups', () => {
    expect(specificity(null)).toBe(0);
    expect(specificity({ modes: ['cycle'], phases: ['pms'], symptoms: [] })).toBe(2);
  });

  it('keeps stored codes the options no longer list', () => {
    expect(withStored(['cycle', 'ttc'], ['ttc', 'old'])).toEqual(['cycle', 'ttc', 'old']);
  });
});
