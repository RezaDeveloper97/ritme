/**
 * "The user just changed her reminder schedule" for the installed Android app
 * (the poke in shared/pwa/notify/device.ts), told apart from a plain refetch.
 *
 * The mutations that change the schedule (features/manage-medication,
 * manage-appointment, manage-reminders, log-intake) carry no `mutationKey`, so
 * the mutation cache alone cannot say which one finished. What they all do is
 * invalidate a care / reminder / notification-settings query from `onSuccess`
 * or `onSettled`. So the signal is the pair: a schedule query was invalidated
 * AND a mutation succeeded, within a short window of each other, in either
 * order (TanStack runs `onSuccess` before it reports the success; a caller's
 * own `mutate(…, { onSuccess })` runs after). A refetch, a page load or a
 * failed save produces at most one half and never fires.
 *
 * It fires the moment the second half arrives — no debounce: Chrome lets a
 * page start the app only while the tap that saved is still "active".
 *
 * A save that carries a `mutationKey` needs no pairing: `isScheduleSave`
 * names the keyed ones, and those fire on their own success.
 */
import { ivfKeys } from '@/entities/ivf';

export const CHANGE_WINDOW_MS = 2000;

/** The settings screen's query-key root (screens/notification-settings; a literal, features can't import screens). */
export const NOTIFICATION_SETTINGS_ROOT = 'notification-settings';
/** The same screen's cycle reminders (time, days before, pill): `['cycle-settings', 'reminders']`. */
const CYCLE_REMINDERS_KEY = ['cycle-settings', 'reminders'] as const;

function startsWith(key: readonly unknown[], prefix: readonly unknown[]): boolean {
  return prefix.every((part, i) => key[i] === part);
}

/**
 * Whether a finished mutation with this key changed the schedule by itself:
 * - the settings screen's two saves — the category switches write their cache
 *   directly instead of invalidating it, so no invalidation would pair;
 * - the IVF writes — a medicine is a care medication reminder and the cycle
 *   dates are care appointments, but they refresh only IVF reads, never a
 *   care query.
 * The page-level cycle settings (`['cycle-settings', 'update']`, manual
 * lengths) are left out on purpose: they move cycle notices, which the server
 * writes at their own time, and no alarm the app arms.
 */
export function isScheduleSave(mutationKey: readonly unknown[] | undefined): boolean {
  if (mutationKey === undefined) return false;
  return (
    mutationKey[0] === NOTIFICATION_SETTINGS_ROOT ||
    startsWith(mutationKey, CYCLE_REMINDERS_KEY) ||
    startsWith(mutationKey, ivfKeys.reminderWrite())
  );
}

export interface ChangeSignal {
  /** A care / reminder / notification-settings query was invalidated. */
  scheduleInvalidated(now: number): void;
  /** Any mutation succeeded. */
  mutationSucceeded(now: number): void;
}

export function createChangeSignal(fire: () => void, windowMs: number = CHANGE_WINDOW_MS): ChangeSignal {
  let invalidatedAt = Number.NEGATIVE_INFINITY;
  let succeededAt = Number.NEGATIVE_INFINITY;
  const check = () => {
    if (Math.abs(invalidatedAt - succeededAt) > windowMs) return;
    // One change is one signal: both halves are spent.
    invalidatedAt = Number.NEGATIVE_INFINITY;
    succeededAt = Number.NEGATIVE_INFINITY;
    fire();
  };
  return {
    scheduleInvalidated(now) {
      invalidatedAt = now;
      check();
    },
    mutationSucceeded(now) {
      succeededAt = now;
      check();
    },
  };
}
