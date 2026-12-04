-- 00149_companion_share_fertile_days.sql — «ریتمی همراه»: the owner's consent to show her companion the days of her
-- likely fertile window and ovulation (his calendar and today page).
--
-- companions  + share_fertile_days  off by default (privacy by default). A separate, explicit consent beside
--                                   share_period_days (00132), on top of the cycle grant: only predicted days from
--                                   today on, never logged history, cycle day/length, lateness or confidence
--                                   (projections.FertileForecast).
--
-- Go-only feature. Laravel owns the prod schema until T-M2-27, so the twin
-- backend/database/migrations/2026_12_04_000147_add_companion_share_fertile_days.php adds the same column and
-- `make schema-diff` stays green. IF [NOT] EXISTS so a database whose Laravel half already ran does not fail.

-- +goose Up
ALTER TABLE `companions` ADD COLUMN IF NOT EXISTS `share_fertile_days` tinyint(1) NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE `companions` DROP COLUMN IF EXISTS `share_fertile_days`;
