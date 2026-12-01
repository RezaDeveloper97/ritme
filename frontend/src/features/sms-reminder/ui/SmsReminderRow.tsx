'use client';

import { useTranslations } from 'next-intl';
import { useId } from 'react';

import { findEntitlement, PLUS_SMS_REMINDERS, usePlusStatus } from '@/entities/plus';
import { Link } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { Switch } from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';
import '@/shared/ui/styles/cfm.css';

/**
 * Whether the user may switch «یادآور پیامکی» on: a running Ritme Plus
 * subscription (entitlement `plus.sms_reminders`). False while the status is
 * loading, so a form never sends the flag before it knows.
 */
export function useSmsReminderAllowed(): boolean {
  return findEntitlement(usePlusStatus().data, PLUS_SMS_REMINDERS)?.allowed === true;
}

interface Props {
  checked: boolean;
  onCheckedChange: (next: boolean) => void;
  /** Autopilot id of the switch (`med.sms`, `appt.sms`). */
  pilotId: string;
}

/**
 * The «یادآور پیامکی» row of a reminder form (medication, doctor appointment):
 * a switch for Plus subscribers — the reminder is then texted on top of the
 * notification — and a link to the paywall for everyone else. Renders nothing
 * until the entitlement is known. Needs the `care` message namespace.
 */
export function SmsReminderRow({ checked, onCheckedChange, pilotId }: Props) {
  const t = useTranslations('care.smsReminder');
  const titleId = useId();
  const hintId = useId();
  const sms = findEntitlement(usePlusStatus().data, PLUS_SMS_REMINDERS);
  if (!sms) return null;
  if (!sms.allowed) {
    return (
      <Link href="/plus" className="cfm-set cfm-set-link">
        <span className="cfm-set-body">
          <span className="cfm-set-t">{t('title')}</span>
          <span className="cfm-set-s">{t('lockedHint')}</span>
        </span>
        <PlusBadge label={t('plus')} />
      </Link>
    );
  }
  return (
    <div className="cfm-set">
      <span className="cfm-set-body">
        <span className="cfm-set-t" id={titleId}>
          {t('title')}
        </span>
        <span className="cfm-set-s" id={hintId}>
          {t('hint')}
        </span>
      </span>
      <Switch
        compact
        className="rmd-hit"
        checked={checked}
        labelledBy={titleId}
        describedBy={hintId}
        onCheckedChange={onCheckedChange}
        pilot={pilot(pilotId)}
      />
    </div>
  );
}
