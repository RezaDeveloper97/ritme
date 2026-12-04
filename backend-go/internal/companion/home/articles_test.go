package companionhome

import (
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/companion"
	"github.com/ritme/backend-go/internal/content"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

func TestArticlePhasesAreTipPhasesWithoutGeneral(t *testing.T) {
	assert.Equal(t, TipPhases[:len(TipPhases)-1], ArticlePhases)
	assert.NotContains(t, ArticlePhases, PhaseGeneral)
	assert.Equal(t, content.CompanionArticlePhases, ArticlePhases)
}

func TestPhasesArg(t *testing.T) {
	assert.JSONEq(t, `["luteal"]`, phasesArg(PhaseLuteal))
	assert.JSONEq(t, `["general"]`, phasesArg(PhaseGeneral))
}

func TestPickLink(t *testing.T) {
	links := []companion.Link{{ID: 7}, {ID: 9}}
	l, ok := pickLink(links, 0)
	assert.True(t, ok)
	assert.Equal(t, uint64(7), l.ID)
	l, ok = pickLink(links, 9)
	assert.True(t, ok)
	assert.Equal(t, uint64(9), l.ID)
	_, ok = pickLink(links, 8)
	assert.False(t, ok)
	_, ok = pickLink(nil, 0)
	assert.False(t, ok)
}

func blogQueryOf(kv ...any) phpval.Map {
	m := phpval.NewMap()
	for i := 0; i+1 < len(kv); i += 2 {
		m.Set(kv[i].(string), kv[i+1])
	}
	return m
}

func TestParseBlogQuery(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	q, err := parseBlogQuery(blogQueryOf(), "en", now)
	require.NoError(t, err)
	assert.Equal(t, blogQuery{Page: 1, PerPage: BlogDefaultPerPage}, q)

	q, err = parseBlogQuery(blogQueryOf("page", "3", "per_page", "30", "link_id", "12"), "en", now)
	require.NoError(t, err)
	assert.Equal(t, blogQuery{Page: 3, PerPage: 30, LinkID: 12}, q)

	for _, bad := range []phpval.Map{
		blogQueryOf("per_page", "31"),
		blogQueryOf("per_page", "0"),
		blogQueryOf("page", "x"),
		blogQueryOf("link_id", "0"),
	} {
		_, err := parseBlogQuery(bad, "en", now)
		var he *httpx.FailError
		require.True(t, errors.As(err, &he), bad)
		assert.Equal(t, 422, he.Status)
	}
}

func TestCard(t *testing.T) {
	h := &Handlers{appURL: "https://api.example"}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	got := h.card(articleCard{
		ID: 5, Slug: "s", Title: json.RawMessage(`{"fa":"عنوان","en":"Title"}`),
		Excerpt:         db.NullRawJSON{V: json.RawMessage(`{"fa":"<p>خلاصه</p>"}`), Valid: true},
		Category:        sql.NullString{String: "companion", Valid: true},
		ReadTimeMinutes: sql.NullInt16{Int16: 4, Valid: true},
		ImageUrl:        sql.NullString{String: "https://x/y.jpg", Valid: true},
		ImagePath:       sql.NullString{String: "articles/a.webp", Valid: true},
		PublishedAt:     sql.NullTime{Time: at, Valid: true},
	}, "en", "fa")
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	assert.Equal(t, "Title", m["title"])
	assert.Equal(t, "خلاصه", m["excerpt"]) // default-language fallback, plain text
	assert.Contains(t, m["image_url"], "articles/a.webp")
	assert.InDelta(t, 4, m["read_time_minutes"], 0)
	assert.Equal(t, "2026-12-01", m["published_at"])

	empty := h.card(articleCard{ID: 6, Slug: "t", Title: json.RawMessage(`{"fa":""}`)}, "en", "fa")
	raw, err = json.Marshal(empty)
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":6,"slug":"t","title":null,"excerpt":null,"read_time_minutes":null,"image_url":null,"category":null,"published_at":null}`, string(raw))
}
