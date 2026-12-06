/**
 * The auth-flag cookie name. It lives in its own module — deliberately WITHOUT
 * a `'use client'` directive — so it is a plain string on both sides of the
 * boundary. `token.ts` is a client module; if this constant were exported from
 * there, importing it into the (server/edge) middleware would yield a
 * client-reference proxy instead of the string, and every auth check would
 * silently fail. Keep server-readable constants out of client modules.
 *
 * The cookie is a value-less flag only — never the token itself (CLAUDE.md §11).
 */
export const AUTH_COOKIE = 'ritme_auth';

/**
 * Marks a session whose signup onboarding is unfinished. Its value is the step
 * key to resume at (see `entities/user/model/steps`), so a visitor who drops out
 * mid-flow — or comes back on a later visit — re-enters exactly where they
 * stopped instead of landing in the app half-registered.
 *
 * It is a separate cookie from {@link AUTH_COOKIE} because the two answer
 * different questions: the auth flag says the mobile number was verified, this
 * one says registration was actually finished. Verifying an OTP grants the
 * first immediately, which is why the second is needed at all.
 */
export const ONBOARDING_COOKIE = 'ritme_onboarding';

/**
 * "The welcome intro has been seen" flag. A cookie rather than `localStorage`
 * so the splash route can render its no-JS fallback destination server-side
 * (see `app/[locale]/splash/page.tsx`); it carries no personal data.
 */
export const INTRO_COOKIE = 'ritme_intro_seen';

/**
 * Auth screens reachable without a session. Lives here (not in the middleware)
 * so the client-side session guard gates on exactly the same list the edge does
 * — two copies would drift and produce redirect loops.
 */
export const PUBLIC_SEGMENTS = ['splash', 'welcome', 'signup', 'otp', 'legal', 'shared', 'd', 'emergency', 'places', 'business', 'store'] as const; // legal: the terms page the signup note links to (/legal?tab=terms); store: CB-SHOP-10 public desktop shop (browse without login); business: CB-DIR-12 for-businesses landing (+ /business/join asks for login itself); places: CB-DIR-11 public desktop directory (search, place, booked — booked asks for login itself); shared: B-N6-04 public doctor report; d + emergency: CB-REC-05 doctor code page + public emergency card

/**
 * Same-origin route that answers with a `Set-Cookie` for {@link AUTH_COOKIE}.
 * WebKit caps cookies written by `document.cookie` at 7 days whatever their
 * `max-age`; a cookie set by an HTTP response keeps its full lifetime. The
 * request carries nothing — the cookie is a value-less flag, never the token.
 */
export const SESSION_FLAG_ROUTE = '/api/session/flag';

/** Flag lifetime in seconds (one year, like the token). */
export const AUTH_FLAG_MAX_AGE = 31_536_000;

/** Fired on the window when the session is dropped, so the UI can leave guarded screens. */
export const SESSION_CLEARED_EVENT = 'ritme:session-cleared';
