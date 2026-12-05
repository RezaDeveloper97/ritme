-- 00153_services_plus_tools.sql — «ابزار و خدمات» hub: three tools are for Ritme Plus members (user request,
-- 2026-12-05). Data only, no schema.
--
-- services_care  assistant  «دستیار سلامت» (was «آزمایشی»)   ┐ meta.badge = "plus": the tile carries the «پلاس»
-- services_care  labs       «تحلیل آزمایش»                    │ pill and a free user who taps it gets the Plus offer
-- services_tools food_check «این رو بخورم؟» (pregnancy mode)  ┘ instead of the screen.
--
-- The AI tools are enforced by the AI gate (a running subscription is required); the food check by the client's
-- Plus lock. JSON_SET keeps every other meta key an admin may have edited; Down restores the assistant's beta badge.

-- +goose Up
UPDATE `catalog_items`
SET `meta` = JSON_SET(COALESCE(`meta`, '{}'), '$.badge', 'plus'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE (`group` = 'services_care' AND `code` IN ('assistant', 'labs'))
   OR (`group` = 'services_tools' AND `code` = 'food_check');

-- +goose Down
UPDATE `catalog_items`
SET `meta` = JSON_REMOVE(`meta`, '$.badge'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE ((`group` = 'services_care' AND `code` = 'labs') OR (`group` = 'services_tools' AND `code` = 'food_check'))
  AND `meta` IS NOT NULL;

UPDATE `catalog_items`
SET `meta` = JSON_SET(`meta`, '$.badge', 'beta'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_care' AND `code` = 'assistant' AND `meta` IS NOT NULL;
