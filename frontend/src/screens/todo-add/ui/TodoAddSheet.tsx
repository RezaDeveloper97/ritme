'use client';

import { clsx } from 'clsx';
import { useLocale, useTranslations } from 'next-intl';
import { type FormEvent, useId, useState } from 'react';

import { findEntitlement, PLUS_SMS_REMINDERS, usePlusStatus } from '@/entities/plus';

import {
  CATEGORY_LOOK,
  TODO_CATEGORIES,
  TODO_LIMITS,
  todoFieldErrors,
  useCreateTodoTask,
  useDeleteTodoTask,
  useTodoBoard,
  useTodoTask,
  useUpdateTodoTask,
  type TodoCategory,
  type TodoTask,
  type TodoTaskInput,
} from '@/entities/todo';
import { Link, type Locale } from '@/shared/i18n';
import { addDays, formatDayMonth, fromApiDate, partsToDate, toApiDate, toParts, today } from '@/shared/lib/date';
import { AppSheet, closeSheet, type SheetContentProps } from '@/shared/sheet';
import { CalendarPicker, Icon, PrimaryButton, SecondaryButton, Skeleton, SkeletonGroup, Switch } from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';
import { pilot, pilotOption } from '@/shared/pilot';

import { parseTodoAddArg } from '../model/arg';
import '@/shared/ui/styles/td.css';

/** Visually hidden: the sheet opens on the title input (nbl_Todo_Add has no heading); it still names the dialog. */
export function TodoAddTitle({ arg }: SheetContentProps) {
  const t = useTranslations('todo');
  const target = parseTodoAddArg(arg);
  return <span className="sr-only">{t(target.taskId ? 'add.editTitle' : 'add.title')}</span>;
}

/**
 * `?sheet=todo-add` (redesign 2 of 2026-12-04): everything on show, nothing to unfold — title and note, «کی؟»
 * (امروز · فردا · تاریخ), a time row (a first time turns the reminder on), the reminder switch, «یادآور پیامکی»
 * (Ritme Plus), the category and a full «ذخیره». Quick adds happen in the board's composer; this sheet edits.
 * `arg` = a category to preset (the board's active chip) or a task id to edit.
 */
export function TodoAddSheet({ arg }: SheetContentProps) {
  const t = useTranslations('todo');
  const target = parseTodoAddArg(arg);
  const existing = useTodoTask(target.taskId);
  if (target.taskId) {
    if (existing.isPending) {
      return (
        <SkeletonGroup label={t('common.loading')} className="td-form">
          <Skeleton width="medium" />
          <Skeleton width="short" />
          <Skeleton shape="block" />
        </SkeletonGroup>
      );
    }
    if (existing.isError) {
      return (
        <p className="td-error" role="alert">
          {t('add.notFound')}
        </p>
      );
    }
    return <TaskForm key={existing.data.task.id} task={existing.data.task} />;
  }
  return <TaskForm category={target.category ?? 'personal'} />;
}

function initial(task: TodoTask | undefined, category: TodoCategory): TodoTaskInput {
  if (task) {
    return {
      title: task.title,
      note: task.note,
      category: task.category,
      dueDate: task.dueDate,
      dueTime: task.dueTime,
      remind: task.remind,
      sms: task.sms,
    };
  }
  return { title: '', note: null, category, dueDate: toApiDate(today()), dueTime: null, remind: false, sms: false };
}

