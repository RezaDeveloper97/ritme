'use client';

import { clsx } from 'clsx';
import { useTranslations } from 'next-intl';
import { useState } from 'react';

import { type Article, ArticleCard } from '@/entities/article';
import { type CompanionArticle, type CompanionArticlesPage, useCompanionArticles } from '@/entities/companion';
import { useRouter } from '@/shared/i18n';
import { pilot } from '@/shared/pilot';
import { AppSheet, openSheet } from '@/shared/sheet';
import {
  EmptyState,
  PrimaryButton,
  ScreenHeader,
  SecondaryButton,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
} from '@/shared/ui';
import { BottomNav } from '@/widgets/bottom-nav';
import { LEARN_TOPICS, type LearnTopicId, LearnTile } from '@/widgets/companion-support';
import '@/shared/ui/styles/cmh.css';

type T = ReturnType<typeof useTranslations<'companionHome.learn'>>;

/** The shared article card wants the library shape; a companion card has no cycle tags. */
function asArticle(a: CompanionArticle): Article {
  return {
    id: a.id,
    slug: a.slug,
    title: a.title ?? '',
    excerpt: a.excerpt,
    imageUrl: a.imageUrl,
    readTimeMinutes: a.readTimeMinutes,
    category: a.category,
    cyclePhases: [],
    publishedAt: a.publishedAt,
  };
}

/**
 * `/companion/learn` — «یادگیری», the companion's blog: the articles the admin writes for companions
 * (`GET /companion/articles`). «برای این روزهای …» shows the ones written for the partner's current phase — the
 * phase is read by the server from her shared cycle / pregnancy and never leaves this screen's memory — then every
 * article, page by page. Several partners get a switch. With no article yet, the four short static topics stand in;
 * «افسانه‌های رایج» stays at the end.
 */
