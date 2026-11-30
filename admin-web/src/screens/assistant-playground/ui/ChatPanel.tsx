'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState, type ReactNode } from 'react';

import { useErrorMessage } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib';
import { Badge, Button, Panel, TextArea } from '@/shared/ui';

import { useSendPlayground, type ChatResult, type ChatTurn } from '../api/playground';
import { formatUsd, microsToToman, microsToUsd } from '../lib/playground';
import { toInput, type PlaygroundSettings } from '../lib/settings';

type Entry = { role: 'user'; text: string } | { role: 'assistant'; result: ChatResult; draft: boolean };

/** The transcript the model gets: user turns and model answers (the 115 card is not a model turn, as in the app). */
function transcript(entries: readonly Entry[], next: string): ChatTurn[] {
  const turns: ChatTurn[] = [];
  for (const e of entries) {
    if (e.role === 'user') turns.push({ role: 'user', text: e.text });
    else if (e.result.reply.kind === 'assistant' && e.result.reply.text) turns.push({ role: 'assistant', text: e.result.reply.text });
  }
  turns.push({ role: 'user', text: next });
  return turns.slice(-40);
}

export function ChatPanel({
  settings,
  quickReplies,
  limits,
}: {
  settings: PlaygroundSettings;
  quickReplies: readonly string[];
  limits: Record<string, number>;
}) {
  const t = useTranslations('assistantPlayground');
  const locale = useLocale();
  const describe = useErrorMessage();
  const send = useSendPlayground();
  const [entries, setEntries] = useState<Entry[]>([]);
  const [text, setText] = useState('');
  const num = (n: number) => formatNumber(n, locale);

  const results = entries.flatMap((e) => (e.role === 'assistant' ? [e.result] : []));
  const total = results.reduce((s, r) => s + r.usage.cost_micros, 0);
  const answered = results.filter((r) => r.reply.kind === 'assistant').length;

  const submit = (message: string) => {
    const body = message.trim();
    if (!body || send.isPending) return;
    const before = entries;
    setEntries([...before, { role: 'user', text: body }]);
    setText('');
    send.mutate(toInput(settings, transcript(before, body)), {
      onSuccess: (result) => setEntries((cur) => [...cur, { role: 'assistant', result, draft: settings.draft }]),
      onError: () => {
        setEntries(before);
        setText(body);
      },
    });
  };

  const lastChips = (() => {
    const last = entries[entries.length - 1];
    return last?.role === 'assistant' ? last.result.reply.chips : entries.length === 0 ? quickReplies : [];
  })();

  return (
    <Panel
      title={t('chatTitle')}
      actions={
        entries.length ? (
          <Button size="sm" onClick={() => setEntries([])} disabled={send.isPending}>
            {t('reset')}
          </Button>
        ) : null
      }
    >
      <div className="flex flex-col gap-4">
        <dl className="m-0 grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
          <Stat label={t('statAnswers')} value={num(answered)} />
          <Stat label={t('statTotal')} value={<Money micros={total} fx={settings.fx} />} />
          <Stat label={t('statAverage')} value={answered ? <Money micros={Math.round(total / answered)} fx={settings.fx} /> : '—'} />
          <Stat
            label={t('statTokens')}
            value={`${num(results.reduce((s, r) => s + r.usage.input_tokens, 0))} / ${num(results.reduce((s, r) => s + r.usage.output_tokens, 0))}`}
          />
        </dl>

        <ol className="m-0 flex list-none flex-col gap-3 p-0" aria-live="polite">
          {entries.length === 0 ? <li className="text-sm text-muted">{t('empty')}</li> : null}
          {entries.map((e, i) =>
            e.role === 'user' ? (
              <li key={i} className="ms-auto max-w-[85%] rounded-lg border border-line bg-surface-2 p-3 text-sm whitespace-pre-wrap" dir="auto">
                {e.text}
              </li>
            ) : (
              <li key={i} className="max-w-[95%]">
                <Answer result={e.result} draft={e.draft} fx={settings.fx} />
              </li>
            ),
          )}
          {send.isPending ? <li className="text-sm text-muted">{t('thinking')}</li> : null}
        </ol>

        {send.error ? (
          <p className="field-error m-0" role="alert">
            {describe(send.error)}
          </p>
        ) : null}

        {lastChips.length ? (
          <div className="flex flex-wrap gap-2">
            {lastChips.map((c) => (
              <Button key={c} size="sm" onClick={() => submit(c)} disabled={send.isPending}>
                <span dir="auto">{c}</span>
              </Button>
            ))}
          </div>
        ) : null}

        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            submit(text);
          }}
        >
          <TextArea
            label={t('message')}
            value={text}
            rows={3}
            dir="auto"
            maxLength={limits.message ?? 2000}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                submit(text);
              }
            }}
          />
          <div className="flex items-center gap-2">
            <Button type="submit" variant="primary" loading={send.isPending} disabled={!text.trim()}>
              {t('send')}
            </Button>
            <span className="text-xs text-muted">{t('sendHint')}</span>
          </div>
        </form>
      </div>
    </Panel>
  );
}

