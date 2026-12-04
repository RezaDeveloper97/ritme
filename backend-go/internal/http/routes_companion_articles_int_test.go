package http

import (
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *companionEnv) companionArticles(token, query string) reply {
	e.t.Helper()
	return e.do(fiber.MethodGet, "/api/v1/companion/articles"+query, token, nil)
}

func (e *companionEnv) article(slug, audience string, companionPhases any, sortOrder int) {
	e.t.Helper()
	e.exec(`INSERT INTO articles (slug, title, audience, companion_phases, is_published, published_at, sort_order, created_at, updated_at)
		VALUES (?, JSON_OBJECT('fa', ?), ?, ?, 1, '2026-09-01 10:00:00', ?, NOW(), NOW())`, slug, slug, audience, companionPhases, sortOrder)
}

func slugsOf(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			out = append(out, fmt.Sprint(m["slug"]))
		}
	}
	return out
}

// GET /companion/articles (goose 00148): the companion blog is only companion articles, phase-matched first through
// a readable cycle grant (audited like the home); women never see companion articles in their library.
func TestCompanionArticles_AudienceAndPhase(t *testing.T) {
	e := newCompanionEnv(t)
	sara := e.user("Sara", "09120005001")
	ali := e.user("Ali", "09120005002")
	e.step(sara, "gender", map[string]any{"gender": "female"})
	e.step(sara, "goal", map[string]any{"goal": "cycle"})
	e.step(sara, "cycle", map[string]any{"last_period_start": "2026-09-05", "period_duration": 5, "cycle_duration": 28})
	e.step(ali, "gender", map[string]any{"gender": "male"})
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/onboarding/complete", ali, nil).Status)

	e.article("cmp-cycle", "companion", `["menstrual","follicular","fertile","luteal"]`, 2)
	e.article("cmp-any", "companion", nil, 1)
	e.article("cmp-pregnancy", "companion", `["pregnancy"]`, 0)
	e.article("her-article", "user", nil, 0)

	// A woman's account has no companion blog; without a token it is 401.
	r := e.companionArticles(sara, "")
	assert.Equal(t, fiber.StatusForbidden, r.Status, r.Raw)
	assert.Equal(t, "not_companion_account", r.Body["error_code"])
	assert.Equal(t, fiber.StatusUnauthorized, e.companionArticles("", "").Status)

	// No link: general, for_phase = the articles for any phase, items = every companion article.
	r = e.companionArticles(ali, "")
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, "general", r.data()["phase"])
	assert.Nil(t, r.data()["link_id"])
	assert.Equal(t, []string{"cmp-any"}, slugsOf(r.data()["for_phase"]))
	assert.Equal(t, []string{"cmp-pregnancy", "cmp-any", "cmp-cycle"}, slugsOf(r.data()["items"]))
	for _, q := range []string{"?per_page=31", "?page=0", "?link_id=x"} {
		assert.Equal(t, fiber.StatusUnprocessableEntity, e.companionArticles(ali, q).Status, q)
	}

	// Linked with the cycle shared: her phase picks the articles, and the read is audited.
	link, code := e.invite(sara, map[string]any{"type": "partner", "grants": map[string]any{"cycle": "view"}})
	require.Equal(t, fiber.StatusOK, e.do(fiber.MethodPost, "/api/v1/companions/accept", ali, map[string]any{"code": code}).Status)
	r = e.companionArticles(ali, "?per_page=2")
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Contains(t, []any{"menstrual", "follicular", "fertile", "luteal"}, r.data()["phase"], r.Raw)
	assert.InDelta(t, float64(link), r.data()["link_id"], 0)
	assert.Equal(t, "Sara", r.data()["partner_name"])
	assert.Equal(t, []string{"cmp-cycle"}, slugsOf(r.data()["for_phase"]))
	assert.Equal(t, []string{"cmp-cycle", "cmp-pregnancy"}, slugsOf(r.data()["items"]))
	meta, _ := r.data()["meta"].(map[string]any)
	assert.InDelta(t, 3, meta["total"], 0)
	assert.InDelta(t, 2, meta["last_page"], 0)
	assert.Positive(t, e.count(`SELECT COUNT(*) FROM companion_audit_logs WHERE owner_id = ? AND actor_id = ? AND action = 'read' AND section = 'cycle'`,
		e.ids["Sara"], e.ids["Ali"]))
	assert.Equal(t, fiber.StatusNotFound, e.companionArticles(ali, fmt.Sprintf("?link_id=%d", link+1000)).Status)

	// The companion home reads companion articles only.
	r = e.home(ali)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, []string{"cmp-cycle", "cmp-any"}, slugsOf(r.data()["articles"]))

	// Her library never lists a companion article; a companion article still opens by slug, related within its
	// audience.
	r = e.do(fiber.MethodGet, "/api/v1/articles", sara, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.Equal(t, []string{"her-article"}, slugsOf(r.data()["items"]))
	r = e.do(fiber.MethodGet, "/api/v1/articles/cmp-cycle", ali, nil)
	require.Equal(t, fiber.StatusOK, r.Status, r.Raw)
	assert.NotContains(t, slugsOf(r.data()["related"]), "her-article")
}
