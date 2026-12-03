-- Admin broadcasts (goose 00139): a notification for a list of mobiles, a saved segment or everyone. The job writes
-- inbox rows (user_notifications, type `announcement`); the inbox push sender does the rest.

-- name: CreateAdminBroadcast :execlastid
INSERT INTO `admin_broadcasts` (title, body, action_url, audience, audience_meta, status, created_by, created_at, updated_at)
VALUES (sqlc.arg(title), sqlc.arg(body), sqlc.arg(action_url), sqlc.arg(audience), sqlc.arg(audience_meta), 'queued',
        sqlc.arg(created_by), sqlc.arg(now), sqlc.arg(now));

-- name: GetAdminBroadcast :one
SELECT * FROM `admin_broadcasts` WHERE id = ? LIMIT 1;

-- name: LockAdminBroadcast :one
-- The job's read of its row: held for the chunk's transaction, so two workers never fan the same chunk out.
SELECT * FROM `admin_broadcasts` WHERE id = ? LIMIT 1 FOR UPDATE;

-- name: CountAdminBroadcasts :one
SELECT COUNT(*) FROM `admin_broadcasts`;

-- name: ListAdminBroadcasts :many
SELECT b.*, a.name AS admin_name FROM `admin_broadcasts` b
LEFT JOIN `admins` a ON a.id = b.created_by
ORDER BY b.id DESC
LIMIT ? OFFSET ?;

-- name: AdvanceAdminBroadcast :exec
-- One chunk is written: move the cursor and add its rows.
UPDATE `admin_broadcasts`
SET status = 'sending', cursor_user_id = sqlc.arg(cursor_user_id), recipients = recipients + sqlc.arg(added),
    started_at = COALESCE(started_at, sqlc.arg(now)), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: FinishAdminBroadcast :exec
UPDATE `admin_broadcasts`
SET status = sqlc.arg(status), started_at = COALESCE(started_at, sqlc.arg(now)), finished_at = sqlc.arg(now),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ListBroadcastUsersByMobile :many
-- The accounts behind a list of normalised mobiles (users.mobile is UNIQUE); blocked accounts are left out.
SELECT id, mobile FROM `users` WHERE mobile IN (sqlc.slice(mobiles)) AND blocked_at IS NULL ORDER BY id;

-- name: CountBroadcastPushUsers :one
-- How many of these users have at least one Web Push subscription (the preview's «اعلان فعال»).
SELECT COUNT(DISTINCT user_id) FROM `push_subscriptions` WHERE user_id IN (sqlc.slice(user_ids));

-- name: CountBroadcastAudience :one
-- The size of a filtered audience: every account that is not blocked and matches the directory filters (NULL = no
-- filter; the same columns as CountAdminDirectory). push_only = 1 counts only users with a Web Push subscription.
SELECT COUNT(*) FROM `users` u
LEFT JOIN `admin_user_activity` a ON a.user_id = u.id
WHERE u.blocked_at IS NULL
  AND (sqlc.narg(created_from) IS NULL OR u.created_at >= sqlc.narg(created_from))
  AND (sqlc.narg(created_to) IS NULL OR u.created_at < sqlc.narg(created_to))
  AND (sqlc.narg(plan) IS NULL OR a.plan = sqlc.narg(plan))
  AND (sqlc.narg(churn) IS NULL OR a.churn = sqlc.narg(churn))
  AND (sqlc.narg(mode) IS NULL OR a.mode = sqlc.narg(mode))
  AND (sqlc.narg(data_quality) IS NULL OR a.data_quality = sqlc.narg(data_quality))
  AND (sqlc.narg(main_warning) IS NULL OR a.main_warning = sqlc.narg(main_warning))
  AND (sqlc.narg(active_since) IS NULL OR a.last_activity_at >= sqlc.narg(active_since))
  AND (sqlc.narg(inactive_before) IS NULL OR a.last_activity_at IS NULL OR a.last_activity_at < sqlc.narg(inactive_before))
  AND (sqlc.arg(push_only) = 0 OR EXISTS (SELECT 1 FROM `push_subscriptions` ps WHERE ps.user_id = u.id));

-- name: NextBroadcastBound :one
-- The last user id of the next chunk after the cursor (0 = no user is left).
SELECT CAST(COALESCE(MAX(t.id), 0) AS UNSIGNED) AS bound
FROM (SELECT u.id FROM `users` u WHERE u.id > sqlc.arg(after_id) ORDER BY u.id LIMIT ?) t;

-- name: InsertBroadcastNotices :execrows
-- One chunk of a filtered broadcast: an inbox row for every matching account in (after_id, upto_id].
INSERT INTO `user_notifications` (user_id, `type`, title, body, action_url, data, created_at, updated_at)
SELECT u.id, 'announcement', sqlc.arg(title), sqlc.arg(body), sqlc.arg(action_url), sqlc.arg(data), sqlc.arg(now), sqlc.arg(now)
FROM `users` u
LEFT JOIN `admin_user_activity` a ON a.user_id = u.id
WHERE u.id > sqlc.arg(after_id) AND u.id <= sqlc.arg(upto_id)
  AND u.blocked_at IS NULL
  AND (sqlc.narg(created_from) IS NULL OR u.created_at >= sqlc.narg(created_from))
  AND (sqlc.narg(created_to) IS NULL OR u.created_at < sqlc.narg(created_to))
  AND (sqlc.narg(plan) IS NULL OR a.plan = sqlc.narg(plan))
  AND (sqlc.narg(churn) IS NULL OR a.churn = sqlc.narg(churn))
  AND (sqlc.narg(mode) IS NULL OR a.mode = sqlc.narg(mode))
  AND (sqlc.narg(data_quality) IS NULL OR a.data_quality = sqlc.narg(data_quality))
  AND (sqlc.narg(main_warning) IS NULL OR a.main_warning = sqlc.narg(main_warning))
  AND (sqlc.narg(active_since) IS NULL OR a.last_activity_at >= sqlc.narg(active_since))
  AND (sqlc.narg(inactive_before) IS NULL OR a.last_activity_at IS NULL OR a.last_activity_at < sqlc.narg(inactive_before));

-- name: InsertBroadcastNoticesForUsers :execrows
-- A broadcast to named accounts (audience `mobiles`): one inbox row each, blocked accounts left out.
INSERT INTO `user_notifications` (user_id, `type`, title, body, action_url, data, created_at, updated_at)
SELECT u.id, 'announcement', sqlc.arg(title), sqlc.arg(body), sqlc.arg(action_url), sqlc.arg(data), sqlc.arg(now), sqlc.arg(now)
FROM `users` u
WHERE u.id IN (sqlc.slice(user_ids)) AND u.blocked_at IS NULL;

-- name: LockBroadcastsNamingUser :many
-- Account deletion: the `mobiles` broadcasts whose recipient list (audience_meta.user_ids) still names this user,
-- locked for the delete's transaction (the fan-out job locks the same rows).
SELECT id, audience_meta FROM `admin_broadcasts`
WHERE JSON_CONTAINS(audience_meta, CAST(sqlc.arg(user_id) AS CHAR), '$.user_ids') = 1
ORDER BY id
FOR UPDATE;

-- name: SetAdminBroadcastAudienceMeta :exec
UPDATE `admin_broadcasts` SET audience_meta = sqlc.arg(audience_meta) WHERE id = sqlc.arg(id);
