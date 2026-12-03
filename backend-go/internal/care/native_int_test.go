package care_test

import (
	"encoding/json"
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
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
)

const (
	deviceA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	deviceB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// poll is one POST /push/native/poll of the app holding token, at the test clock.
func (e *env) poll(t *testing.T, token string, ack uint64) response {
	t.Helper()
	body, _ := json.Marshal(map[string]uint64{"ack": ack})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/push/native/poll", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set(care.NativeTokenHeader, token)
	req.Header.Set(clock.Header, now)
	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return response{status: resp.StatusCode, body: m, raw: string(raw)}
}

func noticeIDs(r response) []uint64 {
	list, _ := r.data()["notifications"].([]any)
	out := []uint64{}
	for _, x := range list {
		out = append(out, uint64(x.(map[string]any)["id"].(float64)))
	}
	return out
}

func testNow(t *testing.T) time.Time {
	t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04:05", now, civildate.Tehran)
	if err != nil {
		at, err = time.Parse(time.RFC3339, now)
	}
	require.NoError(t, err)
	return at.In(civildate.Tehran)
}

func TestNativePoll_UnknownDeviceIs404Never401(t *testing.T) {
	e := setup(t)
	for _, token := range []string{"", "short", deviceA} {
		r := e.poll(t, token, 0)
		assert.Equal(t, 404, r.status, r.raw)
		assert.Equal(t, care.ErrorCodeUnknownDevice, r.body["error_code"])
	}
}

func TestNativeDevice_BindValidatesTheToken(t *testing.T) {
	e := setup(t)
	_, tok := e.user(t, "09120000001")
	r := e.do(t, "POST", "/api/v1/push/native-devices", tok, "en", `{"token":"NOT-A-TOKEN"}`)
	assert.Equal(t, 422, r.status, r.raw)
	assert.Contains(t, r.errors(), "token")
	assert.Equal(t, 401, e.do(t, "POST", "/api/v1/push/native-devices", "", "en", `{"token":"`+deviceA+`"}`).status)
}

func TestNativePoll_NewRowsOnceAfterTheAck(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120000002")
	at := testNow(t)
	old := e.notice(t, uid, "announcement", "/home", at.Add(-time.Hour), false) // before the bind: never shown
	require.Equal(t, 200, e.do(t, "POST", "/api/v1/push/native-devices", tok, "fa", `{"token":"`+deviceA+`"}`).status)

	r := e.poll(t, deviceA, 0)
	require.Equal(t, 200, r.status, r.raw)
	assert.Empty(t, noticeIDs(r))
	assert.EqualValues(t, old, r.data()["cursor"])
	assert.EqualValues(t, 1800, r.data()["next_poll_seconds"])

	first := e.notice(t, uid, "announcement", "/home", at.Add(-time.Minute), false)
	read := e.notice(t, uid, "announcement", "/home", at.Add(-time.Minute), true) // seen in the app already
	second := e.notice(t, uid, "announcement", "", at.Add(-time.Minute), false)

	r = e.poll(t, deviceA, old)
	assert.Equal(t, []uint64{first, second}, noticeIDs(r))
	assert.EqualValues(t, second, r.data()["cursor"])
	n := r.data()["notifications"].([]any)[0].(map[string]any)
	assert.Equal(t, "اعلان تازه", n["title"]) // «متن خنثی» is the default
	assert.Equal(t, "/fa/home", n["url"])
	_ = read

	// The answer was lost (no ack): the same rows again. Confirmed: nothing more.
	assert.Equal(t, []uint64{first, second}, noticeIDs(e.poll(t, deviceA, old)))
	assert.Empty(t, noticeIDs(e.poll(t, deviceA, second)))
	// An ack beyond what exists cannot skip a row written later.
	assert.Empty(t, noticeIDs(e.poll(t, deviceA, 1<<40)))
	later := e.notice(t, uid, "announcement", "", at.Add(-time.Second), false)
	assert.Equal(t, []uint64{later}, noticeIDs(e.poll(t, deviceA, second)))
}

// The app asks only when the phone lets it run, so a poll reaches further back than the Web Push sender: a row the
// sender would call stale is still shown, one past NativeNoticeLookback is not.
func TestNativePoll_ReadsRowsOlderThanThePushLookback(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120000006")
	at := testNow(t)
	e.prefs(t, uid, `{}`, false, false) // no quiet hours
	require.Equal(t, 200, e.do(t, "POST", "/api/v1/push/native-devices", tok, "fa", `{"token":"`+deviceA+`"}`).status)

	e.notice(t, uid, "announcement", "", at.Add(-care.NativeNoticeLookback-time.Hour), false) // too old
	pastPush := e.notice(t, uid, "announcement", "", at.Add(-care.NoticeLookback-time.Hour), false)
	edge := e.notice(t, uid, "announcement", "", at.Add(-care.NativeNoticeLookback+time.Hour), false)
	fresh := e.notice(t, uid, "announcement", "", at.Add(-time.Minute), false)

	r := e.poll(t, deviceA, 0)
	require.Equal(t, 200, r.status, r.raw)
	assert.Equal(t, []uint64{pastPush, edge, fresh}, noticeIDs(r))
	assert.EqualValues(t, fresh, r.data()["cursor"])
}

func TestNativePoll_QuietHoursHoldTheRow(t *testing.T) {
	e := setup(t)
	uid, tok := e.user(t, "09120000003")
	at := testNow(t)
	e.prefs(t, uid, `{}`, true, true)
	require.Equal(t, 200, e.do(t, "POST", "/api/v1/push/native-devices", tok, "fa", `{"token":"`+deviceA+`"}`).status)
	id := e.notice(t, uid, "announcement", "", at.Add(-time.Minute), false)
	inQuiet := at.Hour() >= 23 || at.Hour() < 8
	r := e.poll(t, deviceA, 0)
	if inQuiet {
		assert.Empty(t, noticeIDs(r))
		assert.NotEqualValues(t, id, r.data()["cursor"])
	} else {
		assert.Equal(t, []uint64{id}, noticeIDs(r))
	}
}

func TestNativeDevice_MovesWithTheAccountAndUnbinds(t *testing.T) {
	e := setup(t)
	a, tokA := e.user(t, "09120000004")
	b, tokB := e.user(t, "09120000005")
	at := testNow(t)
	require.Equal(t, 200, e.do(t, "POST", "/api/v1/push/native-devices", tokA, "fa", `{"token":"`+deviceB+`"}`).status)
	forA := e.notice(t, a, "announcement", "", at.Add(-time.Minute), false)
	assert.Equal(t, []uint64{forA}, noticeIDs(e.poll(t, deviceB, 0)))

	// Another account signs in on the same phone: its rows only, from now on.
	e.notice(t, b, "announcement", "", at.Add(-time.Minute), false)
	require.Equal(t, 200, e.do(t, "POST", "/api/v1/push/native-devices", tokB, "en", `{"token":"`+deviceB+`"}`).status)
	assert.Empty(t, noticeIDs(e.poll(t, deviceB, 0)))
	forB := e.notice(t, b, "announcement", "", at.Add(-time.Second), false)
	r := e.poll(t, deviceB, 0)
	assert.Equal(t, []uint64{forB}, noticeIDs(r))
	assert.Equal(t, "/en/home", r.data()["notifications"].([]any)[0].(map[string]any)["url"])

	// Account A cannot unbind B's device; B can, and the app is unknown again.
	require.Equal(t, 200, e.do(t, "DELETE", "/api/v1/push/native-devices", tokA, "fa", `{"token":"`+deviceB+`"}`).status)
	assert.Equal(t, 200, e.poll(t, deviceB, 0).status)
	require.Equal(t, 200, e.do(t, "DELETE", "/api/v1/push/native-devices", tokB, "fa", `{"token":"`+deviceB+`"}`).status)
	assert.Equal(t, 404, e.poll(t, deviceB, 0).status)
}
