-- City-services directory (bloom B-N10-05, CB-DIR-01/02): taxonomies, listings and the per-card aggregates.
-- Every listing query selects the SAME column list (aliases included), so the generated row types are identical and
-- the Go side converts them into one shape (internal/cityservices: listingRow). Keep them in sync.
-- Privacy: owner_user_id, applications and licence files are never selected here.

-- name: PublicCities :many
-- Active cities that have a visible (active + published) listing of an active category.
SELECT t.id, t.slug, t.name, t.sort_order, t.is_active FROM city_service_cities t
WHERE t.is_active = 1 AND EXISTS (SELECT 1 FROM city_service_listings l JOIN city_service_categories c ON c.id = l.category_id
    WHERE l.city_id = t.id AND l.is_active = 1 AND l.status = 'published' AND c.is_active = 1)
ORDER BY t.sort_order, t.id;

-- name: ActiveCities :many
-- Every active city (CB-DIR-13 `?scope=join`).
SELECT t.id, t.slug, t.name, t.sort_order, t.is_active FROM city_service_cities t
WHERE t.is_active = 1
ORDER BY t.sort_order, t.id;

-- name: PublicCategories :many
SELECT c.id, c.slug, c.name, c.icon, c.sort_order, c.is_active FROM city_service_categories c
WHERE c.is_active = 1 AND EXISTS (SELECT 1 FROM city_service_listings l JOIN city_service_cities t ON t.id = l.city_id
    WHERE l.category_id = c.id AND l.is_active = 1 AND l.status = 'published' AND t.is_active = 1)
ORDER BY c.sort_order, c.id;

-- name: HasActiveListing :one
SELECT COUNT(*) FROM (SELECT 1 FROM city_service_listings l
    JOIN city_service_categories c ON c.id = l.category_id JOIN city_service_cities t ON t.id = l.city_id
    WHERE l.is_active = 1 AND l.status = 'published' AND c.is_active = 1 AND t.is_active = 1 LIMIT 1) x;

-- name: PublicListing :one
SELECT l.id, l.category_id, l.city_id, l.name, l.district, l.address, l.phone, l.description,
    l.price_text, l.hours_text, l.photos, l.booking_mode, l.booking_url, l.sort_order, l.is_active, l.created_at,
    l.updated_at, c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    l.status, l.verified_at, l.lat, l.lng, l.about, l.age_ranges, l.amenities, l.weekly_hours, l.photo_file_ids,
    l.website_url, l.cancel_free_hours, l.cancel_policy, l.rules, l.rating_avg, l.rating_count
FROM city_service_listings l
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
WHERE l.is_active = 1 AND l.status = 'published' AND c.is_active = 1 AND t.is_active = 1 AND l.id = ?;

-- name: SearchListings :many
-- The SQL-side filters of the public search; an empty / zero / false argument switches its filter off. `amenities`
-- is a JSON array of codes the listing must all carry. Age fit, open-now, the exact radius and the ranking run in Go.
SELECT l.id, l.category_id, l.city_id, l.name, l.district, l.address, l.phone, l.description,
    l.price_text, l.hours_text, l.photos, l.booking_mode, l.booking_url, l.sort_order, l.is_active, l.created_at,
    l.updated_at, c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    l.status, l.verified_at, l.lat, l.lng, l.about, l.age_ranges, l.amenities, l.weekly_hours, l.photo_file_ids,
    l.website_url, l.cancel_free_hours, l.cancel_policy, l.rules, l.rating_avg, l.rating_count
FROM city_service_listings l
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
WHERE l.is_active = 1 AND l.status = 'published' AND c.is_active = 1 AND t.is_active = 1
    AND (l.city_id = sqlc.arg(city_id) OR sqlc.arg(city_id) = 0)
    AND (c.slug = sqlc.arg(category) OR sqlc.arg(category) = '')
    AND (sqlc.arg(q_like) = '' OR l.name LIKE sqlc.arg(q_like) OR l.district LIKE sqlc.arg(q_like_text)
        OR l.description LIKE sqlc.arg(q_like_text) OR l.about LIKE sqlc.arg(q_like_text))
    AND (sqlc.arg(amenities) = '' OR JSON_CONTAINS(COALESCE(l.amenities, '[]'), sqlc.arg(amenities)))
    AND (sqlc.arg(in_bbox) = 0 OR (l.lat BETWEEN sqlc.arg(bbox_min_lat) AND sqlc.arg(bbox_max_lat)
        AND l.lng BETWEEN sqlc.arg(bbox_min_lng) AND sqlc.arg(bbox_max_lng)))
    AND (sqlc.arg(in_radius) = 0 OR (l.lat BETWEEN sqlc.arg(radius_min_lat) AND sqlc.arg(radius_max_lat)
        AND l.lng BETWEEN sqlc.arg(radius_min_lng) AND sqlc.arg(radius_max_lng)))
