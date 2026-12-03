package healthlog_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/healthlog/store"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
)

// BE07-8: the id-addressed daily_health_logs queries are scoped by user_id, so another user's id reads, writes and
// deletes nothing.
func TestDailyHealthLog_ByIDIsUserScoped(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	q := store.New(db)

	newUser := func(mobile string) uint64 {
		res, err := db.Exec("INSERT INTO users (name, mobile, created_at, updated_at) VALUES ('U', ?, NOW(), NOW())", mobile)
		require.NoError(t, err)
		id, err := res.LastInsertId()
		require.NoError(t, err)
		return uint64(id) //nolint:gosec // auto-increment ids are positive
	}
	owner, other := newUser("09120000781"), newUser("09120000782")
	res, err := db.Exec(`INSERT INTO daily_health_logs (user_id, log_date, notes, created_at, updated_at)
		VALUES (?, '2026-11-20', 'mine', NOW(), NOW())`, owner)
	require.NoError(t, err)
	lid, err := res.LastInsertId()
	require.NoError(t, err)
	id := uint64(lid) //nolint:gosec // auto-increment ids are positive

	_, err = q.GetDailyHealthLog(ctx, store.GetDailyHealthLogParams{ID: id, UserID: other})
	require.ErrorIs(t, err, sql.ErrNoRows, "another user's id reads nothing")
	row, err := q.GetDailyHealthLog(ctx, store.GetDailyHealthLogParams{ID: id, UserID: owner})
	require.NoError(t, err)

	upd := store.UpdateDailyHealthLogParams{LogDate: row.LogDate, Notes: sql.NullString{String: "theirs", Valid: true},
		UpdatedAt: row.UpdatedAt, ID: id, UserID: other}
	require.NoError(t, q.UpdateDailyHealthLog(ctx, upd))
	require.NoError(t, q.DeleteDailyHealthLog(ctx, store.DeleteDailyHealthLogParams{ID: id, UserID: other}))

	row, err = q.GetDailyHealthLog(ctx, store.GetDailyHealthLogParams{ID: id, UserID: owner})
	if errors.Is(err, sql.ErrNoRows) {
		t.Fatal("another user's delete removed the row")
	}
	require.NoError(t, err)
	assert.Equal(t, "mine", row.Notes.String, "another user's update changed nothing")
}
