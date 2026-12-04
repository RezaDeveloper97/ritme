'use client';

import { clsx } from 'clsx';
import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import {
  CATEGORY_LOOK,
  CategoryDot,
  TODO_CATEGORIES,
  TaskRow,
  filterGroups,
  isFreshBoard,
  opensList,
  useAcceptTodoSuggestion,
  useDismissTodoSuggestion,
  useTodoBoard,
  useToggleTodoTask,
  type TodoFilter,
  type TodoGroup,
  type TodoSuggestion,
  type TodoTask,
} from '@/entities/todo';
import { type Locale } from '@/shared/i18n';
import { formatWeekdayDayMonth, today } from '@/shared/lib/date';
import { openSheet } from '@/shared/sheet';
import { Accordion, Card, EmptyState, HubHeader, Icon, PrimaryButton, Skeleton, SkeletonGroup, SkyLayer } from '@/shared/ui';
import { pilot, pilotOption } from '@/shared/pilot';
import { BottomNav } from '@/widgets/bottom-nav';

import '@/shared/ui/styles/td.css';

const FILTERS: readonly TodoFilter[] = ['all', ...TODO_CATEGORIES];

/**
 * `/todo` — «کارهای من» (redesign 2 of 2026-12-04, after Mobbin's Superlist «Inbox»):
 * an «افزودن کار…» row on top that looks like an empty task (Things / Superlist), then today / tomorrow / later as
 * quiet headings over flat rows. The row and a tap on a task open the same sheet (`?sheet=todo-add`): new tasks
 * preset the active chip's category. A hub: the bottom nav shows («خدمات» tab).
 */
export function TodoPage() {
  const t = useTranslations('todo');
  const locale = useLocale() as Locale;
  const board = useTodoBoard();
  const toggle = useToggleTodoTask();
  const [filter, setFilter] = useState<TodoFilter>('all');

  const onToggle = (task: TodoTask) => toggle.mutate({ id: task.id, done: !task.done });
  const onEdit = (task: TodoTask) => openSheet('todo-add', String(task.id));

  let body;
  if (board.isPending) {
    body = (
      <SkeletonGroup label={t('common.loading')} className="td-body">
        <Skeleton width="short" />
        <Skeleton shape="block" />
        <Skeleton shape="block" />
        <Skeleton shape="block" />
      </SkeletonGroup>
    );
  } else if (board.isError) {
    body = (
      <Card>
        <EmptyState
          icon="warning"
          title={t('common.loadError')}
          action={
            <PrimaryButton icon="refresh" loading={board.isFetching} onClick={() => void board.refetch()}>
              {t('common.retry')}
            </PrimaryButton>
          }
        />
      </Card>
    );
  } else {
    const b = board.data;
    const groups = filterGroups(b.groups, filter);
    const done = filter === 'all' ? b.done : b.done.filter((x) => x.category === filter);
    const empty = groups.every((g) => g.tasks.length === 0);
    const fresh = isFreshBoard(b);
    body = (
      <div className="td-body">
        {b.suggestion ? <SuggestionCard suggestion={b.suggestion} /> : null}
        <button type="button" className="td-addrow" onClick={() => openSheet('todo-add', filter === 'all' ? undefined : filter)} {...pilot('todo.new')}>
          <span className="td-addrow-plus" aria-hidden>
            <Icon name="plus" size={18} strokeWidth={2.6} />
          </span>
          <span className="td-addrow-text">{t('newTaskRow')}</span>
        </button>
        {empty ? (
          <EmptyState
            icon={filter === 'all' ? 'todo' : CATEGORY_LOOK[filter].icon}
            className={clsx('td-empty', `nb-tone-${filter === 'all' ? 'brand' : CATEGORY_LOOK[filter].tone}`)}
            title={t(fresh ? 'empty.freshTitle' : 'empty.allDoneTitle')}
            body={t('empty.newHint')}
          />
        ) : (
          groups.map((g) => (g.tasks.length ? <GroupSection key={g.key} group={g} onToggle={onToggle} onEdit={onEdit} /> : null))
        )}
        {done.length ? (
          <Accordion
            title={t('doneSection', { count: done.length })}
            icon="checkCircle"
            tone="success"
            className="td-done-acc"
            pilot={pilot('todo.done-section')}
          >
            <ul className="td-rows">
              {done.map((task) => (
                <TaskRow
                  key={task.id}
                  task={task}
                  group="done"
                  onToggle={onToggle}
                  href={opensList(task) ? `/todo/lists/${task.id}` : undefined}
                  onEdit={onEdit}
                />
              ))}
            </ul>
          </Accordion>
        ) : null}
      </div>
    );
  }

  return (
    <div className="view td-screen">
      <SkyLayer />
      <div className="scroll td-scroll">
        <HubHeader date={formatWeekdayDayMonth(today(), locale)} greeting={t('title')} className="td-hub" />
        <div className="td-chips" role="group" aria-label={t('filters.label')} {...pilot('todo.filter', 'choice')}>
          {FILTERS.map((f) => (
            <button
              key={f}
              type="button"
              aria-pressed={filter === f}
              {...pilotOption(f)}
              className={clsx('td-chip', `nb-tone-${f === 'all' ? 'brand' : CATEGORY_LOOK[f].tone}`)}
              onClick={() => setFilter(f)}
            >
              {f === 'all' ? null : <CategoryDot category={f} />}
              {f === 'all' ? t('filters.all') : t(`categories.${f}`)}
            </button>
          ))}
        </div>
        {body}
      </div>
      <BottomNav />
    </div>
  );
}

