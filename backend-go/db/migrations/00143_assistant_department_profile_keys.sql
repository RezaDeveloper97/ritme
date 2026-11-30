-- 00143_assistant_department_profile_keys.sql — which parts of the user's shared profile each assistant department
-- sends to the model (the health-profile extension of the assistant clinic).
--
-- assistant_departments + profile_keys  JSON array of profile keys (internal/assistant ProfileKeys), NULL = every part
--                                        the user shares. Age, life mode and the current pregnancy / postpartum status
--                                        are always sent (they change every answer) and are never listed here. The
--                                        user's own toggles still decide first: a department only narrows them.
--
-- Seeds: sexual health, skin & beauty and mental health get the parts their subject needs; the others get all.
--
-- Go-only feature. Laravel owns the prod schema until T-M2-27, so the twin
-- backend/database/migrations/2026_11_30_000143_add_assistant_department_profile_keys.php adds the same column and the
-- same seeds, and `make schema-diff` stays green. IF [NOT] EXISTS / IS NULL so either half may run first.

-- +goose Up
ALTER TABLE `assistant_departments`
  ADD COLUMN IF NOT EXISTS `profile_keys` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL
    CHECK (json_valid(`profile_keys`)) AFTER `guardrails`;

UPDATE `assistant_departments` SET `profile_keys` = '["cycle","pregnancies","conditions","medications","allergies","recent_logs"]'
  WHERE `code` = 'sexual_health' AND `profile_keys` IS NULL;
UPDATE `assistant_departments` SET `profile_keys` = '["cycle","conditions","medications","allergies","recent_logs","labs"]'
  WHERE `code` = 'skin_beauty' AND `profile_keys` IS NULL;
UPDATE `assistant_departments` SET `profile_keys` = '["cycle","pregnancies","conditions","medications","recent_logs"]'
  WHERE `code` = 'mental_health' AND `profile_keys` IS NULL;

-- +goose Down
ALTER TABLE `assistant_departments` DROP COLUMN IF EXISTS `profile_keys`;
