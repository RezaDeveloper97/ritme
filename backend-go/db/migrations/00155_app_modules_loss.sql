-- 00155_app_modules_loss.sql — new app-module switch `loss` («اتمام بارداری و مراقبت از خودت»: /loss, /loss/care,
-- /loss/next and the «مراقبت از خودت» return rows). Data only, no schema.
--
-- Seeded OFF (user request, 2026-12-06: the section stays hidden until an admin turns it on in «ماژول‌های اپ»).
-- INSERT IGNORE: an admin edit made before this migration runs is never overwritten.

-- +goose Up
INSERT IGNORE INTO `app_modules` (`key`, `enabled`, `created_at`, `updated_at`) VALUES
  ('loss', 0, CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30'), CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30'));

-- +goose Down
DELETE FROM `app_modules` WHERE `key` = 'loss';
