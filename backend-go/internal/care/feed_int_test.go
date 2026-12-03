package care_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/care"
	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
)

// M13 BE07-5 / BE10-4 / BE10-5 / FE15B-5 / BE10-9 — the reminder feed: a vitals plan item, a cycle reminder, a to-do
// reminder and the BBT screen's daily reminder each appear in GET /care/upcoming at the right local time and are
// pushed once by the Web Push sender (TickFeed); the legacy /reminders route keeps the care caps.

// fakeStates is the cycle engine the feed reads: one prepared state for every user (nil = no cycle known).
type fakeStates struct{ st *engine.State }

func (f *fakeStates) ForUser(context.Context, uint64, civildate.Date) (*engine.State, error) {
	return f.st, nil
}

// cycleFrom is a v6 state with one real 5-day period from anchor and a manual 29-day cycle.
func cycleFrom(anchor string) *engine.State {
	start := engine.DayOf(civildate.MustParse(anchor))
	return engine.Prepare(engine.Input{
		Periods:  []engine.Period{{Start: start, End: start + 4}},
		Declared: engine.Declared{CycleLength: engine.Some(29), PeriodLength: engine.Some(5), Manual: true},
	}, engine.DefaultParams())
}

// upcoming is GET /care/upcoming?hours= with extra headers (X-Timezone).
func (e *env) upcoming(t *testing.T, token string, hours int, headers map[string]string) []map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/care/upcoming?hours=%d", hours), nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept-Language", "fa")
	req.Header.Set(clock.Header, now)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	r := response{status: resp.StatusCode, raw: string(raw)}
	require.NoError(t, json.Unmarshal(raw, &r.body))
	out := []map[string]any{}
	for _, it := range r.data()["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// ofKind keeps the items of kind as "at" strings.
func ofKind(items []map[string]any, kind string) []string {
	var out []string
	for _, it := range items {
		if it["kind"] == kind {
			out = append(out, strings.TrimSuffix(it["at"].(string), ":00")) // "Y-m-d H:i:s" → "Y-m-d H:i"
		}
	}
	return out
}

func tehran(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, civildate.Tehran)
	if err != nil {
		panic(err)
	}
	return t
}

// The vitals plan reminder (BE07-5): listed on its planned days at its time, behind the vitals switch, pushed once.
func TestFeed_VitalsPlanReminder(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120007001")
	e.prefs(t, uid, `{"vitals":true}`, false, false)
	e.subscribe(t, uid, "https://fcm.googleapis.com/fcm/send/v1", "fa")
	_, err := e.db.Exec(`INSERT INTO vital_plan_items (user_id, type, slot, days, remind_at, sort_order, created_at, updated_at)
		VALUES (?, 'bp', 'morning', 127, '08:00', 0, '2026-09-23 09:00:00', '2026-09-23 09:00:00')`, uid)
	require.NoError(t, err)

	assert.Equal(t, []string{"2026-09-24 08:00", "2026-09-25 08:00"}, ofKind(e.upcoming(t, tok, 48, nil), "vitals"))

	// Already measured on 09-25 morning: that day is done, nothing to remind.
	_, err = e.db.Exec(`INSERT INTO vital_readings (user_id, type, measured_at, systolic, diastolic, created_at, updated_at)
		VALUES (?, 'bp', '2026-09-25 07:30:00', 120, 80, '2026-09-25 07:30:00', '2026-09-25 07:30:00')`, uid)
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-09-24 08:00"}, ofKind(e.upcoming(t, tok, 48, nil), "vitals"))

	f := &fakePush{}
	p := e.pusher(f)
	n, err := p.TickFeed(context.Background(), tehran("2026-09-24 07:59:00"))
	require.NoError(t, err)
	assert.Zero(t, n, "not due yet")
	tag := fmt.Sprintf("%d:vitals:bp.morning:2026-09-24:08:00", uid)
	for range 2 {
		_, err = p.TickFeed(context.Background(), tehran("2026-09-24 08:00:30"))
		require.NoError(t, err)
	}
	assert.Equal(t, 1, f.attempts("", tag), "pushed once")
	got := f.all()[0].payload
	assert.Equal(t, "/fa/vitals", got["url"])
	assert.Contains(t, got["title"], "فشار")

	// The vitals switch off: neither listed nor pushed.
	_, err = e.db.Exec(`UPDATE notification_preferences SET categories = '{"vitals":false}' WHERE user_id = ?`, uid)
	require.NoError(t, err)
	assert.Empty(t, ofKind(e.upcoming(t, tok, 48, nil), "vitals"))
	n, err = p.TickFeed(context.Background(), tehran("2026-09-24 08:01:00")) // a fresh 09-24 claim would be new
	require.NoError(t, err)
	assert.Zero(t, n)
}

