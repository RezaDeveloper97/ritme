'use client';

import { useTranslations } from 'next-intl';
import { useState } from 'react';

import { Link, useRouter } from '@/shared/i18n';
import { isValidMobile, normalizeMobile } from '@/shared/lib/phone';
import { useOnboardingStore } from '@/entities/user';
import { authErrorKey, OnbFrame, OTP_LENGTH, SIGNUP_CONSENT_VERSIONS, useSendOtp } from '@/features/auth';
import '@/shared/ui/styles/onb.css';

/** `09123456789` → `912 345 6789` (the +98 box carries the country code). */
function displayNational(mobile: string): string {
  const national = mobile.startsWith('0') ? mobile.slice(1) : mobile;
  return [national.slice(0, 3), national.slice(3, 6), national.slice(6)].filter(Boolean).join(' ');
}

/**
 * nbl_Onb_Phone: +98 mobile number. No consent checkboxes (user decision 2026-12-06): a line under the field says
 * that signing in or up means accepting the terms, linked to the public terms page (`/legal?tab=terms`). Asking for
 * the code is that acceptance, so the consent versions are kept for the verify-otp call, which records them in the
 * consent ledger (T-M10-23: a new account is refused without them).
 */
export function SignupPage() {
  const t = useTranslations('auth.phone');
  const te = useTranslations('auth.errors');
  const router = useRouter();
  const setPhone = useOnboardingStore((s) => s.setPhone);
  const setSignupConsents = useOnboardingStore((s) => s.setSignupConsents);
  const sendOtp = useSendOtp();

  // ASCII digits in the local `0…` form, for reliable validation.
  const [phone, setPhoneLocal] = useState('');

  const isValid = isValidMobile(phone);
  const canSubmit = isValid && !sendOtp.isPending;
  const showInvalid = phone.length >= 11 && !isValid;

  const handleSubmit = () => {
    if (!canSubmit) return;
    sendOtp.mutate(phone, {
      onSuccess: () => {
        setPhone(phone);
        setSignupConsents({ ...SIGNUP_CONSENT_VERSIONS });
        // A step, not a place: the code screen takes this one's entry, so Back after sign-in never lands here.
        router.replace('/otp');
      },
    });
  };

  return (
    <OnbFrame
      progress={{ current: 1, total: 9 }}
      onBack={() => router.replace('/splash')}
      title={t('title')}
      subtitle={t('subtitle', { count: OTP_LENGTH })}
      primary={{
        label: sendOtp.isPending ? t('sending') : t('submit'),
        onClick: handleSubmit,
        disabled: !canSubmit,
        loading: sendOtp.isPending,
      }}
    >
      <div className="onb2-phone" dir="ltr">
        <span className="onb2-cc" aria-hidden>
          <span className="onb2-flag">🇮🇷</span>
          +98
        </span>
        <input
          className="onb2-input onb2-phone-input"
          type="tel"
          inputMode="numeric"
          autoComplete="tel-national"
          aria-label={t('label')}
          aria-invalid={showInvalid || undefined}
          placeholder="912 345 6789"
          value={displayNational(phone)}
          onChange={(e) => setPhoneLocal(normalizeMobile(e.target.value))}
          onKeyDown={(e) => e.key === 'Enter' && handleSubmit()}
        />
      </div>
      {showInvalid ? <p className="onb2-error" role="alert">{t('invalid')}</p> : null}

      <p className="onb2-note onb2-legal-note">
        {t.rich('acceptNote', {
          terms: (chunks) => (
            <Link href="/legal?tab=terms" className="onb2-legal-link">
              {chunks}
            </Link>
          ),
        })}
      </p>

      {sendOtp.isError ? (
        <p className="onb2-error" role="alert">
          {authErrorKey(sendOtp.error) === 'invalidCode' ? t('invalid') : te(authErrorKey(sendOtp.error))}
        </p>
      ) : null}
    </OnbFrame>
  );
}
