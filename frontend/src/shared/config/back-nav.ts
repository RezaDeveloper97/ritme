/**
 * Where the back arrow may return to, and the flows that remember where they
 * were started from (frontend/CLAUDE.md §4.2, docs/back-navigation.md).
 * Paths are locale-agnostic (no `/fa` prefix).
 */

/**
 * Screens that are steps, not places: sign-in, onboarding and the payment
 * return. The back arrow never lands on one — it goes to the screen's parent
 * instead — because returning there would restart a finished step.
 */
export const NO_RETURN_PREFIXES: readonly string[] = [
  '/splash',
  '/welcome',
  '/signup',
  '/otp',
  '/onboarding',
  '/teen/onboarding',
  '/plus/return',
  '/plus/success',
];

const matches = (path: string, prefix: string) => path === prefix || path.startsWith(`${prefix}/`);

/** May the back arrow land on `path` (locale stripped)? The root `/` only redirects, so no. */
export function isReturnablePath(path: string): boolean {
  return path !== '/' && path !== '' && !NO_RETURN_PREFIXES.some((p) => matches(path, p));
}

/**
 * Flows the user enters from anywhere and should come back from to the same
 * screen once done or abandoned — e.g. «اشتراک پلاس لازم است» in the
 * assistant chat → paywall → plans → checkout → gateway → success → back to
 * that chat. Every route under a prefix is a step of its flow.
 */
export const FLOWS = {
  plus: ['/plus'],
} as const satisfies Record<string, readonly string[]>;

export type FlowId = keyof typeof FLOWS;

/** The flow `path` (locale stripped) is a step of, or null. */
export function flowOf(path: string): FlowId | null {
  for (const [id, prefixes] of Object.entries(FLOWS) as [FlowId, readonly string[]][]) {
    if (prefixes.some((p) => matches(path, p))) return id;
  }
  return null;
}
