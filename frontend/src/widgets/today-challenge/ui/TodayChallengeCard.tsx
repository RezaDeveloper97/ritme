'use client';

import clsx from 'clsx';
import { useTranslations } from 'next-intl';
import { useSyncExternalStore } from 'react';

import { useTodayChallenge } from '@/entities/challenge';
import { toApiDate, today } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import { Card, CheckTick, IconCircle } from '@/shared/ui';

import { flipDone, parseDone, readDoneRaw, subscribeDone } from '../model/done-store';
import './tc.css';

/**
 * «پیشنهاد امروز» — one small thing to do today that the server picked for her situation (mode, cycle phase / PMS
 * window, what she logged today), with a «انجام شد» tick. It is a suggestion she can take or leave: no streak, no
 * score, no progress bar, and the tick never leaves the device (user decision 2026-11-29).
 *
 * The card renders nothing while loading or when there is no suggestion, so the home feed simply closes up.
 */
export function TodayChallengeCard() {
  const t = useTranslations('challenge');
  const { data: suggestion } = useTodayChallenge();
  const date = toApiDate(today());
  // The stored string is the snapshot (compares by value); the server render has no storage, so nothing is ticked.
  const raw = useSyncExternalStore(subscribeDone, readDoneRaw, () => null);

  if (!suggestion) return null;
  const done = parseDone(raw, date).includes(suggestion.id);

  return (
    <Card as="section" className="tc-nb" aria-labelledby="tc-nb-title">
      <div className="tc-nb-head">
        <IconCircle icon="sparkle" tone="warm" size="sm" />
        <h2 id="tc-nb-title" className="tc-nb-title">
          {t('title')}
        </h2>
      </div>

      <button
        type="button"
        onClick={() => flipDone(date, suggestion.id)}
        role="checkbox"
        aria-checked={done}
        className={clsx('tc-nb-row', done && 'is-done')}
        {...pilot('home.suggestion-done', 'toggle')}
      >
        <span className="tc-nb-check" aria-hidden>
          <CheckTick on={done} />
        </span>
        <span className="tc-nb-body">
          <span className="tc-nb-name">{suggestion.title}</span>
          {suggestion.description && <span className="tc-nb-sub">{suggestion.description}</span>}
        </span>
      </button>
    </Card>
  );
}
