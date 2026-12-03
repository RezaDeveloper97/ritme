'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { type UserProfile, useUserProfile } from '@/entities/user';
import {
  DateWheels,
  datePartsToApiDate,
  useUpdateProfile,
} from '@/features/edit-profile';
import { getApiErrorMessage } from '@/shared/api';
import type { Locale } from '@/shared/i18n';
import { type DateParts, fromApiDate, toApiDate, today, toParts, todayParts } from '@/shared/lib/date';
import { closeSheet } from '@/shared/sheet';
import { pilot } from '@/shared/pilot';
import { WheelPicker } from '@/shared/ui';
import '@/shared/ui/styles/btn.css';
import '@/shared/ui/styles/wheel.css';
import '@/shared/ui/styles/prof.css';

// API bounds for the two durations (POST /profile validation).
const CYCLE_MIN = 15;
const CYCLE_MAX = 60;
const PERIOD_MIN = 1;
const PERIOD_MAX = 15;

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

// Section title styled like ProfilePage's Group headers (13px, muted, bold).
function SectionLabel({ children }: { children: string }) {
  return (
    <div className="prof-group-t">
      {children}
    </div>
  );
}

/**
 * Single "N days" wheel bounded by the API's validation range. Labels go
 * through ICU so digits localize per locale (§6).
 */
function DaysWheel({
  id,
  pilotId,
  min,
  max,
  value,
  onChange,
  label,
}: {
  id: string;
  pilotId: string;
  min: number;
  max: number;
  value: number;
  onChange: (v: number) => void;
  label: (days: number) => string;
}) {
  const items = Array.from({ length: max - min + 1 }, (_, i) => label(min + i));
  return (
    <div className="prof-wheel-center">
      {/* The class stretches inset-inline 0..0; a fixed width + auto inline
          margins centers the band in both directions (RTL-safe, §12). */}
      <div className="wheel-band prof-wheel-band" />
      <WheelPicker
        id={id}
        items={items}
        selectedIndex={clamp(value, min, max) - min}
        width={150}
        onChange={(i) => onChange(min + i)}
        pilot={pilot(pilotId, 'wheel')}
        pilotValues={items.map((_, i) => String(min + i))}
      />
    </div>
  );
}

/**
 * The editable form, mounted only once the profile has loaded so the wheels
 * (which read their initial position on mount) start on the user's saved
 * values. Cycle data is sensitive (§11): displayed and submitted, never logged.
 */
function HealthForm({ profile }: { profile: UserProfile }) {
  const t = useTranslations('profileEdit');
  const loc = useLocale() as Locale;
  const update = useUpdateProfile();

  const health = profile.health;
  const nowParts = todayParts(loc);

  const [cycleDuration, setCycleDuration] = useState(() =>
    clamp(health?.cycleDuration ?? 28, CYCLE_MIN, CYCLE_MAX),
  );
  const [periodDuration, setPeriodDuration] = useState(() =>
    clamp(health?.periodDuration ?? 6, PERIOD_MIN, PERIOD_MAX),
  );
  const [lastPeriod, setLastPeriod] = useState<DateParts>(() =>
    // The API stores Gregorian ISO; the user edits in the calendar their locale
    // reads — Jalali for fa, Gregorian for en (§7).
    health?.lastPeriodStart ? toParts(fromApiDate(health.lastPeriodStart), loc) : todayParts(loc),
  );
  const [localError, setLocalError] = useState<string | null>(null);

  const handleSave = () => {
    if (update.isPending) return;
    setLocalError(null);

    const lastPeriodStart = datePartsToApiDate(lastPeriod, loc);
    // The API rejects future dates; catch it client-side so the user gets a
    // localized message instead of a raw 422.
    if (lastPeriodStart > toApiDate(today())) {
      setLocalError(t('errors.lastPeriodFuture'));
      return;
    }

    update.mutate(
      {
        cycle_duration: cycleDuration,
        period_duration: periodDuration,
        last_period_start: lastPeriodStart,
      },
      { onSuccess: () => closeSheet() },
    );
  };

  const errorMessage =
    localError ?? (update.isError ? (getApiErrorMessage(update.error) ?? t('errors.generic')) : null);

  return (
    <>
      <div className="prof-edit-scroll">
        {/* Cycle length */}
        <section className="prof-group is-tight">
          <SectionLabel>{t('health.cycleLabel')}</SectionLabel>
          <div className="card prof-wheel-card">
            <DaysWheel
              id="ph-cycle"
              pilotId="health.cycle-length"
              min={CYCLE_MIN}
              max={CYCLE_MAX}
              value={cycleDuration}
              onChange={setCycleDuration}
              label={(days) => t('health.dayCount', { days })}
            />
          </div>
        </section>

        {/* Period length */}
        <section className="prof-group">
          <SectionLabel>{t('health.periodLabel')}</SectionLabel>
          <div className="card prof-wheel-card">
            <DaysWheel
              id="ph-period"
              pilotId="health.period-length"
              min={PERIOD_MIN}
              max={PERIOD_MAX}
              value={periodDuration}
              onChange={setPeriodDuration}
              label={(days) => t('health.dayCount', { days })}
            />
          </div>
        </section>

        {/* Last period start — in the locale's calendar (§7) */}
        <section className="prof-group">
          <SectionLabel>{t('health.lastPeriodLabel')}</SectionLabel>
          <div className="card prof-wheel-card">
            <DateWheels
              idPrefix="ph-last"
              pilotId="health.last-period"
              value={lastPeriod}
              onChange={setLastPeriod}
              minYear={nowParts.year - 1}
              maxYear={nowParts.year}
            />
          </div>
          <p className="prof-hint">
            {t('health.lastPeriodHint')}
          </p>
        </section>
      </div>

      <div className="prof-edit-actions">
        {errorMessage ? (
          <p role="alert" className="prof-edit-error">
            {errorMessage}
          </p>
        ) : null}
        <button
          className="btn btn-primary"
          onClick={handleSave}
          disabled={update.isPending}
          {...pilot('health.save')}
        >
          {update.isPending ? t('saving') : t('save')}
        </button>
      </div>
    </>
  );
}

/** Editor for cycle & health settings: cycle/period length, last period start. */
export function ProfileHealthSheet() {
  const t = useTranslations('profileEdit');
  const { data: profile, isError, refetch } = useUserProfile();

  if (!profile) {
    return (
      <div className="prof-edit-loading">
        <p className="prof-edit-loading-t">{isError ? t('loadFailed') : t('loading')}</p>
        {isError && (
          <button type="button" className="chip" onClick={() => void refetch()}>
            {t('retry')}
          </button>
        )}
      </div>
    );
  }
  return <HealthForm profile={profile} />;
}
