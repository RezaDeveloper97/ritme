/**
 * Where the floating bottom nav is shown (Night & Bloom, B-N1-04,
 * docs/night-bloom/nav.md «Where the nav is shown").
 *
 * The nav belongs to **tab roots and first-level hubs** only. Screens with a
 * back-button header, onboarding, checkout, forms and sheets never show it.
 * Paths are locale-agnostic (no `/fa` prefix). A screen task that adds a new
 * hub appends it here — the widget itself never changes for that.
 */

/** Exact paths that show the nav. */
export const NAV_ROOT_PATHS: readonly string[] = [
  '/home',
  '/calendar',
  '/services',
  '/profile',
  '/pregnancy',
  '/pregnancy/weeks',
  '/postpartum',
  '/children',
  '/companion',
  '/companion/calendar', // companion: «تقویم» tab (his reminders + her likely period days)
  '/companion/learn', // companion v2: «یادگیری» tab (compLearn)
  '/companion/actions', // companion v2: «اقدام‌ها» tab (compCards)
  '/analysis',
  '/menopause/score', // CB-MENO-08: menopause mode tab «علائم» (nbl_Meno_Score)
  '/ivf', // CB-IVF-02: IVF «امروز» (nbl_IVF_Home, TTC + «IVF/IUI»)
  '/ivf/meds', // CB-IVF-03: IVF stage tab «درمان» (nbl_IVF_Meds)
  '/vitals', // B-N6-02: «علائم حیاتی» hub (nbl_Vitals_Hub, خدمات tab)
  '/programs', // CB-COND-02: «برنامه‌های مراقبت» hub (nbl_Cond_Hub, خدمات tab)
  '/programs/pelvic', // CB-PELV-02: «کف لگن و مثانه» (nbl_Pelvic_Plan, خدمات tab)
  '/todo', // B-N6-08: «کارهای من» (nbl_Todo_Home, خدمات tab since 2026-12-04)
  '/learn', // B-N8-03: «دوره‌های من» (nbl_Learn_Hub, من tab)
  '/learn/downloads', // B-N8-04: «دانلودها» (nbl_Learn_Downloads, من tab)
  '/assistant', // B-N7-07: «کلینیک دستیار» hub (nbl_v18_AssistantHub, خدمات tab)
  '/insurance', // CB-INS-03: insurance home (nbl_Ins_Home, خدمات tab) — the screen mounts the nav only in the home state, not on the setup form
  '/city-services', // CB-DIR-06: «مادر و کودک» directory home (nbl_Dir_Home, خدمات tab) — the screen mounts the nav only in the home state, not in the list view
  // CB-NAV-03 (IA_Nav «نوار تب»: hidden on forms / log): the transitional `/log` (B-N3-03) and
  // `/pregnancy/calendar` (B-N1-14) entries are gone — both screens now have a back/close header.
];

/** Prefixes whose sub-paths also show the nav (`/pregnancy/weeks/12`, `/analysis/symptoms`). */
export const NAV_ROOT_PREFIXES: readonly string[] = ['/pregnancy/weeks/', '/analysis/'];

/**
 * Path patterns that show the nav: the child home `/children/<id>` (v16_ChildHome, the «کودک» tab, B-N5-05) —
 * but not `/children/new`, `/children/<id>/edit` or the growth/vaccines/… sub-screens (back headers).
 */
export const NAV_ROOT_PATTERNS: readonly RegExp[] = [/^\/children\/\d+$/];

/** Should the bottom nav render on `pathname` (locale already stripped)? */
export function isNavRootPath(pathname: string): boolean {
  const path = pathname.length > 1 && pathname.endsWith('/') ? pathname.slice(0, -1) : pathname;
  return (
    NAV_ROOT_PATHS.includes(path) ||
    NAV_ROOT_PREFIXES.some((p) => path.startsWith(p)) ||
    NAV_ROOT_PATTERNS.some((re) => re.test(path))
  );
}
