-- The Android app's own notification channel (goose 00142): devices bound to an account and the inbox rows a device
-- has not confirmed yet.

-- name: UpsertNativeDevice :exec
-- One row per installed app; an app that changes account moves to the new user and starts from her newest row
-- (cursor_id is assigned before user_id on purpose: the comparison must see the old owner).
INSERT INTO `native_devices` (user_id, token_hash, locale, cursor_id, created_at, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(locale), sqlc.arg(cursor_id), sqlc.arg(now), sqlc.arg(now))
ON DUPLICATE KEY UPDATE
  cursor_id = IF(user_id = VALUES(user_id), cursor_id, VALUES(cursor_id)),
  user_id = VALUES(user_id), locale = VALUES(locale), updated_at = VALUES(updated_at);

-- name: CountNativeDevices :one
SELECT COUNT(*) FROM `native_devices` WHERE user_id = ?;

-- name: DeleteOldestNativeDevice :exec
DELETE FROM `native_devices` WHERE user_id = ? ORDER BY updated_at ASC, id ASC LIMIT 1;

-- name: DeleteNativeDevice :execrows
DELETE FROM `native_devices` WHERE user_id = ? AND token_hash = ?;

-- name: GetNativeDeviceByToken :one
-- A blocked user's device answers like an unknown one (BE10-3).
SELECT nd.* FROM `native_devices` nd
JOIN `users` u ON u.id = nd.user_id AND u.blocked_at IS NULL
WHERE nd.token_hash = ?;

-- name: NewestNotificationID :one
-- The user's newest inbox row (0 = none): where a new device starts and the most a device may confirm.
SELECT CAST(COALESCE(MAX(id), 0) AS UNSIGNED) FROM `user_notifications` WHERE user_id = ?;

-- name: TouchNativeDevice :exec
-- One poll: the device confirmed everything up to cursor_id (never moves back).
UPDATE `native_devices`
SET cursor_id = GREATEST(cursor_id, sqlc.arg(cursor_id)), last_polled_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ListNativeNotices :many
-- Unread inbox rows after the device's cursor, oldest first (the columns of ListUnpushedNotifications).
SELECT id, user_id, `type`, title, body, action_url, read_at, created_at, pushed_at
FROM `user_notifications`
WHERE user_id = sqlc.arg(user_id) AND id > sqlc.arg(after_id) AND read_at IS NULL
  AND created_at > sqlc.arg(created_after)
ORDER BY id
LIMIT ?;
