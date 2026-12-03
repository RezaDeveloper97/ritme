-- City-services bookings (bloom B-N10-05, CB-DIR-03). Every booking read selects the SAME column list (aliases
-- included), so the generated row types are identical and the Go side converts them into one shape (bookingRow).
-- Keep them in sync. Owner-scoped user reads always carry `b.user_id`. The child join re-checks the owner; every join
-- is on a unique key, so it never widens the row count.

-- name: UserBookings :many
SELECT b.id, b.user_id, b.listing_id, b.contact_name, b.contact_phone, b.preferred_date, b.child_age_range, b.note,
    b.status, b.status_note, b.created_at, b.updated_at,
    l.id AS l_id, l.category_id AS l_category_id, l.city_id AS l_city_id, l.name AS l_name, l.district AS l_district,
    l.address AS l_address, l.phone AS l_phone, l.description AS l_description, l.price_text AS l_price_text,
    l.hours_text AS l_hours_text, l.photos AS l_photos, l.booking_mode AS l_booking_mode, l.booking_url AS l_booking_url,
    l.sort_order AS l_sort_order, l.is_active AS l_is_active, l.created_at AS l_created_at, l.updated_at AS l_updated_at,
    c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    b.code, b.service_id, b.slot_id, b.child_id, b.price_toman, b.confirmed_at, b.cancelled_at, b.cancelled_by,
    b.completed_at, v.name AS service_name, v.duration_minutes AS service_duration, s.starts_at AS slot_starts_at,
    s.ends_at AS slot_ends_at, ch.name AS child_name, ch.birth_date AS child_birth, l.lat AS place_lat, l.lng AS place_lng,
    l.cancel_free_hours AS place_cancel_free_hours, l.cancel_policy AS place_cancel_policy, r.id AS review_id,
    r.rating AS review_rating, r.status AS review_status
FROM city_service_bookings b
JOIN city_service_listings l ON l.id = b.listing_id
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
LEFT JOIN city_service_services v ON v.id = b.service_id
LEFT JOIN city_service_slots s ON s.id = b.slot_id
LEFT JOIN children ch ON ch.id = b.child_id AND ch.owner_id = b.user_id
LEFT JOIN city_service_reviews r ON r.booking_id = b.id
WHERE b.user_id = sqlc.arg(user_id)
ORDER BY b.created_at DESC, b.id DESC
LIMIT ?;

-- name: UserBookingsUpcoming :many
-- Open bookings whose slot (or, without one, preferred day) is not over yet, soonest first.
SELECT b.id, b.user_id, b.listing_id, b.contact_name, b.contact_phone, b.preferred_date, b.child_age_range, b.note,
    b.status, b.status_note, b.created_at, b.updated_at,
    l.id AS l_id, l.category_id AS l_category_id, l.city_id AS l_city_id, l.name AS l_name, l.district AS l_district,
    l.address AS l_address, l.phone AS l_phone, l.description AS l_description, l.price_text AS l_price_text,
    l.hours_text AS l_hours_text, l.photos AS l_photos, l.booking_mode AS l_booking_mode, l.booking_url AS l_booking_url,
    l.sort_order AS l_sort_order, l.is_active AS l_is_active, l.created_at AS l_created_at, l.updated_at AS l_updated_at,
    c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    b.code, b.service_id, b.slot_id, b.child_id, b.price_toman, b.confirmed_at, b.cancelled_at, b.cancelled_by,
    b.completed_at, v.name AS service_name, v.duration_minutes AS service_duration, s.starts_at AS slot_starts_at,
    s.ends_at AS slot_ends_at, ch.name AS child_name, ch.birth_date AS child_birth, l.lat AS place_lat, l.lng AS place_lng,
    l.cancel_free_hours AS place_cancel_free_hours, l.cancel_policy AS place_cancel_policy, r.id AS review_id,
    r.rating AS review_rating, r.status AS review_status
FROM city_service_bookings b
JOIN city_service_listings l ON l.id = b.listing_id
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
LEFT JOIN city_service_services v ON v.id = b.service_id
LEFT JOIN city_service_slots s ON s.id = b.slot_id
LEFT JOIN children ch ON ch.id = b.child_id AND ch.owner_id = b.user_id
LEFT JOIN city_service_reviews r ON r.booking_id = b.id
WHERE b.user_id = sqlc.arg(user_id) AND b.status IN ('requested','confirmed') AND (
    (s.starts_at IS NOT NULL AND s.starts_at >= sqlc.arg(now)) OR (s.starts_at IS NULL AND b.preferred_date >= sqlc.arg(today)))
