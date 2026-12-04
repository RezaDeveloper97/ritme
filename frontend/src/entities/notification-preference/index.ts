// Public API of the `notification-preference` entity (B-N1-11): the user's notification settings, read by the
// settings screen and by every form that offers a reminder channel (features/sms-reminder). Import only from here.
export { NOTIFICATION_SETTINGS_PATH, notificationSettingsKeys, useNotificationSettings } from './api/queries';
export {
  applyPatch,
  type CategoryCode,
  type CategoryGroup,
  type CategoryItem,
  displayClock,
  type GroupCode,
  isClock,
  KNOWN_CATEGORIES,
  type NotificationSettings,
  type SettingsPatch,
  settingsSchema,
  SMS_CODES,
  smsAllowedFor,
  type SmsCode,
} from './model/settings';
