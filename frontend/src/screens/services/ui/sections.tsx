'use client';

import { useTranslations } from 'next-intl';

import { isConditionServiceTile, PROGRAMS_HUB_PATH } from '@/entities/condition';
import { PELVIC_PATH, PELVIC_SERVICE_TILE } from '@/entities/pelvic';
import { bookingWhen, type ServiceSection, type ServiceTile, type UpcomingBooking } from '@/entities/service-hub';
import { useTodoBoard } from '@/entities/todo';
import { pilot } from '@/shared/pilot';
import { Link, type Locale, useRouter } from '@/shared/i18n';
import { formatNumber, monthName, toParts } from '@/shared/lib/date';
import { Art3d, type Art3dName, Icon, IconCircle, ListGroup, ListRow, ProgressRing, SectionTitle, StatusPill } from '@/shared/ui';
import './svc.css';

/*
 * The «خدمات» hub sections (B-N7-01, v17_Main). Copy comes from the API (admin catalog) with the bundled strings as
 * fallback. A destination with status `soon` is plain text plus a «به‌زودی» pill — never a link, never a button. A live
 * tile with `badge: beta` is linked and carries an «آزمایشی» pill.
 */

/**
 * 3D illustration per catalog code (care tiles, program cards, shop categories). The catalog is admin data, so a code
 * without a picture here simply keeps its line icon.
 */
const ART_BY_CODE: Partial<Record<string, Art3dName>> = {
  assistant: 'assistant',
  doctors: 'doctors',
  record: 'record',
  labs: 'labs',
  vitals: 'vitals',
  insurance: 'insurance',
  pain_endometriosis: 'pain',
  pmdd: 'mood',
  heavy_bleeding: 'heavy-bleeding',
  pelvic_floor: 'pelvic-floor',
  contraception: 'contraception',
  layette: 'layette',
  checkups: 'checkups',
  medication_reminders: 'medication',
  beauty: 'beauty',
};

function BetaPill() {
  const t = useTranslations('services');
  return <StatusPill tone="brand">{t('beta')}</StatusPill>;
}

function SoonPill() {
  const t = useTranslations('services');
  return <StatusPill tone="neutral">{t('soon')}</StatusPill>;
}

export function BookingCard({ booking, locale }: { booking: UpcomingBooking; locale: Locale }) {
  const t = useTranslations('services');
  const when = bookingWhen(booking);
  const parts = toParts(when.date, locale);
  const title = t('booking.title', { kind: t(`booking.kind.${booking.kind}`), name: booking.providerName });
  return (
    <section className="svc-sec" aria-label={t('booking.label')}>
      <div className="svc-booking">
        <div className="svc-booking-date" aria-hidden>
          <span className="svc-booking-day">{formatNumber(parts.day, locale)}</span>
          <span className="svc-booking-month">{monthName(parts.month, locale)}</span>
        </div>
        <div className="svc-booking-text">
          <p className="svc-booking-title">{title}</p>
          <p className="svc-booking-when">
            {t('booking.when', { days: when.daysAway, time: formatNumber(when.time, locale) })}
          </p>
        </div>
        {booking.href ? (
          <Link
            href={booking.href}
            className="svc-booking-cta"
            aria-label={t('booking.detailsLabel', { name: booking.providerName })}
          >
            {t('booking.details')}
          </Link>
        ) : null}
      </div>
    </section>
  );
}

function Tile({ tile, className }: { tile: ServiceTile; className: string }) {
  const title = tile.title ?? tile.code;
  const live = tile.status === 'live' && tile.href;
  const art = ART_BY_CODE[tile.code];
  return (
    <li className={live ? `${className} is-live` : className}>
      <div className="svc-tile-top">
        <span className="svc-tile-icon">
          {art ? <Art3d name={art} size={48} /> : <IconCircle icon={tile.icon} tone={tile.tone} />}
        </span>
        {!live ? <SoonPill /> : null}
        {live && tile.badge === 'beta' ? <BetaPill /> : null}
      </div>
      <p className="svc-tile-title">
        {live ? (
          <Link href={tile.href as string} className="svc-tile-hit" {...pilot(`services.tile:${tile.code}`)}>
            {title}
          </Link>
        ) : (
          title
        )}
      </p>
    </li>
  );
}

export function CareGrid({ section, tiles }: { section: ServiceSection; tiles: ServiceTile[] }) {
  const t = useTranslations('services');
  return (
    <section className="svc-sec" aria-labelledby="svc-care">
      <SectionTitle id="svc-care" title={section.title ?? t('care.title')} />
      <ul className="svc-grid">
        {tiles.map((tile) => (
          <Tile key={tile.code} tile={tile} className="svc-tile" />
        ))}
      </ul>
    </section>
  );
}

/**
 * «کارهای من» (user request, 2026-12-04): the to-do list as a wide card of «چکاپ و یادآورها» — today's open tasks
 * and a ring of today's progress, plus the «یادآور پیامکی · پلاس» pill (task reminders by SMS are a Ritme Plus extra).
 * The count is left out while the board loads or fails; the card itself always links to /todo.
 */
