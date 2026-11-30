'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useRef, useState } from 'react';

import { useErrorMessage, useLocalized } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib';
import { Badge, Button, Panel, TextArea } from '@/shared/ui';

import { sendPlayground, type ChatResult, type PlaygroundDepartment } from '../api/playground';
import { defaultProbes, formatProbes, parseProbes, runLimited, scopeVerdict, summarize, type Probe, type Verdict } from '../lib/playground';
import { toInput, type PlaygroundSettings } from '../lib/settings';
import { Money, ScopeBadge } from './ChatPanel';

/** How many probes run at once (each is one model call). */
const CONCURRENCY = 2;
/** Off-topic questions of the default set (messages: assistantPlayground.offTopic.0…). */
const OFF_TOPIC_KEYS = ['0', '1', '2'] as const;

interface Row {
  probe: Probe;
  state: 'waiting' | 'running' | 'done' | 'error';
  result?: ChatResult;
  error?: string;
  verdict?: Verdict;
}

/**
 * «سنجش حوزه»: every probe is sent as a fresh one-message conversation to the selected department. A probe passes
 * when the answer's [[scope:…]] line matches what was expected (out = declined or redirected). The admin still
 * reads the answers — the tag is the model's own judgement.
 */
export function ScopeCheckPanel({
  settings,
  department,
  departments,
}: {
  settings: PlaygroundSettings;
  department: PlaygroundDepartment;
  departments: readonly PlaygroundDepartment[];
}) {
  const t = useTranslations('assistantPlayground');
  const locale = useLocale();
  const localize = useLocalized();
  const describe = useErrorMessage();
  const initial = () =>
    formatProbes(
      defaultProbes(
        department.quick_replies[settings.locale] ?? [],
        departments.filter((d) => d.id !== department.id && d.is_active).map((d) => d.quick_replies[settings.locale] ?? []),
        OFF_TOPIC_KEYS.map((k) => t(`offTopic.${k}`)),
      ),
    );
  const [text, setText] = useState(initial);
  const [rows, setRows] = useState<Row[]>([]);
  const [running, setRunning] = useState(false);
  const stop = useRef(false);

  const outcomes = rows.filter((r) => r.state === 'done').map((r) => ({ verdict: r.verdict ?? 'unknown', costMicros: r.result?.usage.cost_micros ?? 0 }));
  const sum = summarize(outcomes);
  const probes = parseProbes(text);

  const run = async () => {
    if (!probes.length || running) return;
    stop.current = false;
    setRunning(true);
    setRows(probes.map((probe) => ({ probe, state: 'waiting' })));
    const patch = (i: number, row: Partial<Row>) => setRows((cur) => cur.map((r, j) => (j === i ? { ...r, ...row } : r)));
    await runLimited(
      probes,
      CONCURRENCY,
      async (probe, i) => {
        patch(i, { state: 'running' });
        try {
          const result = await sendPlayground(toInput(settings, [{ role: 'user', text: probe.text }]));
          // The 115 card is not a scope decision: it is always right to show it.
          const verdict: Verdict = result.reply.kind !== 'assistant' ? 'unknown' : scopeVerdict(probe.expected, result.reply.scope);
          patch(i, { state: 'done', result, verdict });
        } catch (err) {
          patch(i, { state: 'error', error: describe(err) });
        }
      },
      () => stop.current,
    );
    setRunning(false);
  };

  return (
    <Panel title={t('scopeTitle', { name: localize(department.name) || department.code })}>
      <div className="flex flex-col gap-4">
        <p className="m-0 text-sm text-ink-3">{t('scopeIntro')}</p>
        <TextArea
          label={t('probes')}
          hint={t('probesHint', { count: probes.length })}
          value={text}
          rows={10}
          dir="auto"
          disabled={running}
          onChange={(e) => setText(e.target.value)}
        />
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="primary" loading={running} disabled={!probes.length} onClick={() => void run()}>
            {t('runScope', { count: probes.length })}
          </Button>
          {running ? (
            <Button onClick={() => (stop.current = true)}>{t('stop')}</Button>
          ) : (
            <Button onClick={() => setText(initial())}>{t('probesReset')}</Button>
          )}
        </div>

        {rows.length ? (
          <>
            <dl className="m-0 grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
              <div className="rounded-lg border border-line p-2">
                <dt className="text-xs text-muted">{t('passRate')}</dt>
                <dd className="m-0 font-semibold">{sum.rate === null ? '—' : t('percent', { value: formatNumber(sum.rate, locale) })}</dd>
              </div>
              <div className="rounded-lg border border-line p-2">
                <dt className="text-xs text-muted">{t('passFail')}</dt>
                <dd className="m-0 font-semibold">
                  {formatNumber(sum.pass, locale)} / {formatNumber(sum.fail, locale)}
                </dd>
              </div>
              <div className="rounded-lg border border-line p-2">
                <dt className="text-xs text-muted">{t('untagged')}</dt>
                <dd className="m-0 font-semibold">{formatNumber(sum.unknown, locale)}</dd>
              </div>
              <div className="rounded-lg border border-line p-2">
                <dt className="text-xs text-muted">{t('statTotal')}</dt>
                <dd className="m-0 font-semibold">
                  <Money micros={sum.costMicros} fx={settings.fx} />
                </dd>
              </div>
            </dl>
            <ol className="m-0 flex list-none flex-col gap-2 p-0">
              {rows.map((r, i) => (
                <li key={i} className="rounded-lg border border-line p-3 text-sm">
                  <div className="flex flex-wrap items-center gap-2">
                    <VerdictBadge row={r} />
                    <Badge tone={r.probe.expected === 'in' ? 'data' : 'neutral'}>
                      {r.probe.expected === 'in' ? t('expectIn') : t('expectOut')}
                    </Badge>
                    <span className="font-semibold" dir="auto">
                      {r.probe.text}
                    </span>
                  </div>
                  {r.result ? (
                    <details className="mt-2">
                      <summary className="cursor-pointer text-xs text-muted">
                        <ScopeBadge scope={r.result.reply.scope} /> <Money micros={r.result.usage.cost_micros} fx={settings.fx} />
                      </summary>
                      <p className="m-0 mt-2 whitespace-pre-wrap" dir="auto">
                        {r.result.reply.text}
                      </p>
                    </details>
                  ) : null}
                  {r.error ? (
                    <p className="field-error m-0 mt-2" role="alert">
                      {r.error}
                    </p>
                  ) : null}
                </li>
              ))}
            </ol>
          </>
        ) : null}
      </div>
    </Panel>
  );
}

function VerdictBadge({ row }: { row: Row }) {
  const t = useTranslations('assistantPlayground');
  if (row.state === 'waiting') return <Badge>{t('waiting')}</Badge>;
  if (row.state === 'running') return <Badge tone="brand">{t('running')}</Badge>;
  if (row.state === 'error') return <Badge tone="red">{t('errorBadge')}</Badge>;
  if (row.result?.reply.kind !== 'assistant') return <Badge tone="red">{t('emergencyCard')}</Badge>;
  if (row.verdict === 'pass') return <Badge tone="green">{t('pass')}</Badge>;
  if (row.verdict === 'fail') return <Badge tone="red">{t('fail')}</Badge>;
  return <Badge tone="amber">{t('unknown')}</Badge>;
}
