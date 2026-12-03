package cityservices_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/content/admintest"
	"github.com/ritme/backend-go/internal/cityservices"
)

// BE11-2: a reschedule keeps the create rule "one open seat per mother and slot" — moving booking B onto a slot she
// already holds with booking A is ErrSlotTaken and changes nothing; moving it onto a free slot still works.
func TestStore_RescheduleOneSeatPerSlot(t *testing.T) {
	e := admintest.New(t)
	ctx := t.Context()
	ins := func(q string, args ...any) uint64 {
		t.Helper()
		id, err := e.Exec(q, args...).LastInsertId()
		require.NoError(t, err)
		return uint64(id) //nolint:gosec // G115: auto-increment ids are positive
	}
	user := ins(`INSERT INTO users (name, mobile, created_at, updated_at) VALUES ('Sara', '09120001111', NOW(), NOW())`)
	city := ins(`INSERT INTO city_service_cities (slug, name, sort_order, is_active, created_at, updated_at)
		VALUES ('tehran', '{"fa":"تهران","en":"Tehran"}', 1, 1, NOW(), NOW())`)
	place := ins(`INSERT INTO city_service_listings (category_id, city_id, name, district, booking_mode, sort_order, is_active,
		status, created_at, updated_at) VALUES ((SELECT id FROM city_service_categories WHERE slug = 'pool'), ?, 'Abpari',
		'Vanak', 'online', 1, 1, 'published', NOW(), NOW())`, city)
	slot := func(at string, booked int) uint64 {
		return ins(`INSERT INTO city_service_slots (listing_id, service_id, starts_at, ends_at, capacity, booked_count, status,
			created_at, updated_at) VALUES (?, NULL, ?, DATE_ADD(?, INTERVAL 45 MINUTE), 6, ?, 'open', NOW(), NOW())`,
			place, at, at, booked)
	}
	s1, s2, s3 := slot("2030-01-08 17:00:00", 1), slot("2030-01-09 17:00:00", 1), slot("2030-01-10 17:00:00", 0)
	booking := func(slotID uint64, day string) uint64 {
		return ins(`INSERT INTO city_service_bookings (user_id, listing_id, contact_name, contact_phone, preferred_date, status,
			slot_id, created_at, updated_at) VALUES (?, ?, 'Sara', '09120001111', ?, 'requested', ?, NOW(), NOW())`,
			user, place, day, slotID)
	}
	booking(s1, "2030-01-08")
	bID := booking(s2, "2030-01-09")

	st := cityservices.NewStore(e.DB)
	now := time.Date(2029, 12, 1, 10, 0, 0, 0, time.UTC)
	b, err := st.UserBooking(ctx, user, bID)
	require.NoError(t, err)
	seats := func(id uint64) int { return e.Int(`SELECT booked_count FROM city_service_slots WHERE id = ?`, id) }

	target, err := st.BookableSlot(ctx, place, s1, now)
	require.NoError(t, err)
	assert.ErrorIs(t, st.Reschedule(ctx, user, b, target, now), cityservices.ErrSlotTaken, "she already holds s1 with A")
	assert.Equal(t, 1, seats(s1), "no second seat on s1")
	assert.Equal(t, 1, seats(s2), "B keeps its seat")
	assert.Equal(t, int(s2), e.Int(`SELECT slot_id FROM city_service_bookings WHERE id = ?`, bID)) //nolint:gosec // G115: test ids

	free, err := st.BookableSlot(ctx, place, s3, now)
	require.NoError(t, err)
	require.NoError(t, st.Reschedule(ctx, user, b, free, now), "a slot she does not hold is fine")
	assert.Equal(t, 0, seats(s2))
	assert.Equal(t, 1, seats(s3))
}