function TodoCard() {
  const t = useTranslations('services.checkups');
  const board = useTodoBoard();
  const todayTasks = board.data?.groups.find((g) => g.key === 'today')?.tasks ?? null;
  const open = todayTasks ? todayTasks.filter((x) => !x.done).length : null;
  const share = todayTasks && todayTasks.length ? (todayTasks.length - (open ?? 0)) / todayTasks.length : 0;
  return (
    <Link href="/todo" className="svc-todo" {...pilot('services.todo')}>
      <span className="svc-todo-icon" aria-hidden>
        <Icon name="todo" size={26} />
      </span>
      <span className="svc-todo-text">
        <span className="svc-todo-title">{t('todo')}</span>
        <span className="svc-todo-sub">{open === null ? t('todoSub') : t('todoCount', { count: open })}</span>
        <span className="svc-todo-pill">
          <Icon name="chat" size={13} />
          {t('sms')}
          <StatusPill tone="warm" icon="crown" className="svc-todo-plus">
            {t('plus')}
          </StatusPill>
        </span>
      </span>
      {todayTasks && todayTasks.length ? (
        <span className="svc-todo-ring" aria-hidden>
          <ProgressRing value={share} size={44} thickness={5} label="" />
        </span>
      ) : null}
      <Icon name="chevronLeft" size={18} className="svc-todo-chev" />
    </Link>
  );
}

/**
 * «چکاپ و یادآورها» (user request, 2026-12-01): three cards — periodic checkups, medication reminders, doctor
 * (visit) reminders — in the same tile style as «مراقبت سلامت». The checkups destination comes from the catalog
 * section; the two reminder cards open the reminders hub on their own tab and vanish when the admin switches the
 * reminders module off. Under them the wide «کارهای من» card (2026-12-04), gone with the todo module.
 */
export function CheckupsGrid({ section, remindersOn, todoOn }: { section: ServiceSection; remindersOn: boolean; todoOn: boolean }) {
  const t = useTranslations('services');
  const tile = (code: string, title: string, icon: ServiceTile['icon'], href: string | null): ServiceTile => ({
    code,
    title,
    subtitle: null,
    icon,
    tone: 'brand',
    href,
    status: href ? 'live' : 'soon',
    count: null,
    badge: null,
  });
  const tiles: ServiceTile[] = [
    tile('checkups', t('checkups.checkup'), 'stetho', section.href),
    ...(remindersOn
      ? [
          tile('medication_reminders', t('checkups.medication'), 'pill', '/reminders?tab=medications'),
          tile('doctor_reminders', t('checkups.doctor'), 'doctor', '/reminders?tab=appointments'),
        ]
      : []),
  ];
  return (
    <section className="svc-sec" aria-labelledby="svc-checkups">
      <SectionTitle id="svc-checkups" title={t('checkups.heading')} />
      <ul className="svc-grid">
        {tiles.map((x) => (
          <Tile key={x.code} tile={x} className="svc-tile" />
        ))}
      </ul>
      {todoOn ? <TodoCard /> : null}
    </section>
  );
}

/** «ابزارها» (goose 00152): self-serve tools for the user's life mode, in the care-tile style. */
export function ToolsGrid({ section, tiles }: { section: ServiceSection; tiles: ServiceTile[] }) {
  const t = useTranslations('services');
  return (
    <section className="svc-sec" aria-labelledby="svc-tools">
      <div className="svc-sec-head">
        <h2 id="svc-tools" className="nb-sect-title">
          {section.title ?? t('tools.title')}
        </h2>
        <p className="svc-sec-sub">{section.subtitle ?? t('tools.subtitle')}</p>
      </div>
      <ul className="svc-grid">
        {tiles.map((tile) => (
          <Tile key={tile.code} tile={tile} className="svc-tile" />
        ))}
      </ul>
    </section>
  );
}

/** CB-COND-02: a condition-program tile the admin left without a screen opens the programs hub. */
function programsHubTile(tile: ServiceTile): ServiceTile {
  if (!tile.href && tile.code === PELVIC_SERVICE_TILE) return { ...tile, href: PELVIC_PATH, status: 'live' }; // CB-PELV-02
  return !tile.href && isConditionServiceTile(tile.code) ? { ...tile, href: PROGRAMS_HUB_PATH, status: 'live' } : tile;
}

export function ProgramsRow({ section, tiles }: { section: ServiceSection; tiles: ServiceTile[] }) {
  const t = useTranslations('services');
  return (
    <section className="svc-sec" aria-labelledby="svc-programs">
      <div className="svc-sec-head">
        <h2 id="svc-programs" className="nb-sect-title">
          {section.title ?? t('programs.title')}
        </h2>
        <p className="svc-sec-sub">{section.subtitle ?? t('programs.subtitle')}</p>
      </div>
      <ul className="svc-programs">
        {tiles.map((tile) => (
          <Tile key={tile.code} tile={programsHubTile(tile)} className="svc-tile svc-program" />
        ))}
      </ul>
    </section>
  );
}

