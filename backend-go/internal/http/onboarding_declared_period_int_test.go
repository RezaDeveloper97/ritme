package http_test

import (
	"database/sql"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/http/testenv"
)

// periodRow is one cycle_histories row of a user, dates as Y-m-d ("" = NULL).
type periodRow struct {
	Start, End, Source string
	Confirmed          bool
}

func periodRows(t *testing.T, e *testenv.Env, userID uint64) []periodRow {
	t.Helper()
	rows, err := e.DB.Query(`SELECT DATE_FORMAT(period_start_date, '%Y-%m-%d'), COALESCE(DATE_FORMAT(period_end_date, '%Y-%m-%d'), ''),
		source, is_confirmed FROM cycle_histories WHERE user_id = ? ORDER BY period_start_date`, userID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []periodRow
	for rows.Next() {
		var r periodRow
		require.NoError(t, rows.Scan(&r.Start, &r.End, &r.Source, &r.Confirmed))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

// profileDates is user_profiles (last_period_start, onboarding_last_period_start) as Y-m-d ("" = NULL).
func profileDates(t *testing.T, e *testenv.Env, userID uint64) (lmp, declared string) {
	t.Helper()
	var a, b sql.NullString
	require.NoError(t, e.DB.QueryRow(`SELECT DATE_FORMAT(last_period_start, '%Y-%m-%d'), DATE_FORMAT(onboarding_last_period_start, '%Y-%m-%d')
		FROM user_profiles WHERE user_id = ?`, userID).Scan(&a, &b))
	return a.String, b.String
}

// The last period declared on the onboarding cycle step is the user's own logged period (user decision 2026-12-06):
// start..start+period_duration−1, confirmed; a changed answer moves it; «دقیق یادم نیست» (null) removes it.
func TestOnboarding_DeclaredLastPeriodIsLogged(t *testing.T) {
	e := testenv.New(t)
	e.SetNow("2026-09-23T10:00:00+03:30")
	a := e.User()
	put := func(body map[string]any) {
		t.Helper()
		e.MustOK(fiber.StatusOK, fiber.MethodPut, "/api/v1/onboarding/steps/cycle", body, a.Token)
	}
	e.MustOK(fiber.StatusOK, fiber.MethodPut, "/api/v1/onboarding/steps/goal", map[string]any{"goal": "cycle"}, a.Token)

	// The lengths screen, then the date screen.
	put(map[string]any{"period_duration": 6, "cycle_duration": 30})
	assert.Empty(t, periodRows(t, e, a.ID), "lengths alone log nothing")
	put(map[string]any{"last_period_start": "2026-09-01"})
	assert.Equal(t, []periodRow{{Start: "2026-09-01", End: "2026-09-06", Source: "user_logged", Confirmed: true}}, periodRows(t, e, a.ID))
	lmp, declared := profileDates(t, e, a.ID)
	assert.Equal(t, "2026-09-01", lmp)
	assert.Empty(t, declared, "the logged period is the anchor: no declared anchor beside it")

	// Same answer again: idempotent.
	put(map[string]any{"last_period_start": "2026-09-01"})
	assert.Len(t, periodRows(t, e, a.ID), 1)

	// A changed answer moves the period.
	put(map[string]any{"last_period_start": "2026-09-05"})
	assert.Equal(t, []periodRow{{Start: "2026-09-05", End: "2026-09-10", Source: "user_logged", Confirmed: true}}, periodRows(t, e, a.ID))

	// A period that is still running stays open (end after today).
	put(map[string]any{"last_period_start": "2026-09-21"})
	assert.Equal(t, []periodRow{{Start: "2026-09-21", End: "", Source: "user_logged", Confirmed: true}}, periodRows(t, e, a.ID))

	// «دقیق یادم نیست»: no period, no anchor, even after a date was saved.
	put(map[string]any{"last_period_start": nil})
	assert.Empty(t, periodRows(t, e, a.ID))
	lmp, declared = profileDates(t, e, a.ID)
	assert.Empty(t, lmp)
	assert.Empty(t, declared)

	// Lengths are kept through all of it.
	var pd, cd int
	require.NoError(t, e.DB.QueryRow(`SELECT period_duration, cycle_duration FROM user_profiles WHERE user_id = ?`, a.ID).Scan(&pd, &cd))
	assert.Equal(t, 6, pd)
	assert.Equal(t, 30, cd)
}

// Once onboarding is complete, the cycle step never deletes a period: a new answer only adds one.
func TestOnboarding_DeclaredLastPeriodAfterCompletionKeepsPeriods(t *testing.T) {
	e := testenv.New(t)
	e.SetNow("2026-09-23T10:00:00+03:30")
	a := e.User()
	onboard(t, e, a.Token, map[string]any{"last_period_start": "2026-08-01", "period_duration": 5, "cycle_duration": 28}, "")
	require.Len(t, periodRows(t, e, a.ID), 1)

	e.MustOK(fiber.StatusOK, fiber.MethodPut, "/api/v1/onboarding/steps/cycle", map[string]any{"last_period_start": "2026-08-29"}, a.Token)
	got := periodRows(t, e, a.ID)
	require.Len(t, got, 2)
	assert.Equal(t, "2026-08-01", got[0].Start)
	assert.Equal(t, "2026-08-29", got[1].Start)

	e.MustOK(fiber.StatusOK, fiber.MethodPut, "/api/v1/onboarding/steps/cycle", map[string]any{"last_period_start": nil}, a.Token)
	assert.Len(t, periodRows(t, e, a.ID), 2, "unsure after onboarding removes no logged period")
}
