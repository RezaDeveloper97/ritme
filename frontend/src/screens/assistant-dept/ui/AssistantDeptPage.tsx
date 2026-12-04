'use client';

import { useTranslations } from 'next-intl';
import { useState } from 'react';

import {
  BodySkeleton,
  Disclaimer,
  LoadError,
  PersonaHeader,
  stashDraft,
  useAssistantError,
  useDepartment,
  useStartConversation,
} from '@/entities/assistant';
import { ChatThread, Composer, type ChatItem } from '@/features/assistant-chat';
import { useAiGate } from '@/features/ai-gate';
import { pilot } from '@/shared/pilot';
import { getApiErrorStatus } from '@/shared/api';
import { useRouter } from '@/shared/i18n';
import { Card, EmptyState, Icon, PrimaryButton, ScreenHeader, SkyLayer } from '@/shared/ui';
import '@/shared/ui/styles/as.css';

/**
 * `/assistant/[dept]` — a new chat with one character: her portrait, her greeting and starter chips, and the composer.
 * No intro screen and no «start» button: the conversation is created with the first message (chip, text or photo),
 * which the chat screen then sends. `ask=lab` (the lab result «ask the assistant» link) pre-fills a data-free question.
 */
export function AssistantDeptPage({ code, ask }: { code: string; ask?: string }) {
  const t = useTranslations('assistant');
  const router = useRouter();
  const errText = useAssistantError();
  const gate = useAiGate('assistant');
  const q = useDepartment(code);
  const start = useStartConversation();
  // The text of a send that failed before the conversation existed, put back in the composer.
  const [failed, setFailed] = useState<string | null>(null);

  const send = (text: string, photoId: number | null = null) => {
    if (start.isPending || !gate.guard()) return;
    setFailed(null);
    start.mutate(code, {
      onSuccess: (id) => {
        stashDraft(id, { text, photoId });
        router.replace(`/assistant/chat/${id}`);
      },
      onError: (e) => {
        setFailed(text);
        gate.handleError(e);
      },
    });
  };

  if (q.isPending)
    return (
      <div className="view as-view"><SkyLayer /><div className="scroll"><BodySkeleton rows={3} /></div></div>
    );

  if (q.isError || !q.data)
    return (
      <div className="view as-view">
        <SkyLayer />
        <div className="scroll">
          <ScreenHeader title={t('hub.title')} onBack={() => router.back('/assistant')} backLabel={t('common.back')} />
          <div className="as-body">
            {getApiErrorStatus(q.error) === 404 ? (
              <Card><EmptyState icon="chat" title={t('dept.notFound')} action={<PrimaryButton onClick={() => router.push('/assistant')} {...pilot('assistant.open:assistant')}>{t('hub.title')}</PrimaryButton>} /></Card>
            ) : (
              <LoadError onRetry={() => void q.refetch()} busy={q.isFetching} />
            )}
          </div>
        </div>
      </div>
    );

  const d = q.data.department;
  const intro: ChatItem[] = [
    { key: 'intro', role: 'assistant', text: d.intro ?? d.tagline ?? '', card: null, chips: d.quick_replies, triage: null, hasPhoto: false, state: 'complete' },
  ];

  return (
    <div className="view as-view as-chat">
      <ScreenHeader title={d.name} subtitle={t('chat.subtitle')} onBack={() => router.back('/assistant')} backLabel={t('common.back')} />
      <div className="scroll as-chat-scroll">
        <PersonaHeader dept={d} />
        <ChatThread items={intro} busy={start.isPending} onChip={(x) => send(x)} dept={d} />
        {start.isError ? (
          <div className="as-fail" role="alert">
            <Icon name="warning" size={16} />
            <span>{errText(start.error)}</span>
          </div>
        ) : null}
        <Disclaimer />
      </div>
      <div className="as-dock">
        <Composer busy={false} disabled={start.isPending} restore={failed} initial={ask === 'lab' ? t('dept.askLab') : ''} onSend={send} onStop={() => undefined} />
      </div>
    </div>
  );
}
