'use client';

import { clsx } from 'clsx';
import { useLocale, useTranslations } from 'next-intl';
import { useId, useState } from 'react';

import { getApiErrorCode, getApiErrorMessage } from '@/shared/api';
import type { Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import { Card, EmptyState, Icon, InfoNote, PrimaryButton, Skeleton, SkeletonGroup, StatusPill } from '@/shared/ui';

import { useAssistantConsent, useGrantConsent } from '../api/queries';
import type { AssistantMessage, TriageLevel } from '../api/schema';
import { EMERGENCY_PHONE, TRIAGE_TONE } from '../model/format';
import '@/shared/ui/styles/as.css';

/** Triage pill («غیر اورژانسی» …) — a suggestion of the assistant, never a diagnosis. */
export function TriagePill({ level }: { level: TriageLevel }) {
  const t = useTranslations('assistant');
  return (
    <StatusPill tone={TRIAGE_TONE[level]} icon={level === 'emergency' ? 'warning' : 'info'}>
      {t(`triage.${level}`)}
    </StatusPill>
  );
}

const KNOWN = new Set(['ai_unavailable', 'ai_failed', 'ai_budget_exhausted', 'ai_user_budget_exhausted', 'ai_busy', 'too_many_requests', 'assistant_photo_not_found', 'storage_unavailable']);

/** Localized text for a failed assistant call: known `error_code` → our copy, else the server's message, else generic. */
export function useAssistantError() {
  const t = useTranslations('assistant');
  return (error: unknown, code?: string): string => {
    const c = code ?? getApiErrorCode(error);
    if (c && KNOWN.has(c)) return t(`errors.${c}` as 'errors.generic');
    return (error ? getApiErrorMessage(error) : undefined) ?? t('errors.generic');
  };
}

export function LoadError({ onRetry, busy }: { onRetry: () => void; busy?: boolean }) {
  const t = useTranslations('assistant');
  return (
    <Card>
      <EmptyState icon="warning" title={t('common.loadError')} action={<PrimaryButton icon="refresh" loading={busy} onClick={onRetry}>{t('common.retry')}</PrimaryButton>} />
    </Card>
  );
}

export function BodySkeleton({ rows = 3 }: { rows?: number }) {
  const t = useTranslations('assistant');
  return (
    <SkeletonGroup label={t('common.loading')} className="as-body">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} shape="block" />
      ))}
    </SkeletonGroup>
  );
}

/**
 * The 115 alert, pinned above the chat (it sits outside the scrolling thread, so the conversation goes on under it).
 * The call button is always on screen; the explanation can be folded away to give the thread its room back.
 * `card` is the latest card from the SSE stream or a stored message.
 */
export function EmergencyBanner({ card }: { card?: AssistantMessage['card'] }) {
  const t = useTranslations('assistant');
  const locale = useLocale() as Locale;
  const [open, setOpen] = useState(true);
  const bodyId = useId();
  const phone = card?.phone || EMERGENCY_PHONE;
  return (
    <section className={clsx('as-sos', open && 'is-open')} role="alert" aria-label={card?.title || t('emergency.title')}>
      <div className="as-sos-head">
        <Icon name="warning" size={18} className="as-sos-icon" />
        <p className="as-sos-title">{card?.title || t('emergency.title')}</p>
        <a className="as-sos-call" href={`tel:${phone}`} aria-label={`${card?.call_label || t('emergency.call')} ${formatNumber(phone, locale)}`}>
          <Icon name="phone" size={16} />
          <strong>{formatNumber(phone, locale)}</strong>
        </a>
        <button
          type="button"
          className="as-sos-toggle"
          aria-expanded={open}
          aria-controls={bodyId}
          aria-label={open ? t('emergency.less') : t('emergency.more')}
          onClick={() => setOpen((v) => !v)}
          {...pilot('assistant.emergency-toggle')}
        >
          <Icon name="chevronDown" size={18} />
        </button>
      </div>
      <p id={bodyId} className="as-sos-body" hidden={!open}>{card?.body || t('emergency.body')}</p>
    </section>
  );
}

/** Where the 115 alert was raised, inside the thread: a small marker; the alert itself is the pinned banner. */
export function EmergencyMark({ card }: { card?: AssistantMessage['card'] }) {
  const t = useTranslations('assistant');
  return (
    <p className="as-sos-mark" role="note">
      <Icon name="warning" size={14} />
      <span>{card?.title || t('emergency.title')}</span>
    </p>
  );
}

/** Standing «not a doctor» note under hub and chat. */
export function Disclaimer() {
  const t = useTranslations('assistant');
  return <InfoNote icon="shield">{t('common.disclaimer')}</InfoNote>;
}

/** The consent text in force with an accept button; renders nothing once granted. */
export function ConsentCard({ code, onGranted }: { code: 'ai_assistant' | 'assistant_profile'; onGranted?: () => void }) {
  const t = useTranslations('assistant');
  const query = useAssistantConsent(code);
  const grant = useGrantConsent(code);
  if (query.isPending) return <Skeleton shape="card" />;
  const c = query.data;
  if (query.isError || !c) return <LoadError onRetry={() => void query.refetch()} busy={query.isFetching} />;
  if (!c.needs_consent && c.granted) return null;
  return (
    <Card className="as-consent">
      <h2 className="as-h2">{c.title}</h2>
      <p className="as-text">{c.body}</p>
      {c.points.length ? (
        <ul className="as-points">
          {c.points.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      ) : null}
      {grant.isError ? <p className="as-error" role="alert">{t('errors.generic')}</p> : null}
      <PrimaryButton block loading={grant.isPending} onClick={() => grant.mutate(c.version, { onSuccess: () => onGranted?.() })}>
        {t('consent.accept')}
      </PrimaryButton>
    </Card>
  );
}
