'use client';

import { useQueryClient } from '@tanstack/react-query';
import clsx from 'clsx';
import { useSearchParams } from 'next/navigation';
import { useLocale, useTranslations } from 'next-intl';
import { useEffect, useState } from 'react';

import { APPOINTMENT_KINDS, APPOINTMENT_TOPICS, REMIND_BEFORE, type Appointment } from '@/entities/care-reminder';
import {
  isCompanionForbidden,
  parseForUserId,
  RecordedFor,
  RecordForRow,
  RecordForSheet,
  useRecordFor,
} from '@/entities/companion';
import { pregnancyKeys } from '@/entities/pregnancy';
import { useCurrentUser } from '@/entities/user';
import { useAppointmentFor, useCreateAppointment, useUpdateAppointment } from '@/features/manage-appointment';
import { SmsReminderRow, useSmsReminderAllowed } from '@/features/sms-reminder';
import { getApiErrorStatus, getApiSaveErrorMessage } from '@/shared/api';
import { type Locale, useRouter } from '@/shared/i18n';
import { pilot, pilotOption } from '@/shared/pilot';
import {
  type DateParts,
  formatNumber,
  fromApiDate,
  monthName,
  partsToDate,
  toApiDate,
  today,
  toParts,
} from '@/shared/lib/date';
import { clearHandoff, readHandoff } from '@/shared/lib/handoff';
import { AppSheet } from '@/shared/sheet';
import {
  CalendarPicker,
  Icon,
  PrimaryButton,
  ScreenHeader,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
  WheelPicker,
} from '@/shared/ui';

import {
  type AppointmentFormState,
  type FormError,
  type AppointmentPrefill,
  formFromAppointment,
  formFromPrefill,
  prefillFromHandoff,
  prepFromText,
  returnPathFor,
  validateForm,
} from '../model/form';
import '@/shared/ui/styles/rmd.css';
import '@/shared/ui/styles/cfm.css';

const HOURS = Array.from({ length: 24 }, (_, i) => String(i).padStart(2, '0'));
const MINUTES = Array.from({ length: 12 }, (_, i) => String(i * 5).padStart(2, '0'));

interface Props {
  /** `?kind=` on the "new" route; the rest comes from the `?prefill=<id>` handoff. */
  prefill?: AppointmentPrefill;
  /** Present on `/reminders/appointment/[id]/edit`. */
  id?: number;
}

/** Where a companion goes back to (`?from=companion`, B-N4-06; `?from=companion-calendar`), else null. */
function companionReturn(from: string | null): '/companion' | '/companion/calendar' | null {
  if (from === 'companion') return '/companion';
  return from === 'companion-calendar' ? '/companion/calendar' : null;
}

/**
 * Add / edit a doctor's appointment («وقت پزشک», `v13_AddAppointment`): who,
 * specialty, topic, short description, date + time (locale calendar), place,
 * remind-before and the prep list (one line = one checklist item). One form for
 * every visit: «نوع ویزیت» (حضوری / تلفنی / آنلاین) is a choice inside it, not a
 * separate entry — the add chooser has one «نوبت پزشک» row. A new visit starts
 * as `in_person` (or `?kind=`); an edit starts from the stored kind. No add-to-calendar
 * switch here: the detail page has the explicit «افزودن به تقویم» action.
 *
 * «ثبت برای چه کسی؟» (B-N4-06, Hamdam_RecordFor): a companion with edit on an
 * owner's appointments picks «خودم» or her before saving a new visit (`?for=`
 * preselects her); `/reminders/appointment/[id]/edit?for=<ownerId>` edits her
 * record (`for_user_id`). The prep list and care-plan link stay owner-only.
 *
 * Privacy (§11): nothing typed here is logged; it goes to `/care/appointments` only.
 */
export function AppointmentFormPage({ prefill, id }: Props) {
  const searchParams = useSearchParams();
  const forUserId = parseForUserId(searchParams.get('for'));
  const existing = useAppointmentFor(id ?? null, id === undefined ? null : forUserId);
  if (id !== undefined && !existing.data) {
    const forbidden = forUserId !== null && isCompanionForbidden(existing.error);
    const backHref =
      forUserId !== null
        ? (companionReturn(searchParams.get('from')) ?? '/reminders?tab=appointments')
        : `/reminders/appointment/${id}`;
    return (
      <FormShell
        backHref={backHref}
        status={existing.isError ? (forbidden ? 'forbidden' : 'error') : 'loading'}
        onRetry={() => void existing.refetch()}
      />
    );
  }
  return <AppointmentForm key={id ?? 'new'} prefill={prefill} existing={existing.data ?? null} forUserId={forUserId} />;
}

