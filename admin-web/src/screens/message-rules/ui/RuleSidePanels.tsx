'use client';

import Link from 'next/link';
import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { useCan } from '@/features/auth';
import { isApiError } from '@/shared/api';
import { formatNumber } from '@/shared/lib';
import { Badge, Button, Panel, TextInput, toast, useNotifyError, confirm } from '@/shared/ui';

import {
  useConflictCheck,
  usePreview,
  useRuleAction,
  type Conflict,
  type Preview,
  type Rule,
  type Stat,
} from '../api/rules';
import { toConflictView } from '../lib/conflicts';
import { reasonKey } from '../lib/simulator';
import { GrantPrompt } from './SimulatorPanel';

/** Medical approval (Admin_MessageEditor «تأیید»): submit, approve / reject (clinical capability), publish. */
export function ApprovalPanel({ rule, canToggle = true }: { rule: Rule; canToggle?: boolean }) {
  const t = useTranslations('messageRules');
  const notifyError = useNotifyError();
  const act = useRuleAction();
  // A clinical admin approves directly (the banner's «تأیید», D-215); «ارسال برای تأیید» is for the other authors.
  const canApprove = useCan('clinical', 'manage');
  const run = (action: 'submit' | 'toggle', done: string) =>
    act.mutate({ id: rule.id, action }, { onSuccess: () => toast.success(done), onError: notifyError });

  return (
    <Panel title={t('approvalTitle')}>
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone={rule.status === 'approved' ? 'green' : rule.status === 'pending_approval' ? 'amber' : 'neutral'}>
            {t(`statuses.${rule.status}`)}
          </Badge>
          {rule.is_active ? <Badge tone="green">{t('active')}</Badge> : <Badge>{t('inactive')}</Badge>}
          <span className="text-[13px] text-ink-3">{t('version', { n: rule.version })}</span>
          {rule.locked ? <Badge>{t('locked')}</Badge> : null}
        </div>
        <p className="m-0 text-[13px] text-ink-3">{rule.needs_medical_approval ? t('approvalHint') : t('approvalNotNeeded')}</p>
        <div className="flex flex-wrap gap-2">
          {rule.needs_medical_approval && rule.status === 'draft' && !canApprove ? (
            <Button loading={act.isPending} onClick={() => run('submit', t('submitted'))}>
              {t('submit')}
            </Button>
          ) : null}
          {canToggle ? (
          <Button
            loading={act.isPending}
            disabled={!rule.is_active && rule.needs_medical_approval && rule.status !== 'approved'}
            onClick={async () => {
              if (rule.is_active && !(await confirm({ message: t('confirmUnpublish') }))) return;
              run('toggle', t('statusChanged'));
            }}
          >
            {rule.is_active ? t('unpublish') : t('publish')}
          </Button>
          ) : null}
        </div>
      </div>
    </Panel>
  );
}

/**
 * Preview for a user id (the live v6 selection of the rule's slot: kinds, conditions, invariants, caps over her real
 * history) — fact values are never shown. A real user needs a live health-access grant, like the simulator: on
 * `health_access_required` the same reason + ticket prompt is shown.
 */
export function PreviewPanel({ payload, ruleId }: { payload: () => unknown; ruleId?: number }) {
  const t = useTranslations('messageRules');
  const ts = useTranslations('messageSim');
  const notifyError = useNotifyError();
  const preview = usePreview();
  const [userId, setUserId] = useState('');
  const [facts, setFacts] = useState('');
  const [needGrantFor, setNeedGrantFor] = useState<number | null>(null);
  const result: Preview | undefined = preview.data;

  const run = () => {
    setNeedGrantFor(null);
    let parsed: Record<string, unknown> | undefined;
    if (facts.trim()) {
      try {
        parsed = JSON.parse(facts) as Record<string, unknown>;
      } catch {
        toast.error(t('factsInvalid'));
        return;
      }
    }
    const uid = userId.trim() ? Number(userId) : undefined;
    preview.mutate(
      { rule: payload(), rule_id: ruleId, user_id: uid, facts: parsed },
      {
        onError: (e) => {
          if (isApiError(e) && e.code === 'health_access_required' && uid) setNeedGrantFor(uid);
          else notifyError(e);
        },
      },
    );
  };

  return (
    <Panel title={t('previewTitle')}>
      <div className="flex flex-col gap-3">
        <TextInput label={t('previewUser')} value={userId} onChange={(e) => setUserId(e.target.value)} hint={t('previewUserHint')} />
        <TextInput label={t('previewFacts')} dir="ltr" value={facts} onChange={(e) => setFacts(e.target.value)} placeholder='{"mode":"cycle"}' />
        <div>
          <Button loading={preview.isPending} onClick={run}>
            {t('previewRun')}
          </Button>
        </div>
        {needGrantFor !== null ? <GrantPrompt userId={needGrantFor} /> : null}
        {result && needGrantFor === null ? (
          <div className="flex flex-col gap-2 rounded-lg border border-line p-3" aria-live="polite">
            <Badge tone={result.eligible ? 'green' : 'amber'}>{result.eligible ? t('eligible') : t('notEligible')}</Badge>
            {result.eligible ? (
              <>
                <strong>{result.title}</strong>
                <span>{result.body}</span>
                <span className="text-[13px] text-ink-3">{t('variantLabel', { v: result.variant.toUpperCase() })}</span>
              </>
            ) : (
              <ul className="m-0 list-disc ps-5 text-[13px] text-ink-3">
                {result.reasons.map((r) => (
                  <li key={r}>{ts(`reasons.${reasonKey(r)}` as 'reasons.unknown')}</li>
                ))}
              </ul>
            )}
          </div>
        ) : null}
      </div>
    </Panel>
  );
}

