'use client';

import { clsx } from 'clsx';
import { useTranslations } from 'next-intl';
import type { ReactNode } from 'react';

import { Link, useDirection } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { Icon, type IconName } from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';
import '@/shared/ui/styles/an.css';
import './anh.css';

/** Accent of a card's icon tile — one of the Night & Bloom `.nb-tone-*` tones. */
export type HubTone = 'brand' | 'data' | 'warm' | 'bloom' | 'period';

/** `analysis.card:<key>` — the key is the detail route («cycle», «body») unless two cards share one. */
const cardPilot = (href: string, pilotKey?: string) =>
  pilot(`analysis.card:${pilotKey ?? href.split('?')[0].split('/').filter((s) => s && s !== 'analysis').join('.')}`);

interface HubCardProps {
  title: string;
  /** The card's icon, drawn in a soft tile of `tone` so the hub scans by shape, not only by text. */
  icon: IconName;
  tone: HubTone;
  /** Small line under the title («۶ سیکل اخیر»). */
  sub?: ReactNode;
  /** Detail screen; the whole card becomes one link. Omitted for a card without a screen yet. */
  href?: string;
  /** Autopilot key of this card when the href alone is not unique. */
  pilotKey?: string;
  /** A Plus section: shows the «پلاس» badge. */
  plus?: boolean;
  /** A verdict beside the title («منظم»). */
  badge?: ReactNode;
  className?: string;
  children?: ReactNode;
}

/**
 * One hub result card: flat surface, a tone icon tile + title 15/800 + a chevron chip, then the body. The whole
 * card is one link to its detail screen. Cards with nothing to draw yet (not enough data, or Plus) are rows of
 * the hub's two shelves instead — see {@link ShelfRow}.
 */
export function HubCard({
  title,
  icon,
  tone,
  sub,
  href,
  plus,
  badge,
  className,
  children,
  pilotKey,
}: HubCardProps) {
  const tPlus = useTranslations('plus.gate');
  const rtl = useDirection() === 'rtl';
  const head = (
    <span className="an-card-head">
      <span className={clsx('an-card-icon', `nb-tone-${tone}`)} aria-hidden>
        <Icon name={icon} size={18} strokeWidth={2} />
      </span>
      <span className="an-card-titles">
        <span className="an-card-title-row">
          <b className="an-card-title">{title}</b>
          {plus ? <PlusBadge label={tPlus('label')} /> : null}
          {badge}
        </span>
        {sub ? <span className="an-card-sub">{sub}</span> : null}
      </span>
      {href ? (
        <span className="an-card-go" aria-hidden>
          <Icon name={rtl ? 'chevronLeft' : 'chevronRight'} size={16} strokeWidth={2.2} />
        </span>
      ) : null}
    </span>
  );

  if (href) {
    return (
      <Link
        href={href}
        className={clsx('nb-card an-card is-link', className)}
        {...cardPilot(href, pilotKey)}
      >
        {head}
        {children}
      </Link>
    );
  }
  return (
    <section className={clsx('nb-card an-card', className)} aria-label={title}>
      {head}
      {children}
    </section>
  );
}

/** The quiet «not enough data yet» line inside a card. */
export function NotReady({ children }: { children: ReactNode }) {
  return <p className="an-card-note is-pending">{children}</p>;
}

interface ShelfRowProps {
  title: string;
  icon: IconName;
  tone: HubTone;
  /** What is missing («۳ بار دیگر وزنت را ثبت کن») or what Plus would show. */
  body: string;
  /** Detail screen of a pending analysis; a locked one has none (the shelf holds the one unlock button). */
  href?: string;
  pilotKey?: string;
}

/**
 * One line of a shelf: a small tone tile, the analysis' name and one sentence. An analysis with no result yet
 * takes a row, not a card, so the hub stays mostly results.
 */
export function ShelfRow({ title, icon, tone, body, href, pilotKey }: ShelfRowProps) {
  const rtl = useDirection() === 'rtl';
  const inner = (
    <>
      <span className={clsx('anh-row-icon', `nb-tone-${tone}`)} aria-hidden>
        <Icon name={icon} size={16} strokeWidth={2} />
      </span>
      <span className="anh-row-text">
        <b className="anh-row-title">{title}</b>
        <span className="anh-row-body">{body}</span>
      </span>
      {href ? (
        <Icon name={rtl ? 'chevronLeft' : 'chevronRight'} size={16} strokeWidth={2.2} className="anh-row-go" />
      ) : null}
    </>
  );
  return (
    <li>
      {href ? (
        <Link
          href={href}
          className="anh-row is-link"
          {...cardPilot(href, pilotKey)}
        >
          {inner}
        </Link>
      ) : (
        <span className="anh-row">{inner}</span>
      )}
    </li>
  );
}
