package care_test

// BE10-3: a blocked user gets nothing through the channels that do not use her session — her installed app's poll
// (device secret) answers like an unknown device and the Web Push senders list no subscription or medication of hers,
// even when rows were left behind (the admin block also deletes them: internal/admin/users).

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/care"
	"github.com/ritme/backend-go/internal/care/store"
)

func TestBlockedUser_NoNativePollNoPushTargets(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120000071")
	require.Equal(t, 200, e.do(t, "POST", "/api/v1/push/native-devices", tok, "fa", `{"token":"`+deviceA+`"}`).status)
	e.subscribe(t, uid, "https://push.test/blocked", "fa")
	_, err := e.db.Exec(`INSERT INTO reminders (user_id, type, title, recurrence, is_active, created_at, updated_at)
		VALUES (?, 'medication', 'Iron', 'daily', 1, '2026-09-23 09:00:00', '2026-09-23 09:00:00')`, uid)
	require.NoError(t, err)

	q := store.New(e.db)
	pushable := func() bool {
		meds, err := q.ListPushableMedications(t.Context())
		require.NoError(t, err)
		for _, m := range meds {
			if m.UserID == uid {
				return true
			}
		}
		return false
	}
	// Before the block: every channel reaches her.
	require.Equal(t, 200, e.poll(t, deviceA, 0).status)
	subs, err := q.ListPushSubscriptions(t.Context(), uid)
	require.NoError(t, err)
	require.Len(t, subs, 1)
	require.True(t, pushable())

	_, err = e.db.Exec(`UPDATE users SET blocked_at = '2026-09-23 10:00:00' WHERE id = ?`, uid)
	require.NoError(t, err)

	r := e.poll(t, deviceA, 0)
	assert.Equal(t, 404, r.status, r.raw)
	assert.Equal(t, care.ErrorCodeUnknownDevice, r.body["error_code"])
	subs, err = q.ListPushSubscriptions(t.Context(), uid)
	require.NoError(t, err)
	assert.Empty(t, subs, "no push target for a blocked user")
	assert.False(t, pushable(), "a blocked user's medications are not in the push working set")
}
