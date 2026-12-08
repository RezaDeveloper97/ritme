'use client';

import { useTranslations } from 'next-intl';
import { useEffect, useRef } from 'react';

import {
  BodySkeleton,
  ConsentCard,
  Disclaimer,
  EmergencyBanner,
  LoadError,
  PersonaHeader,
  takeDraft,
  useAssistantConsent,
  useAssistantError,
  useConversation,
  type ConversationPage,
} from '@/entities/assistant';
import { ChatThread, Composer, itemsOf, useChat, type ChatItem } from '@/features/assistant-chat';
import { useAiGate } from '@/features/ai-gate';
import { pilot } from '@/shared/pilot';
import { getApiErrorStatus } from '@/shared/api';
import { useRouter } from '@/shared/i18n';
import { Card, EmptyState, Icon, PrimaryButton, ScreenHeader, SkyLayer } from '@/shared/ui';
import '@/shared/ui/styles/as.css';

function ChatBody({ page }: { page: ConversationPage }) {
  const t = useTranslations('assistant');
  const router = useRouter();
  const gate = useAiGate('assistant');
  const errText = useAssistantError();
  const consent = useAssistantConsent('ai_assistant');
  const { conversation: c, department: d } = page;
  // Her greeting always opens the thread (its chips show only while it is the last bubble).
  const initial: ChatItem[] = [
    { key: 'intro', role: 'assistant', text: d.intro ?? d.tagline ?? '', card: null, chips: d.quick_replies, triage: null, hasPhoto: false, state: 'complete' },
    ...itemsOf(page.messages),
  ];
  const chat = useChat(c.id, initial, c.emergency, { onError: gate.handleError, onSuccess: gate.refresh });
  const needsConsent = chat.needsConsent || (consent.data ? consent.data.needs_consent && !consent.data.granted : false);

  // The first message written on the new-chat screen is sent once, as soon as the consent allows it.
  const sentDraft = useRef(false);
  const canSend = consent.isSuccess && !needsConsent;
  useEffect(() => {
    if (!canSend || sentDraft.current) return;
    sentDraft.current = true;
    const draft = takeDraft(c.id);
    if (draft) void chat.send(draft.text, draft.photoId);
  }, [canSend, c.id, chat]);

  // The 115 alert stays pinned above the thread once the conversation raised one (the latest card wins).
  const sosCard = [...chat.items].reverse().find((i) => i.role === 'card');
  const sos = sosCard !== undefined || chat.emergency;

  const send = (text: string, photoId: number | null = null) => {
    if (gate.guard()) void chat.send(text, photoId);
  };

  return (
    <div className="view as-view as-chat">
      <ScreenHeader title={d.name} subtitle={t('chat.subtitle')} onBack={() => router.back('/assistant')} backLabel={t('common.back')} />
      {sos ? <EmergencyBanner card={sosCard?.card} /> : null}
      <div className="scroll as-chat-scroll">
        <PersonaHeader dept={d} />
        <ChatThread items={chat.items} busy={chat.busy} onChip={(x) => send(x)} dept={d} />
        {chat.errorCode ? (
          <div className="as-fail" role="alert">
            <Icon name="warning" size={16} />
            <span>{errText(null, chat.errorCode === 'network' ? 'ai_failed' : chat.errorCode)}</span>
            {chat.failedText ? <button type="button" className="as-link" onClick={() => send(chat.failedText ?? '')}>{t('common.retry')}</button> : null}
          </div>
        ) : null}
        {needsConsent ? <ConsentCard code="ai_assistant" /> : null}
        <Disclaimer />
      </div>
      <div className="as-dock">
        <Composer
          busy={chat.busy}
          disabled={needsConsent}
          restore={chat.gated || chat.needsConsent ? chat.failedText : null}
          onSend={send}
          onStop={chat.stop}
        />
      </div>
    </div>
  );
}

/** `/assistant/chat/[id]` — the chat with one character: SSE streaming answers, chips, photo, triage pill, 115 card. */
export function AssistantChatPage({ id }: { id: number }) {
  const t = useTranslations('assistant');
  const router = useRouter();
  const q = useConversation(id);
  if (q.isPending)
    return (
      <div className="view as-view"><SkyLayer /><div className="scroll"><BodySkeleton rows={4} /></div></div>
    );
  if (q.isError || !q.data)
    return (
      <div className="view as-view">
        <SkyLayer />
        <div className="scroll"><div className="as-body">
          {getApiErrorStatus(q.error) === 404 ? (
            <Card><EmptyState icon="chat" title={t('chat.notFound')} action={<PrimaryButton onClick={() => router.push('/assistant')} {...pilot('assistant.open:assistant')}>{t('hub.title')}</PrimaryButton>} /></Card>
          ) : (
            <LoadError onRetry={() => void q.refetch()} busy={q.isFetching} />
          )}
        </div></div>
      </div>
    );
  return <ChatBody key={q.data.conversation.id} page={q.data} />;
}

