'use client';

import { useTranslations } from 'next-intl';
import { useId, useState } from 'react';

import { smsAllowedFor, type SmsCode, useNotificationSettings } from '@/entities/notification-preference';
import { findEntitlement, PLUS_SMS_REMINDERS, usePlusStatus } from '@/entities/plus';
import { Link } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { Icon, Switch } from '@/shared/ui';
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

/**
 * Why SMS is off for `kind` in the notification settings: `all` = the master
 * «یادآور پیامکی» switch, `kind` = this kind's switch under it, null = on (or
 * the settings are still loading — the server gate decides then).
 */
export function useSmsSettingsBlock(kind: SmsCode): 'all' | 'kind' | null {
  const settings = useNotificationSettings().data;
  if (!settings || smsAllowedFor(settings, kind)) return null;
  return settings.smsReminders ? 'kind' : 'all';
}

interface Props {
  kind: SmsCode;
  checked: boolean;
  onCheckedChange: (next: boolean) => void;
  /** Autopilot id of the switch (`med.sms`, `appt.sms`). */
  pilotId: string;
  /** Autopilot id of the link to the notification settings (`med.sms-settings`, `appt.sms-settings`). */
  pilotSettingsId: string;
}

/**
 * The «یادآور پیامکی» row of a reminder form (medication, doctor appointment):
 * a switch for Plus subscribers — the reminder is then texted on top of the
 * notification — and a link to the paywall for everyone else. When the user
 * switched SMS off in the notification settings, turning the tick on is
 * refused with a note that links there («اول آنجا روشنش کن»); a tick saved
 * earlier shows the same note. Renders nothing until the entitlement is known.
 * Needs the `care` message namespace.
 */
export function SmsReminderRow({ kind, checked, onCheckedChange, pilotId, pilotSettingsId }: Props) {
  const t = useTranslations('care.smsReminder');
  const titleId = useId();
  const hintId = useId();
  const noteId = useId();
  const sms = findEntitlement(usePlusStatus().data, PLUS_SMS_REMINDERS);
  const blocked = useSmsSettingsBlock(kind);
  const [asked, setAsked] = useState(false);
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
  const showNote = blocked !== null && (checked || asked);
  return (
    <div className="cfm-sms">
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
          describedBy={showNote ? `${hintId} ${noteId}` : hintId}
          onCheckedChange={(next) => {
            if (next && blocked) {
              setAsked(true); // off in the settings: explain instead of a tick that would do nothing
              return;
            }
            setAsked(false);
            onCheckedChange(next);
          }}
          pilot={pilot(pilotId)}
        />
      </div>
      {showNote ? (
        <p id={noteId} className="cfm-sms-note" role="status">
          <Icon name="info" size={15} className="cfm-sms-note-icon" />
          <span className="cfm-sms-note-text">
            {t(blocked === 'all' ? 'offAll' : `offKind.${kind}`)}{' '}
            <Link href="/profile/notifications" className="cfm-sms-note-link" {...pilot(pilotSettingsId)}>
              {t('openSettings')}
            </Link>
          </span>
        </p>
      ) : null}
    </div>
  );
}
