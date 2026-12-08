'use client';

import { useLocale, useTranslations } from 'next-intl';
import { useState, type ReactNode } from 'react';

import { useUserMode } from '@/entities/message';
import { membershipOf, usePlusStatus } from '@/entities/plus';
import { useUserAvatar, useUserProfile } from '@/entities/user';
import { useLogout } from '@/features/auth';
import { AvatarPickerSheet, QuickEditSheet, type QuickEditField } from '@/features/edit-profile';
import { DeleteAccountConfirm } from '@/features/manage-account';
import { pilot } from '@/shared/pilot';
import { localizeHref, useRouter, type Locale } from '@/shared/i18n';
import { formatLongDate, fromApiDate } from '@/shared/lib/date';
import { useMounted } from '@/shared/lib/use-mounted';
import { leaveSignedOut } from '@/shared/session';
import {
  Icon,
  ListGroup,
  ListRow,
  ScreenHeader,
  Skeleton,
  SkeletonGroup,
  SkyLayer,
  StatusPill,
} from '@/shared/ui';
import { WomanAvatar } from '@/shared/ui/illustrations';
import { useNavMode } from '@/widgets/bottom-nav';

import { MeErrorCard } from './MeErrorCard';
import { groupMobile } from './me-format';
import './acct.css';

/** One labelled value with an action at the end (`nbl_Me_Profile` field card). */
function FieldRow({
  label,
  value,
  action,
  valueDir,
}: {
  label: string;
  value: ReactNode;
  action: ReactNode;
  valueDir?: 'ltr';
}) {
  return (
    <div className="acct-field">
      <div className="acct-field-body">
        <span className="acct-field-label">{label}</span>
        <bdi dir={valueDir} className="acct-field-value">
          {value}
        </bdi>
      </div>
      {action}
    </div>
  );
}

/**
 * Account screen (B-N1-10, `nbl_Me_Profile` / `nbd_Me_Profile`) at
 * `/profile/account`. Name and birth date are editable today (POST /profile);
 * family name, email, phone change and the device list have no API yet
 * and show «به‌زودی» (bloom/QUESTIONS.md); photo upload is off for now, so the
 * avatar is one of the built-in `WomanAvatar`s, picked in `AvatarPickerSheet`. The cycle & health numbers (lengths,
 * last period, weight, height) are edited only on `/cycle/settings`.
 */
export function AccountPage() {
  const t = useTranslations('me');
  const te = useTranslations('profileEdit');
  const router = useRouter();
  const loc = useLocale() as Locale;
  const mounted = useMounted();
  const profileQuery = useUserProfile();
  const { data: userMode } = useUserMode();
  const { data: plusStatus } = usePlusStatus();
  const navMode = useNavMode().mode;
  const logout = useLogout();
  const [editing, setEditing] = useState<QuickEditField | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [avatarOpen, setAvatarOpen] = useState(false);

  const profile = profileQuery.data;
  const health = profile?.health;
  const avatar = useUserAvatar(profile?.id);
  const loading = !mounted || profileQuery.isLoading;
  const soon = <StatusPill tone="neutral">{t('soon')}</StatusPill>;
  const member = plusStatus ? membershipOf(plusStatus).kind !== 'none' : Boolean(userMode?.isPremium);
  // Teen and companion accounts are never sold Plus (same rule as the «من» hub card).
  const plusOpen = navMode !== 'teen' && navMode !== 'companion';

  const edit = (field: QuickEditField, label: string) => (
    <button
      type="button"
      className="acct-action"
      aria-label={t('account.editLabel', { field: label })}
      onClick={() => setEditing(field)}
      {...pilot(`account.edit:${field}`)}
    >
      {t('account.edit')}
    </button>
  );

  const handleLogout = () => {
    if (logout.isPending) return;
    logout.mutate(undefined, {
      onSettled: () => leaveSignedOut(localizeHref('/signup', loc)),
    });
  };

  return (
    <div className="view acct-page">
      <SkyLayer />
      <div className="scroll acct-scroll">
        <ScreenHeader title={t('account.title')} onBack={() => router.back('/profile')} backLabel={t('account.back')} />

        {loading ? (
          <SkeletonGroup label={t('loading')} className="acct-skel">
            <Skeleton shape="circle" className="acct-skel-avatar" />
            <Skeleton shape="card" />
            <Skeleton shape="card" />
          </SkeletonGroup>
        ) : profileQuery.isError ? (
          <MeErrorCard onRetry={() => profileQuery.refetch()} />
        ) : (
          <>
            {/* Photo upload is off for now — everyone gets the default avatar. */}
            <div className="acct-photo">
              <button
                type="button"
                className="acct-avatar"
                aria-label={te('avatar.open')}
                aria-expanded={avatarOpen}
                onClick={() => setAvatarOpen(true)}
                {...pilot('account.avatar')}
              >
                <WomanAvatar kind={avatar} size={92} />
                <span className="acct-avatar-edit" aria-hidden>
                  <Icon name="pencil" size={14} />
                </span>
              </button>
              <span className="acct-photo-hint">{te('avatar.open')}</span>
            </div>

            <section className="nb-card acct-fields">
              <FieldRow
                label={t('account.name')}
                value={profile?.name || t('account.empty')}
                action={edit('name', t('account.name'))}
              />
              <FieldRow label={t('account.familyName')} value={t('account.empty')} action={soon} />
              <FieldRow
                label={t('account.mobile')}
                value={profile?.mobile ? groupMobile(profile.mobile, loc) : t('account.empty')}
                valueDir="ltr"
                action={soon}
              />
              <FieldRow
                label={t('account.birthday')}
                value={health?.birthday ? formatLongDate(fromApiDate(health.birthday), loc) : t('account.empty')}
                action={edit('birthday', t('account.birthday'))}
              />
              <FieldRow label={t('account.email')} value={t('account.empty')} action={soon} />
            </section>

            <ListGroup>
              <ListRow
                icon="crown"
                iconTone="warm"
                title={t('account.subscription')}
                description={member ? t('plus.active') : plusOpen ? t('plus.upsellSub') : undefined}
                onClick={plusOpen ? () => router.push('/plus') : undefined}
                pilot={plusOpen ? pilot('account.open:plus') : undefined}
              />
              <ListRow
                icon="smartphone"
                title={t('account.sessions')}
                description={t('account.sessionsSub')}
                trailing={soon}
              />
            </ListGroup>

          </>
        )}

        <button type="button" className="acct-logout" onClick={handleLogout} disabled={logout.isPending}>
          <Icon name="logout" size={18} />
          {logout.isPending ? t('loggingOut') : t('logout')}
        </button>
        <button type="button" className="acct-delete" onClick={() => setDeleteOpen(true)}>
          {t('account.delete')}
        </button>
      </div>

      <AvatarPickerSheet open={avatarOpen} onClose={() => setAvatarOpen(false)} userId={profile?.id} />
      <QuickEditSheet
        field={editing}
        values={{ name: profile?.name, birthday: health?.birthday }}
        onClose={() => setEditing(null)}
      />
      {/* Deleting ends the session and lands on /signup (§11). */}
      <DeleteAccountConfirm open={deleteOpen} onClose={() => setDeleteOpen(false)} />
    </div>
  );
}