ORDER BY l.sort_order, l.id
LIMIT ?;

-- name: ServiceAgeFit :many
-- Per listing with age-bounded active services: whether one of them fits the age (1 / 0).
SELECT listing_id,
    CAST(MAX(COALESCE(age_min_months, 0) <= sqlc.arg(age_months) AND COALESCE(age_max_months, 65535) >= sqlc.arg(age_months)) AS SIGNED) AS fit
FROM city_service_services
WHERE is_active = 1 AND (age_min_months IS NOT NULL OR age_max_months IS NOT NULL)
    AND listing_id IN (sqlc.slice(ids))
GROUP BY listing_id;

-- name: PriceFrom :many
SELECT listing_id, CAST(MIN(price_toman) AS SIGNED) AS price_from FROM city_service_services
WHERE is_active = 1 AND price_toman IS NOT NULL AND listing_id IN (sqlc.slice(ids))
GROUP BY listing_id;

-- name: NextFreeSlot :many
SELECT s.listing_id, MIN(s.starts_at) AS next_at FROM city_service_slots s
LEFT JOIN city_service_services v ON v.id = s.service_id
WHERE s.status = 'open' AND s.booked_count < s.capacity AND s.starts_at > sqlc.arg(now)
    AND (s.service_id IS NULL OR v.is_active = 1)
    AND s.listing_id IN (sqlc.slice(ids))
GROUP BY s.listing_id;

-- name: PlacePhotoPaths :many
SELECT id, path FROM files WHERE purpose = 'place_photo' AND visibility = 'public' AND id IN (sqlc.slice(ids));

-- name: ActiveServices :many
SELECT id, kind, name, description, format, duration_minutes, age_min_months, age_max_months, capacity, price_toman,
    package_sessions, package_validity_days
FROM city_service_services
WHERE listing_id = ? AND is_active = 1
ORDER BY sort_order, id;

-- name: ActiveServiceRow :one
SELECT id, kind, name, description, format, duration_minutes, age_min_months, age_max_months, capacity, price_toman,
    package_sessions, package_validity_days
FROM city_service_services
WHERE id = sqlc.arg(id) AND listing_id = sqlc.arg(listing_id) AND is_active = 1;

-- name: OpenSlots :many
-- Open slots of a place in [from, to) after now; service_id 0 = every service, else that service's plus the
-- place-wide ones (service_id NULL). Slots of an inactive service are skipped.
SELECT s.id, s.service_id, s.starts_at, s.ends_at, s.capacity, s.booked_count FROM city_service_slots s
LEFT JOIN city_service_services v ON v.id = s.service_id
WHERE s.listing_id = sqlc.arg(listing_id) AND s.status = 'open' AND s.starts_at > sqlc.arg(now)
    AND s.starts_at >= sqlc.arg(from_at) AND s.starts_at < sqlc.arg(to_at)
    AND (s.service_id IS NULL OR v.is_active = 1)
    AND (s.service_id IS NULL OR s.service_id = sqlc.arg(service_id) OR sqlc.arg(service_id) = 0)
ORDER BY s.starts_at, s.id
LIMIT ?;

-- name: BookableSlot :one
SELECT s.id, s.service_id, s.starts_at, s.ends_at, s.capacity, s.booked_count
FROM city_service_slots s LEFT JOIN city_service_services v ON v.id = s.service_id
WHERE s.id = sqlc.arg(id) AND s.listing_id = sqlc.arg(listing_id) AND s.status = 'open' AND s.starts_at > sqlc.arg(now)
    AND (s.service_id IS NULL OR v.is_active = 1);

-- name: ReviewSummary :one
SELECT COUNT(*) AS review_count, AVG(rating) AS avg_rating, AVG(score_cleanliness) AS avg_cleanliness,
    AVG(score_instructor) AS avg_instructor, AVG(score_amenities) AS avg_amenities
FROM city_service_reviews WHERE listing_id = ? AND status = 'published';

-- name: LatestReviews :many
SELECT r.id, r.rating, r.body, u.name AS author, r.created_at FROM city_service_reviews r
JOIN users u ON u.id = r.user_id
WHERE r.listing_id = ? AND r.status = 'published'
ORDER BY r.created_at DESC, r.id DESC
LIMIT ?;
