-- 00146_scheduled_pushes.sql — the reminders of the shared reminder feed already pushed by Web Push (M13 BE07-5,
-- BE10-4, BE10-5, FE15B-5): vitals plan items, cycle reminders (before period, PMS, fertile window, daily pill), to-do
-- reminders and the legacy custom / doctor reminders. One row per occurrence, claimed with INSERT IGNORE so two
-- processes never push it twice (the twin of reminder_pushes for reminders that are not medication doses). push_key
-- is "<user>:<kind>:<ref>:<Y-m-d>:<HH:MM>" (care.ScheduledKey).
--
-- Laravel twin: 2026_12_03_000146_create_scheduled_pushes_table.php (schema only, no model).

-- +goose Up
CREATE TABLE IF NOT EXISTS `scheduled_pushes` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `push_key` varchar(120) NOT NULL,
  `sent_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `scheduled_pushes_push_key_unique` (`push_key`),
  KEY `scheduled_pushes_user_id_foreign` (`user_id`),
  CONSTRAINT `scheduled_pushes_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS `scheduled_pushes`;
