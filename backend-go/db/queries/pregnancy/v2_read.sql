-- Pregnancy v2 read model (T-M7-02, internal/pregnancy/v2): the Today screen's extras and the message
-- rows it reads. Every user-scoped query filters by user_id.

-- name: GetV2TodayExtras :one
-- One row for the Today screen: the unread alert count, the next upcoming non-cancelled
-- M3 appointment at or after `now`, and the first active care-plan item whose week window has not ended and that is
-- neither done nor booked (the next-visit fallback). As in the calendar (calendar.ResolveItem), an item is done or
-- booked when a non-cancelled appointment of this pregnancy (scheduled at or after `pregnancy_start`) links it through
-- meta.care_item_key (audit 2026-12 BE05-4). The users row only anchors the single result row.
-- The count is the unread pregnancy alerts of GET /pregnancy/v2/alerts (T-M10-08b, D-165): the active preg.* rows of
-- the alerts inbox (is_read = state <> active there). An active row is always open and the v2 list shows open rows
-- whatever their age, so `alerts_since` never hides one (the open_flag term); it stays in the signature for the callers.
SELECT
  (SELECT COUNT(*) FROM `message_inbox` mi
    WHERE mi.user_id = sqlc.arg(user_id) AND mi.rule_key LIKE 'preg.%' AND mi.state = 'active'
      AND (mi.last_at IS NULL OR mi.last_at >= sqlc.arg(alerts_since) OR mi.open_flag = 1)) AS unread_alerts,
  a.id AS appointment_id,
  a.title AS appointment_title,
  a.scheduled_at AS appointment_at,
  a.meta AS appointment_meta,
  ci.`key` AS care_item_key,
  ci.title AS care_item_title,
  ci.week_from AS care_item_week_from,
  ci.week_to AS care_item_week_to
FROM `users` u
LEFT JOIN `reminders` a ON a.id = (
  SELECT r.id FROM `reminders` r
  WHERE r.user_id = sqlc.arg(user_id) AND r.`type` = 'appointment'
    AND r.scheduled_at >= sqlc.arg(now)
    AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(r.meta, '$.status')), 'scheduled') <> 'cancelled'
  ORDER BY r.scheduled_at, r.id
  LIMIT 1
)
LEFT JOIN `pregnancy_care_items` ci ON ci.id = (
  SELECT c.id FROM `pregnancy_care_items` c
  WHERE c.is_active = 1 AND c.week_to >= sqlc.arg(current_week)
    AND NOT EXISTS (
      SELECT 1 FROM `reminders` lr
      WHERE lr.user_id = sqlc.arg(user_id) AND lr.`type` = 'appointment'
        AND lr.scheduled_at >= sqlc.arg(pregnancy_start)
        AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(lr.meta, '$.status')), 'scheduled') <> 'cancelled'
        AND JSON_UNQUOTE(JSON_EXTRACT(lr.meta, '$.care_item_key')) = c.`key`
    )
  ORDER BY c.week_from, c.sort_order, c.id
  LIMIT 1
)
WHERE u.id = sqlc.arg(user_id);

-- name: ListV2MessagePayloads :many
-- The live message_contents rows of one group/item in the given locales (request locale + default
-- language, for the fallback) — the week tip and the setup templates.
SELECT locale, payload FROM `message_contents`
WHERE `group` = sqlc.arg(message_group) AND item_key = sqlc.arg(item_key)
  AND is_active = 1 AND is_approved = 1 AND locale IN (sqlc.slice(locales));

-- name: ListV2MessageGroupPayloads :many
-- Every live message_contents row of one group in the given locales (request locale + default language)
-- — the Setup screen's copy (GET /pregnancy/v2/setup-copy, T-M7-20).
SELECT item_key, locale, payload FROM `message_contents`
WHERE `group` = sqlc.arg(message_group)
  AND is_active = 1 AND is_approved = 1 AND locale IN (sqlc.slice(locales));
