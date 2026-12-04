'use client';

import { clsx } from 'clsx';
import { useTranslations } from 'next-intl';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { findEntitlement, PLUS_SMS_REMINDERS, usePlusStatus } from '@/entities/plus';
import { TODO_LIMITS, todoFieldErrors, useCreateTodoTask, type TodoCategory } from '@/entities/todo';
import { Link } from '@/shared/i18n';
import { addDays, toApiDate, today } from '@/shared/lib/date';
import { Icon } from '@/shared/ui';
import { PlusBadge } from '@/shared/ui/plus-gate';
import { pilot, pilotOption } from '@/shared/pilot';

/** When the new task is due: the three pills of the composer. */
const WHEN = ['today', 'tomorrow', 'none'] as const;
type When = (typeof WHEN)[number];

/**
 * The composer docked over the bottom nav (Mobbin: Superlist «New task», Evernote «Enter task» + «Due today / Due
 * tomorrow», ChatGPT's bottom input). Type a title and press Enter: the task is added for today in `category` (the
 * board's chip) and the field stays open for the next one. While the field is in use, one row of optional pills sits
 * over it — today / tomorrow / no date, a time (a task with a time is reminded — the pill rings), and «پیامک» of Ritme Plus
 * (a switch for a subscriber, a link to /plus for everyone else). Everything else is in the edit sheet.
 */
export function QuickAdd({ category }: { category: TodoCategory }) {
  const t = useTranslations('todo.quick');
  const create = useCreateTodoTask();
  const sms = findEntitlement(usePlusStatus().data, PLUS_SMS_REMINDERS);
  const inputRef = useRef<HTMLInputElement>(null);
  const [title, setTitle] = useState('');
  const [when, setWhen] = useState<When>('today');
  const [time, setTime] = useState<string | null>(null);
  const [textMe, setTextMe] = useState(false);
  const [open, setOpen] = useState(false);
  const [hint, setHint] = useState<string | null>(null);
  const [added, setAdded] = useState<string | null>(null);

  // «… اضافه شد» fades after a moment.
  useEffect(() => {
    if (!added) return undefined;
    const id = window.setTimeout(() => setAdded(null), 2500);
    return () => window.clearTimeout(id);
  }, [added]);

  const dated = when !== 'none';
  const canRemind = dated && !!time;
  const errors = create.error ? todoFieldErrors(create.error) : {};
  const errText = create.error ? (Object.values(errors)[0] ?? t('error')) : null;
  const showPills = open || title.trim() !== '';

  const pickWhen = (w: When) => {
    setHint(null);
    setWhen(w);
    if (w === 'none') {
      // A reminder needs a date (server rule): no date drops the time and both reminders.
      setTime(null);
      setTextMe(false);
    }
  };
  const pickTime = (v: string) => {
    setHint(null);
    const next = v || null;
    setTime(next);
    // A time is asking to be reminded (the pill shows the ringing bell); clearing it drops the SMS too.
    if (!next) setTextMe(false);
  };
  const toggleSms = () => {
    if (!canRemind) {
      setHint(t('needsTime'));
      return;
    }
    setHint(null);
    setTextMe((on) => !on);
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const clean = title.trim();
    if (!clean || create.isPending) return;
    const dueDate = when === 'today' ? toApiDate(today()) : when === 'tomorrow' ? toApiDate(addDays(today(), 1)) : null;
    create.mutate(
      { title: clean, note: null, category, dueDate, dueTime: dueDate ? time : null, remind: canRemind, sms: canRemind && textMe },
      {
        onSuccess: () => {
          setAdded(clean);
          setTitle('');
          setTime(null);
          setTextMe(false);
          setHint(null);
          inputRef.current?.focus();
        },
      },
    );
  };

  return (
    <form
      className={clsx('td-quick', showPills && 'is-open')}
      onSubmit={submit}
      onFocus={() => setOpen(true)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOpen(false);
      }}
      noValidate
    >
      <p className="td-quick-status" role="status" aria-live="polite">
        {errText ?? hint ?? (added ? t('added', { title: added }) : '')}
      </p>
      {showPills ? (
        <div className="td-quick-pills">
          <div className="td-quick-when" role="group" aria-label={t('when')} {...pilot('todo.quick-when', 'choice')}>
            {WHEN.map((w) => (
              <button
                key={w}
                type="button"
                className="td-qpill"
                aria-pressed={when === w}
                {...pilotOption(w)}
                onClick={() => pickWhen(w)}
              >
                {t(`whenOptions.${w}`)}
              </button>
            ))}
          </div>
          <label className={clsx('td-qpill is-time', time && 'is-on', !dated && 'is-disabled')}>
            <Icon name={canRemind ? 'bellRing' : 'clock'} size={15} />
            <span className="sr-only">{t(canRemind ? 'timeRemind' : 'time')}</span>
            <input
              type="time"
              dir="ltr"
              className="td-qtime"
              value={time ?? ''}
              disabled={!dated}
              onChange={(e) => pickTime(e.target.value)}
              {...pilot('todo.quick-time', 'text')}
            />
          </label>
          {sms?.allowed ? (
            <button
              type="button"
              className="td-qpill is-sms"
              aria-pressed={canRemind && textMe}
              onClick={toggleSms}
              {...pilot('todo.quick-sms')}
            >
              <Icon name="chat" size={15} />
              {t('sms')}
            </button>
          ) : sms ? (
            <Link href="/plus" className="td-qpill is-sms is-locked" {...pilot('todo.sms-promo')}>
              <Icon name="chat" size={15} />
              {t('sms')}
              <PlusBadge label={t('plus')} />
            </Link>
          ) : null}
        </div>
      ) : null}

      <div className="td-quick-bar">
        <span className="td-quick-plus" aria-hidden>
          <Icon name="plus" size={20} />
        </span>
        <label className="sr-only" htmlFor="td-quick-input">
          {t('label')}
        </label>
        <input
          ref={inputRef}
          id="td-quick-input"
          className="td-quick-input"
          value={title}
          maxLength={TODO_LIMITS.title}
          placeholder={t('placeholder')}
          autoComplete="off"
          enterKeyHint="send"
          onChange={(e) => {
            create.reset();
            setTitle(e.target.value);
          }}
          {...pilot('todo.quick', 'text')}
        />
        <button
          type="submit"
          className="td-quick-send"
          aria-label={t('add')}
          disabled={!title.trim() || create.isPending}
          aria-busy={create.isPending || undefined}
          {...pilot('todo.quick-add')}
        >
          <Icon name="send" size={19} className="td-quick-send-ic" />
        </button>
      </div>

    </form>
  );
}
