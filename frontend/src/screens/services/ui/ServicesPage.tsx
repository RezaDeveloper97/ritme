'use client';

import { Fragment } from 'react';
import { useLocale, useTranslations } from 'next-intl';

import { type AppModule, moduleOfRoute, useAppModules } from '@/entities/app-module';
import { iaOrderedSections, type ServiceSection, type ServicesHub, useServicesHub } from '@/entities/service-hub';
import { type Locale } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import {
  EmptyState,
  HubHeader,
  PrimaryButton,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
} from '@/shared/ui';
import { BottomNav, useNavMode } from '@/widgets/bottom-nav';
import { HeaderActions } from '@/widgets/notification-bell';

import {
  BookingCard,
  CareGrid,
  CheckupsGrid,
  LearningCard,
  MotherChildCard,
  PartnerCard,
  ProgramsRow,
  ShopCard,
  SosCard,
  ToolsGrid,
} from './sections';
import './svc.css';

/**
 * «خدمات» tab (B-N7-01, nbl_/nbd_v17_Main). Every section, its order and its copy come from GET /services (admin
 * catalog); a destination without a screen yet is shown «به‌زودی» and never linked. The upcoming-booking card
 * renders only when the API returns a booking. The emergency card stays on screen while loading and on error.
 */
export function ServicesPage() {
  const t = useTranslations('services');
  const hub = useServicesHub();

  return (
    <div className="view svc-page">
      <SkyLayer />
      <div className="scroll svc-scroll">
        <HubHeader
          date={t('subtitle')}
          greeting={t('title')}
          actions={
            <HeaderActions
              className="nb-hbtn is-soft"
              pilotBell={pilot('services.header:bell')}
              pilotTheme={pilot('services.header:theme')}
            />
          }
        />
        {hub.isPending ? (
          <>
            <SkeletonGroup label={t('loading')} className="svc-skel">
              <div className="svc-grid">
                {Array.from({ length: 6 }, (_, i) => (
                  <Skeleton key={i} shape="card" className="svc-skel-tile" />
                ))}
              </div>
              <Skeleton shape="card" className="svc-skel-row" />
            </SkeletonGroup>
            <SosCard section={null} />
          </>
        ) : hub.isError ? (
          <>
            <div className="svc-sec">
              <EmptyState
                icon="warning"
                title={t('loadError')}
                action={<PrimaryButton onClick={() => void hub.refetch()}>{t('retry')}</PrimaryButton>}
              />
            </div>
            <SosCard section={null} />
          </>
        ) : (
          <HubSections hub={hub.data} />
        )}
      </div>
      <BottomNav />
    </div>
  );
}

/** Sections that carry content (search — never shown — and the emergency card alone count as an empty hub). */
function hasContent(section: ServiceSection, hub: ServicesHub): boolean {
  switch (section.code) {
    case 'booking':
      return hub.upcomingBooking !== null;
    case 'care':
      return hub.care.length > 0;
    case 'programs':
      return hub.programs.length > 0;
    case 'tools':
      return hub.tools.length > 0;
    case 'search':
    case 'emergency':
      return false;
    default:
      return true;
  }
}

/** «خدمات» sections that an admin module switch hides as a whole. */
const SECTION_MODULE: Partial<Record<string, AppModule>> = {
  programs: 'programs',
  mother_child: 'mother_child',
  learning: 'learning',
  shop: 'shop',
};

function HubSections({ hub: raw }: { hub: ServicesHub }) {
  const t = useTranslations('services');
  // Care tiles / program cards into a module the admin switched off are dropped (the API would answer 403).
  const modules = useAppModules();
  const on = (href: string | null) => {
    const owner = href ? moduleOfRoute(href) : null;
    return !owner || modules[owner];
  };
  // Whole sections that are an admin module of their own.
  const sectionOn = (code: string) => {
    const owner = SECTION_MODULE[code];
    return !owner || modules[owner];
  };
  const hub = {
    ...raw,
    sections: raw.sections.filter((x) => sectionOn(x.code)),
    care: raw.care.filter((x) => on(x.href)),
    programs: raw.programs.filter((x) => on(x.href)),
    tools: raw.tools.filter((x) => on(x.href)),
  };
  const locale = useLocale() as Locale;
  const empty = !hub.sections.some((s) => hasContent(s, hub));
  // «دعوت همراه»: for an owner with the companion module on — not a companion account, not a teen (her sharing is
  // «همراهی مادر»). It goes right before the shop / emergency card, or last when the catalog has neither.
  const navMode = useNavMode().mode;
  const partner = modules.companion && navMode !== null && navMode !== 'companion' && navMode !== 'teen';
  const ordered = iaOrderedSections(hub.sections);
  const partnerAt = partner ? ordered.findIndex((s) => s.code === 'shop' || s.code === 'emergency') : -1;

  return (
    <>
      {/* CB-NAV-03: shop last (own frame), emergency card at the very end — whatever the catalog order. */}
      {ordered.map((section, i) =>
        i === partnerAt ? (
          <Fragment key={section.code}>
            <PartnerCard />
            {renderSection(section)}
          </Fragment>
        ) : (
          renderSection(section)
        ),
      )}
      {partner && partnerAt === -1 ? <PartnerCard /> : null}
    </>
  );

  function renderSection(section: ServiceSection) {
    switch (section.code) {
      case 'search':
        return null; // the search bar was removed from «خدمات» (user request, 2026-12-01)
      case 'booking':
        return hub.upcomingBooking ? (
          <BookingCard key={section.code} booking={hub.upcomingBooking} locale={locale} />
        ) : null;
      case 'care':
        return hub.care.length ? <CareGrid key={section.code} section={section} tiles={hub.care} /> : null;
      case 'tools':
        return hub.tools.length ? <ToolsGrid key={section.code} section={section} tiles={hub.tools} /> : null;
      case 'checkups':
        return <CheckupsGrid key={section.code} section={section} remindersOn={modules.reminders} todoOn={modules.todo} />;
      case 'programs':
        return hub.programs.length ? (
          <ProgramsRow key={section.code} section={section} tiles={hub.programs} />
        ) : null;
      case 'mother_child':
        return <MotherChildCard key={section.code} section={section} />;
      case 'learning':
        return <LearningCard key={section.code} section={section} />;
      case 'shop':
        return <ShopCard key={section.code} section={section} />;
      case 'emergency':
        return (
          <Fragment key={section.code}>
            {empty ? (
              <div className="svc-sec">
                <EmptyState icon="grid" title={t('empty.title')} body={t('empty.body')} />
              </div>
            ) : null}
            <SosCard section={section} />
          </Fragment>
        );
      default:
        return null;
    }
  }
}