/** Conflict check against the other published messages of the same placement. */
export function ConflictPanel({ payload, ruleId, initial }: { payload: () => unknown; ruleId?: number; initial?: Conflict[] }) {
  const t = useTranslations('messageRules');
  const locale = useLocale();
  const notifyError = useNotifyError();
  const check = useConflictCheck();
  const list = check.data?.conflicts ?? initial ?? [];

  return (
    <Panel
      title={t('conflictsTitle')}
      actions={
        <Button size="sm" loading={check.isPending} onClick={() => check.mutate({ rule: payload(), rule_id: ruleId }, { onError: notifyError })}>
          {t('conflictsRun')}
        </Button>
      }
    >
      {list.length === 0 ? (
        <p className="m-0 text-[13px] text-ink-3">{t('noConflicts')}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-3 p-0">
          {list.map(toConflictView).map((c) => (
            <li key={c.ruleId} className="flex flex-col gap-1 text-[13px]" data-winner={c.winner}>
              <span className="flex flex-wrap items-center gap-2">
                <Link href={`/messages/rules/${c.ruleId}`} className="font-semibold">
                  {c.title}
                </Link>
                <span className="text-ink-3">
                  {t('priority')} {formatNumber(c.priority, locale)}
                </span>
                {c.safety ? <Badge tone="red">{t('kinds.safety')}</Badge> : null}
                {c.slot ? <Badge>{t(`placements.${c.slot}` as 'placements.smart_tip')}</Badge> : null}
                {c.coShown ? <Badge tone="green">{t('coShown')}</Badge> : null}
              </span>
              <span className={c.winner === 'this' ? 'text-ink' : 'text-ink-3'}>
                {t(`winner.${c.winner}`)}
                {c.tieBreak ? ` ${t('tieBreak')}` : ''}
              </span>
              {c.facts.length + (c.schedule ? 1 : 0) + (c.hours ? 1 : 0) > 0 || c.audience !== null ? (
                <ul className="m-0 list-disc ps-5 text-[12px] text-ink-3" aria-label={t('overlapTitle')}>
                  {c.facts.map((f) => (
                    <li key={f} dir="ltr">
                      {f}
                    </li>
                  ))}
                  {c.schedule ? <li dir="ltr">{t('overlapSchedule', { range: c.schedule })}</li> : null}
                  {c.hours ? <li dir="ltr">{t('overlapHours', { range: c.hours })}</li> : null}
                  {c.audience !== null ? <li>{t('overlapAudience', { n: formatNumber(Math.round(c.audience), locale) })}</li> : null}
                </ul>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

/** A/B numbers of the last 7 days. */
export function VariantStats({ a, b }: { a: Stat; b: Stat }) {
  const t = useTranslations('messageRules');
  const locale = useLocale();
  const n = (v: number) => formatNumber(v, locale);
  const row = (label: string, s: Stat) => (
    <tr>
      <th scope="row">{label}</th>
      <td className="num">{n(s.impressions)}</td>
      <td className="num">{n(s.clicks)}</td>
      <td className="num">{s.impressions > 0 ? `${n(Math.round(s.ctr * 100))}٪` : '—'}</td>
    </tr>
  );
  return (
    <Panel title={t('variantStats')} bodyClassName="">
      <table className="data-table">
        <thead>
          <tr>
            <th scope="col">{t('variant')}</th>
            <th scope="col">{t('impressions7d')}</th>
            <th scope="col">{t('clicks')}</th>
            <th scope="col">{t('ctr')}</th>
          </tr>
        </thead>
        <tbody>
          {row('A', a)}
          {row('B', b)}
        </tbody>
      </table>
    </Panel>
  );
}
