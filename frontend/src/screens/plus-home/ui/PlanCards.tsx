'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useRef, type KeyboardEvent } from 'react';

import { formatToman, type PlusPlan } from '@/entities/plus';
import { pilot, pilotOption } from '@/shared/pilot';
import { useDirection, type Locale } from '@/shared/i18n';
import { formatNumber } from '@/shared/lib/date';

/**
 * Plan cards of `/plus` (B-N2-07, `nbl_Prem_Plans`): one radio per plan from `GET /plus/plans` (title, badge,
 * price per month, savings, credits — nothing hard-coded). APG radiogroup.
 */
export function PlanCards({ plans, value, onChange }: { plans: PlusPlan[]; value: number | null; onChange: (id: number) => void }) {
  const t = useTranslations('plus');
  const loc = useLocale() as Locale;
  const rtl = useDirection() === 'rtl';
  const refs = useRef<Array<HTMLButtonElement | null>>([]);
  const tabStop = Math.max(0, plans.findIndex((p) => p.id === value));
  // APG radiogroup: arrows move selection and focus together, wrapping.
  const onKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    const n = plans.length;
    const forward = rtl ? 'ArrowLeft' : 'ArrowRight';
    const backward = rtl ? 'ArrowRight' : 'ArrowLeft';
    let next: number | null = null;
    if (event.key === forward || event.key === 'ArrowDown') next = (index + 1) % n;
    else if (event.key === backward || event.key === 'ArrowUp') next = (index - 1 + n) % n;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = n - 1;
    if (next === null) return;
    event.preventDefault();
    onChange(plans[next].id);
    refs.current[next]?.focus();
  };
  return (
    <div role="radiogroup" aria-label={t('plans.groupLabel')} className="plus-plans" {...pilot('plus.plan', 'choice')}>
      {plans.map((plan, index) => {
        const checked = plan.id === value;
        const price = formatToman(plan.price, loc);
        const minutes = plan.durationMinutes != null;
        return (
          <button
            key={plan.id}
            ref={(el) => {
              refs.current[index] = el;
            }}
            type="button"
            role="radio"
            aria-checked={checked}
            tabIndex={index === tabStop ? 0 : -1}
            className="plus-plan"
            onClick={() => onChange(plan.id)}
            {...pilotOption(String(plan.id))}
            onKeyDown={(event) => onKeyDown(event, index)}
          >
            {plan.badge ? <span className="plus-plan-badge">{plan.badge}</span> : null}
            <span className="plus-plan-dot" aria-hidden />
            <span className="plus-plan-main">
              <span className="plus-plan-head">
                <b className="plus-plan-title">{plan.title}</b>
                {!minutes && plan.savingsPercent > 0 ? (
                  <span className="plus-save">{t('plans.save', { percent: formatNumber(plan.savingsPercent, loc) })}</span>
                ) : null}
              </span>
              <span className="plus-plan-sub">
                {minutes
                  ? t('plans.minutesPrice', { price, minutes: plan.durationMinutes ?? 0 })
                  : plan.durationMonths <= 1
                    ? t('plans.monthly', { price })
                    : t('plans.every', { price, months: formatNumber(plan.durationMonths, loc) })}
              </span>
              {plan.aiCredits > 0 ? (
                <span className="plus-plan-credits">{t('plans.credits', { count: formatNumber(plan.aiCredits, loc) })}</span>
              ) : null}
            </span>
            {minutes ? null : (
              <span className="plus-plan-price">
                <b className="plus-plan-num">{formatToman(plan.monthlyPrice, loc)}</b>
                <span className="plus-plan-unit">{t('plans.perMonth')}</span>
              </span>
            )}
          </button>
        );
      })}
    </div>
  );
}
