'use client';

import { useTranslations } from 'next-intl';

import { useMounted } from '@/shared/lib/use-mounted';
import type { PilotAttrs } from '@/shared/pilot';
import { useThemeStore } from '@/shared/theme';
import { Icon } from '@/shared/ui';

import { NotificationBell } from './NotificationBell';
import '@/shared/ui/styles/home.css';

/** One-tap light/dark switch; the icon waits for mount so the server render can't disagree with the stored theme. */
export function ThemeToggle({ className, pilot }: { className: string; pilot?: PilotAttrs }) {
  const t = useTranslations('home');
  const theme = useThemeStore((s) => s.theme);
  const setTheme = useThemeStore((s) => s.setTheme);
  const mounted = useMounted();
  const dark = mounted && theme === 'dark';
  return (
    <button
      type="button"
      className={className}
      onClick={() => setTheme(dark ? 'light' : 'dark')}
      aria-label={dark ? t('header.themeLight') : t('header.themeDark')}
      {...pilot}
    >
      <Icon name={dark ? 'sun' : 'moon'} size={20} strokeWidth={1.8} />
    </button>
  );
}

/**
 * The two header actions of every mode's Today and of the «تحلیل», «خدمات» and «من» tabs: notifications and the
 * light/dark switch. `className` is the host header's button style (`home-hdr-btn` or `nb-hbtn is-soft`);
 * `pilotBell` / `pilotTheme` are the host's autopilot names for the two buttons (frontend/CLAUDE.md §11.6).
 */
export function HeaderActions({
  className,
  pilotBell,
  pilotTheme,
}: {
  className: string;
  pilotBell?: PilotAttrs;
  pilotTheme?: PilotAttrs;
}) {
  return (
    <>
      <NotificationBell className={className} pilot={pilotBell} />
      <ThemeToggle className={className} pilot={pilotTheme} />
    </>
  );
}
