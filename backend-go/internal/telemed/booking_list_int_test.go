package telemed_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/telemed"
)

// Audit 2026-12 BE11-12: the 500-row cap of the user's booking list keeps the newest rows, so a user with more than
// 500 past bookings still sees her upcoming visit and her latest past ones.
func TestBookings_ListCapKeepsNewest(t *testing.T) {
	be := setupBooking(t, false)
	uid, _ := be.user(t, "A", "09120000511")
	const past = 501
	vals := make([]string, 0, past+1)
	args := make([]any, 0, 3*(past+1))
	for i := range past { // completed visits on the days before 2030-01-08 (the test clock), oldest first
		vals = append(vals, `(?, ?, ?, 'video', 20, DATE_SUB('2030-01-08 10:00:00', INTERVAL ? DAY),
			DATE_SUB('2030-01-08 10:20:00', INTERVAL ? DAY), 'completed', 'self', 0, 0, NOW(), NOW())`)
		args = append(args, fmt.Sprintf("TBL%d", i), uid, be.a, past-i, past-i)
	}
	vals = append(vals, `(?, ?, ?, 'video', 20, '2030-01-09 10:00:00', '2030-01-09 10:20:00', 'confirmed', 'self', 0, 0, NOW(), NOW())`)
	args = append(args, "TBLUP", uid, be.a)
	be.Exec(`INSERT INTO telemed_bookings (reference, user_id, doctor_id, mode, duration_minutes, starts_at, ends_at,
		status, for_whom, price_rials, total_rials, created_at, updated_at) VALUES `+strings.Join(vals, ","), args...)

	ctx := context.Background()
	up, err := be.bk.List(ctx, uid, telemed.ScopeUpcoming)
	require.NoError(t, err)
	require.Len(t, up, 1, "the upcoming visit survives the cap")
	assert.Equal(t, "TBLUP", up[0].Reference)

	old, err := be.bk.List(ctx, uid, telemed.ScopePast)
	require.NoError(t, err)
	require.Len(t, old, 499, "500 newest rows minus the upcoming one")
	assert.Equal(t, fmt.Sprintf("TBL%d", past-1), old[0].Reference, "past list starts with the latest visit")

	all, err := be.bk.List(ctx, uid, telemed.ScopeAll)
	require.NoError(t, err)
	require.Len(t, all, 500)
	assert.Equal(t, "TBLUP", all[len(all)-1].Reference, "all stays soonest first")
}