// The cycle reminders (BE10-4): «۲ روز قبل از پریود» at 09:00 from the engine's prediction; the pill only when on.
func TestFeed_BeforePeriodReminder(t *testing.T) {
	e := setup(t)
	e.states.st = cycleFrom("2026-09-01") // next period 2026-09-30 → before-period 2026-09-28 09:00
	uid, tok := e.user(t, "09120007002")
	e.prefs(t, uid, `{}`, false, false)
	e.subscribe(t, uid, "https://fcm.googleapis.com/fcm/send/c1", "fa")

	items := e.upcoming(t, tok, 168, nil)
	// PMS starts 09-27 (next − 3), before-period 09-28; the pill is opt-in, the daily log is the message engine's.
	assert.Equal(t, []string{"2026-09-27 09:00", "2026-09-28 09:00"}, ofKind(items, "cycle"))

	_, err := e.db.Exec(`UPDATE notification_preferences SET categories = '{"pill":true,"before_period":false,"pms":false}' WHERE user_id = ?`, uid)
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-09-23 21:00", "2026-09-24 21:00"}, ofKind(e.upcoming(t, tok, 48, nil), "cycle"))
	_, err = e.db.Exec(`UPDATE notification_preferences SET categories = '{}' WHERE user_id = ?`, uid)
	require.NoError(t, err)

	f := &fakePush{}
	p := e.pusher(f)
	n, err := p.TickFeed(context.Background(), tehran("2026-09-28 09:00:30"))
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	got := f.all()[0].payload
	assert.Equal(t, fmt.Sprintf("%d:cycle:before_period:2026-09-28", uid), got["tag"])
	assert.Equal(t, "پریودت نزدیکه", got["title"])
	assert.Equal(t, "/fa/cycle", got["url"])
}

// The to-do reminder (BE10-5): at the task's due time on the user's own clock, not Tehran's.
func TestFeed_TodoReminderOnTheUsersClock(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120007003")
	e.prefs(t, uid, `{}`, false, false)
	e.storeZone(t, uid, "Europe/Berlin")
	e.subscribe(t, uid, "https://fcm.googleapis.com/fcm/send/t1", "fa")
	res, err := e.db.Exec(`INSERT INTO todo_tasks (user_id, title, category, due_date, due_time, remind, created_at, updated_at)
		VALUES (?, 'خرید نوار بهداشتی', 'personal', '2026-09-24', '18:00', 1, '2026-09-23 09:00:00', '2026-09-23 09:00:00')`, uid)
	require.NoError(t, err)
	taskID, _ := res.LastInsertId()

	// 18:00 Berlin (CEST) = 19:30 Tehran.
	assert.Equal(t, []string{"2026-09-24 18:00"}, ofKind(e.upcoming(t, tok, 48, map[string]string{"X-Timezone": "Europe/Berlin"}), "todo"))

	f := &fakePush{}
	p := e.pusher(f)
	n, err := p.TickFeed(context.Background(), tehran("2026-09-24 18:00:30"))
	require.NoError(t, err)
	assert.Zero(t, n, "18:00 Tehran is not her 18:00")
	n, err = p.TickFeed(context.Background(), tehran("2026-09-24 19:30:30"))
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, 1, f.attempts("", fmt.Sprintf("%d:todo:%d:2026-09-24:18:00", uid, taskID)))
	assert.Contains(t, f.all()[0].payload["body"], "خرید نوار بهداشتی")

	// A ticked task is not reminded.
	_, err = e.db.Exec(`UPDATE todo_tasks SET done_at = '2026-09-23 11:00:00' WHERE id = ?`, taskID)
	require.NoError(t, err)
	assert.Empty(t, ofKind(e.upcoming(t, tok, 48, nil), "todo"))
}

