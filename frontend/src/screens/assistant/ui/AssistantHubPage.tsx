'use client';

import { useLocale, useTranslations } from 'next-intl';

import {
  AssistantAvatar,
  BodySkeleton,
  ConversationRow,
  Disclaimer,
  LoadError,
  useHub,
} from '@/entities/assistant';
import { useServicesHubHref } from '@/entities/app-module';
import { CreditMeter, useAiCredits } from '@/entities/ai-credit';
import { pilot } from '@/shared/pilot';
import { Link, useRouter, type Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { Icon, ScreenHeader, SectionTitle, SkyLayer, UrgentCard } from '@/shared/ui';
import { BottomNav } from '@/widgets/bottom-nav';
import '@/shared/ui/styles/as.css';

/**
 * `/assistant` — «دستیار سلامت», one simple step: pick who to talk to (a named character per department, goose
 * 00147), and the chat opens with her greeting. Below: recent conversations, credits, what she knows, and 115.
 */
export function AssistantHubPage() {
  const t = useTranslations('assistant');
  const locale = useLocale() as Locale;
  const router = useRouter();
  // «من» while an admin switched the services hub off.
  const servicesHref = useServicesHubHref();
  const hub = useHub();
  const credits = useAiCredits();

  let body;
  if (hub.isPending) body = <BodySkeleton rows={5} />;
  else if (hub.isError) body = <div className="as-body"><LoadError onRetry={() => void hub.refetch()} busy={hub.isFetching} /></div>;
  else {
    const h = hub.data;
    body = (
      <div className="as-body">
        <section aria-labelledby="as-who">
          <h2 id="as-who" className="as-greet">{t('hub.greeting')}</h2>
          <p className="as-text">{t('hub.pick')}</p>
          <ul className="as-cast">
            {h.departments.map((d) => (
              <li key={d.code}>
                <Link href={`/assistant/${d.code}`} className="as-person" {...pilot(`assistant.dept:${d.code}`)}>
                  <AssistantAvatar dept={d} size="md" />
                  <span className="as-person-main">
                    <strong>{d.name}</strong>
                    {d.tagline ? <span>{d.tagline}</span> : null}
                  </span>
                  <Icon name="chevronRight" size={18} className="as-flip as-person-go" />
                </Link>
              </li>
            ))}
          </ul>
        </section>

        {credits.data ? (
          credits.data.canUse ? (
            <Link href="/profile/credits" className="as-quota is-credits" aria-label={t('hub.credits')}>
              <CreditMeter credits={credits.data} />
            </Link>
          ) : (
            <Link href="/plus" className="as-quota is-spent">
              <Icon name="crown" size={18} />
              <span>{t('hub.noSubscription')}</span>
              <span className="as-link">{t('hub.plus')}</span>
            </Link>
          )
        ) : null}

        {h.recent.length > 0 ? (
          <section aria-labelledby="as-recent">
            <SectionTitle id="as-recent" title={t('hub.recent')} actionLabel={t('hub.all')} onAction={() => router.push('/assistant/history')} />
            <div className="as-list">{h.recent.map((c) => <ConversationRow key={c.id} c={c} />)}</div>
          </section>
        ) : null}

        <Link href="/assistant/profile" className="as-knows" {...pilot('assistant.open:assistant-profile')}>
          <Icon name="shield" size={18} />
          <span>{h.profile.consent.granted ? t('hub.knows') : t('hub.knowsOff')}</span>
          <Icon name="chevronRight" size={16} className="as-flip" />
        </Link>

        <UrgentCard variant="note" title={t('hub.urgent')} hotlines={[{ label: t('emergency.line'), number: h.emergency.phone, display: formatNumber(h.emergency.phone, locale) }]} hotlinesLabel={t('emergency.line')} />
        <Disclaimer />
      </div>
    );
  }

  return (
    <div className="view as-view">
      <SkyLayer />
      <div className="scroll">
        <ScreenHeader title={t('hub.title')} subtitle={t('hub.subtitle')} onBack={() => router.back(servicesHref)} backLabel={t('common.back')} />
        {body}
      </div>
      <BottomNav />
    </div>
  );
}
