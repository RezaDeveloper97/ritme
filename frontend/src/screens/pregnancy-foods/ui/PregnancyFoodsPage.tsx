'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { usePlusFree } from '@/entities/plus';
import {
  FOOD_CATEGORIES,
  type FoodCategory,
  type FoodVerdict,
  filterFoods,
  type PregnancyFood,
  usePregnancyFoods,
} from '@/entities/pregnancy-guide';
import { type Locale, useRouter } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot, pilotOption } from '@/shared/pilot';
import {
  ChipGroup,
  EmptyState,
  Icon,
  type IconName,
  InfoNote,
  PillChip,
  PrimaryButton,
  ScreenHeader,
  SearchField,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
  StatusPill,
  type Tone,
} from '@/shared/ui';
import '@/shared/ui/styles/ptool.css';
import { PlusRequiredSheet } from '@/widgets/plus-required-sheet';

/*
 * «این رو بخورم؟» (`/pregnancy/foods`, tool `food_check`, goose 00152): search a food, filter by group, and read a
 * three-level verdict — «بی‌خطر» · «با احتیاط» · «نخور» — with a one-line reason (Mobbin: Yuka's additive list with a
 * coloured risk label at the row's end). Admin content (catalog `pregnancy_foods`, needs_review until the content owner
 * signs it off); general guidance, not medical advice (§11). For Ritme Plus members only (user request, 2026-12-05):
 * a free user sees the Plus offer instead of the list (fails open while the Plus status is unknown).
 */

const VERDICT_LOOK: Record<FoodVerdict, { tone: Tone; icon: IconName }> = {
  safe: { tone: 'success', icon: 'checkCircle' },
  limit: { tone: 'warm', icon: 'warning' },
  avoid: { tone: 'danger', icon: 'x' },
};

export function PregnancyFoodsPage() {
  const t = useTranslations('pregnancyTools.foods');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const query = usePregnancyFoods(locale);
  const [category, setCategory] = useState<FoodCategory | 'all'>('all');
  const [search, setSearch] = useState('');
  const [open, setOpen] = useState<string | null>(null);
  const free = usePlusFree();
  const [offer, setOffer] = useState(false);

  const all = query.data ?? [];
  const present = new Set(all.map((f) => f.category));
  const categories = FOOD_CATEGORIES.filter((c) => present.has(c));
  const list = filterFoods(all, category, search);

  let body;
  if (free) {
    body = (
      <EmptyState
        icon="crown"
        title={t('plusTitle')}
        body={t('plusBody')}
        action={
          <PrimaryButton icon="crown" onClick={() => setOffer(true)} {...pilot('foods.plus')}>
            {t('plusCta')}
          </PrimaryButton>
        }
      />
    );
  } else if (query.isPending) {
    body = (
      <SkeletonGroup label={t('loading')} className="ptool-skel">
        <Skeleton shape="card" />
        <Skeleton shape="card" />
      </SkeletonGroup>
    );
  } else if (query.isError) {
    body = (
      <EmptyState
        icon="apple"
        title={t('loadError')}
        action={
          <PrimaryButton icon="refresh" loading={query.isFetching} onClick={() => void query.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (list.length === 0) {
    body = <EmptyState icon="search" title={t('noResults')} body={t('noResultsBody')} />;
  } else {
    body = (
      <>
        <p className="ptool-count" aria-live="polite">
          {t('count', { c: list.length, n: formatNumber(list.length, locale) })}
        </p>
        <ul className="nb-card ptool-foods">
          {list.map((food) => (
            <FoodRow
              key={food.code}
              food={food}
              open={open === food.code}
              onToggle={() => setOpen((o) => (o === food.code ? null : food.code))}
            />
          ))}
        </ul>
      </>
    );
  }

  return (
    <div className="view ptool-page">
      <SkyLayer />
      <div className="scroll ptool-scroll">
        <ScreenHeader
          title={t('title')}
          subtitle={t('subtitle')}
          onBack={() => router.back('/services')}
          backLabel={t('back')}
        />
        <div className="ptool-body">
          {free ? null : (
            <>
              <SearchField
                value={search}
                onValueChange={setSearch}
                label={t('search')}
                placeholder={t('search')}
                clearLabel={t('clear')}
                {...pilot('foods.search')}
              />
              {categories.length > 1 ? (
                <ChipGroup label={t('filterLabel')} pilot={pilot('foods.category', 'choice')} className="ptool-chips">
                  {(['all', ...categories] as const).map((c) => (
                    <PillChip
                      key={c}
                      pressed={category === c}
                      onPressedChange={() => setCategory(c)}
                      {...pilotOption(c)}
                    >
                      {t(`category.${c}`)}
                    </PillChip>
                  ))}
                </ChipGroup>
              ) : null}
              <div className="ptool-legend" aria-hidden>
                {(['safe', 'limit', 'avoid'] as const).map((v) => (
                  <StatusPill key={v} tone={VERDICT_LOOK[v].tone} icon={VERDICT_LOOK[v].icon}>
                    {t(`verdict.${v}`)}
                  </StatusPill>
                ))}
              </div>
            </>
          )}
          {body}
          <InfoNote className="ptool-note">{t('disclaimer')}</InfoNote>
        </div>
      </div>
      {free ? <PlusRequiredSheet feature="foodCheck" open={offer} onClose={() => setOffer(false)} /> : null}
    </div>
  );
}

function FoodRow({ food, open, onToggle }: { food: PregnancyFood; open: boolean; onToggle: () => void }) {
  const t = useTranslations('pregnancyTools.foods');
  const look = VERDICT_LOOK[food.verdict];
  const panelId = `food-${food.code}`;
  return (
    <li className="ptool-food">
      <button
        type="button"
        className="ptool-food-row"
        aria-expanded={food.body ? open : undefined}
        aria-controls={food.body ? panelId : undefined}
        onClick={food.body ? onToggle : undefined}
        {...pilot(`foods.item:${food.code}`)}
      >
        <span className="ptool-food-title">{food.title}</span>
        <StatusPill tone={look.tone} icon={look.icon}>
          {t(`verdict.${food.verdict}`)}
        </StatusPill>
        {food.body ? <Icon name="chevronDown" size={18} className="ptool-food-chev" /> : null}
      </button>
      {food.body && open ? (
        <p id={panelId} className="ptool-food-body">
          {food.body}
        </p>
      ) : null}
    </li>
  );
}
