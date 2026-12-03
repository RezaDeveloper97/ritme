package http

import (
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// BE05-1 (user decision 2026-12-03: archive the previous pregnancy's data): the week-keyed pregnancy rows
// (pregnancy_weekly_logs, pregnancy_week_user_state) move to their archive tables when a new pregnancy starts, so
// pregnancy B's week 10 never shows or mixes pregnancy A's week 10. Editing the current pregnancy's dating archives
// nothing; the archive is in the account export and goes with the account.
func TestPregnancyEpisode_ArchivesPreviousPregnancyWeeks(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.user("Sara", "09120007001")
	nina := e.user("Nina", "09120007002") // control user
	saraID := e.ids["Sara"]
	const today = "2026-09-23" // companionNow
	day := "/api/v1/pregnancy/v2/days/" + today

	for _, tok := range []string{sara, nina} {
		e.step(tok, "gender", map[string]any{"gender": "female"})
		e.step(tok, "goal", map[string]any{"goal": "cycle"})
		e.step(tok, "cycle", map[string]any{"last_period_start": "2026-08-02", "period_duration": 5, "cycle_duration": 28})
	}
	onboard := func(tok, lmp string) {
		t.Helper()
		r := e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", tok, map[string]any{"age_source": "lmp", "lmp_date": lmp})
		require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	}
	weightMissing := func() int {
		return e.count(`SELECT COUNT(*) FROM message_inbox WHERE user_id = ? AND rule_key = 'preg.weight_missing'
			AND state <> 'archived'`, saraID)
	}

	// Pregnancy A: LMP 2026-07-17 → 9w5d on 2026-09-23, week 10. Weight + BP + sugar for week 10, a ticked task.
	onboard(sara, "2026-07-17")
	onboard(nina, "2026-07-17")
	for _, tok := range []string{sara, nina} {
		r := e.do(fiber.MethodPost, "/api/v1/pregnancy/weekly", tok, map[string]any{
			"log_date": today, "pregnancy_week": 10, "weight": 61.5, "has_blood_pressure_device": true,
			"systolic_pressure": 118, "diastolic_pressure": 76, "fasting_blood_sugar": 88,
		})
		require.Contains(t, []int{fiber.StatusOK, fiber.StatusCreated}, r.Status, r.Raw)
		r = e.do(fiber.MethodPut, "/api/v1/pregnancy/v2/weeks/10/state", tok, map[string]any{"done_task_keys": []string{"folic_acid"}})
		require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	}
	a := e.do(fiber.MethodGet, day, sara, nil)
	require.Equal(t, fiber.StatusOK, a.Status, a.Raw)
	assert.EqualValues(t, 10, a.data()["week"])
	assert.EqualValues(t, 61.5, a.data()["weight"])
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodGet, "/api/v1/pregnancy/v2/today", sara, nil).Status)
	assert.Zero(t, weightMissing(), "A has her week-10 weight")

	// A ends in a loss; pregnancy B starts (LMP 2026-07-16 → 9w6d, also week 10 today).
	r := e.do(fiber.MethodPost, "/api/v1/loss", sara, map[string]any{"type": "early_miscarriage"})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ?`, saraID), "a loss alone archives nothing")
	onboard(sara, "2026-07-16")

	// B's week 10 is empty: no weight, no last weight, no ticked task, and the weight-missing alert fires.
	b := e.do(fiber.MethodGet, day, sara, nil)
	require.Equal(t, fiber.StatusOK, b.Status, b.Raw)
	assert.EqualValues(t, 10, b.data()["week"])
	assert.Nil(t, b.data()["weight"], "A's weight is not B's")
	assert.Nil(t, b.data()["last_weight"])
	w := e.do(fiber.MethodGet, "/api/v1/pregnancy/v2/weeks/10", sara, nil)
	require.Equal(t, fiber.StatusOK, w.Status, w.Raw)
	assert.Empty(t, w.data()["done_task_keys"], "A's checklist is not pre-ticked")
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodGet, "/api/v1/pregnancy/v2/today", sara, nil).Status)
	assert.Equal(t, 1, weightMissing(), "weight_missing_week sees no weight in B's week 10")

	// The archive holds A's rows, with A's dating as the episode marker; the live tables are B's only.
	type archived struct {
		Weight, Systolic, Fasting, LMP string
	}
	var got archived
	require.NoError(t, e.db.QueryRow(`SELECT weight, systolic_pressure, fasting_blood_sugar, DATE_FORMAT(episode_lmp_date, '%Y-%m-%d')
		FROM pregnancy_weekly_logs_archive WHERE user_id = ? AND pregnancy_week = 10`, saraID).
		Scan(&got.Weight, &got.Systolic, &got.Fasting, &got.LMP))
	assert.Equal(t, archived{Weight: "61.50", Systolic: "118", Fasting: "88.00", LMP: "2026-07-17"}, got)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_week_user_state_archive WHERE user_id = ? AND week = 10
		AND JSON_CONTAINS(done_task_keys, '"folic_acid"') AND archived_at IS NOT NULL`, saraID))
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ?`, saraID))
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_week_user_state WHERE user_id = ?`, saraID))
	// The control user is untouched.
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ? AND systolic_pressure = 118`, e.ids["Nina"]))
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_week_user_state WHERE user_id = ?`, e.ids["Nina"]))
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs_archive WHERE user_id = ?`, e.ids["Nina"]))

	// Saving B's weight creates a clean row: none of A's BP / sugar.
	r = e.do(fiber.MethodPut, day, sara, map[string]any{"weight": 58})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ? AND pregnancy_week = 10
		AND weight = 58 AND systolic_pressure IS NULL AND diastolic_pressure IS NULL AND fasting_blood_sugar IS NULL
		AND has_blood_pressure_device = 0`, saraID))

	// Editing the current pregnancy's dating (onboarding again while pregnant, PUT /profile) is not a new episode.
	onboard(sara, "2026-07-16")
	r = e.do(fiber.MethodPut, "/api/v1/pregnancy/profile", sara, map[string]any{"age_source": "lmp", "lmp_date": "2026-07-15"})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ?`, saraID))
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs_archive WHERE user_id = ?`, saraID))

	// POST /pregnancy/activate after pregnancy mode was off is a new episode too.
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/pregnancy/deactivate", sara, nil).Status)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ?`, saraID), "deactivate keeps the rows")
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/pregnancy/activate", sara, nil).Status)
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ?`, saraID))
	assert.Equal(t, 2, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs_archive WHERE user_id = ?`, saraID))
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs_archive WHERE user_id = ? AND weight = 58
		AND episode_lmp_date = '2026-07-15'`, saraID))

	// The account export carries the archive.
	x := e.doStep(fiber.MethodGet, "/api/v1/profile/export", sara, e.mintStepUp(sara), nil)
	require.Equal(t, fiber.StatusOK, x.Status, x.Raw)
	tools, ok := x.data()["pregnancy_tools"].(map[string]any)
	require.True(t, ok, x.Raw)
	logs, _ := tools["weekly_logs_archive"].([]any)
	require.Len(t, logs, 2)
	first := logs[0].(map[string]any)
	assert.EqualValues(t, saraID, first["user_id"])
	assert.Equal(t, "61.50", first["weight"])
	assert.EqualValues(t, 118, first["systolic_pressure"])
	assert.Equal(t, "2026-07-17", first["episode_lmp_date"])
	assert.NotNil(t, first["archived_at"])
	states, _ := tools["week_state_archive"].([]any)
	require.Len(t, states, 1)
	assert.Equal(t, []any{"folic_acid"}, states[0].(map[string]any)["done_task_keys"])

	// Account deletion removes the archive (user_id cascades); the control user's rows stay.
	r = e.doStep(fiber.MethodDelete, "/api/v1/account", sara, e.mintStepUp(sara), nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs_archive WHERE user_id = ?`, saraID))
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_week_user_state_archive WHERE user_id = ?`, saraID))
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_weekly_logs WHERE user_id = ?`, e.ids["Nina"]))
}
