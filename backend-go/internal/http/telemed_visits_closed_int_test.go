package http_test

import (
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/http/testenv"
	"github.com/ritme/backend-go/internal/telemed"
)

// User decision 2026-12-03 («ویزیت آنلاین رو فعلاً لغو کن، ویزیت آنلاین و بازپرداخت نداریم»): online doctor visits are
// off. Every booking / consultation route answers 403 visits_unavailable before touching anything (still behind auth),
// the user cancel is gone for good (no cancellations, no refunds), and the doctor directory and the user's existing
// bookings stay readable.
func TestTelemedVisits_ClosedAndNoCancel(t *testing.T) {
	require.False(t, telemed.VisitsAvailable, "online visits stay off until the user reopens them")
	e := testenv.New(t)
	acc := e.User()

	closed := []struct {
		method, path string
		body         any
	}{
		{fiber.MethodGet, "/api/v1/telemed/doctors/1/slots?mode=video", nil},
		{fiber.MethodGet, "/api/v1/telemed/bookings/quote?doctor_id=1&mode=video", nil},
		{fiber.MethodPost, "/api/v1/telemed/bookings", map[string]any{"doctor_id": 1, "mode": "video", "starts_at": "2030-01-08 16:00", "for_whom": "self"}},
		{fiber.MethodPost, "/api/v1/telemed/bookings/verify", map[string]any{"reference": "TM-1", "authority": "A1"}},
		{fiber.MethodPost, "/api/v1/telemed/bookings/1/reschedule", map[string]any{"starts_at": "2030-01-08 16:30"}},
		{fiber.MethodGet, "/api/v1/telemed/bookings/1/messages", nil},
		{fiber.MethodPost, "/api/v1/telemed/bookings/1/messages", map[string]any{"body": "hi"}},
		{fiber.MethodGet, "/api/v1/telemed/bookings/1/video", nil},
	}
	for _, c := range closed {
		r := e.Do(c.method, c.path, c.body, acc.Token)
		assert.Equal(t, fiber.StatusForbidden, r.Status, "%s %s: %s", c.method, c.path, r.Raw)
		assert.Equal(t, telemed.ErrorCodeVisitsUnavailable, r.Body["error_code"], "%s %s", c.method, c.path)
		assert.NotEmpty(t, r.Body["message"], "%s %s", c.method, c.path)
		assert.Equal(t, fiber.StatusUnauthorized, e.Do(c.method, c.path, c.body, "").Status, "%s %s: still behind auth", c.method, c.path)
	}
	assert.Zero(t, e.Count(`SELECT COUNT(*) FROM telemed_bookings`), "nothing was held")
	assert.Zero(t, e.Count(`SELECT COUNT(*) FROM telemed_messages`), "nothing was sent")

	// No cancellations: the route is gone.
	r := e.Do(fiber.MethodPost, "/api/v1/telemed/bookings/1/cancel", nil, acc.Token)
	assert.Contains(t, []int{fiber.StatusNotFound, fiber.StatusMethodNotAllowed}, r.Status, r.Raw)
	assert.NotEqual(t, telemed.ErrorCodeVisitsUnavailable, r.Body["error_code"])

	// The directory and the user's own bookings stay open.
	for _, p := range []string{"/api/v1/telemed/doctors", "/api/v1/telemed/doctors/filters", "/api/v1/telemed/bookings?scope=all"} {
		assert.Equal(t, fiber.StatusOK, e.Do(fiber.MethodGet, p, nil, acc.Token).Status, p)
	}
	r = e.Do(fiber.MethodGet, "/api/v1/telemed/bookings/999999", nil, acc.Token)
	assert.Equal(t, fiber.StatusNotFound, r.Status, r.Raw)
	assert.Equal(t, telemed.ErrorCodeBookingNotFound, r.Body["error_code"])
}