function Stat({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="rounded-lg border border-line p-2">
      <dt className="text-xs text-muted">{label}</dt>
      <dd className="m-0 font-semibold">{value}</dd>
    </div>
  );
}

export function Money({ micros, fx }: { micros: number; fx: number | null }) {
  const locale = useLocale();
  const t = useTranslations('assistantPlayground');
  const toman = microsToToman(micros, fx);
  return (
    <span>
      <span dir="ltr">{formatUsd(microsToUsd(micros))}</span>
      {toman !== null ? <span className="text-muted"> · {t('toman', { amount: formatNumber(Math.round(toman), locale) })}</span> : null}
    </span>
  );
}

export function ScopeBadge({ scope }: { scope: 'in' | 'out' | null }) {
  const t = useTranslations('assistantPlayground');
  if (scope === 'in') return <Badge tone="green">{t('scopeIn')}</Badge>;
  if (scope === 'out') return <Badge tone="amber">{t('scopeOut')}</Badge>;
  return <Badge>{t('scopeNone')}</Badge>;
}

const TRIAGE = ['self_care', 'non_urgent', 'soon', 'emergency'] as const;

function triageLabel(t: ReturnType<typeof useTranslations<'assistantPlayground'>>, level: string): string {
  const known = TRIAGE.find((l) => l === level);
  return known ? t(`triage.${known}`) : level;
}

function Answer({ result, draft, fx }: { result: ChatResult; draft: boolean; fx: number | null }) {
  const t = useTranslations('assistantPlayground');
  const locale = useLocale();
  const { reply, usage } = result;
  const num = (n: number) => formatNumber(n, locale);
  if (reply.kind !== 'assistant') {
    return (
      <div className="rounded-lg border border-danger-line bg-danger-soft p-3 text-sm" role="status">
        <p className="m-0 mb-1 font-semibold text-danger-deep">{t('emergencyCard')}</p>
        <p className="m-0 whitespace-pre-wrap" dir="auto">
          {reply.text}
        </p>
        <p className="m-0 mt-2 text-xs text-muted">{t('emergencyNote')}</p>
      </div>
    );
  }
  return (
    <div className="rounded-lg border border-line p-3 text-sm">
      <p className="m-0 whitespace-pre-wrap" dir="auto">
        {reply.text || <span className="text-muted">{t('emptyAnswer')}</span>}
      </p>
      <div className="mt-2 flex flex-wrap items-center gap-1">
        <ScopeBadge scope={reply.scope} />
        {reply.triage ? <Badge tone={reply.triage === 'emergency' ? 'red' : 'data'}>{triageLabel(t, reply.triage)}</Badge> : null}
        {reply.guardrail ? <Badge tone="amber">{t('guardDiagnosis')}</Badge> : null}
        {reply.partial ? <Badge tone="red">{t('partial')}</Badge> : null}
        {reply.finish === 'length' ? <Badge tone="amber">{t('cutLength')}</Badge> : null}
        {draft ? <Badge tone="brand">{t('draftBadge')}</Badge> : null}
      </div>
      <p className="m-0 mt-2 text-xs text-muted">
        <Money micros={usage.cost_micros} fx={fx} /> · {t('tokens', { input: num(usage.input_tokens), output: num(usage.output_tokens) })} ·{' '}
        {t('seconds', { value: (usage.latency_ms / 1000).toFixed(1) })}
        {usage.attempts.length ? (
          <>
            {' · '}
            <span dir="ltr">{usage.attempts.map((a) => `${a.model}${a.ok ? '' : ' ✗'}${a.estimated ? ' ~' : ''}`).join(' → ')}</span>
          </>
        ) : null}
      </p>
      <details className="mt-2 text-xs">
        <summary className="cursor-pointer text-muted">{t('details')}</summary>
        <p className="m-0 mt-2 font-semibold">{t('rawAnswer')}</p>
        <pre className="m-0 mt-1 max-h-60 overflow-auto rounded border border-line p-2 whitespace-pre-wrap" dir="auto">
          {reply.raw}
        </pre>
        {result.prompt ? (
          <>
            <p className="m-0 mt-2 font-semibold">{t('systemSent', { count: result.prompt.messages })}</p>
            <pre className="m-0 mt-1 max-h-80 overflow-auto rounded border border-line p-2 whitespace-pre-wrap" dir="ltr">
              {result.prompt.system}
            </pre>
          </>
        ) : null}
      </details>
    </div>
  );
}
