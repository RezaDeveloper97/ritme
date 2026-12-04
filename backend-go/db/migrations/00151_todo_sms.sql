-- 00151_todo_sms.sql — «یادآور پیامکی» on a to-do task (Ritme Plus, internal/remindersms): a task with «یادآور» on
-- may also tick «پیامک»; for a Plus subscriber its reminder is then texted on top of the push, like the medication and
-- appointment reminders of goose 00122.
--
-- todo_tasks.sms         the task's own «یادآور پیامکی» tick (needs remind = 1, validated in Go).
-- todo_reminder_sms      one row per task reminder occurrence the SMS worker handled, claimed with INSERT IGNORE so two
--                        processes never text it twice (the twin of reminder_sms, whose reminder_id points at
--                        `reminders`); occurrence = "Y-m-d HH:MM". Counted with reminder_sms for the daily cap.
--
-- Laravel twin: 2026_12_04_000151_add_todo_sms.php (schema only).

-- +goose Up
ALTER TABLE `todo_tasks` ADD COLUMN IF NOT EXISTS `sms` tinyint(1) NOT NULL DEFAULT 0 AFTER `remind`;

CREATE TABLE IF NOT EXISTS `todo_reminder_sms` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `task_id` bigint(20) unsigned NOT NULL,
  `occurrence` varchar(32) NOT NULL,
  `sent` tinyint(1) NOT NULL DEFAULT 0,
  `sent_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `todo_reminder_sms_task_id_occurrence_unique` (`task_id`,`occurrence`),
  KEY `todo_reminder_sms_user_id_sent_at_index` (`user_id`,`sent_at`),
  CONSTRAINT `todo_reminder_sms_task_id_foreign` FOREIGN KEY (`task_id`) REFERENCES `todo_tasks` (`id`) ON DELETE CASCADE,
  CONSTRAINT `todo_reminder_sms_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS `todo_reminder_sms`;
ALTER TABLE `todo_tasks` DROP COLUMN IF EXISTS `sms`;
