'use client';

import dynamic from 'next/dynamic';
import { useTranslations } from 'next-intl';

import { Skeleton, SkeletonGroup } from '@/shared/ui';

/*
 * `/analysis` shows ONE hub, picked on the client by the life-stage mode, plus the «تاریخچه» tab. Imported
 * statically, every hub (TTC, pregnancy, postpartum) and the whole cycle-history screen shipped with the route and
 * had to download and parse before the page hydrated — and nothing is requested before hydration. Behind
 * `next/dynamic` each one's chunk loads only when AnalysisPage actually renders it.
 */

/** Shown while a hub's chunk loads: the same skeleton AnalysisPage shows while the mode is still unknown. */
function HubChunkLoading() {
  const t = useTranslations('analysis.hub');
  return (
    <SkeletonGroup label={t('loading')} className="an-skel">
      <Skeleton shape="block" className="an-skel-finding" />
      <Skeleton shape="card" />
    </SkeletonGroup>
  );
}

const loading = () => <HubChunkLoading />;

export const LazyAnalysisTtcHub = dynamic(() => import('@/screens/analysis-ttc').then((m) => m.AnalysisTtcHub), {
  loading,
});
export const LazyAnalysisPregnancyHub = dynamic(
  () => import('@/screens/analysis-pregnancy').then((m) => m.AnalysisPregnancyHub),
  { loading },
);
export const LazyAnalysisPostpartumHub = dynamic(
  () => import('@/screens/analysis-postpartum').then((m) => m.AnalysisPostpartumHub),
  { loading },
);
export const LazyCycleHistoryPanel = dynamic(() => import('@/screens/cycle').then((m) => m.CycleHistoryPanel), {
  loading,
});
