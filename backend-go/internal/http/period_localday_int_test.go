package http

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/auth/passport"
	authstore "github.com/ritme/backend-go/internal/auth/store"
	"github.com/ritme/backend-go/internal/platform/cache"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/config"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/usertz"
	profilestore "github.com/ritme/backend-go/internal/profile/store"
)

// BE03-2 (D-126): under the v6 engine the period / BBT writes take "today" from the user-local day the reads use —
// the not-future check and the default start / end day — not from Tehran's clock.
func newLocalDayEnv(t *testing.T) *companionEnv {
	t.Helper()
	db := testdb.New(t)
	keysPath, err := filepath.Abs(keysDir)
	require.NoError(t, err)
	keys, err := passport.LoadKeys(keysPath)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO oauth_clients (id, name, secret, provider, redirect_uris, grant_types, revoked, created_at, updated_at)
		VALUES ('0199c0de-0000-7000-8000-00000c0ffe48', 'Ritme Personal Access Client', NULL, 'users', '[]', '["personal_access"]', 0, '2026-09-23 09:00:00', '2026-09-23 09:00:00')`)
	require.NoError(t, err)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	quiet := slog.New(slog.NewJSONHandler(io.Discard, nil))

	app := fiber.New(fiber.Config{ErrorHandler: httpx.ErrorHandler(nil)})
	app.Use(clock.Middleware(clock.Real{}, true))
	tz := usertz.New(profilestore.New(db), quiet)
	t.Cleanup(tz.Wait)
	app.Use(tz.Handler())
	Mount(app, &Deps{
		Config: &config.Config{
			App:         config.App{Env: "testing", URL: "http://localhost"},
			SMS:         config.SMS{Provider: "log"},
			Passport:    config.Passport{TokenLifetimeDays: 365, RefreshWindowDays: 30},
			StoragePath: keysPath,
			CycleEngine: config.CycleEngineV6,
		},
		DB:     db,
		Cache:  cache.NewFromClient(rdb, "ritme-go-be03-2:"),
		Logger: quiet,
	})
	return &companionEnv{t: t, db: db, app: app, iss: passport.NewIssuer(keys.Private, authstore.New(db), clock.Real{}, 365),
		ids: map[string]uint64{}, uid: map[string]uint64{}, mr: mr}
}

// doTZ is do with the device zone header.
func (e *companionEnv) doTZ(method, path, token, zone, now string, body any) reply {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(e.t, err)
		rd = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(clock.Header, now)
	req.Header.Set(usertz.Header, zone)
	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	require.NoError(e.t, err)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(e.t, err)
	_ = resp.Body.Close()
	out := reply{Status: resp.StatusCode, Raw: string(raw)}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

func TestPeriodWrites_UserLocalDay(t *testing.T) {
	e := newLocalDayEnv(t)
	// Dubai (UTC+4) at 00:10 local on 10-11 — Tehran is still on 10-10 (23:40).
	const dubai, dubaiNow = "Asia/Dubai", "2026-10-11T00:10:00+04:00"
	sara := e.user("Sara", "09120009401")
	r := e.doTZ(fiber.MethodPost, "/api/v1/cycle/period/start", sara, dubai, dubaiNow, map[string]any{"date": "2026-10-11"})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, "2026-10-11", r.data()["period_start_date"])
	r = e.doTZ(fiber.MethodPut, "/api/v1/fertility/days/2026-10-11", sara, dubai, dubaiNow, map[string]any{"bbt": 36.5})
	require.Equal(t, fiber.StatusOK, r.Status, "a BBT for her local today is not a future day: "+r.Raw)
	r = e.doTZ(fiber.MethodPost, "/api/v1/cycle/period/end", sara, dubai, "2026-10-15T00:05:00+04:00", nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, "2026-10-15", r.data()["period_end_date"], "no date: ends on her local today")

	// Berlin (UTC+1 in November) at 22:30 local on 11-10 — Tehran is already on 11-11 (01:00).
	const berlin, berlinNow = "Europe/Berlin", "2026-11-10T22:30:00+01:00"
	nina := e.user("Nina", "09120009402")
	r = e.doTZ(fiber.MethodPost, "/api/v1/cycle/period/start", nina, berlin, berlinNow, map[string]any{"date": "2026-11-11"})
	assert.Equal(t, fiber.StatusUnprocessableEntity, r.Status, "tomorrow in her calendar is a future day: "+r.Raw)
	r = e.doTZ(fiber.MethodPost, "/api/v1/cycle/period/start", nina, berlin, berlinNow, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, "2026-11-10", r.data()["period_start_date"], "no date: starts on her local today, not Tehran's")
	r = e.doTZ(fiber.MethodPost, "/api/v1/cycle/period", nina, berlin, berlinNow,
		map[string]any{"start_date": "2026-11-11", "end_date": "2026-11-12"})
	assert.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
	r = e.doTZ(fiber.MethodPut, "/api/v1/fertility/days/2026-11-11", nina, berlin, berlinNow, map[string]any{"bbt": 36.5})
	assert.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
}

// D-224 (health logs): POST /health-logs and PUT /logs/days/{date} refuse a future day by the same user-local day the
// v6 reads use — Dubai at 00:10 local can log her new day while Tehran is still on the previous one; Berlin late in
// the evening cannot log Tehran's tomorrow.
func TestHealthLogWrites_UserLocalDay(t *testing.T) {
	e := newLocalDayEnv(t)
	const dubai, dubaiNow = "Asia/Dubai", "2026-10-11T00:10:00+04:00"
	sara := e.user("Sara", "09120009411")
	r := e.doTZ(fiber.MethodPost, "/api/v1/health-logs", sara, dubai, dubaiNow,
		map[string]any{"log_date": "2026-10-11", "notes": "x"})
	require.Less(t, r.Status, 300, "a log for her local today is not a future day: "+r.Raw)
	r = e.doTZ(fiber.MethodPut, "/api/v1/logs/days/2026-10-11", sara, dubai, dubaiNow,
		map[string]any{"categories": map[string]any{}})
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)

	const berlin, berlinNow = "Europe/Berlin", "2026-11-10T22:30:00+01:00"
	nina := e.user("Nina", "09120009412")
	r = e.doTZ(fiber.MethodPost, "/api/v1/health-logs", nina, berlin, berlinNow,
		map[string]any{"log_date": "2026-11-11", "notes": "x"})
	assert.Equal(t, fiber.StatusUnprocessableEntity, r.Status, "tomorrow in her calendar is a future day: "+r.Raw)
	r = e.doTZ(fiber.MethodPut, "/api/v1/logs/days/2026-11-11", nina, berlin, berlinNow,
		map[string]any{"categories": map[string]any{}})
	assert.Equal(t, fiber.StatusUnprocessableEntity, r.Status, r.Raw)
}
