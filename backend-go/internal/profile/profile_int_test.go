package profile_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/auth/passport"
	authstore "github.com/ritme/backend-go/internal/auth/store"
	"github.com/ritme/backend-go/internal/consent"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/db/testdb"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/profile"
	profilestore "github.com/ritme/backend-go/internal/profile/store"
)

func TestMain(m *testing.M) { testdb.Main(m) }

const (
	clientID = "0199c0de-0000-7000-8000-00000c0ffee1"
	now      = "2026-09-23T10:00:00+03:30"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type env struct {
	db      *sql.DB
	app     *fiber.App
	iss     *passport.Issuer
	storage string // STORAGE_PATH of the handlers (support-report screenshots)
}

func setup(t *testing.T) *env {
	t.Helper()
	db := testdb.New(t)
	_, err := db.Exec(`INSERT INTO oauth_clients (id, name, secret, provider, redirect_uris, grant_types, revoked, created_at, updated_at)
		VALUES (?, 'Ritme Personal Access Client', NULL, 'users', '[]', '["personal_access"]', 0, '2026-09-23 09:00:00', '2026-09-23 09:00:00')`, clientID)
	require.NoError(t, err)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	q := authstore.New(db)
	guard := auth.NewGuardWith(&key.PublicKey, q, clock.Real{}, quiet)
	storage := t.TempDir()
	h := profile.NewHandlers(profile.Options{DB: db, Logger: quiet, StoragePath: storage})
	ph := profile.NewPrivacyHandlers(profile.PrivacyOptions{Store: profile.WithConsentLedger(profilestore.New(db), consent.NewService(db)),
		StoragePath: storage, Logger: quiet}) // T-M10-23: wired like routes_privacy.go

	app := fiber.New(fiber.Config{ErrorHandler: httpx.ErrorHandler(quiet)})
	app.Use(clock.Middleware(clock.Real{}, true))
	app.Get("/api/v1/profile", guard.RequireUser, h.Show)
	app.Post("/api/v1/profile", guard.RequireUser, h.Store)
	app.Get("/api/v1/profile/export", guard.RequireUser, h.Export)
	app.Delete("/api/v1/account", guard.RequireUser, h.DestroyAccount)
	app.Get("/api/v1/profile/consents", guard.RequireUser, ph.Consents)
	app.Put("/api/v1/profile/consents", guard.RequireUser, ph.UpdateConsents)
	app.Post("/api/v1/support/reports", guard.RequireUser, ph.CreateSupportReport)
	cs := profile.NewCycleSettingsHandlers(db, clock.Real{}) // B-N1-09
	app.Get("/api/v1/profile/cycle-settings", guard.RequireUser, cs.Show)
	app.Put("/api/v1/profile/cycle-settings", guard.RequireUser, cs.Update)
	ob := profile.NewOnboardingHandlers(db, clock.Real{}) // B-N2-01
	app.Get("/api/v1/onboarding", guard.RequireUser, ob.Show)
	app.Post("/api/v1/onboarding/complete", guard.RequireUser, ob.Complete)
	app.Put("/api/v1/onboarding/steps/:step", guard.RequireUser, ob.UpdateStep)
	app.Get("/api/v1/profile/life-stage", guard.RequireUser, ob.ShowLifeStage)
	app.Put("/api/v1/profile/life-stage", guard.RequireUser, ob.UpdateLifeStage)
	app.Get("/api/v1/profile/life-stage/loss-copy", guard.RequireUser, ob.ShowLossCopy) // B-N2-03
	return &env{db: db, app: app, iss: passport.NewIssuer(key, q, clock.Real{}, 365), storage: storage}
}

func (e *env) user(t *testing.T, mobile string) (uint64, string) {
	t.Helper()
	res, err := e.db.Exec(`INSERT INTO users (name, mobile, created_at, updated_at) VALUES ('Test', ?, '2026-09-23 09:00:00', '2026-09-23 09:00:00')`, mobile)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	tok, err := e.iss.Issue(context.Background(), uint64(id), time.Now())
	require.NoError(t, err)
	return uint64(id), tok.AccessToken
}

type response struct {
	status int
	body   map[string]any
	raw    string
}

func (e *env) do(t *testing.T, method, path, token, body string) response {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(clock.Header, now)
	resp, err := e.app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return response{status: resp.StatusCode, body: m, raw: string(raw)}
}

func TestStore_ConcurrentUpdatesIncrementVersionTwice(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000001")
	r := e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"cycle_duration":28,"period_duration":5,"last_period_start":"2026-09-10"}`)
	require.Equal(t, 200, r.status, r.raw)
	var before int
	require.NoError(t, e.db.QueryRow(`SELECT calculation_version FROM user_profiles WHERE user_id=?`, id).Scan(&before))
	require.Equal(t, 1, before)

	var wg sync.WaitGroup
	for _, body := range []string{`{"cycle_duration":30}`, `{"cycle_duration":31}`} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := e.do(t, http.MethodPost, "/api/v1/profile", tok, body)
			assert.Equal(t, 200, r.status, r.raw)
		}()
	}
	wg.Wait()

	var after int
	var status string
	require.NoError(t, e.db.QueryRow(`SELECT calculation_version, calculation_status FROM user_profiles WHERE user_id=?`, id).Scan(&after, &status))
	assert.Equal(t, before+2, after)
	assert.Equal(t, "completed", status)
}

// T-M9-27 (I-01, D-123): the declared LMP goes to user_profiles.onboarding_last_period_start — no cycle_histories
// row (the old seed stored an assumed end as real). Changing it updates only the column (and the legacy
// last_period_start); re-sending the stored value is no declaration; pregnancy mode writes no anchor.
func TestStore_DeclaredLMPWritesTheColumnNotAPeriod(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000002")
	state := func() (declared, legacy string, rows int) {
		var d, l sql.NullString
		require.NoError(t, e.db.QueryRow(`SELECT DATE_FORMAT(onboarding_last_period_start,'%Y-%m-%d'), DATE_FORMAT(last_period_start,'%Y-%m-%d')
			FROM user_profiles WHERE user_id=?`, id).Scan(&d, &l))
		require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM cycle_histories WHERE user_id=?`, id).Scan(&rows))
		return d.String, l.String, rows
	}

	r := e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"period_duration":5,"last_period_start":"2026-09-10"}`)
	require.Equal(t, 200, r.status, r.raw)
	assert.Equal(t, "2026-09-10", r.body["data"].(map[string]any)["profile"].(map[string]any)["onboarding_last_period_start"], r.raw)
	d, l, n := state()
	assert.Equal(t, [3]any{"2026-09-10", "2026-09-10", 0}, [3]any{d, l, n})

	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"last_period_start":"2026-09-21"}`)
	require.Equal(t, 200, r.status, r.raw)
	d, l, n = state()
	assert.Equal(t, [3]any{"2026-09-21", "2026-09-21", 0}, [3]any{d, l, n})

	// A later actual start moves only the legacy column; re-sending it from the profile form is no declaration.
	_, err := e.db.Exec(`UPDATE user_profiles SET last_period_start='2026-09-22' WHERE user_id=?`, id)
	require.NoError(t, err)
	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"last_period_start":"2026-09-22","cycle_duration":30}`)
	require.Equal(t, 200, r.status, r.raw)
	d, l, n = state()
	assert.Equal(t, [3]any{"2026-09-21", "2026-09-22", 0}, [3]any{d, l, n})

	// BE08-2: intention «pregnant» without an activated pregnancy (onboarding goal «باردارم», /pregnancy/activate never
	// finished) is cycle mode — the declared LMP is still the anchor.
	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"pregnancy_intention":"pregnant","last_period_start":"2026-09-15"}`)
	require.Equal(t, 200, r.status, r.raw)
	d, l, n = state()
	assert.Equal(t, [3]any{"2026-09-15", "2026-09-15", 0}, [3]any{d, l, n})

	// Pregnancy mode (an active pregnancy profile): period tracking is off, the anchor is left alone (the old seed
	// was skipped there too).
	_, err = e.db.Exec(`INSERT INTO pregnancy_profiles (user_id, pregnancy_mode, age_source, lmp_date, created_at, updated_at)
		VALUES (?, 1, 'lmp', '2026-08-01', '2026-09-01 09:00:00', '2026-09-01 09:00:00')`, id)
	require.NoError(t, err)
	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"pregnancy_intention":"pregnant","last_period_start":"2026-08-01"}`)
	require.Equal(t, 200, r.status, r.raw)
	d, l, n = state()
	assert.Equal(t, [3]any{"2026-09-15", "2026-08-01", 0}, [3]any{d, l, n})
}

func TestStore_NullUserGoalIsA500WithNoRow(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000003")
	r := e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"user_goal":null}`)
	require.Equal(t, 500, r.status, r.raw)
	assert.Equal(t, false, r.body["success"])
	var n int
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM user_profiles WHERE user_id=?`, id).Scan(&n))
	assert.Zero(t, n, "a rejected INSERT leaves no profile")
}

func TestDestroyAccount_RevokesTokensAndDeletes(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000004")
	require.Equal(t, 200, e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"weight":60}`).status)
	// A refresh token of the user's token (Passport keeps them in a separate table, no FK), and
	// another user's token that must survive.
	var tokID string
	require.NoError(t, e.db.QueryRow(`SELECT id FROM oauth_access_tokens WHERE user_id=?`, id).Scan(&tokID))
	_, err := e.db.Exec(`INSERT INTO oauth_refresh_tokens (id, access_token_id, revoked, expires_at) VALUES ('rt-del', ?, 0, NULL)`, tokID)
	require.NoError(t, err)
	otherID, otherTok := e.user(t, "09120000005")

	r := e.do(t, http.MethodDelete, "/api/v1/account", tok, "")
	require.Equal(t, 200, r.status, r.raw)
	count := func(q string, args ...any) int {
		var n int
		require.NoError(t, e.db.QueryRow(q, args...).Scan(&n))
		return n
	}
	assert.Zero(t, count(`SELECT COUNT(*) FROM users WHERE id=?`, id))
	// D-25 (T-M2-34): the tokens are deleted with the user, not left behind revoked.
	assert.Zero(t, count(`SELECT COUNT(*) FROM oauth_access_tokens WHERE user_id=?`, id))
	assert.Zero(t, count(`SELECT COUNT(*) FROM oauth_refresh_tokens WHERE access_token_id=?`, tokID))
	r = e.do(t, http.MethodGet, "/api/v1/profile", tok, "")
	assert.Equal(t, 401, r.status)
	assert.Equal(t, "token_revoked", r.body["error_code"])

	assert.Equal(t, 1, count(`SELECT COUNT(*) FROM oauth_access_tokens WHERE user_id=? AND revoked=0`, otherID))
	assert.Equal(t, 200, e.do(t, http.MethodGet, "/api/v1/profile", otherTok, "").status)
}

