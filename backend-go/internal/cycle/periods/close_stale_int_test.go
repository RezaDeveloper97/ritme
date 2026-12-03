package periods

// BE03-1 (user decision 2026-12-03): a newer start closes a forgotten older open period on
// min(newStart − 1, oldStart + effective_period_length − 1), in the write's transaction, so the v6 engine anchors on
// the new start instead of dropping it as a second open period (prepare.go, E-02).

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/cycle/engineparams"
	"github.com/ritme/backend-go/internal/cycle/inputs"
	"github.com/ritme/backend-go/internal/cycle/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
)

func staleUser(t *testing.T, db *sql.DB, mobile string) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users (name, mobile, created_at, updated_at) VALUES ('Sara', ?, '2026-07-01 09:00:00', '2026-07-01 09:00:00')`, mobile)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	return uint64(id) //nolint:gosec // G115: test id
}

// staleRows is "start end bleeding" per row, oldest first ("-" = NULL).
func staleRows(t *testing.T, db *sql.DB, uid uint64) []string {
	t.Helper()
	rows, err := db.Query(`SELECT CAST(period_start_date AS CHAR), COALESCE(CAST(period_end_date AS CHAR), '-'),
		COALESCE(CAST(bleeding_length AS CHAR), '-') FROM cycle_histories WHERE user_id = ? ORDER BY period_start_date`, uid)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var s, e, b string
		require.NoError(t, rows.Scan(&s, &e, &b))
		out = append(out, fmt.Sprintf("%s %s %s", s, e, b))
	}
	require.NoError(t, rows.Err())
	return out
}

func at(day string) time.Time {
	d := civildate.MustParse(day)
	return time.Date(d.Year, d.Month, d.Day, 9, 0, 0, 0, civildate.Tehran)
}

// assertEngineAnchorsOn: the v6 engine keeps every period (no contradictory_anchor_data) and its latest period is the
// open one starting on start.
func assertEngineAnchorsOn(t *testing.T, db *sql.DB, uid uint64, start, today string) {
	t.Helper()
	d := civildate.MustParse(today)
	in, err := inputs.Load(context.Background(), store.New(db), uid, d)
	require.NoError(t, err)
	st := engine.Prepare(in, engineparams.For(d))
	assert.Empty(t, st.Excluded(), "no period dropped as contradictory")
	assert.False(t, st.Contradictory())
	ps := st.Periods()
	require.NotEmpty(t, ps)
	last := ps[len(ps)-1]
	assert.Equal(t, engine.DayOf(civildate.MustParse(start)), last.Start)
	assert.True(t, last.Open())
}

func ptr(s string) *civildate.Date {
	d := civildate.MustParse(s)
	return &d
}

// The finding's scenario: «پایان پریود» forgotten on 10-01, «پریود شروع شد» on 10-29. Two closed 7-day periods make the
// engine's effective_period_length 7 (history median), so the old row ends on 10-07.
func TestCloseStaleOpen_ForgottenEndNewStartFourWeeksLater(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	svc := NewService(db)
	uid := staleUser(t, db, "09120000601")

	_, err := svc.Store(ctx, uid, civildate.MustParse("2026-08-06"), ptr("2026-08-12"), at("2026-08-12"))
	require.NoError(t, err)
	_, err = svc.Store(ctx, uid, civildate.MustParse("2026-09-03"), ptr("2026-09-09"), at("2026-09-09"))
	require.NoError(t, err)
	_, err = svc.Start(ctx, uid, civildate.MustParse("2026-10-01"), at("2026-10-01"))
	require.NoError(t, err)

	res, err := svc.Start(ctx, uid, civildate.MustParse("2026-10-29"), at("2026-10-29"))
	require.NoError(t, err)
	assert.False(t, res.Row.PeriodEndDate.Valid, "the new period stays open")

	assert.Equal(t, []string{
		"2026-08-06 2026-08-12 7", "2026-09-03 2026-09-09 7",
		"2026-10-01 2026-10-07 7", // oldStart + effective_period_length(7) − 1
		"2026-10-29 - -",
	}, staleRows(t, db, uid))
	assertEngineAnchorsOn(t, db, uid, "2026-10-29", "2026-10-29")

	active, latest, err := svc.Status(ctx, uid)
	require.NoError(t, err)
	assert.True(t, active)
	assert.Equal(t, civildate.MustParse("2026-10-29"), latest.PeriodStartDate)
}

// A gap shorter than the period length: POST /cycle/period (no blocker) three days after an open start ends the old
// row the day before the new start (default effective_period_length 5 > the 3-day gap).
func TestCloseStaleOpen_GapShorterThanPeriodLength(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	svc := NewService(db)
	uid := staleUser(t, db, "09120000602")

	_, err := svc.Start(ctx, uid, civildate.MustParse("2026-10-01"), at("2026-10-01"))
	require.NoError(t, err)
	_, err = svc.Store(ctx, uid, civildate.MustParse("2026-10-04"), nil, at("2026-10-04"))
	require.NoError(t, err)

	assert.Equal(t, []string{"2026-10-01 2026-10-03 3", "2026-10-04 - -"}, staleRows(t, db, uid))
	assertEngineAnchorsOn(t, db, uid, "2026-10-04", "2026-10-04")
}

// PUT /cycle/period/{id} moving a closed row after a forgotten open one closes the open one too; an open period that
// starts after the written start is left alone.
func TestCloseStaleOpen_UpdateAndLaterOpenUntouched(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	svc := NewService(db)
	uid := staleUser(t, db, "09120000603")

	_, err := svc.Start(ctx, uid, civildate.MustParse("2026-10-01"), at("2026-10-01"))
	require.NoError(t, err)
	moved, err := svc.Store(ctx, uid, civildate.MustParse("2026-09-01"), ptr("2026-09-05"), at("2026-10-02"))
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-09-01 2026-09-05 5", "2026-10-01 - -"}, staleRows(t, db, uid),
		"a back-dated period before the open one closes nothing")

	_, err = svc.Update(ctx, uid, moved.Row.ID, civildate.MustParse("2026-10-29"), nil, at("2026-10-29"))
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-10-01 2026-10-05 5", "2026-10-29 - -"}, staleRows(t, db, uid))
	assertEngineAnchorsOn(t, db, uid, "2026-10-29", "2026-10-29")
}
