-- The shared reminder feed (M13 BE07-5 / BE10-4 / BE10-5 / FE15B-5, internal/care/scheduled.go): the reminders that
-- are not medication doses or care appointments, pushed by Web Push and listed by GET /care/upcoming.

-- name: ListPushUserIDs :many
-- Every user with at least one push subscription who is not blocked: the feed's working set.
SELECT DISTINCT ps.user_id FROM `push_subscriptions` ps
JOIN `users` u ON u.id = ps.user_id AND u.blocked_at IS NULL
ORDER BY ps.user_id;

-- name: ListFeedRemindersOfUsers :many
-- The active custom / doctor reminders (the legacy «یادآورها» sheet, the BBT reminder) of the given users.
SELECT * FROM `reminders`
WHERE user_id IN (sqlc.slice(user_ids)) AND `type` IN ('custom', 'doctor') AND is_active = 1
ORDER BY user_id, id;

-- name: ClaimScheduledPush :execrows
-- 1 = this process pushes the reminder; 0 = another one already did (or released it: ReclaimScheduledPush).
INSERT IGNORE INTO `scheduled_pushes` (user_id, push_key, sent_at) VALUES (?, ?, ?);

-- name: ListReleasedScheduledPushes :many
-- The released claims among the keys due in this tick (push_retry.go marker).
SELECT push_key, sent_at FROM `scheduled_pushes`
WHERE push_key IN (sqlc.slice(push_keys)) AND sent_at < sqlc.arg(released_before);

-- name: ReclaimScheduledPush :execrows
UPDATE `scheduled_pushes` SET sent_at = sqlc.arg(now)
WHERE push_key = sqlc.arg(push_key) AND sent_at = sqlc.arg(released_at);

-- name: ReleaseScheduledPush :exec
UPDATE `scheduled_pushes` SET sent_at = sqlc.arg(released_at) WHERE push_key = sqlc.arg(push_key);

-- name: PruneScheduledPushes :exec
-- Old claims; a released marker (year 2000) is old by construction, so it goes with them once its key is past.
DELETE FROM `scheduled_pushes` WHERE sent_at < sqlc.arg(sent_before);

-- name: CountUserRemindersOfType :one
-- A user's reminders of one type (the legacy /reminders row cap, care.ReminderCaps).
SELECT COUNT(*) FROM `reminders` WHERE user_id = ? AND `type` = ?;
