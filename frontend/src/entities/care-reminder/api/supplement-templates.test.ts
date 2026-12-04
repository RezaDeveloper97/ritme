import { describe, expect, it } from 'vitest';

import { supplementPrefill } from '../model/supplement-template';
import { supplementTemplatesSchema } from './supplement-templates';

describe('supplementTemplatesSchema', () => {
  it('parses catalog rows, falls back on bad meta and drops malformed rows', () => {
    const list = supplementTemplatesSchema.parse({
      group: 'supplement_templates',
      items: [
        {
          code: 'iron',
          title: 'Iron',
          body: 'Why',
          meta: { unit: 'pill', amount: 1, time: '21:00', meal: null, every: 1, period: 'day', note: 'Not with tea' },
        },
        { code: 'vit_d', title: 'Vitamin D', body: null, meta: { unit: 'zzz', time: '25:00', every: 1, period: 'week' } },
        { code: 'monthly', title: 'Too rare', meta: { every: 5, period: 'week' } },
        { code: 'Bad Code', title: 'x', meta: {} },
        { title: 'no code', meta: {} },
      ],
    });
    expect(list.map((t) => [t.code, t.unit, t.time, t.everyDays, t.note])).toEqual([
      ['iron', 'pill', '21:00', 1, 'Not with tea'],
      ['vit_d', 'pill', '09:00', 7, null],
    ]);
  });

  it('turns a template into the medication form prefill', () => {
    const [iron] = supplementTemplatesSchema.parse({
      items: [{ code: 'iron', title: 'Iron', body: null, meta: { unit: 'capsule', amount: 2, time: '08:30', meal: 'after', every: 2, period: 'day' } }],
    });
    expect(supplementPrefill(iron)).toEqual({
      title: 'Iron',
      dose: { time: '08:30', amount: 2, unit: 'capsule', meal: 'after' },
      everyDays: 2,
      notes: '',
    });
  });
});