/** A group: a quiet heading («امروز», «فردا», «بعداً») over flat rows (Superlist «Inbox»). */
function GroupSection({ group, onToggle, onEdit }: { group: TodoGroup; onToggle: (t: TodoTask) => void; onEdit: (t: TodoTask) => void }) {
  const t = useTranslations('todo');
  const id = `td-g-${group.key}`;
  return (
    <section className={clsx('td-group', `is-${group.key}`)} aria-labelledby={id}>
      <h2 id={id} className="td-group-title">
        {t(`groups.${group.key}`)}
      </h2>
      <ul className="td-rows">
        {group.tasks.map((task) => (
          <TaskRow
            key={task.id}
            task={task}
            group={group.key}
            onToggle={onToggle}
            href={opensList(task) ? `/todo/lists/${task.id}` : undefined}
            onEdit={onEdit}
          />
        ))}
      </ul>
    </section>
  );
}

/** «پریودت ۵ روز دیگر است؛ «خرید نوار بهداشتی» را اضافه کنم؟ · افزودن» — admin copy, plain text. */
function SuggestionCard({ suggestion }: { suggestion: TodoSuggestion }) {
  const t = useTranslations('todo');
  const accept = useAcceptTodoSuggestion();
  const dismiss = useDismissTodoSuggestion();
  return (
    <aside className="td-suggest" aria-label={t('suggestion.label')}>
      <Icon name="sparkle" size={18} className="td-suggest-icon" />
      <p className="td-suggest-text">{suggestion.prompt}</p>
      <button
        type="button"
        className="td-suggest-add"
        onClick={() => accept.mutate(suggestion.key)}
        {...pilot('todo.suggest-add')}
        disabled={accept.isPending}
        aria-busy={accept.isPending || undefined}
      >
        {suggestion.action}
      </button>
      <button
        type="button"
        className="td-suggest-x"
        aria-label={t('suggestion.dismiss')}
        onClick={() => dismiss.mutate(suggestion.key)}
        {...pilot('todo.suggest-dismiss')}
        disabled={dismiss.isPending}
      >
        <Icon name="x" size={16} />
      </button>
      {accept.isError ? (
        <p className="td-suggest-err" role="alert">
          {t('suggestion.error')}
        </p>
      ) : null}
    </aside>
  );
}
