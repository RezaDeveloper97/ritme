'use client';

import { useTranslations } from 'next-intl';
import { useState } from 'react';

import { useRouter } from '@/shared/i18n';
import { ScreenHeader, type SegmentedTab, SegmentedTabs, SkyLayer } from '@/shared/ui';
import { BottomNav } from '@/widgets/bottom-nav';

import { MovementForm } from './MovementForm';
import { SymptomsForm } from './SymptomsForm';
import { WeeklyForm } from './WeeklyForm';
import './plog.css';
import '@/shared/ui/styles/pgn.css';

type Tab = 'weekly' | 'movement';
const TABS: Tab[] = ['weekly', 'movement'];

/**
 * `/pregnancy/log?tab=weekly|movement|symptoms` — the v1 pregnancy forms.
 * - `symptoms`: «علائم روزانه» on its own screen. It is about today, so it has its own home tile and is no longer a
 *   tab of the weekly checkup (user request 2026-12-06).
 * - `weekly` / `movement`: the weekly checkup and the kick log, as two tabs.
 */
export function PregnancyLogPage({ initialTab }: { initialTab?: string }) {
  const t = useTranslations('pregnancy');
  const router = useRouter();
  const symptoms = initialTab === 'symptoms';
  const [tab, setTab] = useState<Tab>(TABS.includes(initialTab as Tab) ? (initialTab as Tab) : 'weekly');
  const tabs: SegmentedTab<Tab>[] = TABS.map((value) => ({ value, label: t(`log.tabs.${value}`) }));

  return (
    <div className="view plog-page pgn-screen">
      <SkyLayer />
      <div className="scroll">
        <ScreenHeader
          title={symptoms ? t('log.tabs.symptoms') : t('log.tabs.weekly')}
          onBack={() => router.back('/pregnancy')}
          backLabel={t('back')}
        />
        <div className="pgn-body is-form">
          {symptoms ? (
            <SymptomsForm t={t} />
          ) : (
            <>
              <SegmentedTabs
                tabs={tabs}
                value={tab}
                onChange={setTab}
                label={t('log.tabs.weekly')}
                panelId={(v) => `plog-panel-${v}`}
              />
              <div role="tabpanel" id={`plog-panel-${tab}`}>
                {tab === 'weekly' && <WeeklyForm t={t} />}
                {tab === 'movement' && <MovementForm t={t} />}
              </div>
            </>
          )}
        </div>
      </div>
      <BottomNav />
    </div>
  );
}
