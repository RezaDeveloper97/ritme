'use client';

import { useTranslations } from 'next-intl';
import { useEffect, useState } from 'react';

import { OnbFrame } from '@/features/auth';
import { Icon } from '@/shared/ui';

import '@/shared/ui/styles/onb.css';

/** The lines the screen ticks off while the setup is saved (labels only; the work is one request chain). */
const LINES = ['dating', 'care', 'content'] as const;
/** One line every TICK_MS, so the whole list is done within the setup's minimum display time. */
const TICK_MS = 700;

/**
 * «برنامهٔ بارداری‌ات در حال آماده‌سازی است» — shown while «تأیید» saves the
 * setup (activate → onboarding → confirm → mode), like the cycle sign-up's
 * ready screen. `done` turns the ring into a check; the parent then leaves for
 * `/pregnancy`. No controls: nothing here may be pressed or driven.
 */
export function PreparingStep({ done }: { done: boolean }) {
  const t = useTranslations('pregnancyV2.setup.preparing');
  const [ticked, setTicked] = useState(0);

  useEffect(() => {
    if (ticked >= LINES.length) return;
    const id = setTimeout(() => setTicked((n) => n + 1), TICK_MS);
    return () => clearTimeout(id);
  }, [ticked]);

  const shown = done ? LINES.length : ticked;

  return (
    <OnbFrame className="onb2-ready onb2-prep" privacyNote={false}>
      <div className={`onb2-ready-ring onb2-prep-ring${done ? ' is-done' : ''}`} aria-hidden>
        {done ? <Icon name="check" size={56} strokeWidth={2.6} /> : <Icon name="heart" size={48} strokeWidth={2.2} />}
      </div>
      <h1 className="onb2-title is-center" aria-live="polite">
        {done ? t('doneTitle') : t('title')}
      </h1>
      <p className="onb2-sub is-center">{done ? t('doneBody') : t('body')}</p>

      <ul className="nb-card onb2-ready-card onb2-prep-list">
        {LINES.map((line, i) => (
          <li key={line} className={`onb2-prep-line${i < shown ? ' is-done' : ''}`}>
            <span className="onb2-prep-mark" aria-hidden>
              {i < shown ? <Icon name="check" size={14} strokeWidth={3} /> : null}
            </span>
            <span className="onb2-ready-label">{t(`steps.${line}`)}</span>
          </li>
        ))}
      </ul>
    </OnbFrame>
  );
}
