'use client';

import { useTranslations } from 'next-intl';
import { useId, useRef, useState } from 'react';

import { pilot } from '@/shared/pilot';
import { Icon, PrimaryButton, SecondaryButton } from '@/shared/ui';

import { useSendReport } from '../api/support';
import { IMAGE_ACCEPT, isReportValid, REPORT_MAX, SCREENSHOT_MAX_BYTES, sniffImage } from '../model/support';
import './contact.css';

type ImageError = 'tooLarge' | 'notImage' | null;

/**
 * Reads a picked file as a `data:image/<kind>;base64,…` URL — only when its
 * bytes are a JPEG / PNG / WebP (the extension and the browser's MIME guess are
 * not trusted). Anything else, e.g. a renamed SVG or HTML file, is refused here,
 * and the server checks the bytes again and re-encodes the image to WebP.
 */
async function readImage(file: File): Promise<{ url: string } | { error: Exclude<ImageError, null> }> {
  if (file.size > SCREENSHOT_MAX_BYTES) return { error: 'tooLarge' };
  const kind = sniffImage(new Uint8Array(await file.slice(0, 16).arrayBuffer()));
  if (!kind) return { error: 'notImage' };
  const url = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
  return { url: url.replace(/^data:[^;,]*/, `data:image/${kind}`) };
}

/**
 * The support contact form (B-N1-12) at `/profile/support`: a message and an
 * optional image, sent to POST /support/reports. The report is stored for the
 * support team (admin → پشتیبانی); nothing goes to a third party.
 */
export function ContactForm() {
  const t = useTranslations('me.support.form');
  const send = useSendReport();
  const [message, setMessage] = useState('');
  const [image, setImage] = useState<{ name: string; url: string } | null>(null);
  const [imageError, setImageError] = useState<ImageError>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const ids = useId();

  const reset = () => {
    setMessage('');
    setImage(null);
    setImageError(null);
    send.reset();
  };

  const pick = async (file: File | undefined) => {
    setImageError(null);
    if (!file) return;
    try {
      const read = await readImage(file);
      if ('error' in read) setImageError(read.error);
      else setImage({ name: file.name, url: read.url });
    } catch {
      setImageError('notImage');
    }
  };

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!isReportValid(message) || send.isPending) return;
    send.mutate({ message, screenshot: image?.url });
  };

  if (send.isSuccess) {
    return (
      <div className="ctc-card ctc-done" role="status">
        <Icon name="checkCircle" size={40} className="ctc-done-icon" />
        <p className="ctc-done-title">{t('sent')}</p>
        <p className="ctc-done-body">{t('sentBody')}</p>
        <SecondaryButton onClick={reset} {...pilot('support.new-message')}>
          {t('again')}
        </SecondaryButton>
      </div>
    );
  }

  return (
    <form className="ctc-card" onSubmit={submit} noValidate aria-labelledby={`${ids}-h`}>
      <h2 id={`${ids}-h`} className="ctc-title">
        {t('title')}
      </h2>
      <p className="ctc-lead">{t('lead')}</p>

      <label htmlFor={`${ids}-msg`} className="ctc-label">
        {t('label')}
      </label>
      <textarea
        id={`${ids}-msg`}
        className="ctc-text"
        {...pilot('report.message', 'text')}
        rows={6}
        maxLength={REPORT_MAX}
        value={message}
        placeholder={t('placeholder')}
        aria-describedby={`${ids}-hint`}
        onChange={(e) => setMessage(e.target.value)}
      />
      <p id={`${ids}-hint`} className="ctc-hint">
        {t('hint')}
      </p>

      <input
        ref={fileRef}
        type="file"
        accept={IMAGE_ACCEPT}
        className="ctc-file"
        tabIndex={-1}
        aria-hidden
        onChange={(e) => {
          void pick(e.target.files?.[0]);
          e.target.value = '';
        }}
      />
      {image ? (
        <div className="ctc-shot">
          {/* A local preview of the user's own, byte-checked file (data URL), never a remote image. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={image.url} alt="" className="ctc-shot-img" />
          <span className="ctc-shot-name">{image.name}</span>
          <button type="button" className="ctc-shot-remove" onClick={() => setImage(null)} aria-label={t('remove')}>
            <Icon name="x" size={18} />
          </button>
        </div>
      ) : null}
      <SecondaryButton icon="image" onClick={() => fileRef.current?.click()}>
        {image ? t('replace') : t('attach')}
      </SecondaryButton>
      <p className="ctc-hint">{t('imageHint')}</p>
      {imageError ? (
        <p className="ctc-error" role="alert">
          {t(imageError)}
        </p>
      ) : null}
      {send.isError ? (
        <p className="ctc-error" role="alert">
          {t('error')}
        </p>
      ) : null}

      <PrimaryButton type="submit" loading={send.isPending} disabled={!isReportValid(message)} {...pilot('report.send')}>
        {t('send')}
      </PrimaryButton>
    </form>
  );
}
