-- 00144_pregnancy_episode_archive.sql — finding BE05-1 (docs/quality-2026-12/findings.md), user decision 2026-12-03:
-- "archive the previous pregnancy's data".
--
-- pregnancy_weekly_logs (UNIQUE user_id + pregnancy_week) and pregnancy_week_user_state (UNIQUE user_id + week) have
-- no pregnancy key, so a later pregnancy read and overwrote the earlier one's rows (B's week 10 showed A's weight, BP
-- and ticked checklist). When a NEW pregnancy episode starts (POST /pregnancy/activate or /pregnancy/onboarding while
-- the profile was not in pregnancy mode — internal/pregnancy/episode.go) the user's rows move here, in the same
-- transaction as the profile save, and the live tables start empty for the new pregnancy.
--
-- Each archive row = the live row's columns + source_id (its id in the live table) + archived_at + the episode marker:
-- the previous pregnancy's LMP and due date as the profile held them when it was archived (NULL when unknown).
-- Only these two tables collide: every other pregnancy log is keyed by date or time (symptom logs, fetal movements,
-- daily extras, kick / contraction sessions), the alerts are archived in the inbox when a pregnancy ends.
--
-- Account deletion: user_id cascades like the live tables. Account export: accountexport pregnancy_tools.
-- No backfill: rows already mixed by two pregnancies before this migration stay as they are.
--
-- Laravel twin: backend/database/migrations/2026_12_03_000144_create_pregnancy_episode_archive_tables.php (schema only;
-- production Laravel never reads or writes these tables).

-- +goose Up
CREATE TABLE IF NOT EXISTS `pregnancy_weekly_logs_archive` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `source_id` bigint(20) unsigned NOT NULL,
  `episode_lmp_date` date DEFAULT NULL,
  `episode_due_date` date DEFAULT NULL,
  `archived_at` timestamp NULL DEFAULT NULL,
  `log_date` date NOT NULL,
  `pregnancy_week` int(11) NOT NULL,
  `weight` decimal(5,2) DEFAULT NULL,
  `swelling_locations` json DEFAULT NULL,
  `has_swelling` tinyint(1) DEFAULT NULL,
  `has_shortness_of_breath` tinyint(1) DEFAULT NULL,
  `has_blood_pressure_device` tinyint(1) NOT NULL DEFAULT 0,
  `systolic_pressure` int(11) DEFAULT NULL,
  `diastolic_pressure` int(11) DEFAULT NULL,
  `fasting_blood_sugar` decimal(5,2) DEFAULT NULL,
  `post_meal_blood_sugar` decimal(5,2) DEFAULT NULL,
  `overall_mood` varchar(255) DEFAULT NULL,
  `has_anxiety` tinyint(1) DEFAULT NULL,
  `anxiety_severity` varchar(255) DEFAULT NULL,
  `has_mood_swings` tinyint(1) DEFAULT NULL,
  `mood_swings_severity` varchar(255) DEFAULT NULL,
  `has_depression_feelings` tinyint(1) DEFAULT NULL,
  `depression_severity` varchar(255) DEFAULT NULL,
  `notes` text DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `pregnancy_weekly_logs_archive_user_id_archived_at_index` (`user_id`,`archived_at`),
  CONSTRAINT `pregnancy_weekly_logs_archive_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `pregnancy_week_user_state_archive` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `source_id` bigint(20) unsigned NOT NULL,
  `episode_lmp_date` date DEFAULT NULL,
  `episode_due_date` date DEFAULT NULL,
  `archived_at` timestamp NULL DEFAULT NULL,
  `week` tinyint(3) unsigned NOT NULL,
  `done_task_keys` json DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `pregnancy_week_user_state_archive_user_id_archived_at_index` (`user_id`,`archived_at`),
  CONSTRAINT `pregnancy_week_user_state_archive_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS `pregnancy_week_user_state_archive`;
DROP TABLE IF EXISTS `pregnancy_weekly_logs_archive`;
