package care_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// BE10-2 (user decision 2026-12-03): a medication dose ignores quiet hours. A 23:30 dose of a user with the default
// 23:00–08:00 window on is pushed at 23:30 and listed in /care/upcoming (the shell's alarms and the native poll) at
// 23:30; an appointment reminder in the same window is still held back.
func TestDose_InQuietHoursIsPushedAtItsTime(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120000901")
	e.prefs(t, uid, `{}`, true, false) // quiet hours 23:00–08:00 on
	e.subscribe(t, uid, "https://fcm.googleapis.com/fcm/send/night", "fa")
	med := e.create(t, tok, `{"title":"لووتیروکسین","dose":"1","unit":"mg","form":"tablet","times":["23:30"],"starts_on":"2026-09-01"}`)
	// An appointment whose 1h reminder falls at 23:30 too, saved well before: quiet hours still drop it.
	e.createAppt(t, tok, `{"kind":"in_person","topic":"ultrasound","title":"سونو","scheduled_at":"2026-09-24 00:30:00","remind_before":"1h"}`)

	items := e.upcoming(t, tok, 24, nil)
	assert.Equal(t, []string{"2026-09-23 23:30"}, ofKind(items, "medication"), "listed at the dose time")
	assert.Empty(t, ofKind(items, "appointment"), "an appointment reminder in quiet hours stays held")

	f := &fakePush{}
	sent, err := e.pusher(f).Tick(context.Background(), time.Date(2026, 9, 23, 23, 30, 30, 0, civildate.Tehran))
	require.NoError(t, err)
	assert.Equal(t, 1, sent)
	assert.Equal(t, 1, f.attempts("", fmt.Sprintf("%d:2026-09-23:23:30", med)), "pushed at 23:30, inside quiet hours")
}

// BE10-7 (user decision 2026-12-03): an appointment today at 18:00 saved at 10:00 with the default «۱ روز قبل» lead —
// whose moment (yesterday 18:00) is already past — reminds at the next shorter lead still ahead («۳ ساعت قبل», 15:00):
// remind_at, /care/upcoming and so the shell / native alarm, once. A visit too close for any lead reminds nothing
// extra. Later edits that don't move the visit keep the moment (no second reminder).
func TestAppointment_PastLeadFallsBackToAShorterOne(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120000902")
	e.prefs(t, uid, `{}`, false, false)
	// `now` is 2026-09-23 10:00 Tehran.
	id := e.createAppt(t, tok, `{"kind":"in_person","topic":"ultrasound","title":"سونو","scheduled_at":"2026-09-23 18:00:00","remind_before":"1d","prep":[{"text":"دفترچه"}]}`)
	r := e.do(t, http.MethodGet, apptPath(id, ""), tok, "fa", "")
	require.Equal(t, http.StatusOK, r.status, r.raw)
	assert.Equal(t, "1d", r.data()["remind_before"], "the user's choice is kept")
	assert.Equal(t, "2026-09-23 15:00:00", r.data()["remind_at"], "the effective moment, not yesterday")
	assert.Equal(t, []string{"2026-09-23 15:00"}, ofKind(e.upcoming(t, tok, 48, nil), "appointment"))

	// A prep tick or a title edit (visit and lead unchanged) keeps the same single moment.
	prepID := r.data()["prep"].([]any)[0].(map[string]any)["id"].(string)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPatch, apptPath(id, "/prep/"+prepID), tok, "fa", `{"done":true}`).status)
	require.Equal(t, http.StatusOK, e.do(t, http.MethodPut, apptPath(id, ""), tok, "fa", `{"title":"سونوگرافی"}`).status)
	assert.Equal(t, []string{"2026-09-23 15:00"}, ofKind(e.upcoming(t, tok, 48, nil), "appointment"))

	// 10:40 visit saved at 10:00: no lead (1h, 3h, 1d, 2d) is ahead — no reminder, no instant push.
	soon := e.createAppt(t, tok, `{"kind":"in_person","topic":"lab","title":"آزمایش","scheduled_at":"2026-09-23 10:40:00","remind_before":"1d"}`)
	r = e.do(t, http.MethodGet, apptPath(soon, ""), tok, "fa", "")
	assert.Nil(t, r.data()["remind_at"], r.raw)
	assert.Equal(t, []string{"2026-09-23 15:00"}, ofKind(e.upcoming(t, tok, 48, nil), "appointment"))

	// A lead still ahead at save is used as chosen.
	later := e.createAppt(t, tok, `{"kind":"in_person","topic":"lab","title":"آزمایش","scheduled_at":"2026-09-25 18:00:00","remind_before":"1d"}`)
	assert.Equal(t, "2026-09-24 18:00:00", e.do(t, http.MethodGet, apptPath(later, ""), tok, "fa", "").data()["remind_at"])
}
