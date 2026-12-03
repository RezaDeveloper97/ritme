package telemed_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/content/admintest"
	"github.com/ritme/backend-go/internal/telemed"
)

func TestBookingsAdmin_ListAndGuard(t *testing.T) {
	be := setupBooking(t, true)
	var logs bytes.Buffer
	telemed.NewBookingsAdmin(be.bk.Directory(), slog.New(slog.NewJSONHandler(&logs, nil))).Routes(be.Route(), be.Kit)
	_, tok := be.user(t, "A", "09120000001")
	bid := be.pay(t, tok, "16:00", nil)

	// 401 without a session; the list needs any admin and never leaks notes or the full mobile.
	assert.Equal(t, http.StatusUnauthorized, be.Anonymous().Get("/telemed/bookings").Status)
	r := be.As(admintest.EditorID).Get("/telemed/bookings?status=confirmed")
	require.Equal(t, http.StatusOK, r.Status, r.Body)
	require.Len(t, r.Items(), 1)
	it := r.Items()[0].(map[string]any)
	assert.Equal(t, "0912•••0001", it["user_mobile"])
	assert.Equal(t, "paid", it["payment_status"])
	assert.Empty(t, be.As(admintest.EditorID).Get("/telemed/bookings?status=cancelled").Items())

	// The doctor cannot be deleted while the booking exists (409), even by a super admin.
	d := be.As(admintest.SuperID).JSON(http.MethodDelete, fmt.Sprintf("/telemed/doctors/%d", be.a), nil)
	assert.Equal(t, http.StatusConflict, d.Status)
	assert.Equal(t, "doctor_has_bookings", d.Code())
	assert.Equal(t, 1, be.Int(`SELECT COUNT(*) FROM telemed_doctors WHERE id = ?`, be.a))

	// Ritme has no refunds (user decision 2026-12-03): the refund queue and the manual "refunded" action are gone, a
	// refund_pending row stays as it is, and the old payment statuses stay readable filters and counts.
	be.Exec(`UPDATE telemed_bookings SET payment_status = 'refund_pending' WHERE id = ?`, bid)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/telemed/bookings/refunds"},
		{http.MethodPost, fmt.Sprintf("/telemed/bookings/%d/refunded", bid)},
	} {
		r := be.As(admintest.SuperID).JSON(c.method, c.path, map[string]any{"refund_ref": "BANK-1"})
		assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, r.Status, "%s %s: %s", c.method, c.path, r.Body)
	}
	assert.Equal(t, "refund_pending", be.String(`SELECT payment_status FROM telemed_bookings WHERE id = ?`, bid))
	assert.Zero(t, be.Int(`SELECT COUNT(*) FROM telemed_bookings WHERE refund_id IS NOT NULL`))
	assert.NotContains(t, logs.String(), "mark_refunded")
	l := be.As(admintest.EditorID).Get("/telemed/bookings?payment_status=refund_pending")
	require.Equal(t, http.StatusOK, l.Status, l.Body)
	require.Len(t, l.Items(), 1)
	assert.EqualValues(t, 1, l.Data()["counts"].(map[string]any)["refund_pending"])
	assert.Contains(t, l.Data()["payment_statuses"], "refunded")
	assert.Contains(t, l.Data()["payment_statuses"], "refund_pending")
}
