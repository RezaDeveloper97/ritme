'use client';

import { clsx } from 'clsx';
import { useLocale, useTranslations } from 'next-intl';
import { useState } from 'react';

import { useSmsReminderAllowed } from '@/features/sms-reminder';
import { findEntitlement, PLUS_SMS_REMINDERS, usePlusStatus } from '@/entities/plus';

import {
  CATEGORY_LOOK,
  CategoryDot,
  TODO_CATEGORIES,
  TaskRow,
  filterGroups,
  groupsProgress,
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
import { Link, type Locale } from '@/shared/i18n';
import { formatNumber, formatWeekdayDayMonth, today } from '@/shared/lib/date';
import { openSheet } from '@/shared/sheet';
import {
  Accordion,
  Card,
  EmptyState,
  HubHeader,
  Icon,
  PrimaryButton,
  ProgressRing,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
} from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';
import { pilot, pilotOption } from '@/shared/pilot';
import { BottomNav } from '@/widgets/bottom-nav';
import '@/shared/ui/styles/td.css';

const FILTERS: readonly TodoFilter[] = ['all', ...TODO_CATEGORIES];

/** The glyph of each board group's heading (Attio-style sections). */
const GROUP_ICON = { today: 'sun', tomorrow: 'calendar', later: 'clock' } as const;

/** The add sheet; `arg` = a preset category (from the active chip) or a task id to edit. */
function openAdd(arg?: string) {
  openSheet('todo-add', arg);
}

/**
 * `/todo` — «کارهای من» (nbl_/nbd_Todo_Home, Todo_Empty; redesign 2026-12-04 from Mobbin references — Liven's
 * «۳ از ۴ انجام شد» progress, Asana's three stat cells, Attio's counted sections, Amie's trailing time chip): the
 * summary card (today's ring + today / overdue / done), the «یادآور پیامکی» Ritme Plus strip, category chips with
 * counts, the cycle suggestion, today / tomorrow / later groups as cards (a ticked task stays struck through in its
 * group), the recently done and the «کار جدید» CTA. A hub: the bottom nav shows («من» tab).
 */
export function TodoPage() {
  const t = useTranslations('todo');
  const locale = useLocale() as Locale;
  const board = useTodoBoard();
  const toggle = useToggleTodoTask();
  const [filter, setFilter] = useState<TodoFilter>('all');

  const onToggle = (task: TodoTask) => toggle.mutate({ id: task.id, done: !task.done });
  const counts = board.data ? openCounts(board.data.groups) : null;
  const onEdit = (task: TodoTask) => openAdd(String(task.id));

  let body;
  if (board.isPending) {
    body = (
      <SkeletonGroup label={t('common.loading')} className="td-body">
        <Skeleton shape="block" className="td-skel-suggest" />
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
    const progress = groupsProgress(groups);
    const done = filter === 'all' ? b.done : b.done.filter((x) => x.category === filter);
    const empty = groups.every((g) => g.tasks.length === 0);
    const fresh = isFreshBoard(b);
    body = (
      <div className="td-body">
        {fresh ? null : <SummaryCard groups={groups} done={done.length} progress={progress} />}
        {fresh ? null : <SmsStrip tasks={b.groups.flatMap((g) => g.tasks)} />}
        {b.suggestion ? <SuggestionCard suggestion={b.suggestion} /> : null}
        {empty ? (
          <EmptyState
            icon={filter === 'all' ? 'todo' : CATEGORY_LOOK[filter].icon}
            className={clsx('td-empty', `nb-tone-${filter === 'all' ? 'brand' : CATEGORY_LOOK[filter].tone}`)}
            title={t(fresh ? 'empty.freshTitle' : 'empty.allDoneTitle')}
            body={fresh ? t('empty.freshBody') : undefined}
            action={
              <PrimaryButton icon="plus" onClick={() => openAdd(filter === 'all' ? undefined : filter)} {...pilot('todo.new')}>
                {t('newTask')}
              </PrimaryButton>
            }
          />
        ) : (
          <>
            {groups.map((g) => (g.tasks.length ? <GroupSection key={g.key} group={g} onToggle={onToggle} onEdit={onEdit} /> : null))}
            <PrimaryButton icon="plus" className="td-cta" onClick={() => openAdd(filter === 'all' ? undefined : filter)} {...pilot('todo.new')}>
              {t('newTask')}
            </PrimaryButton>
          </>
        )}
        {done.length ? (
          <Accordion
            title={t('doneSection', { count: done.length })}
            icon="checkCircle"
            tone="success"
            className="td-done-acc"
            pilot={pilot('todo.done-section')}
          >
            <ul className="td-rows td-card">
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
              {f === 'all' ? <span className="td-dot nb-tone-brand" aria-hidden /> : <CategoryDot category={f} />}
              {f === 'all' ? t('filters.all') : t(`categories.${f}`)}
              {counts && counts[f] ? <span className="td-chip-count">{formatNumber(counts[f], locale)}</span> : null}
            </button>
          ))}
        </div>
        {body}
      </div>
      <BottomNav />
    </div>
  );
}

/** Open tasks per chip («همه» included), for the chip badges. */
function openCounts(groups: readonly TodoGroup[]): Record<TodoFilter, number> {
  const out = { all: 0, shopping: 0, work: 0, personal: 0, health: 0 } satisfies Record<TodoFilter, number>;
  for (const g of groups) {
    for (const task of g.tasks) {
      if (task.done) continue;
      out.all += 1;
      out[task.category] += 1;
    }
  }
  return out;
}

/**
 * The summary card (Liven «3 of 4 completed» + Asana's Completed / Overdue / Due cells): today's ring and headline,
 * and three stat cells — open today, overdue, done in the last 30 days. Numbers only; nothing is tappable.
 */
function SummaryCard({
  groups,
  done,
  progress,
}: {
  groups: readonly TodoGroup[];
  done: number;
  progress: { done: number; total: number };
}) {
  const t = useTranslations('todo');
  const locale = useLocale() as Locale;
  const todayTasks = groups.find((g) => g.key === 'today')?.tasks ?? [];
  const todayDone = todayTasks.filter((x) => x.done).length;
  const overdue = groups.reduce((n, g) => n + g.tasks.filter((x) => x.overdue && !x.done).length, 0);
  const left = todayTasks.length - todayDone;
  const stats = [
    { key: 'today', value: left, tone: 'brand' },
    { key: 'overdue', value: overdue, tone: overdue ? 'danger' : 'neutral' },
    { key: 'done', value: done + progress.done, tone: 'success' },
  ] as const;
  return (
    <section className="td-sum" aria-label={t('summary.label')}>
      <div className="td-sum-top">
        <ProgressRing
          value={todayTasks.length ? todayDone / todayTasks.length : 0}
          size={64}
          thickness={7}
          label={t('progress', { done: todayDone, total: todayTasks.length })}
          className="td-ring"
        >
          <span className="td-ring-text">{t('progressShort', { done: todayDone, total: todayTasks.length })}</span>
        </ProgressRing>
        <div className="td-sum-text">
          <p className="td-sum-title">
            {todayTasks.length ? t('summary.headline', { done: todayDone, total: todayTasks.length }) : t('summary.headlineEmpty')}
          </p>
          {todayTasks.length ? <p className="td-sum-sub">{t('summary.sub', { left })}</p> : null}
        </div>
      </div>
      <dl className="td-stats">
        {stats.map((s) => (
          <div key={s.key} className={clsx('td-stat', `nb-tone-${s.tone}`)}>
            <dt className="td-stat-label">{t(`summary.${s.key}`)}</dt>
            <dd className="td-stat-value">{formatNumber(s.value, locale)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/**
 * «یادآور پیامکی» — the Ritme Plus strip of the board. Free users see what Plus adds and a link to the paywall; a
 * subscriber sees how many open tasks are texted. Nothing until the entitlement is known (no flash of the promo).
 */
function SmsStrip({ tasks }: { tasks: readonly TodoTask[] }) {
  const t = useTranslations('todo.sms');
  const known = findEntitlement(usePlusStatus().data, PLUS_SMS_REMINDERS) !== undefined;
  const allowed = useSmsReminderAllowed();
  if (!known) return null;
  if (!allowed) {
    return (
      <Link href="/plus" className="td-sms is-promo" {...pilot('todo.sms-promo')}>
        <span className="td-sms-icon" aria-hidden>
          <Icon name="chat" size={22} />
        </span>
        <span className="td-sms-text">
          <span className="td-sms-title">
            {t('promoTitle')}
            <PlusBadge label={t('plus')} />
          </span>
          <span className="td-sms-body">{t('promoBody')}</span>
        </span>
        <Icon name="chevronLeft" size={18} className="td-sms-chev" />
      </Link>
    );
  }
  const count = tasks.filter((x) => x.sms && !x.done).length;
  return (
    <aside className="td-sms is-active" aria-label={t('activeTitle')}>
      <span className="td-sms-icon" aria-hidden>
        <Icon name="chat" size={22} />
      </span>
      <span className="td-sms-text">
        <span className="td-sms-title">
          {t('activeTitle')}
          <PlusBadge label={t('plus')} />
        </span>
        <span className="td-sms-body">{t('activeBody', { count })}</span>
      </span>
    </aside>
  );
}

function GroupSection({ group, onToggle, onEdit }: { group: TodoGroup; onToggle: (t: TodoTask) => void; onEdit: (t: TodoTask) => void }) {
  const t = useTranslations('todo');
  const locale = useLocale() as Locale;
  const id = `td-g-${group.key}`;
  return (
    <section className={clsx('td-group', `is-${group.key}`)} aria-labelledby={id}>
      <div className="td-group-head">
        <span className="td-group-icon" aria-hidden>
          <Icon name={GROUP_ICON[group.key]} size={16} />
        </span>
        <h2 id={id} className="td-group-title">
          {t(`groups.${group.key}`)}
        </h2>
        <span className="td-group-count" aria-label={t('count', { count: group.tasks.length })}>
          {formatNumber(group.tasks.length, locale)}
        </span>
      </div>
      <ul className="td-rows td-card">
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
