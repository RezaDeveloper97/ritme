-- 00147_services_assistant_beta.sql — «خدمات» hub care tiles (user request, 2026-12-04). Data only, no schema.
--
-- assistant  the health assistant (/assistant, through the AI gate) has shipped: the tile is linked and carries the
--            «آزمایشی» (beta) badge instead of «به‌زودی» — meta.href + meta.badge = "beta".
-- doctors    «پزشک و ماما» is not open to users yet: the tile is hidden (is_active 0) instead of showing «به‌زودی».
--            An admin turns it back on (and sets meta.href) when telemedicine opens.
--
-- JSON_SET keeps every other meta key an admin may have edited.

-- +goose Up
UPDATE `catalog_items`
SET `meta` = JSON_SET(COALESCE(`meta`, '{}'), '$.href', '/assistant', '$.badge', 'beta'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_care' AND `code` = 'assistant';

UPDATE `catalog_items`
SET `is_active` = 0,
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_care' AND `code` = 'doctors';

-- +goose Down
UPDATE `catalog_items`
SET `meta` = JSON_REMOVE(`meta`, '$.href', '$.badge'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_care' AND `code` = 'assistant' AND `meta` IS NOT NULL;

UPDATE `catalog_items`
SET `is_active` = 1,
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_care' AND `code` = 'doctors';
