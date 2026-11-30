-- 00140_challenge_conditions.sql — «پیشنهاد امروز» (today's suggestion, D-219, user decision 2026-11-29): the
-- conditions an admin sets on a daily suggestion, read by the one picker (internal/challenges):
--
--   {"modes": ["cycle","ttc"], "phases": ["luteal","pms"], "symptoms": ["cramps","fatigue"]}
--
-- Every list is optional and an empty list means "any"; NULL = no conditions (a general suggestion). AND across the
-- non-empty lists, OR inside one. The legacy cycle_day_from / cycle_day_to columns stay for production Laravel; Go
-- no longer reads them. The challenges v2 tables and user_challenge_completions stay too (Go stops using them).
--
-- Laravel twin: 2026_11_29_000140_add_challenge_conditions.php (schema only).

-- +goose Up
ALTER TABLE `challenges` ADD COLUMN IF NOT EXISTS `conditions` json DEFAULT NULL;

-- +goose Down
ALTER TABLE `challenges` DROP COLUMN IF EXISTS `conditions`;