function TaskForm({ task, category = 'personal' }: { task?: TodoTask; category?: TodoCategory }) {
  const t = useTranslations('todo');
  const locale = useLocale() as Locale;
  const board = useTodoBoard();
  const create = useCreateTodoTask();
  const update = useUpdateTodoTask();
  const del = useDeleteTodoTask();
  const [form, setForm] = useState<TodoTaskInput>(() => initial(task, category));
  const [calOpen, setCalOpen] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [hint, setHint] = useState<string | null>(null);

  const todayIso = toApiDate(today());
  const tomorrowIso = toApiDate(addDays(today(), 1));
  const custom = form.dueDate !== null && form.dueDate !== todayIso && form.dueDate !== tomorrowIso;
  const saving = create.isPending || update.isPending;
  const err = create.error ?? update.error;
  const errors = err ? todoFieldErrors(err) : {};
  const errText = err ? (Object.values(errors)[0] ?? t('common.saveError')) : null;
  const look = CATEGORY_LOOK[form.category];

  const set = (patch: Partial<TodoTaskInput>) => {
    setHint(null);
    setForm((f) => {
      const next = { ...f, ...patch };
      // A reminder needs a date and a time (server rule): drop it when either goes.
      if (next.remind && (!next.dueDate || !next.dueTime)) next.remind = false;
      // The SMS is a copy of the reminder (server rule): it goes with it.
      if (!next.remind) next.sms = false;
      return next;
    });
  };
  const toggleDate = (iso: string) => set({ dueDate: form.dueDate === iso ? null : iso });

  const remindId = useId();
  const toggleRemind = (next: boolean) => {
    if (next && (!form.dueDate || !form.dueTime)) {
      setHint(t('add.remindNeedsTime'));
      return;
    }
    set({ remind: next });
  };

  // «یادآور پیامکی» on also switches the reminder on when the task has a date and a time.
  const toggleSms = (next: boolean) => {
    if (next && !form.remind) {
      if (!form.dueDate || !form.dueTime) {
        setHint(t('sms.needsRemind'));
        return;
      }
      set({ remind: true, sms: true });
      return;
    }
    set({ sms: next });
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!form.title.trim() || saving) return;
    const done = { onSuccess: () => closeSheet() };
    if (task) update.mutate({ id: task.id, input: form }, done);
    else create.mutate(form, done);
  };

  return (
    <form className="td-form" onSubmit={submit} noValidate>
      <div className="td-form-title">
        <span className={clsx('td-check-box is-static', `nb-tone-${look.tone}`)} aria-hidden />
        <label className="sr-only" htmlFor="td-title">
          {t('add.titleLabel')}
        </label>
        <input
          id="td-title"
          className="td-title-input"
          value={form.title}
          maxLength={TODO_LIMITS.title}
          placeholder={t('add.titlePlaceholder')}
          onChange={(e) => set({ title: e.target.value })}
           
          autoFocus={!task}
          aria-invalid={errors.title ? true : undefined}
          enterKeyHint="done"
          {...pilot('tdadd.title', 'text')}
        />
      </div>
      <label className="sr-only" htmlFor="td-note">
        {t('add.note')}
      </label>
      <input
        id="td-note"
        className="td-note-input"
        value={form.note ?? ''}
        maxLength={TODO_LIMITS.note}
        placeholder={t('add.note')}
        onChange={(e) => set({ note: e.target.value || null })}
        {...pilot('tdadd.note', 'text')}
      />

      <div className="td-field">
        <span className="td-field-label">{t('add.dateGroup')}</span>
        <div className="td-form-chips" role="group" aria-label={t('add.dateGroup')}>
          <button type="button" className="td-fchip nb-tone-brand" aria-pressed={form.dueDate === todayIso} onClick={() => toggleDate(todayIso)} {...pilot('tdadd.today')}>
            {t('add.today')}
          </button>
          <button type="button" className="td-fchip nb-tone-brand" aria-pressed={form.dueDate === tomorrowIso} onClick={() => toggleDate(tomorrowIso)} {...pilot('tdadd.tomorrow')}>
            {t('add.tomorrow')}
          </button>
          <button type="button" className="td-fchip nb-tone-brand" aria-pressed={custom} onClick={() => setCalOpen(true)} {...pilot('tdadd.date')}>
            <Icon name="calendar" size={15} />
            {custom && form.dueDate ? formatDayMonth(fromApiDate(form.dueDate), locale) : t('add.pickDate')}
          </button>
        </div>
      </div>

      <div className="td-setting">
        <Icon name="clock" size={18} className="td-setting-ic" />
        <label className="td-setting-text" htmlFor="td-time">
          {t('add.timeLabel')}
        </label>
        <input
          id="td-time"
          className="td-time-input"
          type="time"
          dir="ltr"
          value={form.dueTime ?? ''}
          onChange={(e) => {
            const next = e.target.value || null;
            // A first time is asking to be reminded (like the board's composer); clearing it drops the reminder.
            set({ dueTime: next, remind: next !== null && form.dueDate !== null && (form.dueTime ? form.remind : true) });
          }}
          {...pilot('tdadd.time', 'text')}
        />
      </div>

      <div className="td-setting">
        <Icon name="bell" size={18} className="td-setting-ic" />
        <span className="td-setting-text" id={remindId}>
          {t('add.remind')}
        </span>
        <Switch compact checked={form.remind} labelledBy={remindId} onCheckedChange={toggleRemind} pilot={pilot('tdadd.remind')} />
      </div>

      <SmsRow checked={form.sms} onCheckedChange={toggleSms} />

      <div className="td-field">
        <span className="td-field-label">{t('add.categoryGroup')}</span>
        <div className="td-form-chips" role="group" aria-label={t('add.categoryGroup')} {...pilot('tdadd.category', 'choice')}>
          {TODO_CATEGORIES.map((c) => (
            <button
              key={c}
              type="button"
              className={clsx('td-fchip', `nb-tone-${CATEGORY_LOOK[c].tone}`)}
              aria-pressed={form.category === c}
              {...pilotOption(c)}
              onClick={() => set({ category: c })}
            >
              <Icon name={CATEGORY_LOOK[c].icon} size={15} />
              {t(`categories.${c}`)}
            </button>
          ))}
        </div>
      </div>

      {hint ? (
        <p className="td-hint" role="status">
          {hint}
        </p>
      ) : null}
      {form.remind && board.data && !board.data.remindersEnabled ? <p className="td-hint">{t('add.remindOff')}</p> : null}
      {errText ? (
        <p className="td-error" role="alert">
          {errText}
        </p>
      ) : null}

      <div className="td-form-foot">
        {task ? (
          confirmDelete ? (
            <div className="td-form-del">
              <span className="td-menu-q">{t('add.deleteConfirm')}</span>
              <SecondaryButton
                variant="text"
                block={false}
                className="td-danger-text"
                loading={del.isPending}
                onClick={() => del.mutate(task.id, { onSuccess: () => closeSheet() })}
              >
                {t('add.confirmDelete')}
              </SecondaryButton>
              <SecondaryButton variant="text" block={false} onClick={() => setConfirmDelete(false)}>
                {t('common.cancel')}
              </SecondaryButton>
            </div>
          ) : (
            <SecondaryButton variant="text" block={false} icon="trash" className="td-danger-text" onClick={() => setConfirmDelete(true)}>
              {t('add.delete')}
            </SecondaryButton>
          )
        ) : (
          <span />
        )}
        <PrimaryButton type="submit" block={false} className="td-save" icon="check" disabled={!form.title.trim() || saving} loading={saving} {...pilot('tdadd.save')}>
          {t('add.save')}
        </PrimaryButton>
      </div>

      <AppSheet open={calOpen} onClose={() => setCalOpen(false)} size="half" title={t('add.calendarTitle')}>
        <div className="td-cal">
          <CalendarPicker
            pilot={pilot('tdadd.calendar', 'calendar')}
            value={form.dueDate ? toParts(fromApiDate(form.dueDate), locale) : null}
            onSelect={(p) => {
              set({ dueDate: toApiDate(partsToDate(p, locale)) });
              setCalOpen(false);
            }}
          />
          <PrimaryButton
            {...pilot('tdadd.clear-date')}
            className="td-cal-clear"
            onClick={() => {
              set({ dueDate: null });
              setCalOpen(false);
            }}
          >
            {t('add.clearDate')}
          </PrimaryButton>
        </div>
      </AppSheet>
    </form>
  );
}

