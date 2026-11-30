package assistant_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/content/admintest"
	"github.com/ritme/backend-go/internal/ai"
	"github.com/ritme/backend-go/internal/ai/credits"
	"github.com/ritme/backend-go/internal/ai/usage"
	"github.com/ritme/backend-go/internal/assistant"
	"github.com/ritme/backend-go/internal/platform/clock"
)

// scriptedChatter answers with a fixed text and usage and remembers the requests it got.
type scriptedChatter struct {
	mu    sync.Mutex
	reqs  []ai.ChatRequest
	reply string
}

func (s *scriptedChatter) ChatStream(_ context.Context, req ai.ChatRequest) (<-chan ai.ChatChunk, error) {
	s.mu.Lock()
	s.reqs = append(s.reqs, req)
	s.mu.Unlock()
	words := strings.SplitAfter(s.reply, " ")
	ch := make(chan ai.ChatChunk, len(words)+1)
	for _, w := range words {
		ch <- ai.ChatChunk{Delta: w}
	}
	ch <- ai.ChatChunk{Done: true, Finish: ai.FinishStop, Usage: ai.Usage{InputTokens: 1000, OutputTokens: 500}}
	close(ch)
	return ch, nil
}

func (s *scriptedChatter) last() ai.ChatRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reqs[len(s.reqs)-1]
}

func (s *scriptedChatter) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reqs)
}

