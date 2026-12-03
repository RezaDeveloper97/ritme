-- City-services admin (bloom B-N10-05 + CB-DIR-05): cities, categories, listings, the booking queue, services,
-- slots, review moderation, the report queue and publishing an approved application. One named query per table
-- where the old code concatenated the table name. Listing reads keep listings.sql's column list.

-- name: AdminCities :many
SELECT t.id, t.slug, t.name, t.sort_order, t.is_active,
    (SELECT COUNT(*) FROM city_service_listings l WHERE l.city_id = t.id) AS listings
FROM city_service_cities t ORDER BY t.sort_order, t.id;

-- name: AdminCategories :many
SELECT t.id, t.slug, t.name, t.icon, t.sort_order, t.is_active,
    (SELECT COUNT(*) FROM city_service_listings l WHERE l.category_id = t.id) AS listings
FROM city_service_categories t ORDER BY t.sort_order, t.id;

-- name: AdminCity :one
SELECT t.id, t.slug, t.name, t.sort_order, t.is_active,
    (SELECT COUNT(*) FROM city_service_listings l WHERE l.city_id = t.id) AS listings
FROM city_service_cities t WHERE t.id = ?;

-- name: AdminCategory :one
SELECT t.id, t.slug, t.name, t.icon, t.sort_order, t.is_active,
    (SELECT COUNT(*) FROM city_service_listings l WHERE l.category_id = t.id) AS listings
FROM city_service_categories t WHERE t.id = ?;

-- name: CitySlugCount :one
SELECT COUNT(*) FROM city_service_cities WHERE slug = sqlc.arg(slug) AND id <> sqlc.arg(except_id);

-- name: CategorySlugCount :one
SELECT COUNT(*) FROM city_service_categories WHERE slug = sqlc.arg(slug) AND id <> sqlc.arg(except_id);