// The BBT screen's daily reminder (FE15B-5): created through POST /reminders with source fertility.bbt, kept in meta,
// listed and pushed daily at 07:00 — deferred to 08:00 while quiet hours (23:00–08:00) are on.
func TestFeed_BBTReminderIsDelivered(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120007004")
	e.prefs(t, uid, `{}`, true, false)
	e.subscribe(t, uid, "https://fcm.googleapis.com/fcm/send/b1", "en")

	r := e.do(t, http.MethodPost, "/api/v1/reminders", tok, "fa",
		`{"type":"custom","title":"یادآوری دمای پایه","recurrence":"daily","recurrence_time":"07:00","source":"fertility.bbt"}`)
	require.Equal(t, http.StatusCreated, r.status, r.raw)
	assert.Equal(t, map[string]any{"source": care.BBTSource}, r.data()["meta"])
	id := uint64(r.data()["id"].(float64))
	list := e.do(t, http.MethodGet, "/api/v1/reminders?type=custom", tok, "en", "")
	require.Equal(t, http.StatusOK, list.status, list.raw)
	assert.Contains(t, list.raw, `"meta":{"source":"fertility.bbt"}`)

	// An unknown source is refused.
	bad := e.do(t, http.MethodPost, "/api/v1/reminders", tok, "fa", `{"type":"custom","title":"x","source":"anything"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, bad.status, bad.raw)

	assert.Equal(t, []string{"2026-09-24 08:00", "2026-09-25 08:00"}, ofKind(e.upcoming(t, tok, 48, nil), "reminder"), "deferred past quiet hours")
	_, err := e.db.Exec(`UPDATE notification_preferences SET quiet_hours_enabled = 0 WHERE user_id = ?`, uid)
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-09-24 07:00", "2026-09-25 07:00"}, ofKind(e.upcoming(t, tok, 48, nil), "reminder"))

	f := &fakePush{}
	p := e.pusher(f)
	n, err := p.TickFeed(context.Background(), tehran("2026-09-24 07:00:30"))
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	got := f.all()[0].payload
	assert.Equal(t, fmt.Sprintf("%d:reminder:%d:2026-09-24:07:00", uid, id), got["tag"])
	assert.Equal(t, "Time to log your BBT", got["title"], "rendered in the browser's language")
	assert.Equal(t, "/en/fertility/bbt", got["url"])
}

// A one-off custom reminder (FE16B-10) fires once at its scheduled_at.
func TestFeed_OneOffCustomReminder(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120007005")
	e.prefs(t, uid, `{}`, false, false)
	r := e.do(t, http.MethodPost, "/api/v1/reminders", tok, "fa",
		`{"type":"doctor","title":"دکتر زنان","recurrence":"none","scheduled_at":"2026-09-24 16:30"}`)
	require.Equal(t, http.StatusCreated, r.status, r.raw)
	assert.Equal(t, []string{"2026-09-24 16:30"}, ofKind(e.upcoming(t, tok, 48, nil), "reminder"))
	// doctor follows the appointments switch.
	_, err := e.db.Exec(`UPDATE notification_preferences SET categories = '{"appointments":false}' WHERE user_id = ?`, uid)
	require.NoError(t, err)
	assert.Empty(t, ofKind(e.upcoming(t, tok, 48, nil), "reminder"))
}

// BE10-9: POST /reminders keeps the care caps — the 101st medication is 422 limit_reached, nothing inserted.
func TestLegacyReminders_MedicationCap(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120007006")
	e.seedReminders(t, uid, "medication", "", care.MaxMedications-1)
	body := `{"type":"medication","title":"آهن","recurrence":"daily","recurrence_time":"08:00"}`

	r := e.do(t, http.MethodPost, "/api/v1/reminders", tok, "fa", body)
	require.Equal(t, http.StatusCreated, r.status, r.raw)
	r = e.do(t, http.MethodPost, "/api/v1/reminders", tok, "en", body)
	assertLimit(t, r, care.T("messages.medication_limit", "en"))
	var n int
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM reminders WHERE user_id = ? AND type = 'medication'`, uid).Scan(&n))
	assert.Equal(t, care.MaxMedications, n)

	// Switching a custom reminder into a medication through PUT is the same new row for the cap.
	e.seedReminders(t, uid, "custom", "", 1)
	var customID uint64
	require.NoError(t, e.db.QueryRow(`SELECT id FROM reminders WHERE user_id = ? AND type = 'custom'`, uid).Scan(&customID))
	r = e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/reminders/%d", customID), tok, "fa", `{"type":"medication"}`)
	assertLimit(t, r, care.T("messages.medication_limit", "fa"))

	// Custom reminders have their own cap.
	e.seedReminders(t, uid, "custom", "", care.MaxFeedReminders-1)
	r = e.do(t, http.MethodPost, "/api/v1/reminders", tok, "fa", `{"type":"custom","title":"x"}`)
	assertLimit(t, r, care.T("messages.reminder_limit", "fa"))
	assert.True(t, strings.Contains(r.raw, "limit_reached"))
}
