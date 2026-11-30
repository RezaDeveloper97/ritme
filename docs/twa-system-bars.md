# System bars: always visible

**Decision:** the installed app shows the Android status bar and navigation bar at all times (gesture handle or the
three buttons — Back, Home, Recents). `display: standalone`, never `fullscreen` / immersive.

Why:

- Immersive mode is for games, video and readers. In a daily health app the three-button user had to swipe up from
  the bottom before every Back (`docs/back-navigation.md`), and the clock, battery and notifications were hidden.
- With the bars in place the system owns the top and bottom edges, so content no longer sits on the glass
  (the `--safe-top` / `--safe-bottom` floors in `globals.css` stay as breathing room).
- The bars are painted in the app's canvas colour (`--page`: `#F7F3FF` light, `#17112B` dark), so the app still
  doesn't read as a web page.

## Where it is set

| Install | Display mode comes from | Status |
|---|---|---|
| PWA installed from the browser | `frontend/src/app/manifest.ts` → `display: 'standalone'` | done; takes effect when Chrome refreshes the installed manifest (usually within a day) or on reinstall |
| TWA (`web.ritme.app`, Play / APK) | the Android project's own config, baked into the APK | **needs a new build** — the project is not in this repository |

## TWA project change (Bubblewrap `twa-manifest.json`)

```json
{
  "display": "standalone",
  "themeColor": "#F7F3FF",
  "themeColorDark": "#17112B",
  "navigationColor": "#F7F3FF",
  "navigationColorDark": "#17112B",
  "navigationDividerColor": "#F7F3FF",
  "navigationDividerColorDark": "#17112B",
  "backgroundColor": "#F7F3FF"
}
```

Then raise `appVersionCode`, run `bubblewrap update` and `bubblewrap build`, and ship the new APK/AAB. The colour
literals belong to the Android project; in `frontend/src` the only sanctioned literal stays `manifest.ts`.

Built with PWABuilder instead: Android package options → Display mode **Standalone**, Status bar / Navigation bar
colour as above. Hand-written `android-browser-helper` project: remove the `DISPLAY_MODE` meta-data (or set it to
standalone) on `LauncherActivity`, and set `STATUS_BAR_COLOR` / `NAVIGATION_BAR_COLOR` (+ `_DARK`) meta-data.

## Check on a device

1. Gesture navigation and three-button navigation (Settings → System → Gestures → System navigation).
2. The status bar and the nav bar are visible on every screen, light and dark, in the app's colour, with readable
   icons (dark icons on the light canvas, light icons at night).
3. A sheet open → Back closes only the sheet (`docs/back-navigation.md`), with the button always reachable.
4. No content hidden behind either bar; the header's first row and the last button have their usual spacing.
