-- 00139_admin_broadcasts.sql — notifications an admin sends to one user, a list of mobiles, a saved segment or
-- everyone (admin panel → «اعلان گروهی», internal/admin/broadcasts). A broadcast is one row here; the queue job
-- `admin.broadcast` fans it out into `user_notifications` rows (type `announcement`), and the existing inbox sender
-- (care.Pusher.TickNotices) pushes those by Web Push — quiet hours, «متن خنثی» and the retry rules stay in one place.
--
-- audience_meta: {} for `all`; {"segment_id", "segment_name", "filters"} for `segment` (the filters as they were
-- when it was sent); {"user_ids", "requested"} for `mobiles` — the numbers themselves are never stored.
-- cursor_user_id is the last user id the job handled: a chunk's rows and the cursor move in one transaction, so a
-- retried job never writes a user's row twice.
--
-- Laravel twin: 2026_11_29_000139_create_admin_broadcasts_table.php (schema only, no model).

-- +goose Up
CREATE TABLE IF NOT EXISTS `admin_broadcasts` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `title` json NOT NULL,
  `body` json DEFAULT NULL,
  `action_url` varchar(255) DEFAULT NULL,
  `audience` varchar(16) NOT NULL,
  `audience_meta` json NOT NULL,
  `status` varchar(16) NOT NULL DEFAULT 'queued',
  `cursor_user_id` bigint(20) unsigned NOT NULL DEFAULT 0,
  `recipients` int(10) unsigned NOT NULL DEFAULT 0,
  `created_by` bigint(20) unsigned DEFAULT NULL,
  `started_at` datetime DEFAULT NULL,
  `finished_at` datetime DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE IF EXISTS `admin_broadcasts`;
