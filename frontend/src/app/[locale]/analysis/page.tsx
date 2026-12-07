import { setRequestLocale } from 'next-intl/server';

import { AnalysisPage, analysisTabOf } from '@/screens/analysis';
import { CyclePredictions } from '@/widgets/cycle-predictions';

import { RouteMessages } from '../../RouteMessages';
import {
  LazyAnalysisPostpartumHub,
  LazyAnalysisPregnancyHub,
  LazyAnalysisTtcHub,
  LazyCycleHistoryPanel,
} from './LazyHubs';

interface Props {
  params: Promise<{ locale: string }>;
  searchParams: Promise<{ tab?: string }>;
}

/**
 * `/analysis` — the «تحلیل» bottom-nav tab: the analysis hub (B-N3-08, An_Hub; TTC An_Hub_TTC, B-N3-11; pregnancy
 * An_Hub_Preg, B-N3-12; postpartum An_Hub_Post, B-N5-07) plus the cycle history as its «تاریخچه» tab (`?tab=history`).
 * The mode-specific hubs and the history panel are lazy (./LazyHubs): only the one on screen is downloaded.
 */
export default async function AnalysisRoute({ params, searchParams }: Props) {
  const { locale } = await params;
  const { tab } = await searchParams;
  setRequestLocale(locale);
  return (
    <RouteMessages route="analysisHub">
      <AnalysisPage
        ttcHub={<LazyAnalysisTtcHub predictions={<CyclePredictions />} />}
        pregnancyHub={<LazyAnalysisPregnancyHub />}
        postpartumHub={<LazyAnalysisPostpartumHub />}
        historyPanel={<LazyCycleHistoryPanel />}
        predictions={<CyclePredictions hideLength />}
        initialTab={analysisTabOf(tab)}
      />
    </RouteMessages>
  );
}
