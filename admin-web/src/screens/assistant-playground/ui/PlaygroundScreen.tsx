'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { useCurrentAdmin } from '@/features/auth';
import { useContentLanguages, useLocalized } from '@/shared/i18n';
import { formatNumber, toNumberText } from '@/shared/lib';
import { Badge, Button, ErrorState, PageHeader, Panel, Select, Skeleton, Switch, TextArea, TextInput } from '@/shared/ui';

import { usePlayground, type PlaygroundSetup } from '../api/playground';
import type { PlaygroundSettings } from '../lib/settings';
import { ChatPanel } from './ChatPanel';
import { ScopeCheckPanel } from './ScopeCheckPanel';

/** /assistant/playground — chat with any assistant department, see each answer's cost and check it stays in scope. */
export function PlaygroundScreen() {
  const t = useTranslations('assistantPlayground');
  const isSuper = useCurrentAdmin()?.role === 'super';
  const query = usePlayground();

  if (!isSuper) {
    return (
      <div className="flex flex-col gap-4">
        <PageHeader title={t('title')} />
        <Panel>
          <p className="m-0 text-ink-3">{t('superOnly')}</p>
        </Panel>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={t('title')} />
      <p className="panel-note m-0">{t('intro')}</p>
      {query.error && !query.data ? (
        <Panel>
          <ErrorState error={query.error} onRetry={() => query.refetch()} />
        </Panel>
      ) : query.isPending ? (
        <Panel>
          <Skeleton className="h-40 w-full" />
        </Panel>
      ) : query.data.departments.length === 0 ? (
        <Panel>
          <p className="m-0 text-muted">{t('noDepartments')}</p>
        </Panel>
      ) : (
        <Workbench setup={query.data} />
      )}
    </div>
  );
}

function Workbench({ setup }: { setup: PlaygroundSetup }) {
  const t = useTranslations('assistantPlayground');
  const uiLocale = useLocale();
  const localize = useLocalized();
  const languages = useContentLanguages();
  const first = setup.departments[0]!;
  const [departmentId, setDepartmentId] = useState(first.id);
  const dept = setup.departments.find((d) => d.id === departmentId) ?? first;
  const [modelId, setModelId] = useState<number | null>(null);
  const [locale, setLocale] = useState<string>(uiLocale);
  const [draft, setDraft] = useState(false);
  const [prompt, setPrompt] = useState(dept.system_prompt);
  const [guardrails, setGuardrails] = useState(dept.guardrails ?? '');
  const [fxToman, setFxToman] = useState(setup.fx_rate ? String(Math.round(setup.fx_rate / 10)) : '');
  const [tab, setTab] = useState<'chat' | 'scope'>('chat');

  const pickDepartment = (id: number) => {
    const d = setup.departments.find((x) => x.id === id);
    if (!d) return;
    setDepartmentId(id);
    setPrompt(d.system_prompt);
    setGuardrails(d.guardrails ?? '');
  };

  const defaultNames = setup.default.model_ids
    .map((id) => setup.models.find((m) => m.id === id)?.title)
    .filter(Boolean)
    .join(' → ');
  const modelOptions = [
    { value: '', label: setup.default.usable ? t('modelDefault', { names: defaultNames || '—' }) : t('modelDefaultNone') },
    ...setup.models.map((m) => ({
      value: String(m.id),
      label: [
        `${m.title} · ${m.provider}`,
        !m.is_active ? t('modelInactive') : '',
        !m.configured && !setup.fake ? t('modelNoKey') : '',
      ]
        .filter(Boolean)
        .join(' '),
    })),
  ];
  const languageOptions = (languages.data?.languages ?? [{ code: uiLocale, name: uiLocale }]).map((l) => ({ value: l.code, label: l.name }));
  const fxNumber = Number(fxToman);
  const settings: PlaygroundSettings = {
    departmentId: dept.id,
    modelId,
    locale,
    draft,
    prompt,
    guardrails,
    fx: fxNumber > 0 ? fxNumber * 10 : null,
  };
  // A new department, model or language starts a new conversation; a draft edit applies from the next message.
  const sessionKey = `${dept.id}:${modelId ?? 'default'}:${locale}`;

  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,340px)_1fr]">
      <Panel title={t('settings')}>
        <div className="flex flex-col gap-4">
          <Select
            label={t('department')}
            value={String(dept.id)}
            options={setup.departments.map((d) => ({
              value: String(d.id),
              label: `${localize(d.name) || d.code}${!d.is_active ? ` ${t('inactive')}` : ''}${d.needs_review ? ` ${t('needsReview')}` : ''}`,
            }))}
            onChange={(e) => pickDepartment(Number(e.target.value))}
          />
          <span className="flex flex-wrap gap-1">
            <Badge tone={dept.is_active ? 'green' : 'neutral'}>{dept.is_active ? t('activeBadge') : t('inactiveBadge')}</Badge>
            {dept.needs_review ? <Badge tone="amber">{t('needsReviewBadge')}</Badge> : null}
          </span>
          <Select
            label={t('model')}
            hint={setup.fake ? t('fakeHint') : t('modelHint')}
            value={modelId === null ? '' : String(modelId)}
            options={modelOptions}
            onChange={(e) => setModelId(e.target.value ? Number(e.target.value) : null)}
          />
          <Select label={t('language')} value={locale} options={languageOptions} onChange={(e) => setLocale(e.target.value)} />
          <TextInput
            label={t('fx')}
            hint={setup.fx_rate ? t('fxHint') : t('fxMissing')}
            inputMode="numeric"
            dir="ltr"
            value={fxToman}
            onChange={(e) => setFxToman(toNumberText(e.target.value).replace(/[.-]/g, ''))}
          />
          {fxNumber > 0 ? <p className="m-0 -mt-3 text-xs text-muted">{t('fxNow', { rate: formatNumber(fxNumber, uiLocale) })}</p> : null}
          <Switch label={t('draft')} hint={t('draftHint')} checked={draft} onChange={setDraft} />
          {draft ? (
            <>
              <TextArea
                label={t('systemPrompt')}
                value={prompt}
                rows={8}
                dir="ltr"
                maxLength={setup.limits.system_prompt ?? 4000}
                onChange={(e) => setPrompt(e.target.value)}
              />
              <TextArea
                label={t('guardrails')}
                value={guardrails}
                rows={4}
                dir="ltr"
                maxLength={setup.limits.guardrails ?? 2000}
                onChange={(e) => setGuardrails(e.target.value)}
              />
              <Button
                size="sm"
                onClick={() => {
                  setPrompt(dept.system_prompt);
                  setGuardrails(dept.guardrails ?? '');
                }}
              >
                {t('draftReset')}
              </Button>
            </>
          ) : null}
        </div>
      </Panel>
      <div className="flex min-w-0 flex-col gap-3">
        <div className="flex gap-2" role="tablist">
          <Button variant={tab === 'chat' ? 'primary' : 'default'} role="tab" aria-selected={tab === 'chat'} onClick={() => setTab('chat')}>
            {t('tabChat')}
          </Button>
          <Button variant={tab === 'scope' ? 'primary' : 'default'} role="tab" aria-selected={tab === 'scope'} onClick={() => setTab('scope')}>
            {t('tabScope')}
          </Button>
        </div>
        {tab === 'chat' ? (
          <ChatPanel key={sessionKey} settings={settings} quickReplies={dept.quick_replies[locale] ?? []} limits={setup.limits} />
        ) : (
          <ScopeCheckPanel key={sessionKey} settings={settings} department={dept} departments={setup.departments} />
        )}
      </div>
    </div>
  );
}
