package care

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	rootdb "github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/care/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

func med(id uint64, title, subtitle, meta string, active bool, starts, ends string) store.Reminder {
	r := store.Reminder{ID: id, Type: TypeMedication, Title: title, IsActive: active,
		Meta: rootdb.NullRawJSON{V: []byte(meta), Valid: true}}
	if subtitle != "" {
		r.Subtitle = sql.NullString{String: subtitle, Valid: true}
	}
	if starts != "" {
		r.StartsOn = civildate.NullDate{Date: civildate.MustParse(starts), Valid: true}
	}
	if ends != "" {
		r.EndsOn = civildate.NullDate{Date: civildate.MustParse(ends), Valid: true}
	}
	return r
}

func TestTodayDoses(t *testing.T) {
	wed := civildate.MustParse("2026-09-23") // Saturday-based weekday 4
	meds := []store.Reminder{
		med(1, "فولیک اسید", "۴۰۰ میکروگرم", `{"v":1,"form":"tablet","times":["08:00","20:00"],"weekdays":[0,1,2,3,4,5,6]}`, true, "2026-09-01", ""),
		med(2, "آهن", "", `{"v":1,"form":"capsule","times":["13:00"],"weekdays":[0,2]}`, true, "", ""),
		med(3, "کلسیم", "", `{"v":1,"form":"tablet","times":["07:00"],"weekdays":[4]}`, false, "", ""),
		med(4, "امگا", "", `{"v":1,"form":"capsule","times":["08:00"],"weekdays":[4]}`, true, "", "2026-09-22"),
		med(5, "ویتامین", "", `{"v":1,"form":"drops","times":["08:00"],"weekdays":[4]}`, true, "2026-09-24", ""),
		med(0, "زینک", "", `{"v":1,"form":"tablet","times":["08:00"],"weekdays":[4]}`, true, "", ""),
	}
	got := TodayDoses(wed, meds, []store.ListIntakesOnDateRow{{ReminderID: 1, Slot: "20:00"}, {ReminderID: 2, Slot: "13:00"}}, "fa")
	assert.Equal(t, []Dose{
		{ReminderID: 0, Title: "زینک", Form: "tablet", Slot: "08:00"},
		{ReminderID: 1, Title: "فولیک اسید ۴۰۰ میکروگرم", Form: "tablet", Slot: "08:00"},
		{ReminderID: 1, Title: "فولیک اسید ۴۰۰ میکروگرم", Form: "tablet", Slot: "20:00", Taken: true},
	}, got, "weekday, window and is_active filtered; sorted by slot then id")

	assert.Equal(t, []Dose{}, TodayDoses(wed, nil, nil, "fa"))
}

