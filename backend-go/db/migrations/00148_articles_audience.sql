-- 00148_articles_audience.sql — «یادگیری» of the companion (همدم) becomes a blog fed by the articles admin.
--
-- articles + audience         'user' (the women's library, the default) | 'companion' (the male companion's blog).
--                             The women's list, related list and home never show a companion article; the companion
--                             blog (GET /companion/articles) and the companion home read only companion articles.
--          + companion_phases JSON list of the partner phases a companion article is written for (menstrual,
--                             follicular, fertile, luteal, pregnancy — internal/companion/home tip phases). NULL or
--                             empty = any phase.
--          + index (audience, is_published) for both lists.
-- Backfill: the old convention was category = 'companion'; those rows become companion articles.
--
-- Go-only feature. Laravel owns the prod schema until T-M2-27, so the twin
-- backend/database/migrations/2026_12_04_000148_add_articles_audience.php adds the same columns and index and
-- `make schema-diff` stays green. IF [NOT] EXISTS so a database whose Laravel half already ran does not fail.

-- +goose Up
ALTER TABLE `articles` ADD COLUMN IF NOT EXISTS `audience` varchar(16) NOT NULL DEFAULT 'user';
ALTER TABLE `articles` ADD COLUMN IF NOT EXISTS `companion_phases` json NULL;
CREATE INDEX IF NOT EXISTS `articles_audience_is_published_index` ON `articles` (`audience`, `is_published`);
UPDATE `articles` SET `audience` = 'companion' WHERE `category` = 'companion';

-- +goose Down
DROP INDEX IF EXISTS `articles_audience_is_published_index` ON `articles`;
ALTER TABLE `articles` DROP COLUMN IF EXISTS `companion_phases`;
ALTER TABLE `articles` DROP COLUMN IF EXISTS `audience`;
