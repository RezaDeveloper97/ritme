'use client';

import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

import { careKeys } from '@/entities/care-reminder';
import { reminderKeys } from '@/entities/reminder';
import { useCurrentUser } from '@/entities/user';
import { nativeChannelVersion, pokeNativeChannel } from '@/shared/pwa';
import { onBeforeLogout, onSessionEnd } from '@/shared/session';

import { createChangeSignal, isScheduleSave, NOTIFICATION_SETTINGS_ROOT } from '../model/changeSignal';
import { createSyncGate, getNotificationChannel, sync, teardown } from '../model/channel';

/** The installed Android app answers a poke from this channel version on (shared/pwa/notify/device.ts). */
const POKE_MIN_VERSION = 2;
/** Mutations land as a burst of invalidations; wait for it to settle, then sync once. */
const CHANGE_DEBOUNCE_MS = 2000;
/**
 * A save usually closes its form with `router.back()` in the same tick; starting the app right then could cancel
 * that step back. This short wait lets it land, and is far inside the few seconds Chrome keeps the tap "active".
 */
const POKE_DELAY_MS = 400;

/**
 * Mounted once in the `[locale]` layout. For a signed-in user it keeps this
 * device's reminders armed: on start, when the app returns to the foreground
 * (throttled), and after anything that changes the schedule — medications,
 * ticked doses, reminders, notification settings — detected through the query
 * cache (and, for the poke, the keyed saves of model/changeSignal.ts). On an explicit logout it removes this
 * device's push subscription / clears the shell's alarms. Renders nothing.
 *
 * Inside the installed Android app (the Trusted Web Activity with its own
 * notification channel) nothing is armed from here: the app fetches its own
 * schedule. A change is instead answered with a poke, so the app fetches now
 * and not at its next timer — see model/changeSignal.ts for how a change is
 * told apart from a refetch.
 */
export function NotificationSync() {
  const queryClient = useQueryClient();
  const userId = useCurrentUser().data?.id;

  useEffect(() => {
    if (userId === undefined) return;
    const channel = getNotificationChannel();
    if (channel === 'unsupported') return;
    const gate = createSyncGate(channel);
    const run = (force: boolean) => {
      if (gate.tryEnter(force)) void sync();
    };
    run(true);

    const onVisible = () => {
      if (document.visibilityState === 'visible') run(false);
    };
    document.addEventListener('visibilitychange', onVisible);
    window.addEventListener('focus', onVisible);

    // Only an app that said it answers a poke gets one: an older one would send Chrome to the store.
    const pokes = channel === 'webpush' && nativeChannelVersion() >= POKE_MIN_VERSION;
    let pokeTimer: ReturnType<typeof setTimeout> | undefined;
    const poke = () => {
      clearTimeout(pokeTimer);
      pokeTimer = setTimeout(() => void pokeNativeChannel(), POKE_DELAY_MS);
    };
    const signal = createChangeSignal(poke);

    let timer: ReturnType<typeof setTimeout> | undefined;
    const unsubscribeCache = queryClient.getQueryCache().subscribe((event) => {
      if (event.type !== 'updated') return;
      const root = event.query.queryKey[0];
      const changes =
        root === careKeys.all[0] || root === reminderKeys.all[0] || root === NOTIFICATION_SETTINGS_ROOT;
      if (!changes) return;
      if (pokes && event.action.type === 'invalidate') signal.scheduleInvalidated(Date.now());
      // Web push needs no re-sync per change: the server decides what to send. Only the shell's local alarms do.
      if (channel !== 'native' || event.action.type !== 'success') return;
      clearTimeout(timer);
      timer = setTimeout(() => run(true), CHANGE_DEBOUNCE_MS);
    });

    const unsubscribeMutations = pokes
      ? queryClient.getMutationCache().subscribe((event) => {
          if (event.type !== 'updated' || event.action.type !== 'success') return;
          // A keyed save says by itself that the schedule changed; the others are told by what they invalidate.
          if (isScheduleSave(event.mutation.options.mutationKey)) poke();
          else signal.mutationSucceeded(Date.now());
        })
      : undefined;

    const offBeforeLogout = onBeforeLogout(() => teardown(true));
    const offSessionEnd = onSessionEnd(() => teardown(false));

    return () => {
      clearTimeout(timer);
      clearTimeout(pokeTimer);
      unsubscribeCache();
      unsubscribeMutations?.();
      offBeforeLogout();
      offSessionEnd();
      document.removeEventListener('visibilitychange', onVisible);
      window.removeEventListener('focus', onVisible);
    };
  }, [queryClient, userId]);

  return null;
}
