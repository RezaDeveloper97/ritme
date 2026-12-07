'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import type { Locale } from '@/shared/i18n';
import { formatDayMonth, formatNumber, fromApiDate, partsToDate, toApiDate, toParts, type DateParts } from '@/shared/lib/date';
import { AppSheet } from '@/shared/sheet';
import { CalendarPicker, Icon, PrimaryButton, SecondaryButton, WheelPicker } from '@/shared/ui';
import { pilot } from '@/shared/pilot';

import { tehranNow, validateMeasuredAt } from '../model/validate';
import '@/shared/ui/styles/vt.css';
import '@/shared/ui/styles/wheel.css';

const HOURS = Array.from({ length: 24 }, (_, i) => i);
const MINUTES = Array.from({ length: 60 }, (_, i) => i);
const pad = (n: number) => String(n).padStart(2, '0');

export type MeasuredAt = { date: string; time: string } | null;

/**
 * «زمان · امروز · ۸:۱۰» row of the add forms. `null` = now (the server stamps
 * it); a tap opens a half sheet with the locale calendar (Jalali in fa) and a
 * an hour : minute wheel pair (the medication reminder's picker). Future times are
 * refused here and by the server.
 */
export function MeasuredAtField({
  value,
  onChange,
  error,
}: {
  value: MeasuredAt;
  onChange: (value: MeasuredAt) => void;
  error?: string;
}) {
  const t = useTranslations('vitals');
  const locale = useLocale() as Locale;
  const [open, setOpen] = useState(false);
  const now = tehranNow();
  const at = value ?? now;
  const dayLabel = at.date === now.date ? t('common.today') : formatDayMonth(fromApiDate(at.date), locale);
  const clock = formatNumber(at.time.replace(/^0(\d)/, '$1'), locale);
  return (
    <>
      <button type="button" className="nb-card vt-time" onClick={() => setOpen(true)} {...pilot('vtadd.time')} aria-label={`${t('add.changeTime')}: ${dayLabel} ${clock}`}>
        <span className="vt-time-label">{t('add.time')}</span>
        <b className="vt-time-value">
          {dayLabel}
          {t('common.separator')}
          <bdi dir="ltr">{clock}</bdi>
        </b>
        <Icon name="clock" size={18} className="vt-time-icon" />
      </button>
      {error ? (
        <p className="vt-error" role="alert">
          {error}
        </p>
      ) : null}
      {open ? <TimeSheet initial={at} onClose={() => setOpen(false)} onPick={(v) => { onChange(v); setOpen(false); }} /> : null}
    </>
  );
}

function TimeSheet({
  initial,
  onClose,
  onPick,
}: {
  initial: { date: string; time: string };
  onClose: () => void;
  onPick: (value: MeasuredAt) => void;
}) {
  const t = useTranslations('vitals');
  const locale = useLocale() as Locale;
  const [parts, setParts] = useState<DateParts>(() => toParts(fromApiDate(initial.date), locale));
  const [hour, setHour] = useState(() => Number(initial.time.slice(0, 2)) || 0);
  const [minute, setMinute] = useState(() => Number(initial.time.slice(3, 5)) || 0);
  const time = `${pad(hour)}:${pad(minute)}`;
  const date = toApiDate(partsToDate(parts, locale));
  const err = validateMeasuredAt({ date, time }, Date.now()).measured_at;
  const errText = err ? t(`add.errors.${err.key}` as 'add.errors.future') : null;
  return (
    <AppSheet
      open
      size="half"
      onClose={onClose}
      title={t('add.timeSheet.title')}
      footer={
        <div className="vt-sheet-foot">
          <SecondaryButton onClick={() => onPick(null)} {...pilot('vtadd.time-now')}>{t('add.timeSheet.now')}</SecondaryButton>
          <PrimaryButton
            disabled={!!err}
            onClick={() => onPick({ date, time })}
            {...pilot('vtadd.time-done')}
          >
            {t('add.timeSheet.done')}
          </PrimaryButton>
        </div>
      }
    >
      <div className="vt-sheet">
        <p className="vt-field-title">{t('add.timeSheet.date')}</p>
        <CalendarPicker value={parts} onSelect={setParts} pilot={pilot('vtadd.date', 'calendar')} />
        <p className="vt-field-title">{t('add.timeSheet.clock')}</p>
        {/* Clock digits read left-to-right in every locale. */}
        <div className="vt-clock" dir="ltr">
          <div className="wheel-band" />
          <WheelPicker
            id="vt-time-hour"
            pilot={pilot('vtadd.time-hour', 'wheel')}
            pilotValues={HOURS.map(String)}
            items={HOURS.map((h) => formatNumber(pad(h), locale))}
            selectedIndex={hour}
            onChange={setHour}
          />
          <span className="vt-clock-sep" aria-hidden>
            :
          </span>
          <WheelPicker
            id="vt-time-minute"
            pilot={pilot('vtadd.time-minute', 'wheel')}
            pilotValues={MINUTES.map(String)}
            items={MINUTES.map((m) => formatNumber(pad(m), locale))}
            selectedIndex={minute}
            onChange={setMinute}
          />
        </div>
        {errText ? (
          <p className="vt-error" role="alert">
            {errText}
          </p>
        ) : null}
      </div>
    </AppSheet>
  );
}
