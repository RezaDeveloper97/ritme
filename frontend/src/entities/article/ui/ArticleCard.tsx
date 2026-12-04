'use client';

import type { PilotAttrs } from '@/shared/pilot';
import { Icon } from '@/shared/ui';

import type { Article } from '../model/types';
import './ac.css';

export interface ArticleCardProps {
  article: Article;
  /**
   * Opens the article. A callback rather than an `href` because an article is
   * no longer a route: it is a sheet the host opens over the current screen.
   */
  onSelect: () => void;
  /**
   * Pre-formatted reading time, e.g. "۴ دقیقه". `null` when the article has no
   * reading time — the host screen owns every string (FSD: entities stay
   * locale-agnostic, like CycleValuesCard).
   */
  readTimeLabel: string | null;
  /**
   * Translated category, e.g. «تغذیه» for `nutrition`. The host resolves it
   * (entities stay locale-agnostic); omitted, the stored value shows as-is.
   */
  categoryLabel?: string | null;
  /** Compact variant for horizontal rails (related reads). */
  compact?: boolean;
  /** Autopilot target of the card (CLAUDE.md §11.6), from the host's id scheme. */
  pilot?: PilotAttrs;
}

/**
 * One article as a tappable card: cover, title, and a meta line. Shared by the
 * library grid and the related-reads rail so the two never drift apart.
 */
export function ArticleCard({
  article,
  onSelect,
  readTimeLabel,
  categoryLabel,
  compact = false,
  pilot,
}: ArticleCardProps) {
  const category = categoryLabel === undefined ? article.category : categoryLabel;
  const meta = readTimeLabel ?? category;

  return (
    <button
      type="button"
      onClick={onSelect}
      className={compact ? 'ac ac-compact' : 'ac'}
      {...pilot}
    >
      <div className="ac-cover">
        {article.imageUrl ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={article.imageUrl}
            alt=""
            loading="lazy"
            draggable={false}
            className="ac-img"
          />
        ) : (
          <Icon name="bookOpen" size={28} stroke="currentColor" />
        )}
        {category && !compact && <span className="ac-tag">{category}</span>}
      </div>

      <div className="ac-body">
        <h3 className="ac-title">{article.title}</h3>
        {!compact && article.excerpt && <p className="ac-excerpt">{article.excerpt}</p>}
        {meta && (
          <div className="ac-meta">
            <Icon name="bookOpen" size={15} stroke="currentColor" />
            <span>{meta}</span>
          </div>
        )}
      </div>
    </button>
  );
}