ORDER BY COALESCE(s.starts_at, b.preferred_date), b.id
LIMIT ?;

-- name: UserBookingsPast :many
-- Everything that is not upcoming, latest first.
SELECT b.id, b.user_id, b.listing_id, b.contact_name, b.contact_phone, b.preferred_date, b.child_age_range, b.note,
    b.status, b.status_note, b.created_at, b.updated_at,
    l.id AS l_id, l.category_id AS l_category_id, l.city_id AS l_city_id, l.name AS l_name, l.district AS l_district,
    l.address AS l_address, l.phone AS l_phone, l.description AS l_description, l.price_text AS l_price_text,
    l.hours_text AS l_hours_text, l.photos AS l_photos, l.booking_mode AS l_booking_mode, l.booking_url AS l_booking_url,
    l.sort_order AS l_sort_order, l.is_active AS l_is_active, l.created_at AS l_created_at, l.updated_at AS l_updated_at,
    c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    b.code, b.service_id, b.slot_id, b.child_id, b.price_toman, b.confirmed_at, b.cancelled_at, b.cancelled_by,
    b.completed_at, v.name AS service_name, v.duration_minutes AS service_duration, s.starts_at AS slot_starts_at,
    s.ends_at AS slot_ends_at, ch.name AS child_name, ch.birth_date AS child_birth, l.lat AS place_lat, l.lng AS place_lng,
    l.cancel_free_hours AS place_cancel_free_hours, l.cancel_policy AS place_cancel_policy, r.id AS review_id,
    r.rating AS review_rating, r.status AS review_status
FROM city_service_bookings b
JOIN city_service_listings l ON l.id = b.listing_id
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
LEFT JOIN city_service_services v ON v.id = b.service_id
LEFT JOIN city_service_slots s ON s.id = b.slot_id
LEFT JOIN children ch ON ch.id = b.child_id AND ch.owner_id = b.user_id
LEFT JOIN city_service_reviews r ON r.booking_id = b.id
WHERE b.user_id = sqlc.arg(user_id) AND (b.status NOT IN ('requested','confirmed') OR COALESCE(
    (s.starts_at IS NOT NULL AND s.starts_at >= sqlc.arg(now)) OR (s.starts_at IS NULL AND b.preferred_date >= sqlc.arg(today)), 0) = 0)
ORDER BY COALESCE(s.starts_at, b.preferred_date) DESC, b.id DESC
LIMIT ?;

-- name: UserBooking :one
SELECT b.id, b.user_id, b.listing_id, b.contact_name, b.contact_phone, b.preferred_date, b.child_age_range, b.note,
    b.status, b.status_note, b.created_at, b.updated_at,
    l.id AS l_id, l.category_id AS l_category_id, l.city_id AS l_city_id, l.name AS l_name, l.district AS l_district,
    l.address AS l_address, l.phone AS l_phone, l.description AS l_description, l.price_text AS l_price_text,
    l.hours_text AS l_hours_text, l.photos AS l_photos, l.booking_mode AS l_booking_mode, l.booking_url AS l_booking_url,
    l.sort_order AS l_sort_order, l.is_active AS l_is_active, l.created_at AS l_created_at, l.updated_at AS l_updated_at,
    c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    b.code, b.service_id, b.slot_id, b.child_id, b.price_toman, b.confirmed_at, b.cancelled_at, b.cancelled_by,
    b.completed_at, v.name AS service_name, v.duration_minutes AS service_duration, s.starts_at AS slot_starts_at,
    s.ends_at AS slot_ends_at, ch.name AS child_name, ch.birth_date AS child_birth, l.lat AS place_lat, l.lng AS place_lng,
    l.cancel_free_hours AS place_cancel_free_hours, l.cancel_policy AS place_cancel_policy, r.id AS review_id,
    r.rating AS review_rating, r.status AS review_status
FROM city_service_bookings b
JOIN city_service_listings l ON l.id = b.listing_id
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
LEFT JOIN city_service_services v ON v.id = b.service_id
LEFT JOIN city_service_slots s ON s.id = b.slot_id
LEFT JOIN children ch ON ch.id = b.child_id AND ch.owner_id = b.user_id
LEFT JOIN city_service_reviews r ON r.booking_id = b.id
WHERE b.id = sqlc.arg(id) AND b.user_id = sqlc.arg(user_id);

