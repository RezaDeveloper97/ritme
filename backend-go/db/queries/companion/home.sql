-- Companion account and panel home (bloom B-N4-03). Read-only.

-- name: GetUserGender :one
-- user_life_profiles.gender of one account (onboarding v2 Gender step; no row / NULL = never asked → a woman's
-- account, the legacy default). male = a companion account.
SELECT gender FROM `user_life_profiles` WHERE user_id = ? LIMIT 1;

-- name: ListCompanionTipContents :many
-- The live admin copy of the «امروز چه کار کنی؟» tips (message_contents group companion_tip) in the given locales
-- (request locale + default language). Not user data.
SELECT item_key, locale, payload FROM `message_contents`
WHERE `group` = 'companion_tip' AND is_active = 1 AND is_approved = 1 AND locale IN (sqlc.slice(locales));

-- name: ListCompanionArticles :many
-- «برای خواندن» on the companion home: published companion articles (audience = companion) written for the partner's
-- phase or for any phase (companion_phases NULL / empty), phase-matched first. phases is a one-element JSON list of a
-- tip phase; for general nothing matches and only the untagged articles come back. Women's articles never show here.
SELECT id, slug, title, excerpt, category, read_time_minutes, image_url, image_path, published_at
FROM `articles`
WHERE is_published = 1 AND audience = 'companion'
  AND (companion_phases IS NULL OR JSON_LENGTH(companion_phases) = 0
    OR JSON_OVERLAPS(companion_phases, sqlc.arg(phases)))
ORDER BY COALESCE(JSON_OVERLAPS(companion_phases, sqlc.arg(phases)), 0) DESC, sort_order, published_at DESC, id DESC
LIMIT 4;

-- name: ListCompanionPhaseArticles :many
-- «مناسب این روزها» of the companion blog (GET /companion/articles for_phase): up to 6 published companion articles
-- tagged with the partner's phase; untagged = 1 (phase general: no link or no readable grant) asks for the articles
-- written for any phase instead.
SELECT id, slug, title, excerpt, category, read_time_minutes, image_url, image_path, published_at
FROM `articles`
WHERE is_published = 1 AND audience = 'companion'
  AND ((CAST(sqlc.arg(untagged) AS SIGNED) = 1 AND (companion_phases IS NULL OR JSON_LENGTH(companion_phases) = 0))
    OR (CAST(sqlc.arg(untagged) AS SIGNED) = 0 AND JSON_OVERLAPS(companion_phases, sqlc.arg(phases))))
ORDER BY sort_order, published_at DESC, id DESC
LIMIT 6;

-- name: CountCompanionBlogArticles :one
-- Every published companion article (the blog list total).
SELECT COUNT(*) FROM `articles` WHERE is_published = 1 AND audience = 'companion';

-- name: ListCompanionBlogArticles :many
-- The companion blog list (GET /companion/articles items): every published companion article, the ones tagged with
-- the partner's phase first, then sort_order, newest first.
SELECT id, slug, title, excerpt, category, read_time_minutes, image_url, image_path, published_at
FROM `articles`
WHERE is_published = 1 AND audience = 'companion'
ORDER BY COALESCE(JSON_OVERLAPS(companion_phases, sqlc.arg(phases)), 0) DESC, sort_order, published_at DESC, id DESC
LIMIT ? OFFSET ?;

-- name: ListOwnersDaySignalEntries :many
-- «ریتمی همراه» v2 day signals: the few health-log slots the coarse yes/no signals derive from (companionhome.Signals),
-- for every partner of the home in one statement. Only codes and the post-partum sleep hours are read — never a note,
-- a free-text item, a pain score or any mood row (mood is never shared, SPEC §1.7); the caller keeps only booleans.
SELECT user_id, category, param, item, value_code, value_num FROM `health_log_entries`
WHERE user_id IN (sqlc.slice(owner_ids)) AND log_date = sqlc.arg(log_date)
  AND ((category = 'pain' AND param = 'location')
    OR (category = 'appetite_energy' AND param = 'energy')
    OR (category = 'sleep' AND param IN ('quality', 'duration', 'hours')));
