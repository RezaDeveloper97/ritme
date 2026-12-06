'use client';

import { clsx } from 'clsx';
import { useEffect, useId, useRef, useState } from 'react';

import type { Locale } from '@/shared/i18n';
import { formatDecimal } from '@/shared/lib/date';
import { Icon, type Tone } from '@/shared/ui';
import { pilot } from '@/shared/pilot';

import { parseLocaleNumber } from '../model/validate';
import '@/shared/ui/styles/vt.css';

function show(value: number | null, decimals: number, locale: Locale): string {
  return value === null ? '' : formatDecimal(value.toFixed(decimals), locale);
}

/**
 * The big number of an add form: + / − (44px) around a typed field that shows
 * the locale's digits (۱۱۸) and accepts any digit script. `layout="tile"` is
 * the AddBP column (label · + · number · − · unit); `row` is the AddGlucose /
 * AddHR line (− number +). Holding − / + repeats, faster the longer it is held,
 * so a big change is one press, not one tap per unit. The caller clamps
 * nothing — validation reports.
 */
export function ValueInput({
  label,
  value,
  onChange,
  step,
  decimals = 0,
  min,
  max,
  unit,
  tone = 'brand',
  layout = 'tile',
  locale,
  increaseLabel,
  decreaseLabel,
  placeholder = '—',
  invalid,
  errorId,
  hideLabel,
  startAt,
  pilotId,
}: {
  /** Autopilot name of the number field (frontend/CLAUDE.md §11.6). */
  pilotId: string;
  label: string;
  value: number | null;
  onChange: (value: number | null) => void;
  step: number;
  decimals?: number;
  min: number;
  max: number;
  unit?: string;
  tone?: Tone;
  layout?: 'tile' | 'row';
  locale: Locale;
  increaseLabel: string;
  decreaseLabel: string;
  placeholder?: string;
  invalid?: boolean;
  errorId?: string;
  hideLabel?: boolean;
  /** First value of an empty field on − / + (an optional pulse starts at 70). */
  startAt?: number;
}) {
  const id = useId();
  // The text being typed; re-derived from `value` whenever it no longer parses to it (−/+, unit switch).
  const [text, setText] = useState(() => show(value, decimals, locale));
  const parsed = parseLocaleNumber(text, decimals);
  const shown = parsed === value ? text : show(value, decimals, locale);
  const round = (n: number) => Math.round(n * 10 ** decimals) / 10 ** decimals;
  // The repeat timer outlives the render that started it, so it reads the live value through a ref.
  const valueRef = useRef(value);
  valueRef.current = value;
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const stop = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
  };
  useEffect(() => stop, []);
  const bump = (dir: 1 | -1): boolean => {
    const cur = valueRef.current;
    const next = round(Math.min(max, Math.max(min, cur === null ? (startAt ?? min) : cur + dir * step)));
    if (next === cur) return false;
    valueRef.current = next;
    setText(show(next, decimals, locale));
    onChange(next);
    return true;
  };
  const hold = (dir: 1 | -1) => {
    stop();
    if (!bump(dir)) return;
    let n = 0;
    const tick = () => {
      if (!bump(dir)) return stop();
      n += 1;
      timer.current = setTimeout(tick, n < 6 ? 140 : n < 20 ? 70 : 35);
    };
    timer.current = setTimeout(tick, 380);
  };
  const stepButton = (dir: 1 | -1) => (
    <button
      type="button"
      className="vt-step"
      aria-label={dir === 1 ? increaseLabel : decreaseLabel}
      disabled={value !== null && (dir === 1 ? value >= max : value <= min)}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.preventDefault(); // keep focus where it is, no text selection while held
        hold(dir);
      }}
      onPointerUp={stop}
      onPointerLeave={stop}
      onPointerCancel={stop}
      onContextMenu={(e) => e.preventDefault()}
      // Keyboard (Enter / Space) and scripted clicks: a pointer press already stepped on pointerdown.
      onClick={(e) => {
        if (e.detail === 0) bump(dir);
      }}
    >
      <Icon name={dir === 1 ? 'plus' : 'minus'} size={18} strokeWidth={2.4} />
    </button>
  );
  const plus = stepButton(1);
  const minus = stepButton(-1);
  const field = (
    <input
      id={id}
      className="vt-num"
      type="text"
      inputMode={decimals ? 'decimal' : 'numeric'}
      autoComplete="off"
      dir="ltr"
      value={shown}
      placeholder={placeholder}
      aria-invalid={invalid || undefined}
      aria-describedby={errorId}
      maxLength={decimals ? 5 : 3}
      {...pilot(pilotId, 'number')}
      onChange={(e) => {
        setText(e.target.value);
        onChange(parseLocaleNumber(e.target.value, decimals));
      }}
      // Typed Latin digits («185») settle into the locale's digits («۱۸۵») once she leaves the field.
      onBlur={() => {
        if (value !== null) setText(show(value, decimals, locale));
      }}
    />
  );
  return (
    <div className={clsx('vt-value', `is-${layout}`, `nb-tone-${tone}`, invalid && 'is-invalid')}>
      <label htmlFor={id} className={clsx('vt-value-label', hideLabel && 'sr-only')}>
        {label}
      </label>
      {layout === 'tile' ? (
        <>
          {plus}
          {field}
          {minus}
        </>
      ) : (
        <div className="vt-value-line">
          {minus}
          {field}
          {plus}
        </div>
      )}
      {unit ? (
        <span className="vt-value-unit" dir="ltr">
          {unit}
        </span>
      ) : null}
    </div>
  );
}