func TestNextAppointment(t *testing.T) {
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, civildate.Tehran)
	appt := func(id uint64, at time.Time, meta string, active bool) store.Reminder {
		return store.Reminder{ID: id, Type: TypeAppointment, IsActive: active, ScheduledAt: sql.NullTime{Time: at, Valid: true},
			Meta: rootdb.NullRawJSON{V: []byte(meta), Valid: true}}
	}
	rows := []store.Reminder{
		appt(1, now.Add(-time.Hour), `{"v":1,"status":"scheduled"}`, true),
		appt(2, now.Add(time.Hour), `{"v":1,"status":"cancelled"}`, false),
		appt(3, now.Add(48*time.Hour), `{"v":1,"status":"scheduled"}`, false),
		appt(4, now.Add(72*time.Hour), `{"v":1,"status":"scheduled"}`, true),
	}
	next := NextAppointment(rows, now)
	require.NotNil(t, next)
	assert.EqualValues(t, 3, next.Row.ID, "reminder off still counts; cancelled and past skipped")
	assert.Nil(t, NextAppointment(rows[:2], now))

	j := TodayJSON(civildate.MustParse("2026-09-23"), nil, next, now, civildate.Tehran, "fa")
	v, _ := j.Get("next_appointment")
	b, err := v.(interface{ MarshalJSON() ([]byte, error) }).MarshalJSON()
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":3,"kind":"in_person","title":"","with":null,"scheduled_at":"2026-09-25 10:00:00",
		"days_until":2,"location":null,"remind_before":"1d","is_active":false}`, string(b))

	// The bell switch travels with the row, so the home card needs no per-appointment fetch.
	j = TodayJSON(civildate.MustParse("2026-09-23"), nil, NextAppointment(rows[3:], now), now, civildate.Tehran, "fa")
	v, _ = j.Get("next_appointment")
	b, err = v.(interface{ MarshalJSON() ([]byte, error) }).MarshalJSON()
	require.NoError(t, err)
	assert.Contains(t, string(b), `"remind_before":"1d","is_active":true}`)
}

// BE10-1: an interval schedule without a strength keeps each dose's amount in amount/unit; the title never carries
// the first dose's «۱ قرص» on every row. A strength (dose + unit) still goes into the title.
func TestTodayDoses_IntervalTitleWithoutFirstDoseAmount(t *testing.T) {
	day := civildate.MustParse("2026-09-23")
	iron := med(1, "آهن", "۱ قرص",
		`{"v":1,"form":"tablet","times":["08:00","20:00"],"weekdays":[0,1,2,3,4,5,6],"frequency":{"every":1,"unit":"day"},`+
			`"doses":[{"time":"08:00","amount":1,"unit":"pill","meal":null},{"time":"20:00","amount":2,"unit":"pill","meal":null}]}`,
		true, "2026-09-01", "")
	folic := med(2, "فولیک", "",
		`{"v":1,"dose":"400","unit":"mcg","form":"tablet","times":["09:00"],"weekdays":[0,1,2,3,4,5,6],"frequency":{"every":1,"unit":"day"},`+
			`"doses":[{"time":"09:00","amount":1,"unit":"pill","meal":null}]}`,
		true, "2026-09-01", "")
	got := TodayDoses(day, []store.Reminder{iron, folic}, nil, "fa")
	require.Len(t, got, 3)
	assert.Equal(t, "آهن", got[0].Title)
	assert.Equal(t, "آهن", got[2].Title, "the 20:00 row does not say «۱ قرص»")
	require.NotNil(t, got[2].Spec)
	assert.Equal(t, 2, got[2].Spec.Amount)
	assert.Equal(t, "فولیک ۴۰۰ "+mustLabel(t, "units", "mcg", "fa"), got[1].Title, "a strength stays in the title")
}

func mustLabel(t *testing.T, group, key, locale string) string {
	t.Helper()
	l, ok := Label(group, key, locale)
	require.True(t, ok)
	return l
}

// BE10-18: days_until of the next appointment counts from the user's day, not Tehran's.
func TestTodayJSON_DaysUntilOnUserZone(t *testing.T) {
	vancouver, err := time.LoadLocation("America/Vancouver")
	require.NoError(t, err)
	// 2026-03-10 20:00 in Vancouver = 2026-03-11 06:30 in Tehran; the visit is 2026-03-11 10:00 Tehran wall-clock.
	now := time.Date(2026, 3, 10, 20, 0, 0, 0, vancouver)
	visit := time.Date(2026, 3, 11, 10, 0, 0, 0, civildate.Tehran)
	a := &Appointment{Row: store.Reminder{ID: 9, ScheduledAt: sql.NullTime{Time: visit, Valid: true}}, Meta: AppointmentMeta{Status: StatusScheduled}}
	days := func(loc *time.Location) any {
		v, _ := TodayJSON(civildate.MustParse("2026-03-10"), nil, a, now, loc, "fa").Get("next_appointment")
		d, _ := v.(interface{ Get(string) (any, bool) }).Get("days_until")
		return d
	}
	assert.EqualValues(t, 1, days(vancouver), "tomorrow on her clock")
	assert.EqualValues(t, 0, days(civildate.Tehran), "a Tehran user: today")
	assert.EqualValues(t, 0, days(nil), "no zone = Tehran")
}