function FormShell({
  backHref,
  status,
  onRetry,
}: {
  backHref: string;
  status: 'loading' | 'error' | 'forbidden';
  onRetry: () => void;
}) {
  const t = useTranslations('care');
  const tr = useTranslations('companions.recordFor');
  return (
    <div className="view rmd-page">
      <div className="scroll rmd-screen">
        <SkyLayer />
        <FormHeader title={t('appointmentForm.editTitle')} backHref={backHref} />
        <div className="rmd-body">
          {status === 'loading' ? (
            <SkeletonGroup label={t('loading')} className="rmd-form-skel">
              <Skeleton shape="card" />
              <Skeleton shape="card" />
            </SkeletonGroup>
          ) : status === 'forbidden' ? (
            <div className="rmd-state">
              <p className="rmd-empty">{tr('forbidden')}</p>
            </div>
          ) : (
            <div className="rmd-state">
              <p className="rmd-empty">{t('loadError')}</p>
              <button type="button" className="rmd-retry" onClick={onRetry}>
                {t('retry')}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function FormHeader({ title, backHref, sub }: { title: string; backHref: string; sub?: string }) {
  const t = useTranslations('care');
  const router = useRouter();
  return <ScreenHeader title={title} subtitle={sub} onBack={() => router.back(backHref)} backLabel={t('back')} />;
}

function AppointmentForm({
  prefill,
  existing,
  forUserId,
}: {
  prefill?: AppointmentPrefill;
  existing: Appointment | null;
  /** `?for=`: preselected owner (new) or the owner whose record this is (edit). */
  forUserId: number | null;
}) {
  const t = useTranslations('care.appointmentForm');
  const tc = useTranslations('care');
  const tr = useTranslations('companions.recordFor');
  const locale = useLocale() as Locale;
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const create = useCreateAppointment();
  const update = useUpdateAppointment();
  // Editing an owner's record: the target is fixed to her (no picker, no prep list).
  const delegatedEdit = existing !== null && forUserId !== null;
  const recordFor = useRecordFor('appointments', forUserId, delegatedEdit);
  const selfName = useCurrentUser().data?.name ?? null;
  const [recordSheet, setRecordSheet] = useState(false);
  const [savedFor, setSavedFor] = useState<{ name: string | null } | null>(null);
  const forOwner = delegatedEdit || (!existing && recordFor.target !== null);
  const smsAllowed = useSmsReminderAllowed();

  const [form, setForm] = useState<AppointmentFormState>(() =>
    existing ? formFromAppointment(existing) : formFromPrefill(prefill ?? {}, toApiDate(today())),
  );
  const [error, setError] = useState<FormError | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [picker, setPicker] = useState<'date' | 'time' | null>(null);
  const [draftDate, setDraftDate] = useState<DateParts | null>(null);
  const [draftTime, setDraftTime] = useState<[number, number]>([10, 0]);

  const set = <K extends keyof AppointmentFormState>(key: K, value: AppointmentFormState[K]) => {
    setForm((f) => ({ ...f, [key]: value }));
    setError(null);
  };

  // A booking from the checkups card or the pregnancy care plan: its title,
  // topic, date and care-plan key were handed over in memory / sessionStorage
  // under `?prefill=<id>` — never in the URL (audit M3-M7 #3). Read after mount:
  // the server render can't see sessionStorage.
  useEffect(() => {
    if (existing) return;
    const handed = readHandoff(searchParams.get('prefill'));
    if (handed) setForm(formFromPrefill({ ...prefill, ...prefillFromHandoff(handed) }, toApiDate(today())));
    // Once, on mount.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (picker === 'date') setDraftDate(form.date ? toParts(fromApiDate(form.date), locale) : null);
    if (picker === 'time') {
      const [h = '10', m = '00'] = form.time ? form.time.split(':') : [];
      setDraftTime([Number(h), Math.floor(Number(m) / 5)]);
    }
    // Only when a picker opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [picker]);

  // `?return_to=` (allow-listed) or a care-plan booking → back to that screen after saving (9b).
  const returnTo = returnPathFor(searchParams.get('return_to'), !existing, form.careItemKey);
  const companionBack = companionReturn(searchParams.get('from'));
  const pending = create.isPending || update.isPending;
  const dateParts = form.date ? toParts(fromApiDate(form.date), locale) : null;
  const submit = (confirmed = false) => {
    const problem = validateForm(form);
    if (problem) {
      setError(problem);
      setRecordSheet(false);
      return;
    }
    setSaveError(null);
    // A new visit with someone to record for: ask «برای چه کسی؟» first; the
    // sheet's CTA comes back here confirmed.
    if (!existing && recordFor.showPicker && !confirmed) {
      setRecordSheet(true);
      return;
    }
    const target = delegatedEdit ? forUserId : existing ? null : recordFor.target;
    const input = {
      kind: form.kind,
      withWhom: form.withWhom,
      specialty: form.specialty,
      topic: form.topic,
      title: form.title,
      date: form.date,
      time: form.time,
      location: form.location,
      remindBefore: form.remindBefore,
      addToCalendar: form.addToCalendar,
      // Sent only by a Plus subscriber for her own record; otherwise the stored value stays (new: off).
      sms: smsAllowed && !target ? form.sms : undefined,
      prep: prepFromText(form.prepText, existing?.prep ?? []),
      // Links a pregnancy care-plan item (→ `booked`); edit keeps the stored key.
      careItemKey: form.careItemKey || null,
    };
    // A per-user cap (422 limit_reached) or the write limit (429) shows the server's
    // localized message; a 429 without one still says «wait a moment», not «couldn't save».
    const onError = (error: unknown) => {
      // The owner revoked the grant meanwhile: say so and refresh the links.
      if (target && isCompanionForbidden(error)) {
        recordFor.onRevoked();
        setRecordSheet(false);
        setSaveError(tr('revoked'));
        return;
      }
      setSaveError(
        getApiSaveErrorMessage(
          error,
          getApiErrorStatus(error) === 429 ? tc('tooManyRequests') : tc('saveError'),
        ),
      );
    };
    const done = (detailHref: string) => {
      clearHandoff();
      // An owner's visit: «برای سارا ثبت شد» — her detail page is hers, not ours.
      if (target) {
        recordFor.onSaved();
        setRecordSheet(false);
        setSavedFor({ name: recordFor.chosen?.name ?? null });
        return;
      }
      // A new visit: the form gives way to its page (Back from there returns where the form was opened from);
      // an edit: back to the page it was opened from (CLAUDE.md §4.2).
      if (!returnTo) return existing ? router.back(detailHref) : router.replace(detailHref);
      // The calendar and Today show this visit (booked care-plan state, next visit).
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.v2.calendarAll() });
      void queryClient.invalidateQueries({ queryKey: pregnancyKeys.v2.today() });
      router.backTo(returnTo);
    };
    if (existing) {
      update.mutate(
        { id: existing.id, patch: input, forUserId: target },
        { onSuccess: () => done(`/reminders/appointment/${existing.id}`), onError },
      );
    } else {
      create.mutate({ ...input, forUserId: target }, {
        onSuccess: (created) => done(`/reminders/appointment/${created.id}`),
        onError,
      });
    }
  };

  const backHref =
    companionBack ??
    returnTo ??
    (existing && !delegatedEdit ? `/reminders/appointment/${existing.id}` : '/reminders?tab=appointments');

  if (savedFor) {
    return (
      <div className="view rmd-page">
        <div className="scroll rmd-screen">
          <SkyLayer />
          <FormHeader title={existing ? t('editTitle') : t('title')} sub={t('subtitle')} backHref={backHref} />
          <div className="rmd-body">
            <RecordedFor
              section="appointments"
              name={savedFor.name}
              onDone={() => router.back(backHref)}
              doneLabel={companionBack ? tr('backToCompanion') : tr('back')}
            />
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="view rmd-page">
      <div className="scroll rmd-screen">
        <SkyLayer />
        <FormHeader title={existing ? t('editTitle') : t('title')} sub={t('subtitle')} backHref={backHref} />

        <form
          className="rmd-body"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            submit();
          }}
        >
          {delegatedEdit ? (
            <RecordForRow section="appointments" target={recordFor.chosen} selfName={selfName} />
          ) : recordFor.showPicker && !existing ? (
            <RecordForRow
              section="appointments"
              target={recordFor.chosen}
              selfName={selfName}
              onChange={() => setRecordSheet(true)}
            />
          ) : null}
          {delegatedEdit && !recordFor.canEdit && (
            <p className="cfm-error is-center" role="alert">{tr('viewOnly')}</p>
          )}

          {/* ── Card 1: who and what ── */}
          <section className="cfm-card">
            <div className="cfm-group is-loose">
              <span className="cfm-label" id="apf-kind">{t('kind')}</span>
              <div className="cfm-chips" role="radiogroup" aria-labelledby="apf-kind" {...pilot('appt.kind', 'choice')}>
                {APPOINTMENT_KINDS.map((kind) => (
                  <button
                    key={kind}
                    type="button"
                    role="radio"
                    aria-checked={form.kind === kind}
                    className="cfm-chip"
                    {...pilotOption(kind)}
                    onClick={() => set('kind', kind)}
                  >
                    {t(`kinds.${kind}`)}
                  </button>
                ))}
              </div>
            </div>
            <label className="cfm-group">
              <span className="cfm-label">{t('with')}</span>
              <span className="cfm-field">
                <Icon name="user" size={18} strokeWidth={1.8} />
                <input
                  value={form.withWhom}
                  placeholder={t('withPlaceholder')}
                  aria-invalid={error === 'with'}
                  aria-describedby={error === 'with' ? 'apf-err-with' : undefined}
                  onChange={(e) => set('withWhom', e.target.value)}
                  {...pilot('appt.with', 'text')}
                />
              </span>
              {error === 'with' && (
                <p className="cfm-error" id="apf-err-with" role="alert">
                  {t('errors.with')}
                </p>
              )}
            </label>
            <label className="cfm-group">
              <span className="cfm-label">{t('specialty')}</span>
              <span className="cfm-field">
                <input
                  value={form.specialty}
                  placeholder={t('specialtyPlaceholder')}
                  onChange={(e) => set('specialty', e.target.value)}
                  {...pilot('appt.specialty', 'text')}
                />
              </span>
            </label>
            <div className="cfm-group is-loose">
              <span className="cfm-label" id="apf-topic">{t('topic')}</span>
              <div className="cfm-chips" role="radiogroup" aria-labelledby="apf-topic" {...pilot('appt.topic', 'choice')}>
                {APPOINTMENT_TOPICS.map((topic) => (
                  <button
                    key={topic}
                    type="button"
                    role="radio"
                    aria-checked={form.topic === topic}
                    className="cfm-chip"
                    {...pilotOption(topic)}
                    onClick={() => set('topic', topic)}
                  >
                    {t(`topics.${topic}`)}
                  </button>
                ))}
              </div>
            </div>
            <label className="cfm-group">
              <span className="cfm-label">{t('shortDescription')}</span>
              <span className="cfm-field">
                <Icon name="note" size={18} strokeWidth={1.8} />
                <input
                  value={form.title}
                  placeholder={t('shortDescriptionPlaceholder')}
                  onChange={(e) => set('title', e.target.value)}
                  {...pilot('appt.title', 'text')}
                />
              </span>
            </label>
          </section>

          {/* ── Card 2: when and where ── */}
          <section className="cfm-card">
            <div className="cfm-two">
              <div className="cfm-group">
                <span className="cfm-label" id="apf-date">{t('date')}</span>
                <button
                  type="button"
                  className="cfm-pick"
                  aria-labelledby="apf-date apf-date-v"
                  onClick={() => setPicker('date')}
                  {...pilot('appt.date')}
                >
                  <span id="apf-date-v" className={clsx('cfm-pick-v', !dateParts && 'is-empty')}>
                    {dateParts
                      ? `${formatNumber(dateParts.day, locale)} ${monthName(dateParts.month, locale)}`
                      : t('pickDate')}
                  </span>
                  <Icon name="calendar" size={18} strokeWidth={1.8} />
                </button>
              </div>
              <div className="cfm-group">
                <span className="cfm-label" id="apf-time">{t('time')}</span>
                <button
                  type="button"
                  className="cfm-pick"
                  aria-labelledby="apf-time apf-time-v"
                  onClick={() => setPicker('time')}
                  {...pilot('appt.time')}
                >
                  <span id="apf-time-v" className={clsx('cfm-pick-v', !form.time && 'is-empty')} dir="ltr">
                    {form.time ? formatNumber(form.time, locale) : t('pickTime')}
                  </span>
                  <Icon name="clock" size={18} strokeWidth={1.8} />
                </button>
              </div>
            </div>
            {(error === 'date' || error === 'time') && (
              <p className="cfm-error" role="alert">{t(`errors.${error}`)}</p>
            )}
            <label className="cfm-group">
              <span className="cfm-label">{t('place')}</span>
              <span className="cfm-field">
                <Icon name="mapPin" size={18} strokeWidth={1.8} />
                <input
                  value={form.location}
                  placeholder={t('placePlaceholder')}
                  dir="auto"
                  onChange={(e) => set('location', e.target.value)}
                  {...pilot('appt.location', 'text')}
                />
              </span>
            </label>
          </section>

          {/* ── Card 3: reminder and prep ── */}
          <section className="cfm-card is-tight">
            <div className="cfm-group is-loose">
              <span className="cfm-label" id="apf-remind">{t('remindBefore')}</span>
              <div className="cfm-chips" role="radiogroup" aria-labelledby="apf-remind" {...pilot('appt.remind', 'choice')}>
                {REMIND_BEFORE.map((value) => (
                  <button
                    key={value}
                    type="button"
                    role="radio"
                    aria-checked={form.remindBefore === value}
                    className="cfm-chip"
                    {...pilotOption(String(value))}
                    onClick={() => set('remindBefore', value)}
                  >
                    {t(`remindOptions.${value}`)}
                  </button>
                ))}
              </div>
            </div>
            {/* «یادآور پیامکی» texts her own phone: not offered while recording for someone else. */}
            {!forOwner && (
              <SmsReminderRow
                kind="appointments"
                checked={form.sms}
                onCheckedChange={(next) => set('sms', next)}
                pilotId="appt.sms"
                pilotSettingsId="appt.sms-settings"
              />
            )}
            {/* The prep checklist stays the owner's own (B-N4-02). */}
            {!forOwner && (
              <label className="cfm-group">
                <span className="cfm-label">{t('prep')}</span>
                <textarea
                  className="cfm-textarea"
                  rows={3}
                  value={form.prepText}
                  placeholder={t('prepPlaceholder')}
                  aria-describedby="apf-prep-hint"
                  onChange={(e) => set('prepText', e.target.value)}
                  {...pilot('appt.prep', 'text')}
                />
                <span className="cfm-caption" id="apf-prep-hint">{t('prepHint')}</span>
              </label>
            )}
          </section>

          {saveError && <p className="cfm-error is-center" role="alert">{saveError}</p>}

          <PrimaryButton
            type="submit"
            loading={pending}
            disabled={delegatedEdit && !recordFor.canEdit}
            {...pilot('appt.save')}
          >
            {pending ? t('saving') : t('save')}
          </PrimaryButton>
        </form>
      </div>

      {recordFor.showPicker && !existing && (
        <RecordForSheet
          open={recordSheet}
          onClose={() => setRecordSheet(false)}
          section="appointments"
          targets={recordFor.targets}
          selfName={selfName}
          value={recordFor.target}
          onChange={recordFor.setTarget}
          onConfirm={() => submit(true)}
          pending={pending}
          error={saveError}
        />
      )}

      <AppSheet
        open={picker === 'date'}
        onClose={() => setPicker(null)}
        size="half"
        title={t('date')}
        footer={
          <PrimaryButton
            disabled={!draftDate}
            {...pilot('appt.date-done')}
            onClick={() => {
              if (draftDate) set('date', toApiDate(partsToDate(draftDate, locale)));
              setPicker(null);
            }}
          >
            {t('confirm')}
          </PrimaryButton>
        }
      >
        <CalendarPicker value={draftDate} onSelect={setDraftDate} pilot={pilot('appt.date-pick', 'calendar')} />
      </AppSheet>

      <AppSheet
        open={picker === 'time'}
        onClose={() => setPicker(null)}
        size="half"
        title={t('time')}
        footer={
          <PrimaryButton
            {...pilot('appt.time-done')}
            onClick={() => {
              set('time', `${HOURS[draftTime[0]]}:${MINUTES[draftTime[1]]}`);
              setPicker(null);
            }}
          >
            {t('confirm')}
          </PrimaryButton>
        }
      >
        <div className="jdw-row" dir="ltr">
          <WheelPicker
            id="apf-hour"
            pilot={pilot('appt.hour', 'wheel')}
            pilotValues={HOURS.map(String)}
            items={HOURS.map((h) => formatNumber(h, locale))}
            selectedIndex={draftTime[0]}
            onChange={(i) => setDraftTime(([, m]) => [i, m])}
          />
          <WheelPicker
            id="apf-minute"
            pilot={pilot('appt.minute', 'wheel')}
            pilotValues={MINUTES.map(String)}
            items={MINUTES.map((m) => formatNumber(m, locale))}
            selectedIndex={draftTime[1]}
            onChange={(i) => setDraftTime(([h]) => [h, i])}
          />
        </div>
      </AppSheet>
    </div>
  );
}
