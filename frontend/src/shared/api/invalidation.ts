import type { QueryClient } from '@tanstack/react-query';

/**
 * Every query root that reads the cycle engine's output. After any write that
 * can move a prediction (period, day log, fertility log, profile lengths, cycle
 * settings, contraception) all of them go stale together: the fertility window
 * and chance, the regularity analysis, the daily message and the before-period
 * care reminders all derive from the same cycle view.
 *
 * `shared` cannot import the entity key factories, so these are literals;
 * `invalidation.test.ts` asserts they equal the factories' `all` keys.
 */
export const CYCLE_DEPENDENT_ROOTS: readonly (readonly string[])[] = [
  ['cycle'],
  ['fertility'],
  ['analysis'],
  ['message'],
  ['care'],
  ['period-status'],
  ['period-history'],
  // picked server-side from the current phase / cycle day: the home's phase articles, today's challenge and the
  // to-do board's cycle suggestion
  ['article', 'cycle-section'],
  ['challenge'],
  ['todo'],
];

/** Invalidate every cycle-dependent query root (see {@link CYCLE_DEPENDENT_ROOTS}). */
export function invalidateCycleDependents(queryClient: QueryClient): void {
  for (const root of CYCLE_DEPENDENT_ROOTS) {
    void queryClient.invalidateQueries({ queryKey: [...root] });
  }
}

/**
 * Every query root that shows a health alert raised by a log write: the alerts inbox (`entities/alert`) and the
 * home feed with its bell (`entities/message` `feedKeys`). The server writes a pregnancy alert as an inbox row,
 * so a log save that can raise one must refresh both, or the new alert shows up to a minute late.
 *
 * Literals for the same reason as {@link CYCLE_DEPENDENT_ROOTS}; `invalidation.test.ts` pins them to the factories.
 */
export const ALERT_READER_ROOTS: readonly (readonly string[])[] = [
  ['alerts'],
  ['message', 'feed'],
];

/** Invalidate every alert-reading query root (see {@link ALERT_READER_ROOTS}). */
export function invalidateAlertReaders(queryClient: QueryClient): void {
  for (const root of ALERT_READER_ROOTS) {
    void queryClient.invalidateQueries({ queryKey: [...root] });
  }
}

/**
 * The message engine's root (`entities/message` `messageKeys.all`): the feed and the user's mode. A mode switch
 * (pregnancy on/off, re-dating) changes which messages apply, so it refreshes all of them. Literal for the same
 * reason as {@link CYCLE_DEPENDENT_ROOTS}; pinned to the factory in `invalidation.test.ts`.
 */
export const MESSAGE_ROOT: readonly string[] = ['message'];

/** Invalidate every message-engine query (see {@link MESSAGE_ROOT}). */
export function invalidateMessages(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: [...MESSAGE_ROOT] });
}
