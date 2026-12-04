'use client';

import { useLocale, useTranslations } from 'next-intl';

import { pilot } from '@/shared/pilot';
import { useRouter } from '@/shared/i18n';
import { Accordion, EmptyState, Icon, PrimaryButton, ScreenHeader, Skeleton, SkeletonGroup, SkyLayer } from '@/shared/ui';

import { useSupportBoxes } from '../api/support';
import { contactOf } from '../model/support';
import { ContactForm } from './ContactForm';
import './sup.css';

/**
 * Support (B-N1-12) at `/profile/support`: first of all a contact form (a
 * message and an optional image → POST /support/reports), then the FAQ
 * accordion and the admin-set chat link and phone line. FAQ = admin `help`
 * boxes; chat target and phone = admin `support` boxes (see model/support.ts) —
 * no contact detail lives in code.
 */
export function SupportPage() {
  const t = useTranslations('me.support');
  const router = useRouter();
  const locale = useLocale();
  const faq = useSupportBoxes('help', locale);
  const contact = useSupportBoxes('support', locale);
  const { phone, chat } = contactOf(contact.data ?? []);
  const items = faq.data ?? [];

  const external = (url: string) => (url.startsWith('http') ? { target: '_blank', rel: 'noopener noreferrer' } : {});

  let faqBody;
  if (faq.isPending) {
    faqBody = (
      <SkeletonGroup label={t('loading')} className="sup-skel">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} shape="block" className="sup-skel-row" />
        ))}
      </SkeletonGroup>
    );
  } else if (faq.isError) {
    faqBody = (
      <EmptyState
        icon="help"
        title={t('error')}
        action={
          <PrimaryButton icon="refresh" loading={faq.isFetching} onClick={() => void faq.refetch()}>
            {t('retry')}
          </PrimaryButton>
        }
      />
    );
  } else if (items.length === 0) {
    faqBody = <p className="sup-empty">{t('empty')}</p>;
  } else {
    faqBody = (
      <div className="sup-faq">
        {items.map((q) => (
          <Accordion key={q.id} title={q.heading} className="sup-q" pilot={pilot(`support.faq:${q.id}`)}>
            <p className="sup-a">{q.body}</p>
            {q.linkUrl && q.linkLabel ? (
              <a className="sup-a-link" href={q.linkUrl} {...external(q.linkUrl)}>
                {q.linkLabel}
              </a>
            ) : null}
          </Accordion>
        ))}
      </div>
    );
  }

  return (
    <div className="view sup-page">
      <SkyLayer />
      <div className="scroll sup-scroll">
        <ScreenHeader title={t('title')} onBack={() => router.back('/profile')} backLabel={t('back')} />

        <ContactForm />

        {chat?.linkUrl ? (
          <a className="sup-chat" href={chat.linkUrl} {...external(chat.linkUrl)}>
            <Icon name="chat" size={18} />
            {t('chat')}
          </a>
        ) : null}

        {phone?.linkUrl ? (
          <p className="sup-phone">
            {phone.heading}:{' '}
            <a className="sup-phone-num" href={phone.linkUrl}>
              <bdi dir="ltr">{phone.linkLabel}</bdi>
            </a>
            {phone.body ? <span> · {phone.body}</span> : null}
          </p>
        ) : null}

        <section className="sup-sec" aria-labelledby="sup-faq-h">
          <h2 id="sup-faq-h" className="sup-label">
            {t('faq')}
          </h2>
          {faqBody}
        </section>
      </div>
    </div>
  );
}
