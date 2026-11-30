-- 00142_native_devices.sql — the Android app's own notification channel (no FCM): one row per installed app. The app
-- makes a random secret, the signed-in web app binds it to the account (POST /push/native-devices) and the app then
-- asks POST /push/native/poll for the inbox rows after cursor_id. Only the sha256 of the secret is stored.
--
-- Laravel twin: 2026_11_30_000142_create_native_devices_table.php (schema only, no model).

-- +goose Up
CREATE TABLE IF NOT EXISTS `native_devices` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `token_hash` char(64) NOT NULL,
  `locale` varchar(5) NOT NULL DEFAULT 'fa',
  `cursor_id` bigint(20) unsigned NOT NULL DEFAULT 0,
  `last_polled_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `native_devices_token_hash_unique` (`token_hash`),
  KEY `native_devices_user_id_foreign` (`user_id`),
  CONSTRAINT `native_devices_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS `native_devices`;