export function MotherChildCard({ section }: { section: ServiceSection }) {
  const t = useTranslations('services');
  const caption = section.caption ?? t('motherChild.caption');
  const pill = (
    <>
      <Art3d name="mother-child" size={28} />
      <span>{caption}</span>
      {section.href ? null : <SoonPill />}
    </>
  );
  return (
    <section className="svc-sec" aria-labelledby="svc-mc">
      <SectionTitle id="svc-mc" title={section.title ?? t('motherChild.title')} />
      <div className="svc-map">
        <div className="svc-map-art" aria-hidden>
          <span className="svc-map-road is-h1" />
          <span className="svc-map-road is-h2" />
          <span className="svc-map-road is-v1" />
          <span className="svc-map-road is-v2" />
          <span className="svc-map-block is-a" />
          <span className="svc-map-block is-b" />
          <span className="svc-map-pin is-a">
            <Icon name="drop" size={16} />
          </span>
          <span className="svc-map-pin is-b">
            <Icon name="home" size={16} />
          </span>
        </div>
        {section.href ? (
          <Link href={section.href} className="svc-map-pill">
            {pill}
          </Link>
        ) : (
          <p className="svc-map-pill">{pill}</p>
        )}
      </div>
    </section>
  );
}

export function LearningCard({ section }: { section: ServiceSection }) {
  const t = useTranslations('services');
  const router = useRouter();
  const href = section.href;
  return (
    <section className="svc-sec" aria-labelledby="svc-learn">
      <SectionTitle id="svc-learn" title={section.title ?? t('learning.title')} />
      <ListGroup className="svc-learn">
        <ListRow
          icon="gradCap"
          iconTone="period"
          art="learning"
          title={section.subtitle ?? t('learning.card')}
          description={section.caption ?? t('learning.caption')}
          onClick={href ? () => router.push(href) : undefined}
          trailing={href ? undefined : <SoonPill />}
        />
      </ListGroup>
    </section>
  );
}

export function ShopCard({ section }: { section: ServiceSection }) {
  const t = useTranslations('services');
  return (
    <section className="svc-sec" aria-labelledby="svc-shop">
      <div className="svc-shop">
        <div className="svc-shop-head">
          <Art3d name="shop" size={36} />
          <h2 id="svc-shop" className="svc-shop-title">
            {section.title ?? t('shop.title')}
          </h2>
          <span className="svc-shop-tag">{t('shop.tag')}</span>
          <span className="svc-shop-end">
            {section.href ? (
              <Link href={section.href} className="svc-shop-enter">
                {t('shop.enter')}
              </Link>
            ) : (
              <SoonPill />
            )}
          </span>
        </div>
        {section.categories.length ? (
          <ul className="svc-shop-cats">
            {section.categories.map((c, i) => (
              <li key={c.code} className={i % 2 ? 'svc-shop-cat is-alt' : 'svc-shop-cat'}>
                <span className="svc-shop-art" aria-hidden>
                  {ART_BY_CODE[c.code] ? (
                    <Art3d name={ART_BY_CODE[c.code] as Art3dName} size={76} />
                  ) : (
                    <Icon name={c.icon} size={44} strokeWidth={1.4} />
                  )}
                </span>
                <span className="svc-shop-cat-title">{c.title ?? c.code}</span>
              </li>
            ))}
          </ul>
        ) : null}
        <p className="svc-shop-note">{section.subtitle ?? t('shop.note')}</p>
      </div>
    </section>
  );
}

/** Always rendered (also while loading / on error): `section` null = bundled copy and 115. */
export function SosCard({ section }: { section: ServiceSection | null }) {
  const t = useTranslations('services');
  return (
    <div className="svc-sos">
      <IconCircle icon="info" tone="neutral" size="md" />
      <div className="svc-sos-text">
        <p className="svc-sos-title">{section?.title ?? t('sos.title')}</p>
        <p className="svc-sos-body">{section?.subtitle ?? t('sos.body')}</p>
      </div>
    </div>
  );
}

/**
 * «همراه» → «دعوت همراه» (user request, 2026-12-04): invite a partner or see who is linked (/companions). Not an admin
 * catalog section — the page shows it, before the shop and the emergency card, wherever the companion module is on.
 */
export function PartnerCard() {
  const t = useTranslations('services');
  const router = useRouter();
  return (
    <section className="svc-sec" aria-labelledby="svc-partner">
      <SectionTitle id="svc-partner" title={t('partner.title')} />
      <ListGroup>
        <ListRow
          icon="users"
          iconTone="brand"
          title={t('partner.card')}
          description={t('partner.caption')}
          onClick={() => router.push('/companions')}
          pilot={pilot('services.open:companions')}
        />
      </ListGroup>
    </section>
  );
}
