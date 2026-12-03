package http

import (
	"context"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/clinicalconfig"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/pregnancy"
	"github.com/ritme/backend-go/internal/pregnancy/store"
)

// pregnantUser is a female cycle user (cycle length cycleDays) ready to set up a pregnancy.
func (e *companionEnv) pregnantUser(name, mobile string, cycleDays int) string {
	e.t.Helper()
	tok := e.user(name, mobile)
	e.step(tok, "gender", map[string]any{"gender": "female"})
	e.step(tok, "goal", map[string]any{"goal": "cycle"})
	e.step(tok, "cycle", map[string]any{"last_period_start": "2026-08-02", "period_duration": 5, "cycle_duration": cycleDays})
	return tok
}

// BE05-2: a new pregnancy starts on a clean profile. Pregnancy A was dated by a scan and had its first felt movement;
// after it ends, pregnancy B set up by LMP shows no LMP-vs-scan comparison with A's scan, and B's first felt movement
// is recorded on its own date.
func TestPregnancyEpisode_NewPregnancyStartsWithoutPreviousDating(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.pregnantUser("Sara", "09120007101", 28)
	saraID := e.ids["Sara"]

	// A: dated by a scan (2026-05-01 at 8w0d), first movement felt on 2026-08-20.
	r := e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{
		"age_source": "ultrasound", "ultrasound_date": "2026-05-01", "ultrasound_weeks": 8, "ultrasound_days": 0,
	})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/fetal-movement", sara, map[string]any{
		"log_date": "2026-08-20", "pregnancy_week": 24, "movement_status": "felt",
	})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_profiles WHERE user_id = ? AND fetal_movement_felt = 1
		AND first_fetal_movement_date = '2026-08-20'`, saraID))

	// A ends; B is set up by LMP.
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/pregnancy/deactivate", sara, nil).Status)
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{"age_source": "lmp", "lmp_date": "2026-08-01"})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	dating, _ := r.data()["dating"].(map[string]any)
	assert.Equal(t, "lmp", dating["basis"])
	assert.Nil(t, dating["discrepancy_days"], "no comparison with the previous pregnancy's scan: %s", r.Raw)
	assert.Equal(t, false, dating["replaced"])
	profile, _ := r.data()["profile"].(map[string]any)
	assert.Nil(t, profile["ultrasound_date"])
	assert.Nil(t, profile["ultrasound_weeks"])
	assert.Equal(t, false, profile["fetal_movement_felt"])
	assert.Nil(t, profile["first_fetal_movement_date"])

	st := e.do(fiber.MethodGet, "/api/v1/pregnancy/status", sara, nil)
	require.Equal(t, fiber.StatusOK, st.Status, st.Raw)
	sd, _ := st.data()["dating"].(map[string]any)
	assert.Nil(t, sd["discrepancy_days"], st.Raw)

	// B's first felt movement is recorded.
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/fetal-movement", sara, map[string]any{
		"log_date": "2026-09-22", "pregnancy_week": 8, "movement_status": "felt",
	})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_profiles WHERE user_id = ? AND fetal_movement_felt = 1
		AND first_fetal_movement_date = '2026-09-22'`, saraID))

	// POST /pregnancy/activate after a pregnancy ended is a new episode too: no dating, onboarding asked again; the
	// person's history stays.
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/pregnancy/deactivate", sara, nil).Status)
	_, err := e.db.Exec(`UPDATE pregnancy_profiles SET blood_type = 'A', is_locked = 1 WHERE user_id = ?`, saraID)
	require.NoError(t, err)
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/activate", sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, true, r.data()["onboarding_required"])
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_profiles WHERE user_id = ? AND pregnancy_mode = 1
		AND lmp_date IS NULL AND age_source IS NULL AND estimated_due_date IS NULL AND fetal_movement_felt = 0
		AND first_fetal_movement_date IS NULL AND is_locked = 0 AND onboarding_completed = 0 AND blood_type = 'A'`, saraID))
}

// BE05-5: the pregnancy's preg.* alerts end with it — after a birth (postpartum activation) and after a deactivation —
// so the next pregnancy's alert centre starts empty.
func TestPregnancyEpisode_PreviousAlertsDoNotCarryOver(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.pregnantUser("Sara", "09120007201", 28)
	saraID := e.ids["Sara"]
	onboard := func() {
		t.Helper()
		r := e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{"age_source": "lmp", "lmp_date": "2026-07-17"})
		require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	}
	raise := func() {
		t.Helper()
		_, err := e.db.Exec(`INSERT INTO message_inbox (user_id, rule_id, version, rule_key, kind, level, state, first_at, last_at,
			created_at, updated_at) VALUES (?, 1, 1, 'preg.critical_symptom', 'safety', 'urgent', 'active', NOW(), NOW(), NOW(), NOW())`, saraID)
		require.NoError(t, err)
	}
	open := func() int {
		return e.count(`SELECT COUNT(*) FROM message_inbox WHERE user_id = ? AND rule_key LIKE 'preg.%' AND state <> 'archived'`, saraID)
	}

	// A birth.
	onboard()
	raise()
	r := e.do(fiber.MethodPost, "/api/v1/postpartum/activate", sara, map[string]any{"birth_date": "2026-09-14"})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Zero(t, open(), "the birth archives the pregnancy's alerts")
	onboard()
	r = e.do(fiber.MethodGet, "/api/v1/pregnancy/alerts", sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Empty(t, r.data()["alerts"], r.Raw)

	// A deactivation, then the next pregnancy.
	raise()
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/pregnancy/deactivate", sara, nil).Status)
	onboard()
	assert.Zero(t, open(), "a new pregnancy archives the previous one's alerts")
	r = e.do(fiber.MethodGet, "/api/v1/pregnancy/alerts", sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Empty(t, r.data()["alerts"], r.Raw)
}

// BE05-6: with pregnancy.edd.cycle_correction on and a 35-day cycle, /pregnancy/status, v2 Today, the dating preview
// and the due date a scan writes all carry the same corrected due date (LMP + 280 + 7).
func TestPregnancyDueDate_CycleCorrectionEverywhere(t *testing.T) {
	e := newCompanionEnv(t) // Mount installs the DB loader; SetVersions (after it) replaces it for this test
	clinicalconfig.SetVersions([]clinicalconfig.Version{{Key: clinicalconfig.KeyPregnancyEDDCycleCorrect, Version: 2,
		Value: clinicalconfig.Value{"enabled": 1}, EffectiveFrom: civildate.MustParse("2025-12-01")}})
	t.Cleanup(clinicalconfig.Reset)
	sara := e.pregnantUser("Sara", "09120007301", 35)
	saraID := e.ids["Sara"]
	const lmp, want = "2026-07-01", "2027-04-14" // 2026-07-01 + 280 = 2027-04-07, + (35 − 28)

	r := e.do(fiber.MethodPost, "/api/v1/pregnancy/v2/dating-preview", sara, map[string]any{"source": "lmp", "lmp_date": lmp})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, want, r.data()["due_date"], "preview")

	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{"age_source": "lmp", "lmp_date": lmp})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	statusDue := func() any {
		st := e.do(fiber.MethodGet, "/api/v1/pregnancy/status", sara, nil)
		require.Equal(t, fiber.StatusOK, st.Status, st.Raw)
		d, _ := st.data()["estimated_due_date"].(map[string]any)
		return d["date"]
	}
	todayDue := func() any {
		td := e.do(fiber.MethodGet, "/api/v1/pregnancy/v2/today", sara, nil)
		require.Equal(t, fiber.StatusOK, td.Status, td.Raw)
		d, _ := td.data()["due"].(map[string]any)
		return d["date"]
	}
	assert.Equal(t, want, statusDue(), "/pregnancy/status")
	assert.Equal(t, want, todayDue(), "v2 Today")

	// A record's scan that agrees with the LMP (8w4d on 2026-08-30 = the GA by LMP): the LMP basis stays and the
	// stored due date is the corrected one, not plain Naegele.
	_, err := e.db.Exec(`UPDATE pregnancy_profiles SET estimated_due_date = NULL WHERE user_id = ?`, saraID)
	require.NoError(t, err)
	p, decision, err := pregnancy.ApplyUltrasoundDatingByRule(context.Background(), store.New(e.db), saraID,
		pregnancy.UltrasoundDating{ScanDate: civildate.MustParse("2026-08-30"), Weeks: 8, Days: 4},
		time.Date(2026, 9, 23, 10, 0, 0, 0, civildate.Tehran))
	require.NoError(t, err)
	assert.False(t, decision.Replaced)
	assert.Equal(t, want, p.EstimatedDueDate.Date.String(), "the scan path")
	due, ok, err := pregnancy.CurrentDue(context.Background(), store.New(e.db), p, civildate.MustParse("2026-09-23"))
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, want, due.String(), "CurrentDue")
	assert.Equal(t, want, statusDue())
	assert.Equal(t, want, todayDue())
}

// BE05-7: the Setup preview and the save share one rule set — weeks ≥ 1 for a scan or a manual entry, and a
// gestational age of at most 42+6 — on POST /pregnancy/onboarding and PUT /pregnancy/profile too.
func TestPregnancyDating_OneRuleSetForPreviewAndSave(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.pregnantUser("Sara", "09120007401", 28)
	saraID := e.ids["Sara"]

	// 0 weeks 5 days from a scan: refused by both.
	scan := map[string]any{"ultrasound_date": "2026-09-20", "ultrasound_weeks": 0, "ultrasound_days": 5}
	r := e.do(fiber.MethodPost, "/api/v1/pregnancy/v2/dating-preview", sara, merge(scan, map[string]any{"source": "ultrasound"}))
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	assert.Contains(t, r.Body["errors"], "ultrasound_weeks")
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, merge(scan, map[string]any{"age_source": "ultrasound"}))
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	assert.Contains(t, r.Body["errors"], "ultrasound_weeks")

	// An LMP 14 months ago (GA past 42+6): refused by both, with the same message.
	old := "2025-07-20"
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/v2/dating-preview", sara, map[string]any{"source": "lmp", "lmp_date": old})
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	previewErrs, _ := r.Body["errors"].(map[string]any)
	require.Contains(t, previewErrs, "lmp_date")
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{"age_source": "lmp", "lmp_date": old})
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	errs, _ := r.Body["errors"].(map[string]any)
	require.Contains(t, errs, "lmp_date", r.Raw)
	assert.Equal(t, previewErrs["lmp_date"], errs["lmp_date"])
	assert.Zero(t, e.count(`SELECT COUNT(*) FROM pregnancy_profiles WHERE user_id = ? AND pregnancy_mode = 1`, saraID),
		"nothing saved")

	// A dated pregnancy: PUT /pregnancy/profile refuses an out-of-range LMP (the copy of the language files) and
	// keeps the saved one; a save that does not touch the dating still works.
	r = e.do(fiber.MethodPost, "/api/v1/pregnancy/onboarding", sara, map[string]any{"age_source": "lmp", "lmp_date": "2026-07-01"})
	require.Equal(t, fiber.StatusCreated, r.Status, r.Raw)
	r = e.do(fiber.MethodPut, "/api/v1/pregnancy/profile", sara, map[string]any{"lmp_date": old})
	require.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	errs, _ = r.Body["errors"].(map[string]any)
	assert.Equal(t, []any{"With these details the pregnancy would be past 42 weeks; please check the date."}, errs["lmp_date"], r.Raw)
	assert.Equal(t, 1, e.count(`SELECT COUNT(*) FROM pregnancy_profiles WHERE user_id = ? AND lmp_date = '2026-07-01'`, saraID))
	r = e.do(fiber.MethodPut, "/api/v1/pregnancy/profile", sara, map[string]any{"blood_type": "B"})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
}

func merge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
