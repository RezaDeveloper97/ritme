-- Reminders by SMS for Ritme Plus (goose 00122, internal/remindersms). The sender passes the Plus users in; nothing
-- here reads a plus_ table.

-- name: ListActiveMedicationsOfUsers :many
SELECT * FROM `reminders`
WHERE `type` = 'medication' AND is_active = 1 AND user_id IN (sqlc.slice('user_ids'))
ORDER BY user_id, id;

-- name: ListActiveAppointmentsOfUsers :many
-- Appointments whose visit is inside the window (the caller derives remind-at and skips cancelled ones).
SELECT * FROM `reminders`
WHERE `type` = 'appointment' AND is_active = 1 AND user_id IN (sqlc.slice('user_ids'))
  AND scheduled_at >= sqlc.arg(from_at) AND scheduled_at < sqlc.arg(to_at)
ORDER BY user_id, scheduled_at, id;

-- name: ClaimReminderSMS :execrows
-- 1 = this process handles the occurrence; 0 = another one already did.
INSERT IGNORE INTO `reminder_sms` (user_id, reminder_id, occurrence, sent, sent_at)
VALUES (?, ?, ?, 0, ?);

-- name: MarkReminderSMSSent :exec
UPDATE `reminder_sms` SET sent = 1 WHERE reminder_id = ? AND occurrence = ?;

-- name: CountReminderSMSSince :one
-- The SMS a user was sent since a moment (the per-day cap): care reminders and to-do tasks together.
SELECT CAST(
  (SELECT COUNT(*) FROM `reminder_sms` r WHERE r.user_id = sqlc.arg(user_id) AND r.sent = 1 AND r.sent_at >= sqlc.arg(sent_at))
  + (SELECT COUNT(*) FROM `todo_reminder_sms` t WHERE t.user_id = sqlc.arg(user_id) AND t.sent = 1 AND t.sent_at >= sqlc.arg(sent_at))
AS SIGNED) AS sent_count;

-- name: PruneReminderSMS :exec
DELETE FROM `reminder_sms` WHERE sent_at < ?;

-- name: ListSMSTasksOfUsers :many
-- To-do tasks (goose 00147) whose reminder is also texted: open, «یادآور» and «پیامک» on, dated and timed, due in
-- [date_from, date_to] (the caller places each on the user's own clock).
SELECT id, user_id, title, due_date, due_time FROM `todo_tasks`
WHERE user_id IN (sqlc.slice('user_ids')) AND remind = 1 AND sms = 1 AND done_at IS NULL AND due_time IS NOT NULL
  AND due_date >= sqlc.arg(date_from) AND due_date <= sqlc.arg(date_to)
ORDER BY user_id, id;

-- name: ClaimTodoSMS :execrows
-- 1 = this process handles the task reminder occurrence; 0 = another one already did.
INSERT IGNORE INTO `todo_reminder_sms` (user_id, task_id, occurrence, sent, sent_at)
VALUES (?, ?, ?, 0, ?);

-- name: MarkTodoSMSSent :exec
UPDATE `todo_reminder_sms` SET sent = 1 WHERE task_id = ? AND occurrence = ?;

-- name: PruneTodoSMS :exec
DELETE FROM `todo_reminder_sms` WHERE sent_at < ?;

-- name: GetUserMobile :one
SELECT mobile FROM `users` WHERE id = ? LIMIT 1;
