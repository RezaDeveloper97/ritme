'use client';

import { useTranslations } from 'next-intl';
import { useRouter } from 'next/navigation';
import { useState } from 'react';

import { fieldError, fieldErrorsOf } from '@/shared/api';
import { useLocalized } from '@/shared/i18n';
import { blankToNull, toIntOrNull } from '@/shared/lib';
import {
  CheckboxGrid,
  FormPage,
  LoadGate,
  PageHeader,
  Switch,
  TextInput,
  toast,
  TranslatableField,
  useNotifyError,
  type Translations,
} from '@/shared/ui';

import { challengesApi, type Challenge, type ChallengeOptions } from '../api/challenges';
import { CONDITION_GROUPS, toDraft, toPayload, withStored, type ConditionGroup } from '../lib/conditions';
import { useConditionLabel } from './condition-labels';

/** /challenges/new and /challenges/:id — one «پیشنهاد امروز» and who it is for. */
export function ChallengeFormScreen({ id }: { id: number | null }) {
  const t = useTranslations('challenges');
  const detail = challengesApi.useDetail(id);
  const options = challengesApi.useOptions();
  return (
    <LoadGate
      queries={[detail, options]}
      header={<PageHeader title={id === null ? t('new') : t('edit')} backHref="/challenges" backLabel={t('backToList')} />}
    >
      {() => (options.data ? <ChallengeForm id={id} row={detail.data?.challenge ?? null} options={options.data} /> : null)}
    </LoadGate>
  );
}

function ChallengeForm({ id, row, options }: { id: number | null; row: Challenge | null; options: ChallengeOptions }) {
  const t = useTranslations('challenges');
  const tc = useTranslations('crud');
  const router = useRouter();
  const localize = useLocalized();
  const notifyError = useNotifyError();
  const label = useConditionLabel();
  const save = challengesApi.useSave(id);

  const [title, setTitle] = useState<Translations>(row?.title ?? {});
  const [description, setDescription] = useState<Translations>(row?.description ?? {});
  const [category, setCategory] = useState(row?.category ?? '');
  const [sortOrder, setSortOrder] = useState(String(row?.sort_order ?? 0));
  const [active, setActive] = useState(row?.is_active ?? true);
  const [conditions, setConditions] = useState(() => toDraft(row?.conditions));
  const errors = fieldErrorsOf(save.error);
  const err = (name: string) => fieldError(save.error, name);
  /** `conditions.modes` or the first `conditions.modes.N` message (admin 422 bag). */
  const groupError = (g: ConditionGroup) =>
    err(`conditions.${g}`) ?? Object.entries(errors ?? {}).find(([k]) => k.startsWith(`conditions.${g}.`))?.[1][0];

  const submit = () =>
    save.mutate(
      {
        title,
        description,
        category: blankToNull(category),
        sort_order: toIntOrNull(sortOrder) ?? 0,
        is_active: active,
        conditions: toPayload(conditions),
      },
      {
        onSuccess: () => {
          toast.success(id === null ? tc('created') : tc('saved'));
          router.push('/challenges');
        },
        onError: notifyError,
      },
    );

  return (
    <FormPage
      title={id === null ? t('new') : localize(row?.title) || t('edit')}
      backHref="/challenges"
      backLabel={t('backToList')}
      onSubmit={submit}
      submitLabel={id === null ? tc('create') : tc('saveChanges')}
      saving={save.isPending}
    >
      <p className="field-hint m-0">{t('formHint')}</p>
      <TranslatableField name="title" label={t('titleField')} value={title} onChange={setTitle} required maxLength={255} errors={errors} />
      <TranslatableField name="description" label={t('description')} value={description} onChange={setDescription} kind="textarea" errors={errors} />
      <div className="form-grid">
        <TextInput
          label={tc('category')}
          value={category}
          onChange={(e) => setCategory(e.target.value)}
          maxLength={255}
          list="challenge-categories"
          error={err('category')}
        />
        <TextInput
          label={tc('sortOrder')}
          hint={tc('sortOrderHint')}
          type="number"
          value={sortOrder}
          onChange={(e) => setSortOrder(e.target.value)}
          error={err('sort_order')}
        />
        <Switch label={tc('isActive')} checked={active} onChange={setActive} />
      </div>
      <datalist id="challenge-categories">
        {options.categories.map((c) => (
          <option key={c} value={c} />
        ))}
      </datalist>
      <fieldset className="field m-0 min-w-0 border-0 p-0">
        <legend className="field-label mb-1.5 p-0">{t('conditions.title')}</legend>
        <span className="field-hint mb-2 block">{t('conditions.hint')}</span>
        {err('conditions') ? <span className="field-error" role="alert">{err('conditions')}</span> : null}
        <div className="flex flex-col gap-4">
          {CONDITION_GROUPS.map((g) => (
            <CheckboxGrid
              key={g}
              label={t(`conditions.groups.${g}`)}
              hint={t('conditions.emptyMeansAll')}
              options={withStored(options[g], conditions[g]).map((code) => ({ value: code, label: label(g, code) }))}
              value={conditions[g]}
              onChange={(next) => setConditions((c) => ({ ...c, [g]: next }))}
              error={groupError(g)}
            />
          ))}
        </div>
      </fieldset>
    </FormPage>
  );
}