-- name: AdminBookings :many
-- The request queue: requested first, then newest. Empty status / zero listing = no filter.
SELECT b.id, b.user_id, b.listing_id, b.contact_name, b.contact_phone, b.preferred_date, b.child_age_range, b.note,
    b.status, b.status_note, b.created_at, b.updated_at,
    l.id AS l_id, l.category_id AS l_category_id, l.city_id AS l_city_id, l.name AS l_name, l.district AS l_district,
    l.address AS l_address, l.phone AS l_phone, l.description AS l_description, l.price_text AS l_price_text,
    l.hours_text AS l_hours_text, l.photos AS l_photos, l.booking_mode AS l_booking_mode, l.booking_url AS l_booking_url,
    l.sort_order AS l_sort_order, l.is_active AS l_is_active, l.created_at AS l_created_at, l.updated_at AS l_updated_at,
    c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    b.code, b.service_id, b.slot_id, b.child_id, b.price_toman, b.confirmed_at, b.cancelled_at, b.cancelled_by,
    b.completed_at, v.name AS service_name, v.duration_minutes AS service_duration, s.starts_at AS slot_starts_at,
    s.ends_at AS slot_ends_at, ch.name AS child_name, ch.birth_date AS child_birth, l.lat AS place_lat, l.lng AS place_lng,
    l.cancel_free_hours AS place_cancel_free_hours, l.cancel_policy AS place_cancel_policy, r.id AS review_id,
    r.rating AS review_rating, r.status AS review_status
FROM city_service_bookings b
JOIN city_service_listings l ON l.id = b.listing_id
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
LEFT JOIN city_service_services v ON v.id = b.service_id
LEFT JOIN city_service_slots s ON s.id = b.slot_id
LEFT JOIN children ch ON ch.id = b.child_id AND ch.owner_id = b.user_id
LEFT JOIN city_service_reviews r ON r.booking_id = b.id
WHERE (b.status = sqlc.arg(status) OR sqlc.arg(status) = '')
    AND (b.listing_id = sqlc.arg(listing_id) OR sqlc.arg(listing_id) = 0)
ORDER BY (b.status = 'requested') DESC, b.created_at DESC, b.id DESC
LIMIT ? OFFSET ?;

-- name: CountAdminBookings :one
SELECT COUNT(*) FROM city_service_bookings b
WHERE (b.status = sqlc.arg(status) OR sqlc.arg(status) = '')
    AND (b.listing_id = sqlc.arg(listing_id) OR sqlc.arg(listing_id) = 0);

-- name: AdminBooking :one
SELECT b.id, b.user_id, b.listing_id, b.contact_name, b.contact_phone, b.preferred_date, b.child_age_range, b.note,
    b.status, b.status_note, b.created_at, b.updated_at,
    l.id AS l_id, l.category_id AS l_category_id, l.city_id AS l_city_id, l.name AS l_name, l.district AS l_district,
    l.address AS l_address, l.phone AS l_phone, l.description AS l_description, l.price_text AS l_price_text,
    l.hours_text AS l_hours_text, l.photos AS l_photos, l.booking_mode AS l_booking_mode, l.booking_url AS l_booking_url,
    l.sort_order AS l_sort_order, l.is_active AS l_is_active, l.created_at AS l_created_at, l.updated_at AS l_updated_at,
    c.slug AS cat_slug, c.name AS cat_name, c.icon AS cat_icon, t.name AS city_name, t.slug AS city_slug,
    b.code, b.service_id, b.slot_id, b.child_id, b.price_toman, b.confirmed_at, b.cancelled_at, b.cancelled_by,
    b.completed_at, v.name AS service_name, v.duration_minutes AS service_duration, s.starts_at AS slot_starts_at,
    s.ends_at AS slot_ends_at, ch.name AS child_name, ch.birth_date AS child_birth, l.lat AS place_lat, l.lng AS place_lng,
    l.cancel_free_hours AS place_cancel_free_hours, l.cancel_policy AS place_cancel_policy, r.id AS review_id,
    r.rating AS review_rating, r.status AS review_status
FROM city_service_bookings b
JOIN city_service_listings l ON l.id = b.listing_id
JOIN city_service_categories c ON c.id = l.category_id
JOIN city_service_cities t ON t.id = l.city_id
LEFT JOIN city_service_services v ON v.id = b.service_id
LEFT JOIN city_service_slots s ON s.id = b.slot_id
LEFT JOIN children ch ON ch.id = b.child_id AND ch.owner_id = b.user_id
LEFT JOIN city_service_reviews r ON r.booking_id = b.id
WHERE b.id = ?;