// Review #2 (T-M2-34, D-24): a profile save without last_period_start no longer fabricates a
// confirmed period dated today — neither on a new profile nor on an edit of one without it.
func TestStore_NoLastPeriodStartSeedsNothing(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000006")
	cycles := func() int {
		var n int
		require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM cycle_histories WHERE user_id=?`, id).Scan(&n))
		return n
	}
	lmp := func() sql.NullString {
		var v sql.NullString
		require.NoError(t, e.db.QueryRow(`SELECT last_period_start FROM user_profiles WHERE user_id=?`, id).Scan(&v))
		return v
	}

	r := e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"weight":60}`)
	require.Equal(t, 200, r.status, r.raw)
	assert.Nil(t, r.body["data"].(map[string]any)["profile"].(map[string]any)["last_period_start"])
	assert.False(t, lmp().Valid, "new profile: no invented LMP")
	assert.Zero(t, cycles(), "new profile: no cycle history row")

	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"pregnancy_intention":"unsure","height":165}`)
	require.Equal(t, 200, r.status, r.raw)
	assert.False(t, lmp().Valid, "edit: still no LMP")
	assert.Zero(t, cycles())

	r = e.do(t, http.MethodGet, "/api/v1/profile", tok, "")
	require.Equal(t, 200, r.status, r.raw)

	// Declaring the period later stores the onboarding anchor, still no row (T-M9-27, D-123).
	r = e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"last_period_start":"2026-09-10"}`)
	require.Equal(t, 200, r.status, r.raw)
	assert.Equal(t, "2026-09-10", lmp().String[:10])
	assert.Zero(t, cycles())
}

