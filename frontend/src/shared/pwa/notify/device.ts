/**
 * The Android app's own notification channel (no push service). The app opens
 * the site with `#nd=<secret>`: 64 hex characters only it knows. The signed-in
 * web app hands that secret to the API once (features/push-notifications), and
 * from then on the app itself asks the API for new notifications.
 *
 * Next to the secret the app may say how much it can do: `#nd=<secret>&nv=2`.
 * `nv` is the channel version (absent = 1). From version 2 the app answers a
 * "poke" — an intent the page starts so the app asks the API right now instead
 * of at its next timer (`pokeNativeChannel`).
 *
 * A store build of the app also names its payment channel:
 * `#nd=<secret>&nv=2&pc=bazaar`. `pc` is where the app was installed from, and
 * so which payment service its purchases must go through (`nativePayChannel`;
 * the API maps the channel to a gateway). An app that sends none pays like the
 * web app.
 *
 * All of it lives in sessionStorage, not localStorage: a later visit in a plain
 * browser tab must not believe the app is still installed. They are taken out
 * of the address bar at once and never logged.
 */
const STORAGE_KEY = 'ritme_native_device';
const VERSION_KEY = 'ritme_native_version';
const TOKEN = /^[0-9a-f]{64}$/;
const VERSION = /^[1-9][0-9]{0,3}$/;
const HASH_PARAM = 'nd';
const VERSION_PARAM = 'nv';
const PAY_CHANNEL_KEY = 'ritme_native_pay_channel';
const PAY_CHANNEL = /^[a-z0-9_-]{1,32}$/;
const PAY_CHANNEL_PARAM = 'pc';

/** The first channel version whose app answers a poke. */
const POKE_MIN_VERSION = 2;
/** A burst of saves is one poke. */
export const POKE_GAP_MS = 5000;
/**
 * Starts the app's no-UI poll activity. Only ever opened when the app said it
 * has one (version >= 2): Chrome sends an intent nothing answers to the store.
 */
export const POKE_URL = 'intent://poll#Intent;scheme=ritme-native;package=web.ritme.app;end';