/**
 * «یادآور پیامکی» (Ritme Plus, entitlement `plus.sms_reminders`): a switch for a subscriber — the task's reminder is
 * then texted on top of the notification — and a link to the paywall for everyone else. Nothing until the
 * entitlement is known, so the form never offers a switch it would have to take back.
 */
function SmsRow({ checked, onCheckedChange }: { checked: boolean; onCheckedChange: (next: boolean) => void }) {
  const t = useTranslations('todo.sms');
  const titleId = useId();
  const hintId = useId();
  const sms = findEntitlement(usePlusStatus().data, PLUS_SMS_REMINDERS);
  if (!sms) return null;
  const icon = (
    <span className="td-sms-icon" aria-hidden>
      <Icon name="chat" size={18} />
    </span>
  );
  if (!sms.allowed) {
    return (
      <Link href="/plus" className="td-sms-row is-locked">
        {icon}
        <span className="td-sms-text">
          <span className="td-sms-title">{t('title')}</span>
          <span className="td-sms-body">{t('lockedHint')}</span>
        </span>
        <PlusBadge label={t('plus')} />
      </Link>
    );
  }
  return (
    <div className={clsx('td-sms-row', !checked && 'is-off')}>
      {icon}
      <span className="td-sms-text">
        <span className="td-sms-title" id={titleId}>
          {t('title')}
          <PlusBadge label={t('plus')} />
        </span>
        <span className="td-sms-body" id={hintId}>
          {t('hint')}
        </span>
      </span>
      <Switch
        compact
        checked={checked}
        labelledBy={titleId}
        describedBy={hintId}
        onCheckedChange={onCheckedChange}
        pilot={pilot('tdadd.sms')}
      />
    </div>
  );
}
