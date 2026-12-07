'use client';

import { clsx } from 'clsx';
import { useMemo } from 'react';

import type { Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import { WheelPicker, type Tone } from '@/shared/ui';

import '@/shared/ui/styles/vt.css';
import '@/shared/ui/styles/wheel.css';

/** Wheel code of the «not measured» row of an optional value. */
const NONE = 'none';

/**
 * One AddBP column: label · a scroll wheel of whole numbers · unit. A flick
 * moves many steps at once, so she no longer taps − / + once per unit. An
 * `optional` value gets a «—» row on top for "not measured" (`null`).
 */
export function WheelTile({
  label,
  value,
  onChange,
  min,
  max,
  unit,
  tone = 'brand',
  locale,
  optional,
  invalid,
  pilotId,
}: {
  label: string;
  value: number | null;
  onChange: (value: number | null) => void;
  min: number;
  max: number;
  unit: string;
  tone?: Tone;
  locale: Locale;
  optional?: boolean;
  invalid?: boolean;
  /** Autopilot name of the wheel (frontend/CLAUDE.md §11.6). */
  pilotId: string;
}) {
  const values = useMemo(() => {
    const nums: (number | null)[] = Array.from({ length: max - min + 1 }, (_, i) => min + i);
    return optional ? [null, ...nums] : nums;
  }, [min, max, optional]);
  const items = useMemo(() => values.map((v) => (v === null ? '—' : formatNumber(v, locale))), [values, locale]);
  const codes = useMemo(() => values.map((v) => (v === null ? NONE : String(v))), [values]);
  const clamped = value === null ? null : Math.min(max, Math.max(min, value));
  const index = Math.max(0, values.indexOf(clamped ?? (optional ? null : min)));
  return (
    <div className={clsx('vt-wheel-tile', `nb-tone-${tone}`, invalid && 'is-invalid')}>
      <span className="vt-value-label" id={`${pilotId}-label`}>
        {label}
      </span>
      <div className="vt-wheel-box" dir="ltr" role="group" aria-labelledby={`${pilotId}-label`}>
        <div className="wheel-band" />
        <WheelPicker
          id={pilotId.replace('.', '-')}
          pilot={pilot(pilotId, 'wheel')}
          pilotValues={codes}
          items={items}
          selectedIndex={index}
          width={84}
          onChange={(i) => onChange(values[i] ?? null)}
        />
      </div>
      <span className="vt-value-unit" dir="ltr">
        {unit}
      </span>
    </div>
  );
}