-- name: BookingCounts :one
-- The caller's upcoming and past bookings («پیش رو · ۲»).
SELECT CAST(COALESCE(SUM(u), 0) AS SIGNED) AS upcoming, CAST(COALESCE(SUM(1 - u), 0) AS SIGNED) AS past FROM (
    SELECT (b.status IN ('requested','confirmed') AND COALESCE(
        (s.starts_at IS NOT NULL AND s.starts_at >= sqlc.arg(now)) OR (s.starts_at IS NULL AND b.preferred_date >= sqlc.arg(today)), 0)) AS u
    FROM city_service_bookings b LEFT JOIN city_service_slots s ON s.id = b.slot_id WHERE b.user_id = sqlc.arg(user_id)) x;

-- name: UserChild :one
SELECT id, name, birth_date FROM children WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id);

-- name: UserContact :one
SELECT name, mobile FROM users WHERE id = ?;

-- name: LockUser :one
SELECT id FROM users WHERE id = ? FOR UPDATE;

-- name: LockSlot :one
SELECT capacity, booked_count, status, starts_at FROM city_service_slots
WHERE id = sqlc.arg(id) AND listing_id = sqlc.arg(listing_id) FOR UPDATE;

-- name: TakeSeat :exec
UPDATE city_service_slots SET booked_count = booked_count + 1, updated_at = sqlc.arg(updated_at) WHERE id = sqlc.arg(id);

-- name: ReleaseSeat :exec
-- Gives one seat back (never below zero).
UPDATE city_service_slots SET booked_count = booked_count - 1, updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND booked_count > 0;

-- name: CountOpenOnSlot :one
-- Open bookings of the user on a slot, except one booking id (0 = none).
SELECT COUNT(*) FROM city_service_bookings WHERE user_id = sqlc.arg(user_id) AND slot_id = sqlc.arg(slot_id)
    AND status IN ('requested','confirmed') AND id <> sqlc.arg(except_id);

-- name: OpenBookingCounts :one
-- The user's open bookings from today on, and how many of them are at listing_id.
SELECT COUNT(*) AS total, CAST(COALESCE(SUM(listing_id = sqlc.arg(listing_id)), 0) AS SIGNED) AS for_listing
FROM city_service_bookings
WHERE user_id = sqlc.arg(user_id) AND status IN ('requested','confirmed') AND preferred_date >= sqlc.arg(today);

-- name: InsertBooking :execlastid
INSERT INTO city_service_bookings
    (user_id, listing_id, contact_name, contact_phone, preferred_date, child_age_range, note, status, code,
     service_id, slot_id, child_id, price_toman, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 'requested', ?, ?, ?, ?, ?, ?, ?);

-- name: CancelOwnBooking :execrows
UPDATE city_service_bookings SET status = 'cancelled', cancelled_at = sqlc.arg(now), cancelled_by = sqlc.arg(cancelled_by),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id) AND status = sqlc.arg(status);

-- name: RescheduleBooking :execrows
UPDATE city_service_bookings SET slot_id = sqlc.arg(new_slot_id), preferred_date = sqlc.arg(preferred_date),
    status = 'requested', confirmed_at = NULL, updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id) AND status = sqlc.arg(status) AND slot_id = sqlc.arg(old_slot_id);

-- name: InsertReview :execresult
-- The review of a completed booking of the user, in the given (pending) status; no row when the booking is not hers
-- or not completed.
INSERT INTO city_service_reviews (listing_id, booking_id, user_id, rating, score_cleanliness, score_instructor,
    score_amenities, body, status, created_at, updated_at)
SELECT b.listing_id, b.id, b.user_id, sqlc.arg(rating), sqlc.arg(score_cleanliness), sqlc.arg(score_instructor),
    sqlc.arg(score_amenities), sqlc.arg(body), sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(updated_at)
FROM city_service_bookings b
WHERE b.id = sqlc.arg(booking_id) AND b.user_id = sqlc.arg(user_id) AND b.status = 'completed';

-- name: CountOpenReports :one
SELECT COUNT(*) FROM city_service_reports WHERE user_id = sqlc.arg(user_id) AND listing_id = sqlc.arg(listing_id)
    AND status = 'open';

-- name: InsertReport :execlastid
INSERT INTO city_service_reports (listing_id, user_id, reason, note, status, created_at, updated_at)
VALUES (?, ?, ?, ?, 'open', ?, ?);
