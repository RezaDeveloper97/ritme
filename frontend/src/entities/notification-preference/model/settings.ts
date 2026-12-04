import { z } from 'zod';

/**
 * Notification settings (B-N1-11) — GET/PUT /profile/notification-settings.
 * The server owns the category list and order (cycle · health · other); the
 * screen only renders what it gets, so a new category needs no client release
 * beyond its copy.
 */

export type CategoryCode =
  | 'before_period'
  | 'pms'
  | 'fertile_window'
  | 'daily_log'
  | 'medications'
  | 'appointments'
  | 'checkups'
  | 'vitals'
  | 'learning'
  | 'companion'
  | 'articles';

export type GroupCode = 'cycle' | 'health' | 'other';

/** The codes this build has copy for; unknown codes from a newer server are hidden. */
export const KNOWN_CATEGORIES: readonly CategoryCode[] = [
  'before_period',
  'pms',
  'fertile_window',
  'daily_log',
  'medications',
  'appointments',
  'checkups',
  'vitals',
  'learning',
  'companion',
  'articles',
];
const KNOWN_GROUPS: readonly GroupCode[] = ['cycle', 'health', 'other'];

/** The reminder kinds Ritme Plus can text (the SMS section), in screen order. */
export type SmsCode = 'medications' | 'appointments';
export const SMS_CODES: readonly SmsCode[] = ['medications', 'appointments'];
const isSmsCode = (code: string): code is SmsCode => (SMS_CODES as readonly string[]).includes(code);

export interface CategoryItem {
  code: CategoryCode;
  enabled: boolean;
}

export interface CategoryGroup {
  code: GroupCode;
  items: CategoryItem[];
}

export interface NotificationSettings {
  groups: CategoryGroup[];
  quietHours: { enabled: boolean; start: string; end: string };
  neutralCopy: boolean;
  /** Plus: the master switch of the SMS section. Absent from an older server → true. */
  smsReminders: boolean;
  /** Plus: which reminder kinds may go out by SMS (under the master switch). Absent → all on. */
  smsCategories: Record<SmsCode, boolean>;
}

/** A partial PUT body — omitted keys keep their stored value. */
export interface SettingsPatch {
  categories?: Partial<Record<CategoryCode, boolean>>;
  quiet_hours?: { enabled?: boolean; start?: string; end?: string };
  neutral_copy?: boolean;
  sms_reminders?: boolean;
  sms_categories?: Partial<Record<SmsCode, boolean>>;
}

const isCategory = (code: string): code is CategoryCode => (KNOWN_CATEGORIES as readonly string[]).includes(code);
const isGroup = (code: string): code is GroupCode => (KNOWN_GROUPS as readonly string[]).includes(code);

/** Boundary parser (CLAUDE.md §10): unknown groups / categories are dropped. */
export const settingsSchema = z
  .object({
    groups: z
      .array(
        z.object({
          code: z.string(),
          items: z.array(z.object({ code: z.string(), enabled: z.boolean() })).default([]),
        }),
      )
      .default([]),
    quiet_hours: z
      .object({
        enabled: z.boolean().default(true),
        start: z.string().default('23:00'),
        end: z.string().default('08:00'),
      })
      .prefault({}),
    neutral_copy: z.boolean().default(true),
    sms_reminders: z.boolean().default(true),
    sms_categories: z.array(z.object({ code: z.string(), enabled: z.boolean() })).catch([]).default([]),
  })
  .transform(
    (raw): NotificationSettings => ({
      groups: raw.groups.flatMap((g) => {
        if (!isGroup(g.code)) return [];
        const items = g.items.flatMap((i) => (isCategory(i.code) ? [{ code: i.code, enabled: i.enabled }] : []));
        return items.length ? [{ code: g.code, items }] : [];
      }),
      quietHours: raw.quiet_hours,
      neutralCopy: raw.neutral_copy,
      smsReminders: raw.sms_reminders,
      smsCategories: smsCategoriesOf(raw.sms_categories),
    }),
  );

function smsCategoriesOf(items: { code: string; enabled: boolean }[]): Record<SmsCode, boolean> {
  const out: Record<SmsCode, boolean> = { medications: true, appointments: true };
  for (const i of items) if (isSmsCode(i.code)) out[i.code] = i.enabled;
  return out;
}

/**
 * Whether a reminder of `kind` may go out by SMS under these settings: the
 * master «یادآور پیامکی» switch and the kind's switch are both on (the server
 * gate, notifications.SMSEnabled).
 */
export function smsAllowedFor(s: NotificationSettings, kind: SmsCode): boolean {
  return s.smsReminders && s.smsCategories[kind];
}

/** The settings with `patch` applied — the optimistic cache value while a PUT is in flight. */
export function applyPatch(s: NotificationSettings, patch: SettingsPatch): NotificationSettings {
  const cats = patch.categories ?? {};
  return {
    groups: s.groups.map((g) => ({
      ...g,
      items: g.items.map((i) => (cats[i.code] === undefined ? i : { ...i, enabled: Boolean(cats[i.code]) })),
    })),
    quietHours: { ...s.quietHours, ...patch.quiet_hours },
    neutralCopy: patch.neutral_copy ?? s.neutralCopy,
    smsReminders: patch.sms_reminders ?? s.smsReminders,
    smsCategories: { ...s.smsCategories, ...stripUndefined(patch.sms_categories) },
  };
}

const CLOCK = /^([01]\d|2[0-3]):([0-5]\d)$/;

/** Whether `value` is the `HH:MM` the API accepts (what `<input type="time">` yields). */
export function isClock(value: string): boolean {
  return CLOCK.test(value);
}

/** «08:00» → «8:00» as drawn on the board; digits are localized by the caller. */
export function displayClock(value: string): string {
  const m = CLOCK.exec(value);
  return m ? `${Number(m[1])}:${m[2]}` : value;
}

function stripUndefined(patch: Partial<Record<SmsCode, boolean>> | undefined): Partial<Record<SmsCode, boolean>> {
  const out: Partial<Record<SmsCode, boolean>> = {};
  for (const code of SMS_CODES) if (patch?.[code] !== undefined) out[code] = patch[code];
  return out;
}