/** The secret inside a location hash (`#nd=…`, alone or among other `&` pairs), or null. Pure. */
export function parseDeviceHash(hash: string): string | null {
  const value = new URLSearchParams(hash.replace(/^#/, '')).get(HASH_PARAM);
  return value !== null && TOKEN.test(value) ? value : null;
}

/** The channel version a stored or hash value stands for: a plain positive number, else 1. Pure. */
function toVersion(value: string | null): number {
  return value !== null && VERSION.test(value) ? Number(value) : 1;
}

/**
 * The channel version inside a location hash: 0 without a well-formed secret,
 * 1 when the secret comes alone (or with an unreadable `nv`), else `nv`. Pure.
 */
export function parseNativeVersion(hash: string): number {
  if (parseDeviceHash(hash) === null) return 0;
  return toVersion(new URLSearchParams(hash.replace(/^#/, '')).get(VERSION_PARAM));
}

/**
 * The payment channel inside a location hash: null without a well-formed
 * secret (only the app names a channel) or without a well-formed `pc`. Pure.
 */
export function parsePayChannel(hash: string): string | null {
  if (parseDeviceHash(hash) === null) return null;
  const value = new URLSearchParams(hash.replace(/^#/, '')).get(PAY_CHANNEL_PARAM);
  return value !== null && PAY_CHANNEL.test(value) ? value : null;
}

/** The hash without the app's launch values (`''` when nothing else was in it). Pure. */
export function stripDeviceHash(hash: string): string {
  const params = new URLSearchParams(hash.replace(/^#/, ''));
  if (!params.has(HASH_PARAM) && !params.has(VERSION_PARAM) && !params.has(PAY_CHANNEL_PARAM)) return hash;
  params.delete(HASH_PARAM);
  params.delete(VERSION_PARAM);
  params.delete(PAY_CHANNEL_PARAM);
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
    window.sessionStorage.setItem(VERSION_KEY, String(parseNativeVersion(window.location.hash)));
    const channel = parsePayChannel(window.location.hash);
    if (channel === null) window.sessionStorage.removeItem(PAY_CHANNEL_KEY);
    else window.sessionStorage.setItem(PAY_CHANNEL_KEY, channel);
    const { pathname, search, hash } = window.location;
    window.history.replaceState(window.history.state, '', pathname + search + stripDeviceHash(hash));
    return token;
  } catch {
    return null; // storage blocked: this launch simply has no native channel
  }
}

/**
 * The same capture as an inline script for the `[locale]` layout. The secret
 * used to be read only when the lazily loaded notifications chunk ran, while
 * the splash leaves after 2.2 s (and its no-JS fallback after 3.5 s) with a
 * navigation that drops the hash — a slow chunk lost the secret for the whole
 * launch. Inline, it runs before any chunk has loaded. Must stay in step with
 * `captureNativeDevice` (device.test.ts runs both on the same hashes).
 */
export const nativeDeviceInitScript =
  `(function(){try{` +
  `var p=new URLSearchParams(location.hash.replace(/^#/,''));` +
  `var d=p.get('${HASH_PARAM}');if(!d||!${String(TOKEN)}.test(d))return;` +
  `var v=p.get('${VERSION_PARAM}');` +
  `sessionStorage.setItem('${STORAGE_KEY}',d);` +
  `sessionStorage.setItem('${VERSION_KEY}',v&&${String(VERSION)}.test(v)?String(Number(v)):'1');` +
  `var c=p.get('${PAY_CHANNEL_PARAM}');` +
  `if(c&&${String(PAY_CHANNEL)}.test(c))sessionStorage.setItem('${PAY_CHANNEL_KEY}',c);` +
  `else sessionStorage.removeItem('${PAY_CHANNEL_KEY}');` +
  `p.delete('${HASH_PARAM}');p.delete('${VERSION_PARAM}');p.delete('${PAY_CHANNEL_PARAM}');var r=p.toString();` +
  `history.replaceState(history.state,'',location.pathname+location.search+(r?'#'+r:''))` +
  `}catch(e){}})()`;

/** The secret of the installed app this tab runs in, or null in a plain browser. */
export function nativeDeviceToken(): string | null {
  return captureNativeDevice();
}

/** The channel version of the installed app this tab runs in: 0 in a plain browser, 1 for an app that sent no `nv`. */
export function nativeChannelVersion(): number {
  if (captureNativeDevice() === null) return 0;
  try {
    return toVersion(window.sessionStorage.getItem(VERSION_KEY));
  } catch {
    return 1;
  }
}

/**
 * The payment channel of the installed app this tab runs in (`bazaar`, …), or
 * null in a plain browser and in an app that names none. Sent with every
 * checkout so the API picks that store's payment service.
 */
export function nativePayChannel(): string | null {
  if (captureNativeDevice() === null) return null;
  try {
    const value = window.sessionStorage.getItem(PAY_CHANNEL_KEY);
    return value !== null && PAY_CHANNEL.test(value) ? value : null;
  } catch {
    return null;
  }
}

let lastPokeAt = Number.NEGATIVE_INFINITY;

/**
 * Ask the installed app to fetch its notifications and reminder alarms now.
 * Does nothing in a plain browser or an app older than version 2, and at most
 * once per `POKE_GAP_MS`. Chrome starts the intent only while a tap is still
 * "active" (a few seconds); outside one it quietly refuses, which is fine —
 * the app's own timer still comes. Never throws. Returns whether it fired.
 */
export function pokeNativeChannel(now: number = Date.now()): boolean {
  try {
    if (nativeChannelVersion() < POKE_MIN_VERSION) return false;
    if (now - lastPokeAt < POKE_GAP_MS) return false;
    lastPokeAt = now;
    window.location.href = POKE_URL;
    return true;
  } catch {
    return false;
  }
}
