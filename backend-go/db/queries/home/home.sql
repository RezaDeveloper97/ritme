-- Home page (backend/app/Services/HomePage/**, HomeController). The daily suggestion («پیشنهاد امروز», D-219) reads
-- through internal/challenges (db/queries/challenges).
-- The cycle inputs (profile, cycle_histories, the daily-log window) come from the cycle service
-- (db/queries/cycle/engine.sql); these are the home-only reads and the notification writes.
-- `whereDate(col, $d)` on a DATE column is plain equality; ties that Laravel leaves to MariaDB come
-- back in primary-key order and are made explicit with `id`.

-- name: CountUnreadNotifications :one
-- $user->appNotifications()->unread()->count().
SELECT COUNT(*) FROM `user_notifications` WHERE user_id = ? AND read_at IS NULL;

-- name: GetDoctorReminder :one
-- $user->reminders()->active()->ofType('doctor')->relevantOn($date)->orderBy('scheduled_at')->first().
SELECT id, title, subtitle, notes, scheduled_at, recurrence, recurrence_time, meta
FROM `reminders`
WHERE user_id = sqlc.arg(user_id) AND is_active = 1 AND `type` = 'doctor'
  AND ((recurrence <> 'none'
        AND (starts_on IS NULL OR starts_on <= sqlc.arg(day))
        AND (ends_on IS NULL OR ends_on >= sqlc.arg(day)))
    OR (recurrence = 'none' AND scheduled_at IS NOT NULL AND scheduled_at >= sqlc.arg(day_start)))
ORDER BY scheduled_at, id
LIMIT 1;

-- name: GetMedicationReminder :one
-- ...->ofType('medication')->relevantOn($date)->orderByRaw('COALESCE(recurrence_time, TIME(scheduled_at))')->first().
SELECT id, title, subtitle, notes, scheduled_at, recurrence, recurrence_time, meta
FROM `reminders`
WHERE user_id = sqlc.arg(user_id) AND is_active = 1 AND `type` = 'medication'
  AND ((recurrence <> 'none'
        AND (starts_on IS NULL OR starts_on <= sqlc.arg(day))
        AND (ends_on IS NULL OR ends_on >= sqlc.arg(day)))
    OR (recurrence = 'none' AND scheduled_at IS NOT NULL AND scheduled_at >= sqlc.arg(day_start)))
ORDER BY COALESCE(recurrence_time, TIME(scheduled_at)), id
LIMIT 1;

-- name: ListHomeRemindersV6 :many
-- v6 home (T-M9-34b): GetDoctorReminder and GetMedicationReminder in one read — the first relevant reminder of each
-- type in that query's own order (doctor: scheduled_at, id; medication: COALESCE(recurrence_time, TIME(scheduled_at)),
-- id). At most one row per type.
SELECT id, `type`, title, subtitle, notes, scheduled_at, recurrence, recurrence_time, meta
FROM (
    SELECT id, `type`, title, subtitle, notes, scheduled_at, recurrence, recurrence_time, meta,
           ROW_NUMBER() OVER (
               PARTITION BY `type`
               ORDER BY CASE WHEN `type` = 'doctor' THEN scheduled_at END,
                        CASE WHEN `type` = 'medication' THEN COALESCE(recurrence_time, TIME(scheduled_at)) END,
                        id
           ) AS rn
    FROM `reminders`
    WHERE user_id = sqlc.arg(user_id) AND is_active = 1 AND `type` IN ('doctor', 'medication')
      AND ((recurrence <> 'none'
            AND (starts_on IS NULL OR starts_on <= sqlc.arg(day))
            AND (ends_on IS NULL OR ends_on >= sqlc.arg(day)))
        OR (recurrence = 'none' AND scheduled_at IS NOT NULL AND scheduled_at >= sqlc.arg(day_start)))
) AS r
WHERE rn = 1;

-- name: ListPublishedHomeArticles :many
-- Article::published(), whole table in sort_order, id (T-M9-13b: a configcache snapshot). forPhase($candidates)
-- (untagged, or JSON_OVERLAPS with the candidates), the `cycle_phases is null` ordering and limit(6) are applied in Go.
-- Companion articles (audience = companion, goose 00148) are never a woman's reading.
SELECT id, slug, title, excerpt, cycle_phases, category, read_time_minutes, image_url, image_path
FROM `articles`
WHERE is_published = 1 AND audience <> 'companion'
ORDER BY sort_order, id;

-- name: CountUserNotifications :one
SELECT COUNT(*) FROM `user_notifications` WHERE user_id = ?;

-- name: ListUserNotifications :many
-- $user->appNotifications()->orderByDesc('created_at')->paginate($perPage).
SELECT id, `type`, title, body, action_url, read_at, created_at
FROM `user_notifications`
WHERE user_id = ?
ORDER BY created_at DESC, id
LIMIT ? OFFSET ?;

-- name: GetNotificationOwner :one
-- Route-model binding {notification}.
SELECT id, user_id, read_at FROM `user_notifications` WHERE id = ? LIMIT 1;

-- name: MarkNotificationRead :exec
-- $notification->update(['read_at' => now()]) (touches updated_at).
UPDATE `user_notifications` SET read_at = ?, updated_at = ? WHERE id = ?;

-- name: MarkAllNotificationsRead :execrows
-- $user->appNotifications()->unread()->update(['read_at' => now()]) (Eloquent adds updated_at).
UPDATE `user_notifications` SET read_at = ?, updated_at = ?
WHERE user_id = ? AND read_at IS NULL;