func TestPlayground_ChatCostScopeAndSafety(t *testing.T) {
	e := admintest.New(t)
	var logs bytes.Buffer
	chat := &scriptedChatter{reply: "That is a skin question, please ask the skin department.\n[[triage:self_care]]\n[[scope:out]]\n[[chips:Ok|Thanks]]"}
	catalog := credits.NewCatalog(e.DB)
	client := ai.NewClientWith(ai.Options{Provider: ai.ProviderGemini, Router: catalog,
		Recorder: usage.NewRecorder(e.DB, clock.Real{}, nil),
		Adapters: map[string]ai.Adapter{ai.ProviderGemini: {Chatter: chat}}})
	assistant.NewPlayground(e.DB, client, catalog, slog.New(slog.NewJSONHandler(&logs, nil))).Routes(e.Route(), e.Kit)

	// The seeded assistant slot runs on the seeded Gemini Flash (300 / 2500 milli-USD per 1M tokens).
	e.Exec(`UPDATE ai_features SET is_active = 1, model_id = (SELECT id FROM ai_models WHERE code = 'gemini-flash'),
		fallback_model_id = NULL WHERE ` + "`key`" + ` = 'assistant'`)
	e.Exec(`UPDATE ai_models SET is_active = 1, input_price_milli = 300, output_price_milli = 2500 WHERE code = 'gemini-flash'`)
	e.Exec(`INSERT INTO assistant_departments (code, sort_order, is_active, name, system_prompt, needs_review, created_at, updated_at)
		VALUES ('pg_draft', 99, 0, '{"en":"Draft dept"}', 'Saved gyn prompt.', 1, NOW(), NOW())`)
	id := e.Int(`SELECT id FROM assistant_departments WHERE code = 'pg_draft'`)

	// Super only.
	assert.Equal(t, http.StatusUnauthorized, e.Anonymous().Get("/assistant/playground").Status)
	assert.Equal(t, http.StatusForbidden, e.As(admintest.EditorID).Get("/assistant/playground").Status)
	assert.Equal(t, http.StatusForbidden, e.As(admintest.EditorID).JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{}).Status)

	su := e.As(admintest.SuperID)
	r := su.Get("/assistant/playground")
	require.Equal(t, http.StatusOK, r.Status, r.Body)
	assert.Equal(t, true, r.Obj("default")["usable"])
	assert.Contains(t, r.Data(), "fx_rate")
	var flash map[string]any
	for _, m := range r.Data()["models"].([]any) {
		if mm := m.(map[string]any); mm["code"] == "gemini-flash" {
			flash = mm
		}
	}
	require.NotNil(t, flash, "the chat models of the catalogue are listed")
	assert.Equal(t, true, flash["configured"])
	found := false
	for _, d := range r.Data()["departments"].([]any) {
		found = found || d.(map[string]any)["code"] == "pg_draft"
	}
	assert.True(t, found, "inactive, unreviewed departments can be tried")

	msg := func(text string) []any {
		return []any{map[string]any{"role": "user", "text": "Hi"}, map[string]any{"role": "assistant", "text": "Hello!"},
			map[string]any{"role": "user", "text": text}}
	}

	// A normal answer on the slot's model: the visible text, the control lines and the priced usage.
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"messages": msg("What cream helps acne?")})
	require.Equal(t, http.StatusOK, r.Status, r.Body)
	reply := r.Obj("reply")
	assert.Equal(t, "That is a skin question, please ask the skin department.", reply["text"])
	assert.Equal(t, "out", reply["scope"])
	assert.Equal(t, "self_care", reply["triage"])
	assert.Equal(t, []any{"Ok", "Thanks"}, reply["chips"])
	usage := r.Obj("usage")
	assert.EqualValues(t, 1550, usage["cost_micros"], "1000 × 300 + 500 × 2500 milli-USD per 1M tokens")
	attempts := usage["attempts"].([]any)
	require.Len(t, attempts, 1)
	assert.Equal(t, "gemini-flash-latest", attempts[0].(map[string]any)["model"])
	assert.Equal(t, 1, e.Int(`SELECT COUNT(*) FROM ai_usage_logs WHERE feature = 'assistant_playground' AND cost_micros = 1550`),
		"logged for the cost report, apart from the users' assistant")

	sys := chat.last().System
	assert.Contains(t, sys, "Saved gyn prompt.")
	assert.Contains(t, sys, "## Scope")
	assert.Contains(t, sys, "[[scope:in]]")
	assert.Contains(t, r.Obj("prompt")["system"], "## Scope")
	assert.Len(t, chat.last().Messages, 3, "the transcript is sent as given")

	// A draft replaces the saved prompt for this answer only.
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"draft": true, "system_prompt": "Draft skin prompt.", "guardrails": "Draft guard.", "messages": msg("acne?")})
	require.Equal(t, http.StatusOK, r.Status, r.Body)
	assert.Contains(t, chat.last().System, "Draft skin prompt.")
	assert.Contains(t, chat.last().System, "Draft guard.")
	assert.NotContains(t, chat.last().System, "Saved gyn prompt.")
	assert.Equal(t, "Saved gyn prompt.", e.String(`SELECT system_prompt FROM assistant_departments WHERE id = ?`, id), "nothing is saved")

	// An emergency gets the 115 card and never reaches the model.
	before := chat.count()
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"messages": msg("I have heavy bleeding")})
	require.Equal(t, http.StatusOK, r.Status, r.Body)
	assert.Equal(t, "emergency", r.Obj("reply")["kind"])
	assert.Equal(t, true, r.Obj("reply")["emergency"])
	assert.Equal(t, before, chat.count())

	// Validation: the transcript ends with a user turn; an unknown model; a draft needs its prompt.
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"messages": []any{map[string]any{"role": "user", "text": "Hi"}, map[string]any{"role": "assistant", "text": "Hello"}}})
	assert.Equal(t, http.StatusUnprocessableEntity, r.Status)
	assert.Contains(t, r.Errors(), "messages")
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"model_id": 999999, "messages": msg("x")})
	assert.Equal(t, http.StatusUnprocessableEntity, r.Status)
	assert.Contains(t, r.Errors(), "model_id")
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"draft": true, "messages": msg("x")})
	assert.Equal(t, http.StatusUnprocessableEntity, r.Status)
	assert.Contains(t, r.Errors(), "system_prompt")
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"messages": []any{map[string]any{"role": "system", "text": "x"}}})
	assert.Equal(t, http.StatusUnprocessableEntity, r.Status)

	// A model picked from the catalogue is pinned.
	r = su.JSON(http.MethodPost, "/assistant/playground/chat", map[string]any{"department_id": id, "locale": "en",
		"model_id": flash["id"], "messages": msg("x")})
	require.Equal(t, http.StatusOK, r.Status, r.Body)

	// Audit lines carry the department and the cost, never the text.
	assert.Contains(t, logs.String(), `"audit":"assistant_playground.chat"`)
	assert.NotContains(t, logs.String(), "acne")
	assert.NotContains(t, logs.String(), "bleeding")
}
