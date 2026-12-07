-- 00156_services_doctor_note_wording.sql — wording fix for the last card of the «خدمات» hub:
-- «ریتمی جای پزشک نیست» → «ریتمی جایگزین پزشک نیست». Copy only; rows an admin already edited are left alone.

-- +goose Up
UPDATE `catalog_items`
SET `title` = JSON_SET(`title`, '$.fa', 'ریتمی جایگزین پزشک نیست'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_sections' AND `code` = 'emergency'
  AND JSON_UNQUOTE(JSON_EXTRACT(`title`, '$.fa')) = 'ریتمی جای پزشک نیست';

-- +goose Down
UPDATE `catalog_items`
SET `title` = JSON_SET(`title`, '$.fa', 'ریتمی جای پزشک نیست'),
    `updated_at` = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE `group` = 'services_sections' AND `code` = 'emergency'
  AND JSON_UNQUOTE(JSON_EXTRACT(`title`, '$.fa')) = 'ریتمی جایگزین پزشک نیست';
