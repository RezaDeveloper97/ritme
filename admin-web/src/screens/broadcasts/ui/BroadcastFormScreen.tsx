'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useRouter } from 'next/navigation';
import { useState } from 'react';

import { useSegments } from '@/entities/segment';
import { fieldError, fieldErrorsOf } from '@/shared/api';
import { blankToNull, formatNumber } from '@/shared/lib';
import {
  confirm,
  FormPage,
  Select,
  TextArea,
  TextInput,
  toast,
  TranslatableField,
  useNotifyError,
  type Translations,
} from '@/shared/ui';

import {
  AUDIENCES,
  usePreviewBroadcast,
  useSendBroadcast,
  type Audience,
  type AudienceInput,
  type BroadcastPreview,
} from '../api/broadcasts';

const AUDIENCE_KEYS = { all: 'audienceAll', segment: 'audienceSegment', mobiles: 'audienceMobiles' } as const;

/** One number per line, comma or semicolon; the API normalises digits and the +98 spellings. */
function splitMobiles(text: string): string[] {
  return text
    .split(/[\n,;،]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/**
 * /broadcasts/new — write a notification, pick who gets it, then confirm against the live audience size.
 * Nothing is sent before the confirm step: submit first asks the API how many users the audience is today.
 */
export function BroadcastFormScreen() {
  const t = useTranslations('broadcasts');
  const locale = useLocale();
  const router = useRouter();
  const notifyError = useNotifyError();
  const segments = useSegments();
  const preview = usePreviewBroadcast();
  const send = useSendBroadcast();

  const [title, setTitle] = useState<Translations>({});
  const [body, setBody] = useState<Translations>({});
  const [actionUrl, setActionUrl] = useState('');
  const [audience, setAudience] = useState<Audience>('mobiles');
  const [segmentId, setSegmentId] = useState('');
  const [mobiles, setMobiles] = useState('');

  // A role without the «segments» capability cannot list them: the option is simply not offered.
  const segmentItems = segments.data?.items.filter((s) => s.valid !== false) ?? [];
  const audiences = AUDIENCES.filter((a) => a !== 'segment' || segmentItems.length > 0);
  const error = send.error ?? preview.error;

  const n = (value: number) => formatNumber(value, locale);
  const confirmMessage = (p: BroadcastPreview) => {
    const lines = [
      p.suppressed || p.recipients === null
        ? t('confirmSmallSegment')
        : t('confirmRecipients', { count: p.recipients, countText: n(p.recipients) }),
    ];
    if (p.push_reach !== null) lines.push(t('confirmPushReach', { countText: n(p.push_reach) }));
    if (p.unmatched) lines.push(t('confirmUnmatched', { countText: n(p.unmatched) }));
    if (p.unmatched_mobiles?.length) lines.push(p.unmatched_mobiles.join('، '));
    return lines.join('\n');
  };

  const submit = async () => {
    const target: AudienceInput = { audience };
    if (audience === 'segment') target.segment_id = Number(segmentId) || 0;
    if (audience === 'mobiles') target.mobiles = splitMobiles(mobiles);
    send.reset();
    let p: BroadcastPreview;
    try {
      p = await preview.mutateAsync(target);
    } catch (e) {
      notifyError(e);
      return;
    }
    if (p.recipients === 0) {
      toast.error(t('nobody'));
      return;
    }
    if (!(await confirm({ title: t('confirmTitle'), message: confirmMessage(p), confirmLabel: t('send') }))) return;
    send.mutate(
      { ...target, title, body, action_url: blankToNull(actionUrl) },
      {
        onSuccess: () => {
          toast.success(t('queued'));
          router.push('/broadcasts');
        },
        onError: notifyError,
      },
    );
  };

  return (
    <FormPage
      title={t('new')}
      backHref="/broadcasts"
      backLabel={t('backToList')}
      onSubmit={() => void submit()}
      submitLabel={t('review')}
      saving={preview.isPending || send.isPending}
    >
      <TranslatableField
        name="title"
        label={t('titleField')}
        value={title}
        onChange={setTitle}
        required
        errors={fieldErrorsOf(send.error)}
      />
      <TranslatableField
        name="body"
        label={t('bodyField')}
        value={body}
        onChange={setBody}
        kind="textarea"
        errors={fieldErrorsOf(send.error)}
      />
      <div className="form-grid">
        <TextInput
          label={t('actionUrl')}
          hint={t('actionUrlHint')}
          dir="ltr"
          placeholder="/home"
          value={actionUrl}
          onChange={(e) => setActionUrl(e.target.value)}
          error={fieldError(send.error, 'action_url')}
        />
        <Select
          label={t('audience')}
          value={audience}
          onChange={(e) => setAudience(e.target.value as Audience)}
          options={audiences.map((a) => ({ value: a, label: t(AUDIENCE_KEYS[a]) }))}
          error={fieldError(error, 'audience')}
        />
        {audience === 'segment' ? (
          <Select
            label={t('segment')}
            hint={t('segmentHint')}
            value={segmentId}
            onChange={(e) => setSegmentId(e.target.value)}
            options={[
              { value: '', label: t('segmentPick') },
              ...segmentItems.map((s) => ({ value: String(s.id), label: s.name })),
            ]}
            error={fieldError(error, 'segment_id')}
          />
        ) : null}
      </div>
      {audience === 'mobiles' ? (
        <TextArea
          label={t('mobiles')}
          hint={t('mobilesHint')}
          dir="ltr"
          rows={5}
          placeholder={'09121234567\n09351234567'}
          value={mobiles}
          onChange={(e) => setMobiles(e.target.value)}
          error={fieldError(error, 'mobiles')}
        />
      ) : null}
      {audience === 'all' ? <p className="field-hint">{t('allHint')}</p> : null}
      <p className="field-hint">{t('deliveryNote')}</p>
    </FormPage>
  );
}
