package assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/assistant/store"
	"github.com/ritme/backend-go/internal/catalog"
	catalogstore "github.com/ritme/backend-go/internal/catalog/store"
	"github.com/ritme/backend-go/internal/labs"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
)

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	r, err := db.Exec(q, args...)
	require.NoError(t, err)
	id, _ := r.LastInsertId()
	return id
}

func newUser(t *testing.T, db *sql.DB, mobile string) uint64 {
	t.Helper()
	return uint64(mustExec(t, db, `INSERT INTO users (name, mobile, created_at, updated_at) VALUES ('Sara', ?, NOW(), NOW())`, mobile)) //nolint:gosec // test ids
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}

func TestSources_PregnancyLogsAndLabs(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	today := civildate.MustParse("2026-11-30")
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	labsSvc := labs.NewService(labs.Options{DB: db, Catalog: catalog.NewReader(catalogstore.New(db), nil, 0, quiet), Logger: quiet})
	src := NewSources(db, labsSvc, nil)

	// Pregnant: LMP 2026-06-15 → 24w0d on 2026-11-30; Rh negative; a hand-typed condition never passes.
	preg := newUser(t, db, "09120000101")
	mustExec(t, db, `INSERT INTO pregnancy_profiles (user_id, pregnancy_mode, age_source, lmp_date, rh_factor,
		has_miscarriage_history, pre_existing_conditions, created_at, updated_at)
		VALUES (?, 1, 'lmp', '2026-06-15', 'negative', 1, '["gestational_diabetes","my own words here"]', NOW(), NOW())`, preg)
	v, err := src.Pregnancy(ctx, preg, today)
	require.NoError(t, err)
	p := v.(map[string]any)
	assert.Equal(t, "pregnant", p["status"])
	assert.Equal(t, 25, p["week"], "24 completed weeks → week 25")
	assert.Equal(t, "24w0d", p["gestational_age"])
	assert.Equal(t, 2, p["trimester"])
	assert.Equal(t, true, p["rh_negative"])
	assert.Equal(t, []string{"gestational_diabetes"}, p["pregnancy_conditions"])
	assert.NotContains(t, asJSON(t, p), "miscarriage", "the loss-history flag is never read")

	// A pregnancy that ended (a loss leaves the profile with pregnancy_mode off): nothing about it.
	ended := newUser(t, db, "09120000102")
	mustExec(t, db, `INSERT INTO pregnancy_profiles (user_id, pregnancy_mode, age_source, lmp_date, created_at, updated_at)
		VALUES (?, 0, 'lmp', '2026-07-01', NOW(), NOW())`, ended)
	v, err = src.Pregnancy(ctx, ended, today)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"status": "none_recorded"}, v)

	// Logs of the last 14 days: counts, symptoms without custom items, never the note text.
	for _, row := range []string{
		`(?, '2026-11-28', 'bleeding', 'flow', 'flow', 'heavy')`,
		`(?, '2026-11-27', 'bleeding', 'flow', 'flow', 'medium')`,
		`(?, '2026-11-27', 'symptoms', 'general', 'headache', 'moderate')`,
		`(?, '2026-11-26', 'symptoms', 'general', 'headache', 'moderate')`,
		`(?, '2026-11-26', 'symptoms', 'general', 'custom_9', 'moderate')`,
		`(?, '2026-11-10', 'symptoms', 'general', 'acne', 'moderate')`, // outside the window
	} {
		mustExec(t, db, `INSERT INTO health_log_entries (user_id, log_date, category, param, item, value_code) VALUES `+row, ended)
	}
	mustExec(t, db, `INSERT INTO health_log_entries (user_id, log_date, category, param, item, value_text)
		VALUES (?, '2026-11-27', 'note', 'text', 'text', 'my private diary line')`, ended)
	v, err = src.RecentLogs(ctx, ended, today, "en")
	require.NoError(t, err)
	logs := v.(map[string]any)
	assert.Equal(t, 2, logs["bleeding_days"])
	assert.Equal(t, 1, logs["heavy_flow_days"])
	body := asJSON(t, logs)
	assert.Contains(t, body, "headache")
	assert.NotContains(t, body, "custom_")
	assert.NotContains(t, body, "acne")
	assert.NotContains(t, body, "diary")
	v, err = src.RecentLogs(ctx, preg, today, "en")
	require.NoError(t, err)
	assert.Nil(t, v, "nothing logged → no part")

	// Labs: the latest ready report in the window, out-of-range first; unconfirmed reads and hCG dropped; no title.
	old := mustExec(t, db, `INSERT INTO lab_reports (user_id, source, category, title, taken_on, status, interpret_count, created_at, updated_at)
		VALUES (?, 'manual', 'blood', 'Old', '2026-01-10', 'ready', 0, NOW(), NOW())`, ended)
	lab := mustExec(t, db, `INSERT INTO lab_reports (user_id, source, category, title, lab_name, taken_on, status, interpret_count, created_at, updated_at)
		VALUES (?, 'manual', 'blood', 'Dr Karimi checkup', 'Pasteur Lab', '2026-11-18', 'ready', 0, NOW(), NOW())`, ended)
	for _, m := range []string{
		`(?, ?, 'Hemoglobin', 13.1, 'g/dL', 12, 16, 'manual', NOW())`,
		`(?, ?, 'Ferritin', 9, 'ng/mL', 15, 150, 'manual', NOW())`,
		`(?, ?, 'Beta hCG', 1200, 'mIU/mL', NULL, NULL, 'manual', NOW())`,
		`(?, ?, 'Glucose', 300, 'mg/dL', 70, 100, 'ocr', NULL)`, // unconfirmed OCR read
	} {
		mustExec(t, db, `INSERT INTO lab_markers (lab_id, user_id, name, value, unit, ref_low, ref_high, source, confirmed_at) VALUES `+m, lab, ended)
	}
	mustExec(t, db, `INSERT INTO lab_markers (lab_id, user_id, name, value, unit, source, confirmed_at) VALUES (?, ?, 'TSH', 2, 'mIU/L', 'manual', NOW())`, old, ended)
	mustExec(t, db, `UPDATE lab_markers SET confidence = 0.2 WHERE name = 'Glucose'`)
	v, err = src.Labs(ctx, ended, today, "en")
	require.NoError(t, err)
	reports := v.([]map[string]any)
	require.Len(t, reports, 1, "the January report is outside six months")
	assert.Equal(t, 12, reports[0]["days_ago"])
	results := reports[0]["results"].([]map[string]any)
	require.NotEmpty(t, results)
	assert.Equal(t, "Ferritin", results[0]["test"], "out-of-range first")
	assert.Equal(t, "15-150", results[0]["range"])
	body = asJSON(t, reports)
	assert.NotContains(t, body, "hCG")
	assert.NotContains(t, body, "Glucose", "an unconfirmed OCR read never reaches the model")
	assert.NotContains(t, body, "Karimi")
	assert.NotContains(t, body, "Pasteur")
	assert.NotContains(t, body, "2026-11-18", "relative dates only")
}

func TestPromptProfile_DepartmentFilterAndMissing(t *testing.T) {
	skin := deptWithKeys(`["cycle","labs"]`)
	assert.Equal(t, []string{"age", "pregnancy", "cycle"}, promptKeys([]string{"age", "pregnancy", "cycle", "medications"}, skin),
		"always-sent keys pass, medications is not the skin department's")
	all := deptWithKeys("")
	assert.Equal(t, []string{"age", "medications"}, promptKeys([]string{"age", "medications"}, all))
	bad := deptWithKeys(`{"not":"a list"}`)
	_, isAll := DepartmentProfileKeys(bad)
	assert.True(t, isAll, "an unreadable filter falls back to her own choice")

	data := map[string]any{"age": 30, "cycle": map[string]any{}}
	assert.Equal(t, []string{"life_mode", "pregnancy", "labs"}, missingKeys(data, skin))
}

func deptWithKeys(raw string) store.AssistantDepartment {
	return store.AssistantDepartment{ID: 7, ProfileKeys: sql.NullString{String: raw, Valid: raw != ""}}
}