export function CompanionLearnPage() {
  const t = useTranslations('companionHome.learn');
  const router = useRouter();
  const [linkId, setLinkId] = useState<number | null>(null);
  const [topic, setTopic] = useState<LearnTopicId | null>(null);
  const query = useCompanionArticles(linkId);
  const pages = query.data?.pages ?? [];
  const first: CompanionArticlesPage | undefined = pages[0];
  const items = pages.flatMap((p) => p.items);

  let body;
  if (query.isPending) {
    body = <BlogSkeleton label={t('blog.loading')} />;
  } else if (query.isError && items.length === 0) {
    body = (
      <EmptyState
        icon="bookOpen"
        title={t('blog.errorTitle')}
        body={t('blog.errorBody')}
        action={
          <PrimaryButton block={false} onClick={() => void query.refetch()} {...pilot('companion-learn.retry')}>
            {t('blog.retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (items.length === 0) {
    body = (
      <>
        <div className="cmh2-learn-intro">
          <h2 className="cmh2-title is-start">{t('blog.emptyTitle')}</h2>
          <p className="cmh2-sub is-start">{t('blog.emptyBody')}</p>
        </div>
        <div className="cmh2-tiles">
          {LEARN_TOPICS.map((tp) => (
            <LearnTile
              key={tp.id}
              topic={tp}
              label="long"
              onOpen={() => setTopic(tp.id)}
              pilot={pilot(`companion-learn.topic:${tp.id}`)}
              tall
            />
          ))}
        </div>
      </>
    );
  } else {
    body = (
      <>
        {first && first.forPhase.length > 0 ? <ForPhase page={first} t={t} /> : null}
        <section className="cmh-sec" aria-labelledby="cmh2-blog-all">
          <h2 id="cmh2-blog-all" className="cmh2-blog-head">
            {t('blog.allTitle')}
          </h2>
          <div className="cmh2-blog-list" aria-busy={query.isFetchingNextPage}>
            {items.map((a) => (
              <ArticleCard
                key={a.id}
                article={asArticle(a)}
                onSelect={() => openSheet('article', a.slug)}
                categoryLabel={null}
                readTimeLabel={a.readTimeMinutes == null ? null : t('blog.min', { n: a.readTimeMinutes })}
                pilot={pilot(`companion-learn.article:${a.id}`)}
              />
            ))}
          </div>
          {query.hasNextPage ? (
            <SecondaryButton
              className="cmh2-blog-more"
              loading={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
              {...pilot('companion-learn.more')}
            >
              {t('blog.more')}
            </SecondaryButton>
          ) : null}
        </section>
      </>
    );
  }

  const partners = first?.partners ?? [];
  const selected = first?.linkId ?? null;

  return (
    <div className="view cmh-page">
      <SkyLayer />
      <ScreenHeader title={t('title')} onBack={() => router.back('/companion')} backLabel={t('back')} />
      <div className="scroll cmh-scroll">
        <div className="cmh-body">
          <div className="cmh2-learn-intro">
            <h1 className="cmh2-title is-start">{t('heading')}</h1>
            <p className="cmh2-sub is-start">{t('sub')}</p>
          </div>
          {partners.length > 1 ? (
            <div className="cmh-switch" role="tablist" aria-label={t('blog.partners')}>
              {partners.map((p) => {
                const on = p.linkId === selected;
                return (
                  <button
                    key={p.linkId}
                    type="button"
                    role="tab"
                    aria-selected={on}
                    className={clsx('cmh-switch-chip', on && 'is-on')}
                    onClick={() => setLinkId(p.linkId)}
                    {...pilot(`companion-learn.partner:${p.linkId}`)}
                  >
                    {p.partnerName ?? t('blog.someone')}
                  </button>
                );
              })}
            </div>
          ) : null}
          {body}
          <section className="nb-card cmh2-myth" aria-labelledby="cmh2-myth-title">
            <h2 id="cmh2-myth-title" className="cmh2-myth-title">
              {t('myths.title')}
            </h2>
            <p className="cmh2-myth-body">{t('myths.body')}</p>
          </section>
          <p className="cmh2-blog-note">{t('disclaimer')}</p>
        </div>
      </div>
      <AppSheet
        open={topic != null}
        onClose={() => setTopic(null)}
        size="half"
        title={topic ? t(`topics.${topic}.long`) : undefined}
      >
        {topic ? (
          <div className="cmh2-sheet-copy">
            <p>{t(`topics.${topic}.body`)}</p>
            <p className="cmh2-sheet-note">{t('disclaimer')}</p>
          </div>
        ) : null}
      </AppSheet>
      <BottomNav mode="companion" />
    </div>
  );
}

/** «برای این روزهای …»: the articles written for the partner's phase, as a horizontal rail. */
function ForPhase({ page, t }: { page: CompanionArticlesPage; t: T }) {
  const title =
    page.phase === 'general'
      ? t('blog.forStart')
      : page.partnerName
        ? t('blog.forPhase', { name: page.partnerName })
        : t('blog.forPhaseNoName');
  return (
    <section className="cmh-sec" aria-labelledby="cmh2-blog-phase">
      <h2 id="cmh2-blog-phase" className="cmh2-blog-head">
        {title}
      </h2>
      <div className="cmh2-blog-strip">
        {page.forPhase.map((a) => (
          <ArticleCard
            key={a.id}
            article={asArticle(a)}
            onSelect={() => openSheet('article', a.slug)}
            categoryLabel={null}
            readTimeLabel={a.readTimeMinutes == null ? null : t('blog.min', { n: a.readTimeMinutes })}
            pilot={pilot(`companion-learn.phase-article:${a.id}`)}
            compact
          />
        ))}
      </div>
    </section>
  );
}

function BlogSkeleton({ label }: { label: string }) {
  return (
    <SkeletonGroup label={label} className="cmh2-blog-list">
      <Skeleton shape="card" />
      <Skeleton shape="card" />
      <Skeleton shape="card" />
    </SkeletonGroup>
  );
}
