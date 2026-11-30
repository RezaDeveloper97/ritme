import type { MetadataRoute } from 'next';

// Served at /manifest.webmanifest.
//
// - `id` stays "/" — changing it would make every existing install a different
//   app in the browser's eyes.
// - `start_url` is the unprefixed splash: "/" cost two redirects (/ → /fa →
//   /fa/splash) on every launch; "/splash" costs one, and the middleware still
//   picks the user's locale (a hard-coded "/fa/splash" would force fa on en
//   users). The manifest text is fa-only by design for M1 (dir/lang below too);
//   a per-locale manifest is future work.
// - `display: standalone`: the Android status bar and navigation bar (gesture
//   handle or the three buttons, Back included) stay visible and are painted
//   in the app's own colour (theme-color = live --page). Fullscreen hid them:
//   three-button users had to swipe up before they could press Back, and the
//   clock and notifications disappeared — immersive mode is for games and
//   video, not a daily health app. The installed TWA takes its display mode
//   from its own Android build (docs/twa-system-bars.md), not from here.
// - One theme/background colour: the manifest has no per-scheme colours, so it
//   carries the Night & Bloom light canvas (#F7F3FF = --page). The runtime
//   theme-color meta switches to #17112B at night (chromeInitScript / store).
// - Every icon is generated from one master (see public/icons); maskable icons
//   keep the round mark inside the 80% safe-zone circle on a white plate.
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: 'ریتمی، همراه سلامت زنان',
    short_name: 'ریتمی',
    description: 'پیگیری چرخهٔ قاعدگی و بارداری',
    id: '/',
    start_url: '/splash',
    scope: '/',
    display: 'standalone',
    orientation: 'portrait',
    dir: 'rtl',
    lang: 'fa',
    categories: ['health', 'medical', 'lifestyle'],
    background_color: '#F7F3FF',
    theme_color: '#F7F3FF',
    icons: [
      { src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
      { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
      { src: '/icons/maskable-192.png', sizes: '192x192', type: 'image/png', purpose: 'maskable' },
      { src: '/icons/maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
    ],
    shortcuts: [
      {
        name: 'ثبت امروز',
        short_name: 'ثبت',
        url: '/fa/log',
        icons: [
          { src: '/icons/shortcut-log-96.png', sizes: '96x96', type: 'image/png' },
          { src: '/icons/shortcut-log-192.png', sizes: '192x192', type: 'image/png' },
        ],
      },
      {
        name: 'تقویم',
        short_name: 'تقویم',
        url: '/fa/calendar',
        icons: [
          { src: '/icons/shortcut-calendar-96.png', sizes: '96x96', type: 'image/png' },
          { src: '/icons/shortcut-calendar-192.png', sizes: '192x192', type: 'image/png' },
        ],
      },
    ],
    screenshots: [
      {
        src: '/screenshots/home-narrow.png',
        sizes: '1080x2340',
        type: 'image/png',
        form_factor: 'narrow',
        label: 'صفحهٔ اصلی ریتمی',
      },
      {
        src: '/screenshots/calendar-narrow.png',
        sizes: '1080x2340',
        type: 'image/png',
        form_factor: 'narrow',
        label: 'تقویم چرخه',
      },
      {
        src: '/screenshots/home-wide.png',
        sizes: '1280x800',
        type: 'image/png',
        form_factor: 'wide',
        label: 'ریتمی روی صفحهٔ بزرگ',
      },
    ],
  };
}
