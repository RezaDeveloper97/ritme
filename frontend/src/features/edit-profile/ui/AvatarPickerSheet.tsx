'use client';

import clsx from 'clsx';
import { useTranslations } from 'next-intl';

import { useAvatarStore, useUserAvatar } from '@/entities/user';
import { pilot, pilotOption } from '@/shared/pilot';
import { AppSheet } from '@/shared/sheet';
import { WOMAN_AVATARS, WomanAvatar } from '@/shared/ui/illustrations';
import '@/shared/ui/styles/wav.css';

/**
 * Pick one of the built-in avatars (photo upload is off for now). A tap saves
 * the pick on this device for this account and closes the sheet.
 */
export function AvatarPickerSheet({
  open,
  onClose,
  userId,
}: {
  open: boolean;
  onClose: () => void;
  userId: number | null | undefined;
}) {
  const t = useTranslations('profileEdit.avatar');
  const current = useUserAvatar(userId);
  const setAvatar = useAvatarStore((s) => s.setAvatar);

  return (
    <AppSheet open={open} onClose={onClose} size="half" title={t('title')}>
      <div role="group" aria-label={t('choice')} className="wav-grid" {...pilot('avatar.pick', 'choice')}>
        {WOMAN_AVATARS.map((kind) => (
          <button
            key={kind}
            type="button"
            aria-pressed={kind === current}
            aria-label={t(`kinds.${kind}`)}
            className={clsx('wav-option', kind === current && 'is-on')}
            onClick={() => {
              if (userId != null) setAvatar(userId, kind);
              onClose();
            }}
            {...pilotOption(kind)}
          >
            <WomanAvatar kind={kind} size={68} />
          </button>
        ))}
      </div>
    </AppSheet>
  );
}
