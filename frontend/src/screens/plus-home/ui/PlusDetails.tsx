'use client';

import { useTranslations } from 'next-intl';

import { pilot } from '@/shared/pilot';
import { Accordion, Icon, type IconName } from '@/shared/ui';

type BenefitKey = 'analysis' | 'longRange' | 'prediction' | 'ai' | 'pdf' | 'visit' | 'companion' | 'sms';

/**
 * What Plus adds, in the order a user meets it. Mirrors the backend entitlements
 * (`backend-go/internal/plus/entitlements.go`) plus the AI credits a running subscription carries
 * (`docs/ai-credits.md`). Marketing copy only; the credit amounts are on the plan cards (API).
 */
const BENEFITS: readonly { key: BenefitKey; icon: IconName }[] = [
  { key: 'analysis', icon: 'chart' },
  { key: 'longRange', icon: 'history' },
  { key: 'prediction', icon: 'thermo' },
  { key: 'ai', icon: 'sparkle' },
  { key: 'pdf', icon: 'fileDoc' },
  { key: 'visit', icon: 'stetho' },
  { key: 'companion', icon: 'users' },
  { key: 'sms', icon: 'phone' },
];

/** What never sits behind Plus (logging, predictions, ranges up to 6 months, reminders). */
const FREE = ['tracking', 'prediction', 'shortRange', 'reminders', 'todo'] as const;

/** Answers that hold for every channel (no auto-renew claim: a bank payment does not renew by itself). */
const FAQ = ['credits', 'ends', 'stack', 'devices', 'companion'] as const;

/** «با پلاس چه داری» — one expandable row per benefit: title + one line, the full description on open. */
export function PlusBenefits() {
  const t = useTranslations('plus.paywall');
  return (
    <section className="plus-section" aria-labelledby="plus-benefits-title">
      <h2 id="plus-benefits-title" className="plus-section-title">
        {t('benefitsTitle')}
      </h2>
      <div className="plus-acc-list">
        {BENEFITS.map((b) => (
          <Accordion
            key={b.key}
            className="plus-acc"
            icon={b.icon}
            tone="warm"
            title={t(`benefits.${b.key}.title`)}
            summary={t(`benefits.${b.key}.sub`)}
            pilot={pilot(`plus.benefit:${b.key}`)}
          >
            <p className="plus-acc-body">{t(`benefits.${b.key}.body`)}</p>
          </Accordion>
        ))}
      </div>
      <div className="plus-free">
        <h3 className="plus-free-title">{t('freeTitle')}</h3>
        <ul className="plus-free-list">
          {FREE.map((key) => (
            <li key={key} className="plus-free-item">
              <Icon name="check" size={14} strokeWidth={2.6} />
              <span>{t(`freeItems.${key}`)}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

/** «سؤال‌های رایج» — the short answers people look for before paying. */
export function PlusFaq() {
  const t = useTranslations('plus.paywall');
  return (
    <section className="plus-section" aria-labelledby="plus-faq-title">
      <h2 id="plus-faq-title" className="plus-section-title">
        {t('faqTitle')}
      </h2>
      <div className="plus-acc-list">
        {FAQ.map((key) => (
          <Accordion key={key} className="plus-acc" title={t(`faq.${key}.q`)} pilot={pilot(`plus.faq:${key}`)}>
            <p className="plus-acc-body">{t(`faq.${key}.a`)}</p>
          </Accordion>
        ))}
      </div>
    </section>
  );
}
