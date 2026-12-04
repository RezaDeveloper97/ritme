'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { type BabyName, filterNames, type NameFilter, useBabyNames, usePicks } from '@/entities/pregnancy-guide';
import { useCurrentUser } from '@/entities/user';
import { type Locale, useRouter } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot, pilotOption } from '@/shared/pilot';
import {
  ChipGroup,
  EmptyState,
  Icon,
  PillChip,
  PrimaryButton,
  ScreenHeader,
  SearchField,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
  StatusPill,
} from '@/shared/ui';
import '@/shared/ui/styles/ptool.css';

/*
 * «انتخاب اسم» (`/pregnancy/names`, tool `baby_names`, goose 00147). Search over name and meaning, a gender / «نشان‌شده»
 * chip row and one card per name with its meaning, origin and a heart (Mobbin: Vocabulary «Favorites», Insight Timer
 * «Ideas / Saved»). Names are admin content (catalog `baby_names`); the hearts stay on this device (entities/pregnancy-guide
 * picks), keyed by the account.
 */

const FILTERS: readonly NameFilter[] = ['all', 'girl', 'boy', 'favorites'];

export function PregnancyNamesPage() {
  const t = useTranslations('pregnancyTools.names');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const query = useBabyNames(locale);
  const userId = useCurrentUser().data?.id ?? null;
  const { picked, toggle } = usePicks(userId, 'names');
  const [filter, setFilter] = useState<NameFilter>('all');
  const [search, setSearch] = useState('');

  const list = filterNames(query.data ?? [], filter, search, picked);

  let body;
  if (query.isPending) {
    body = (
      <SkeletonGroup label={t('loading')} className="ptool-skel">
        <Skeleton shape="card" />
        <Skeleton shape="card" />
        <Skeleton shape="card" />
      </SkeletonGroup>
    );
  } else if (query.isError) {
    body = (
      <EmptyState
        icon="star"
        title={t('loadError')}
        action={
          <PrimaryButton icon="refresh" loading={query.isFetching} onClick={() => void query.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (list.length === 0) {
    body =
      filter === 'favorites' && !search ? (
        <EmptyState icon="heart" title={t('noFavorites')} body={t('noFavoritesBody')} />
      ) : (
        <EmptyState icon="search" title={t('noResults')} />
      );
  } else {
    body = (
      <>
        <p className="ptool-count" aria-live="polite">
          {t('count', { c: list.length, n: formatNumber(list.length, locale) })}
        </p>
        <ul className="ptool-list">
          {list.map((name) => (
            <NameCard key={name.code} name={name} liked={picked.has(name.code)} onToggle={() => toggle(name.code)} />
          ))}
        </ul>
      </>
    );
  }

  return (
    <div className="view ptool-page">
      <SkyLayer />
      <div className="scroll ptool-scroll">
        <ScreenHeader title={t('title')} subtitle={t('subtitle')} onBack={() => router.back('/services')} backLabel={t('back')} />
        <div className="ptool-body">
          <SearchField
            value={search}
            onValueChange={setSearch}
            label={t('search')}
            placeholder={t('search')}
            clearLabel={t('clear')}
            {...pilot('names.search')}
          />
          <ChipGroup label={t('filterLabel')} pilot={pilot('names.filter', 'choice')} className="ptool-chips">
            {FILTERS.map((f) => (
              <PillChip
                key={f}
                pressed={filter === f}
                onPressedChange={() => setFilter(f)}
                icon={f === 'favorites' ? 'heart' : undefined}
                {...pilotOption(f)}
              >
                {f === 'favorites' && picked.size > 0
                  ? t('filter.favoritesCount', { n: formatNumber(picked.size, locale) })
                  : t(`filter.${f}`)}
              </PillChip>
            ))}
          </ChipGroup>
          {body}
        </div>
      </div>
    </div>
  );
}

function NameCard({ name, liked, onToggle }: { name: BabyName; liked: boolean; onToggle: () => void }) {
  const t = useTranslations('pregnancyTools.names');
  return (
    <li className="nb-card ptool-name">
      <div className="ptool-name-text">
        <div className="ptool-name-head">
          <h2 className="ptool-name-title">{name.name}</h2>
          <StatusPill tone={name.gender === 'girl' ? 'bloom' : 'data'}>{t(`gender.${name.gender}`)}</StatusPill>
        </div>
        {name.meaning ? <p className="ptool-name-meaning">{name.meaning}</p> : null}
        <p className="ptool-name-origin">{t('origin', { origin: t(`origins.${name.origin}`) })}</p>
      </div>
      <button
        type="button"
        className="ptool-heart"
        aria-pressed={liked}
        aria-label={liked ? t('unlike', { name: name.name }) : t('like', { name: name.name })}
        onClick={onToggle}
        {...pilot(`names.like:${name.code}`)}
      >
        <Icon name="heart" size={22} />
      </button>
    </li>
  );
}