-- name: InsertCity :execlastid
INSERT INTO city_service_cities (slug, name, sort_order, is_active, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: InsertCategory :execlastid
INSERT INTO city_service_categories (slug, name, icon, sort_order, is_active, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: UpdateCity :exec
UPDATE city_service_cities SET slug = ?, name = ?, sort_order = ?, is_active = ?, updated_at = ? WHERE id = ?;

-- name: UpdateCategory :exec
UPDATE city_service_categories SET slug = ?, name = ?, icon = ?, sort_order = ?, is_active = ?, updated_at = ? WHERE id = ?;

-- name: DeleteCity :exec
DELETE FROM city_service_cities WHERE id = ?;

-- name: DeleteCategory :exec
DELETE FROM city_service_categories WHERE id = ?;

-- name: CityCount :one
SELECT COUNT(*) FROM city_service_cities WHERE id = ?;

-- name: CategoryCount :one
SELECT COUNT(*) FROM city_service_categories WHERE id = ?;

-- name: CategoryIDBySlug :one
SELECT id FROM city_service_categories WHERE slug = ?;

-- name: AdminListings :many
-- Any state. Zero / empty arguments switch a filter off; active is 'active' | 'inactive' | anything else = all.
SELECT l.id, l.category_id, l.city_id, l.name, l.district, l.address, l.phone, l.description,
    l.price_text, l.hours_text, l.photos, l.booking_mode, l.booking_url, l.sort_order, l.is_active, l.created_at,
    l.updated_at, c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    l.status, l.verified_at, l.lat, l.lng, l.about, l.age_ranges, l.amenities, l.weekly_hours, l.photo_file_ids,
    l.website_url, l.cancel_free_hours, l.cancel_policy, l.rules, l.rating_avg, l.rating_count
FROM city_service_listings l
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
WHERE (l.city_id = sqlc.arg(city_id) OR sqlc.arg(city_id) = 0)
    AND (l.category_id = sqlc.arg(category_id) OR sqlc.arg(category_id) = 0)
    AND (sqlc.arg(active) <> 'active' OR l.is_active = 1)
    AND (sqlc.arg(active) <> 'inactive' OR l.is_active = 0)
    AND (l.status = sqlc.arg(listing_status) OR sqlc.arg(listing_status) = '')
    AND (sqlc.arg(q_like) = '' OR l.name LIKE sqlc.arg(q_like) OR l.district LIKE sqlc.arg(q_like_text))
ORDER BY l.sort_order, l.id
LIMIT ? OFFSET ?;

-- name: CountAdminListings :one
-- The total of AdminListings (counted on the listing table alone, like before).
SELECT COUNT(*) FROM city_service_listings l
WHERE (l.city_id = sqlc.arg(city_id) OR sqlc.arg(city_id) = 0)
    AND (l.category_id = sqlc.arg(category_id) OR sqlc.arg(category_id) = 0)
    AND (sqlc.arg(active) <> 'active' OR l.is_active = 1)
    AND (sqlc.arg(active) <> 'inactive' OR l.is_active = 0)
    AND (l.status = sqlc.arg(listing_status) OR sqlc.arg(listing_status) = '')
    AND (sqlc.arg(q_like) = '' OR l.name LIKE sqlc.arg(q_like) OR l.district LIKE sqlc.arg(q_like_text));

-- name: AdminListing :one
SELECT l.id, l.category_id, l.city_id, l.name, l.district, l.address, l.phone, l.description,
    l.price_text, l.hours_text, l.photos, l.booking_mode, l.booking_url, l.sort_order, l.is_active, l.created_at,
    l.updated_at, c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    l.status, l.verified_at, l.lat, l.lng, l.about, l.age_ranges, l.amenities, l.weekly_hours, l.photo_file_ids,
    l.website_url, l.cancel_free_hours, l.cancel_policy, l.rules, l.rating_avg, l.rating_count
FROM city_service_listings l
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
WHERE l.id = ?;

-- name: InsertListing :execlastid
INSERT INTO city_service_listings (category_id, city_id, name, district, address, phone, description, price_text,
    hours_text, booking_mode, booking_url, sort_order, is_active, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateListing :exec
UPDATE city_service_listings SET category_id = ?, city_id = ?, name = ?, district = ?, address = ?, phone = ?,
    description = ?, price_text = ?, hours_text = ?, booking_mode = ?, booking_url = ?, sort_order = ?, is_active = ?,
    updated_at = ?
WHERE id = ?;

-- name: SetListingPhotos :exec
UPDATE city_service_listings SET photos = ?, updated_at = ? WHERE id = ?;

-- name: ToggleListing :exec
UPDATE city_service_listings SET is_active = 1 - is_active, updated_at = ? WHERE id = ?;

-- name: CountListingBookings :one
SELECT COUNT(*) FROM city_service_bookings WHERE listing_id = ?;

-- name: DeleteListing :exec
DELETE FROM city_service_listings WHERE id = ?;

-- name: MoveBooking :execrows
-- Status compare-and-set on `from_status`, stamping the status history of the new status.
UPDATE city_service_bookings SET status = sqlc.arg(to_status), status_note = sqlc.arg(status_note),
    updated_at = sqlc.arg(now),
    confirmed_at = IF(sqlc.arg(moved_to) = 'confirmed', sqlc.arg(stamp_at), confirmed_at),
    cancelled_at = IF(sqlc.arg(moved_to) = 'cancelled', sqlc.arg(stamp_at), cancelled_at),
    cancelled_by = IF(sqlc.arg(moved_to) = 'cancelled', sqlc.arg(cancelled_by), cancelled_by),
    completed_at = IF(sqlc.arg(moved_to) = 'completed', sqlc.arg(stamp_at), completed_at)
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: BookingSlotID :one
SELECT slot_id FROM city_service_bookings WHERE id = ?;

-- name: SaveListingDir :exec
-- verified_at keeps its first time while verified stays on.
UPDATE city_service_listings SET status = sqlc.arg(status),
    verified_at = IF(sqlc.arg(verified), COALESCE(verified_at, sqlc.arg(now)), NULL), lat = sqlc.arg(lat),
    lng = sqlc.arg(lng), about = sqlc.arg(about), age_ranges = sqlc.arg(age_ranges), amenities = sqlc.arg(amenities),
    weekly_hours = sqlc.arg(weekly_hours), website_url = sqlc.arg(website_url),
    cancel_free_hours = sqlc.arg(cancel_free_hours), cancel_policy = sqlc.arg(cancel_policy), rules = sqlc.arg(rules),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SetListingFilePhotos :exec
UPDATE city_service_listings SET photo_file_ids = ?, updated_at = ? WHERE id = ?;

-- name: CatalogOptions :many
SELECT code, title FROM catalog_items WHERE `group` = ? AND is_active = 1 ORDER BY sort_order, id;

-- name: AdminServices :many
SELECT v.id, v.kind, v.name, v.description, v.format, v.duration_minutes, v.age_min_months, v.age_max_months,
    v.capacity, v.price_toman, v.package_sessions, v.package_validity_days, v.sort_order, v.is_active,
    (SELECT COUNT(*) FROM city_service_slots s WHERE s.service_id = v.id) AS slot_count,
    (SELECT COUNT(*) FROM city_service_bookings b WHERE b.service_id = v.id) AS booking_count
FROM city_service_services v
WHERE v.listing_id = ?
ORDER BY v.sort_order, v.id;

-- name: AdminService :one
SELECT v.id, v.kind, v.name, v.description, v.format, v.duration_minutes, v.age_min_months, v.age_max_months,
    v.capacity, v.price_toman, v.package_sessions, v.package_validity_days, v.sort_order, v.is_active,
    (SELECT COUNT(*) FROM city_service_slots s WHERE s.service_id = v.id) AS slot_count,
    (SELECT COUNT(*) FROM city_service_bookings b WHERE b.service_id = v.id) AS booking_count
FROM city_service_services v
WHERE v.id = sqlc.arg(id) AND v.listing_id = sqlc.arg(listing_id);

-- name: InsertService :execlastid
INSERT INTO city_service_services (listing_id, kind, name, description, format, duration_minutes, age_min_months,
    age_max_months, capacity, price_toman, package_sessions, package_validity_days, sort_order, is_active, created_at,
    updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateService :exec
UPDATE city_service_services SET kind = ?, name = ?, description = ?, format = ?, duration_minutes = ?,
    age_min_months = ?, age_max_months = ?, capacity = ?, price_toman = ?, package_sessions = ?,
    package_validity_days = ?, sort_order = ?, is_active = ?, updated_at = ?
WHERE id = ? AND listing_id = ?;

-- name: DeleteUnusedService :execrows
DELETE FROM city_service_services WHERE city_service_services.id = sqlc.arg(id)
    AND city_service_services.listing_id = sqlc.arg(listing_id)
    AND NOT EXISTS (SELECT 1 FROM city_service_bookings b WHERE b.service_id = sqlc.arg(service_id));

-- name: DeactivateListingServices :exec
UPDATE city_service_services SET is_active = 0, updated_at = ? WHERE listing_id = ?;

-- name: AdminSlots :many
-- service_id 0 = every slot of the listing.
SELECT id, service_id, starts_at, ends_at, capacity, booked_count, status FROM city_service_slots
WHERE listing_id = sqlc.arg(listing_id) AND starts_at >= sqlc.arg(from_at) AND starts_at < sqlc.arg(to_at)
    AND (service_id = sqlc.arg(service_id) OR sqlc.arg(service_id) = 0)
ORDER BY starts_at, id
LIMIT ?;

-- name: AdminSlot :one
SELECT id, service_id, starts_at, ends_at, capacity, booked_count, status FROM city_service_slots
WHERE id = sqlc.arg(id) AND listing_id = sqlc.arg(listing_id);

-- name: InsertSlotIfFree :execrows
-- A slot that already exists at the same start for the same service is skipped.
INSERT INTO city_service_slots (listing_id, service_id, starts_at, ends_at, capacity, booked_count, status, created_at,
    updated_at)
SELECT sqlc.arg(listing_id), sqlc.arg(service_id), sqlc.arg(starts_at), sqlc.arg(ends_at), sqlc.arg(capacity), 0, 'open',
    sqlc.arg(now), sqlc.arg(now)
FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM city_service_slots x
    WHERE x.listing_id = sqlc.arg(same_listing_id) AND x.starts_at = sqlc.arg(same_starts_at)
    AND x.service_id <=> sqlc.arg(same_service_id));

-- name: UpdateSlotIfFits :execrows
-- The capacity guard sits in the UPDATE itself, so it cannot race a booking that takes a seat.
UPDATE city_service_slots SET capacity = sqlc.arg(capacity), status = sqlc.arg(status), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND listing_id = sqlc.arg(listing_id) AND booked_count <= sqlc.arg(capacity);

-- name: DeleteUnusedSlot :execrows
DELETE FROM city_service_slots WHERE city_service_slots.id = sqlc.arg(id)
    AND city_service_slots.listing_id = sqlc.arg(listing_id) AND city_service_slots.booked_count = 0
    AND NOT EXISTS (SELECT 1 FROM city_service_bookings b WHERE b.slot_id = sqlc.arg(slot_id));

-- name: AdminReviews :many
-- Pending first (oldest first), then newest. Empty status / zero listing = no filter.
SELECT r.id, r.listing_id, r.booking_id, l.name AS listing_name, r.rating, r.score_cleanliness, r.score_instructor,
    r.score_amenities, r.body, r.status, u.name AS author, r.created_at
FROM city_service_reviews r JOIN city_service_listings l ON l.id = r.listing_id LEFT JOIN users u ON u.id = r.user_id
WHERE (r.status = sqlc.arg(status) OR sqlc.arg(status) = '')
    AND (r.listing_id = sqlc.arg(listing_id) OR sqlc.arg(listing_id) = 0)
ORDER BY (r.status = 'pending') DESC, CASE WHEN r.status = 'pending' THEN r.created_at END ASC, r.created_at DESC, r.id DESC
LIMIT ? OFFSET ?;

-- name: CountAdminReviews :one
SELECT COUNT(*) FROM city_service_reviews r
WHERE (r.status = sqlc.arg(status) OR sqlc.arg(status) = '')
    AND (r.listing_id = sqlc.arg(listing_id) OR sqlc.arg(listing_id) = 0);

-- name: AdminReview :one
SELECT r.id, r.listing_id, r.booking_id, l.name AS listing_name, r.rating, r.score_cleanliness, r.score_instructor,
    r.score_amenities, r.body, r.status, u.name AS author, r.created_at
FROM city_service_reviews r JOIN city_service_listings l ON l.id = r.listing_id LEFT JOIN users u ON u.id = r.user_id
WHERE r.id = ?;

-- name: ModerateReview :execrows
UPDATE city_service_reviews SET status = sqlc.arg(to_status), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: RecomputeRating :exec
-- A listing's rating_avg / rating_count from its published reviews.
UPDATE city_service_listings SET
    rating_avg = (SELECT ROUND(AVG(r.rating), 2) FROM city_service_reviews r WHERE r.listing_id = sqlc.arg(avg_listing_id) AND r.status = 'published'),
    rating_count = (SELECT COUNT(*) FROM city_service_reviews r WHERE r.listing_id = sqlc.arg(count_listing_id) AND r.status = 'published')
WHERE city_service_listings.id = sqlc.arg(id);

-- name: AdminReports :many
-- Open first (oldest first), then newest. Empty status = no filter. The reporter is never selected.
SELECT p.id, p.listing_id, l.name AS listing_name, p.reason, p.note, p.status, p.resolved_at, p.created_at
FROM city_service_reports p JOIN city_service_listings l ON l.id = p.listing_id
WHERE (p.status = sqlc.arg(status) OR sqlc.arg(status) = '')
ORDER BY (p.status = 'open') DESC, CASE WHEN p.status = 'open' THEN p.created_at END ASC, p.created_at DESC, p.id DESC
LIMIT ? OFFSET ?;

-- name: CountAdminReports :one
SELECT COUNT(*) FROM city_service_reports p WHERE (p.status = sqlc.arg(status) OR sqlc.arg(status) = '');

-- name: AdminReport :one
SELECT p.id, p.listing_id, l.name AS listing_name, p.reason, p.note, p.status, p.resolved_at, p.created_at
FROM city_service_reports p JOIN city_service_listings l ON l.id = p.listing_id
WHERE p.id = ?;

-- name: CloseReport :execrows
UPDATE city_service_reports SET status = sqlc.arg(status), resolved_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'open';

-- name: PublishApplicationUpdate :exec
-- An approved application re-published onto the listing it already points at.
UPDATE city_service_listings SET category_id = sqlc.arg(category_id), city_id = sqlc.arg(city_id), name = sqlc.arg(name),
    district = sqlc.arg(district), address = sqlc.arg(address), phone = sqlc.arg(phone),
    booking_mode = sqlc.arg(booking_mode), booking_url = NULL, lat = sqlc.arg(lat), lng = sqlc.arg(lng),
    about = sqlc.arg(about), age_ranges = sqlc.arg(age_ranges), amenities = sqlc.arg(amenities),
    weekly_hours = sqlc.arg(weekly_hours), photo_file_ids = sqlc.arg(photo_file_ids), status = 'published', is_active = 1,
    verified_at = COALESCE(verified_at, sqlc.arg(verified_at)), owner_user_id = sqlc.arg(owner_user_id),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: PublishApplicationInsert :execlastid
INSERT INTO city_service_listings (category_id, city_id, name, district, address, phone, booking_mode, lat, lng, about,
    age_ranges, amenities, weekly_hours, photo_file_ids, verified_at, owner_user_id, status, is_active, sort_order,
    rating_count, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'published', 1, 0, 0, ?, ?);
