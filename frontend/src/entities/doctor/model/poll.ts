/** How much slower the chat poll runs after a failed read (a flaky network), instead of stopping. */
export const THREAD_ERROR_BACKOFF = 3;

/**
 * The chat poll interval. A failed read slows the poll down but never stops it: stopping left an open chat silent
 * for good after one timeout, with no visible sign, until a refocus or remount. The next successful read puts the
 * status back to `success` and the normal pace with it.
 */
export function threadPollInterval(status: 'pending' | 'error' | 'success', intervalMs: number): number {
  return status === 'error' ? intervalMs * THREAD_ERROR_BACKOFF : intervalMs;
}
