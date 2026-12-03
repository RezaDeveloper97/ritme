'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { type UserProfile, useUserProfile } from '@/entities/user';
import {
  DateWheels,
  datePartsToApiDate,
  type UpdateProfileInput,
  useUpdateProfile,
} from '@/features/edit-profile';
import { pilot } from '@/shared/pilot';
import { getApiErrorMessage } from '@/shared/api';
import type { Locale } from '@/shared/i18n';
import { birthYearRange, type DateParts, formatNumber, fromApiDate, toApiDate, today, toParts, todayParts } from '@/shared/lib/date';
import { closeSheet } from '@/shared/sheet';
import { Icon, RulerPicker } from '@/shared/ui';
import '@/shared/ui/styles/btn.css';
import '@/shared/ui/styles/prof.css';

const localizeNum = formatNumber;
const SEED_WEIGHT = 60;
const SEED_HEIGHT = 165;


// Section title styled like ProfilePage's Group headers (13px, muted, bold).
function SectionLabel({ children }: { children: string }) {
  return (
    <div className="prof-group-t">
      {children}
    </div>
  );
}

/**
 * The editable form, mounted only once the profile has loaded so the wheel and
 * ruler pickers (which read their initial position on mount) start on the
 * user's saved values. Sensitive data (§11): displayed and submitted, never
 * logged.
 */
function PersonalForm({ profile }: { profile: UserProfile }) {
  const t = useTranslations('profileEdit');
  const loc = useLocale() as Locale;
  const update = useUpdateProfile();

  const health = profile.health;
  const nowParts = todayParts(loc);
  const birthYears = birthYearRange(loc);

  const seedBirth: DateParts = { year: nowParts.year - 25, month: 1, day: 1 };
  const [name, setName] = useState(profile.name ?? '');
  const [birth, setBirth] = useState<DateParts>(() =>
    // Birthday crosses the API as Gregorian ISO; edit it in the calendar the
    // user's locale reads — Jalali for fa, Gregorian for en (§7).
    health?.birthday
      ? toParts(fromApiDate(health.birthday), loc)
      : seedBirth,
  );
  const [weight, setWeight] = useState(health?.weight ?? SEED_WEIGHT);
  const [height, setHeight] = useState(health?.height ?? SEED_HEIGHT);
  const [localError, setLocalError] = useState<string | null>(null);

  const handleSave = () => {
    if (update.isPending) return;
    setLocalError(null);

    const birthday = datePartsToApiDate(birth, loc);
    // The API requires the birthday to be strictly before today; catch it
    // client-side so the user gets a localized message instead of a 422.
    if (birthday >= toApiDate(today())) {
      setLocalError(t('errors.birthdayFuture'));
      return;
    }

    // Send a value only when the profile already had it or the user moved the
    // control off its placeholder seed; otherwise a name-only save would store
    // made-up data (RulerPicker fires onChange on mount, so compare to the seed).
    const payload: UpdateProfileInput = {};
    if (health?.birthday || birth.year !== seedBirth.year || birth.month !== seedBirth.month || birth.day !== seedBirth.day) {
      payload.birthday = birthday;
    }
    if (health?.weight != null || Math.round(weight) !== SEED_WEIGHT) payload.weight = Math.round(weight);
    if (health?.height != null || Math.round(height) !== SEED_HEIGHT) payload.height = Math.round(height);
    const trimmed = name.trim();
    if (trimmed.length > 0) payload.name = trimmed;

    update.mutate(payload, { onSuccess: () => closeSheet() });
  };

  const errorMessage =
    localError ?? (update.isError ? (getApiErrorMessage(update.error) ?? t('errors.generic')) : null);

  return (
    <>
      <div className="prof-edit-scroll">
        {/* Name */}
        <section className="prof-group is-tight">
          <SectionLabel>{t('personal.nameLabel')}</SectionLabel>
          <div className="field">
            <input
              {...pilot('personal.name', 'text')}
              value={name}
              placeholder={t('personal.namePlaceholder')}
              onChange={(e) => setName(e.target.value)}
            />
            <span className="placeholder-soft">
              <Icon name="pencil" size={18} />
            </span>
          </div>
        </section>

        {/* Birthday — wheels follow the locale's calendar (§7) */}
        <section className="prof-group">
          <SectionLabel>{t('personal.birthdayLabel')}</SectionLabel>
          <div className="card prof-wheel-card">
            <DateWheels
              idPrefix="pp-birth"
              pilotId="personal.birthday"
              value={birth}
              onChange={setBirth}
              minYear={birthYears.min}
              maxYear={nowParts.year}
            />
          </div>
        </section>

        {/* Weight */}
        <section className="prof-group">
          <SectionLabel>{t('personal.weightLabel')}</SectionLabel>
          <div className="card prof-wheel-card is-tall">
            <RulerPicker
              pilot={pilot('personal.weight', 'ruler')}
              min={30}
              max={200}
              value={weight}
              unit={t('personal.kgUnit')}
              onChange={setWeight}
              toDisplay={(v) => localizeNum(v, loc)}
            />
          </div>
        </section>

        {/* Height */}
        <section className="prof-group">
          <SectionLabel>{t('personal.heightLabel')}</SectionLabel>
          <div className="card prof-wheel-card is-tall">
            <RulerPicker
              pilot={pilot('personal.height', 'ruler')}
              min={100}
              max={220}
              value={height}
              unit={t('personal.cmUnit')}
              onChange={setHeight}
              toDisplay={(v) => localizeNum(v, loc)}
            />
          </div>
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
          {...pilot('personal.save')}
        >
          {update.isPending ? t('saving') : t('save')}
        </button>
      </div>
    </>
  );
}

/** Editor for the account's personal info: name, birthday, weight, height. */
export function ProfilePersonalSheet() {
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
  return <PersonalForm profile={profile} />;
}