// T-M9-23 (D-127): ten concurrent first saves for a new user leave exactly one profile row, and every request
// answers 200 (the losers of the INSERT race land on the winner's row).
func TestStore_ConcurrentFirstSaveCreatesOneRow(t *testing.T) {
	e := setup(t)
	id, tok := e.user(t, "09120000023")

	const n = 10
	var wg sync.WaitGroup
	statuses := make([]int, n)
	raws := make([]string, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r := e.do(t, http.MethodPost, "/api/v1/profile", tok, `{"birthday":"1995-04-01","weight":60,"height":165,"cycle_duration":28}`)
			statuses[i], raws[i] = r.status, r.raw
		}()
	}
	close(start)
	wg.Wait()
	for i := range n {
		assert.Equal(t, 200, statuses[i], raws[i])
	}

	var rows int
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM user_profiles WHERE user_id=?`, id).Scan(&rows))
	assert.Equal(t, 1, rows, "exactly one profile")
	var weight string
	var height, cycle int
	require.NoError(t, e.db.QueryRow(`SELECT weight, height, cycle_duration FROM user_profiles WHERE user_id=?`, id).Scan(&weight, &height, &cycle))
	assert.Equal(t, "60.00", weight)
	assert.Equal(t, 165, height)
	assert.Equal(t, 28, cycle)
}
