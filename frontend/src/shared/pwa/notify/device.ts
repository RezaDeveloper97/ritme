/**
 * The Android app's own notification channel (no push service). The app opens
 * the site with `#nd=<secret>`: 64 hex characters only it knows. The signed-in
 * web app hands that secret to the API once (features/push-notifications), and
 * from then on the app itself asks the API for new notifications.
 *
 * The secret lives in sessionStorage, not localStorage: a later visit in a
 * plain browser tab must not believe the app is still installed. It is taken
 * out of the address bar at once and never logged.
 */
const STORAGE_KEY = 'ritme_native_device';
const TOKEN = /^[0-9a-f]{64}$/;
const HASH_PARAM = 'nd';

/** The secret inside a location hash (`#nd=…`, alone or among other `&` pairs), or null. Pure. */
export function parseDeviceHash(hash: string): string | null {
  const value = new URLSearchParams(hash.replace(/^#/, '')).get(HASH_PARAM);
  return value !== null && TOKEN.test(value) ? value : null;
}

/** The hash without the secret (`''` when nothing else was in it). Pure. */
export function stripDeviceHash(hash: string): string {
  const params = new URLSearchParams(hash.replace(/^#/, ''));
  if (!params.has(HASH_PARAM)) return hash;
  params.delete(HASH_PARAM);
  const rest = params.toString();
  return rest ? `#${rest}` : '';
}

/** Read the secret the app passed on this launch, keep it for the tab and clean the address. Safe to call often. */
export function captureNativeDevice(): string | null {
  if (typeof window === 'undefined') return null;
  try {
    const token = parseDeviceHash(window.location.hash);
    if (token === null) return window.sessionStorage.getItem(STORAGE_KEY);
    window.sessionStorage.setItem(STORAGE_KEY, token);
    const { pathname, search, hash } = window.location;
    window.history.replaceState(window.history.state, '', pathname + search + stripDeviceHash(hash));
    return token;
  } catch {
    return null; // storage blocked: this launch simply has no native channel
  }
}

/** The secret of the installed app this tab runs in, or null in a plain browser. */
export function nativeDeviceToken(): string | null {
  return captureNativeDevice();
}
