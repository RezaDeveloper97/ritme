'use client';

import { useLocale, useTranslations } from 'next-intl';

import { useModuleEnabled } from '@/entities/app-module';
import { BAG_LISTS, type BagItem, type BagList, useBirthBagItems, usePicks } from '@/entities/pregnancy-guide';
import { useCurrentUser } from '@/entities/user';
import { type Locale, useRouter } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';
import { pilot } from '@/shared/pilot';
import {
  Card,
  Checkbox,
  EmptyState,
  InfoNote,
  ListGroup,
  ListRow,
  PrimaryButton,
  ProgressBar,
  ScreenHeader,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
} from '@/shared/ui';
import '@/shared/ui/styles/ptool.css';

/*
 * «ساک بیمارستان و سیسمونی» (`/pregnancy/hospital-bag`, tool `birth_bag`, goose 00152). The bag is a checklist in four
 * groups (مدارک · مادر · نوزاد · همراه) with an overall progress card and a «x از y» count per group (Mobbin: Trip.com
 * packing list, Target registry checklist). The ticks stay on this device (entities/pregnancy-guide picks), keyed by
 * the account. The layette list («سیسمونی») already lives in the shop (`/shop/checklist`, CB-SHOP-09, with
 * have / in-cart states and family sharing), so this screen links to it instead of keeping a second copy.
 */
export function HospitalBagPage() {
  const t = useTranslations('pregnancyTools.bag');
  const router = useRouter();
  const locale = useLocale() as Locale;
  const query = useBirthBagItems(locale);
  const userId = useCurrentUser().data?.id ?? null;
  const { picked, toggle } = usePicks(userId, 'bag');
  const shopOn = useModuleEnabled('shop');
  const n = (v: number) => formatNumber(v, locale);

  const items = query.data ?? [];
  const packed = items.filter((i) => picked.has(i.code)).length;

  let body;
  if (query.isPending) {
    body = (
      <SkeletonGroup label={t('loading')} className="ptool-skel">
        <Skeleton shape="card" />
        <Skeleton shape="card" />
      </SkeletonGroup>
    );
  } else if (query.isError || items.length === 0) {
    body = (
      <EmptyState
        icon="bag"
        title={t('loadError')}
        action={
          <PrimaryButton icon="refresh" loading={query.isFetching} onClick={() => void query.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else {
    body = (
      <>
        <Card className="ptool-bag-head">
          <ProgressBar
            value={packed}
            max={items.length}
            label={t('progress')}
            valueLabel={t('progressValue', { n: n(packed), total: n(items.length) })}
            tone={packed === items.length ? 'success' : 'brand'}
          />
          <p className="ptool-bag-lead">{packed === items.length ? t('allPacked') : t('lead')}</p>
        </Card>
        {BAG_LISTS.map((list) => (
          <BagGroup
            key={list}
            list={list}
            items={items.filter((i) => i.list === list)}
            picked={picked}
            onToggle={toggle}
          />
        ))}
      </>
    );
  }

  return (
    <div className="view ptool-page">
      <SkyLayer />
      <div className="scroll ptool-scroll">
        <ScreenHeader title={t('title')} subtitle={t('subtitle')} onBack={() => router.back('/services')} backLabel={t('back')} />
        <div className="ptool-body">
          {body}
          {shopOn ? (
            <ListGroup>
              <ListRow
                icon="box"
                iconTone="bloom"
                title={t('layette')}
                description={t('layetteBody')}
                onClick={() => router.push('/shop/checklist')}
                pilot={pilot('bag.layette')}
              />
            </ListGroup>
          ) : null}
          <InfoNote icon="lock" className="ptool-note">
            {t('private')}
          </InfoNote>
        </div>
      </div>
    </div>
  );
}

function BagGroup({
  list,
  items,
  picked,
  onToggle,
}: {
  list: BagList;
  items: BagItem[];
  picked: ReadonlySet<string>;
  onToggle: (code: string) => void;
}) {
  const t = useTranslations('pregnancyTools.bag');
  const locale = useLocale() as Locale;
  if (items.length === 0) return null;
  const done = items.filter((i) => picked.has(i.code)).length;
  const headId = `bag-${list}`;
  return (
    <Card as="section" className="ptool-bag-group" aria-labelledby={headId}>
      <div className="ptool-bag-group-head">
        <h2 id={headId} className="ptool-bag-group-title">
          {t(`lists.${list}`)}
        </h2>
        <span className={done === items.length ? 'ptool-bag-group-count is-done' : 'ptool-bag-group-count'}>
          {t('progressValue', { n: formatNumber(done, locale), total: formatNumber(items.length, locale) })}
        </span>
      </div>
      {items.map((item) => (
        <Checkbox
          key={item.code}
          checked={picked.has(item.code)}
          onCheckedChange={() => onToggle(item.code)}
          label={item.title}
          pilot={pilot(`bag.item:${item.code}`)}
        />
      ))}
    </Card>
  );
}
