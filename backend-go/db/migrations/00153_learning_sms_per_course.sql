-- 00153_learning_sms_per_course.sql — the «دوره برایت باز شد» SMS goes out once per course, naming it: a grant that
-- opens a group queues one outbox row per course of the group, the dispatcher texts that course's title.
--
-- learning_sms_outbox.course_id   the course the row is about. NULL = a row queued before this migration (one row per
--                                 grant): the dispatcher texts the grant's first course for it.
--
-- Laravel twin: 2026_12_05_000153_add_learning_sms_outbox_course_id.php (schema only).

-- +goose Up
ALTER TABLE `learning_sms_outbox`
  ADD COLUMN IF NOT EXISTS `course_id` bigint(20) unsigned DEFAULT NULL AFTER `grant_id`,
  ADD CONSTRAINT `learning_sms_outbox_course_id_foreign` FOREIGN KEY IF NOT EXISTS (`course_id`) REFERENCES `learning_courses` (`id`) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE `learning_sms_outbox` DROP FOREIGN KEY IF EXISTS `learning_sms_outbox_course_id_foreign`;
ALTER TABLE `learning_sms_outbox` DROP INDEX IF EXISTS `learning_sms_outbox_course_id_foreign`;
ALTER TABLE `learning_sms_outbox` DROP COLUMN IF EXISTS `course_id`;
