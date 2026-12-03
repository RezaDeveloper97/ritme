package assistant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/content/form"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/ai"
	"github.com/ritme/backend-go/internal/ai/credits"
	creditstore "github.com/ritme/backend-go/internal/ai/credits/store"
	aistore "github.com/ritme/backend-go/internal/ai/store"
	"github.com/ritme/backend-go/internal/assistant/store"
	"github.com/ritme/backend-go/internal/platform/config"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// Playground serves /api/admin/v1/assistant/playground* (admin-api.md §19d) — super admins only, like the department
// editor whose prompts it runs. A super admin chats with any department (inactive or unreviewed ones included),
// optionally with an unsaved draft of its prompt and guardrails and on any chat model of the catalogue, and sees per
// answer the visible text, the control lines (triage, chips, scope), the full system prompt and the tokens and cost
// of every model attempt.
//
// It answers exactly like the user chat (Prepare): the same BaseGuard, scope rule, diagnosis note and emergency floor
// (an emergency message gets the 115 card and never reaches a model). What differs is deliberate:
//   - nothing is stored: the transcript comes from the admin's browser (the user chat never accepts history — L4 —
//     but here the author of every turn is the same super admin testing her own prompt);
//   - no profile is shared, no photo, no credits, no consent: calls are labelled ai.FeatureAssistantPlayground in
//     the usage log, priced like any call and counted against the global daily cap (Client.Chat);
//   - the model is pinned per request (ai.WithRoutes): the assistant slot's routes by default, or one catalogue
//     model that can chat (inactive models too, so a model can be tried before it is assigned).
//
// The audit line carries the department, the model and the cost, never the text.
type Playground struct {
	q       *store.Queries
	models  *creditstore.Queries
	usage   *aistore.Queries
	catalog *credits.Catalog
	client  *ai.Client // nil = no AI configured (503 ai_unavailable)
	logger  *slog.Logger
}

// Playground limits.
const (
	MaxPlaygroundTurns     = 40   // messages of one transcript (≤ ai.MaxChatMessages)
	MaxPlaygroundTurnRunes = 8000 // one earlier turn (a model answer can be long); the new message keeps MaxMessageRunes
	// PlaygroundTimeout bounds one answer (the model streams; the admin waits for the whole of it).
	PlaygroundTimeout = 90 * time.Second
)

// Playground error codes.
const (
	CodePlaygroundNoModel = "ai_feature_disabled" // the assistant slot has no usable model and none was picked
	CodeAIUnavailable     = "ai_unavailable"
	CodeAIBudget          = "ai_budget_exhausted"
	CodeAIFailed          = "ai_failed"
)

// NewPlayground wires the handlers. client may be nil (no provider configured).
func NewPlayground(conn *sql.DB, client *ai.Client, catalog *credits.Catalog, logger *slog.Logger) *Playground {
	if logger == nil {
		logger = slog.Default()
	}
	return &Playground{q: store.New(conn), models: creditstore.New(conn), usage: aistore.New(conn), catalog: catalog, client: client, logger: logger}
}

// Routes mounts the module; every route is super only.
func (h *Playground) Routes(route Route, kit *httpadmin.Kit) {
	s := kit.Super
	route(fiber.MethodGet, "/assistant/playground", s(h.Show))
	route(fiber.MethodPost, "/assistant/playground/chat", s(h.Chat))
}

func (h *Playground) configured() []string {
	if h.client == nil {
		return nil
	}
	return h.client.ConfiguredProviders()
}

// chatModels are the catalogue models that can chat (active or not).
func (h *Playground) chatModels(ctx context.Context) ([]creditstore.AiModel, error) {
	rows, err := h.models.ListModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("assistant playground: models: %w", err)
	}
	return slices.DeleteFunc(rows, func(m creditstore.AiModel) bool { return !credits.Serves(m, []ai.Capability{ai.CapChat}) }), nil
}

// Show is GET /assistant/playground: {departments, models, default, provider, fake, fx_rate, limits}.
func (h *Playground) Show(c fiber.Ctx) error {
	ctx := c.Context()
	depts, err := h.q.ListAdminDepartments(ctx)
	if err != nil {
		return err
	}
	models, err := h.chatModels(ctx)
	if err != nil {
		return err
	}
	slot, _, err := h.catalog.Feature(ctx, ai.FeatureAssistant)
	if err != nil {
		return err
	}
	configured := h.configured()
	ds := make([]*jsonx.OrderedMap, 0, len(depts))
	for _, d := range depts {
		raw := func(s sql.NullString) any {
			if !s.Valid || s.String == "" {
				return nil
			}
			return form.Raw([]byte(s.String))
		}
		ds = append(ds, jsonx.Obj("id", d.ID, "code", d.Code, "name", form.Raw([]byte(d.Name)), "is_active", d.IsActive,
			"needs_review", d.NeedsReview, "quick_replies", raw(d.QuickReplies), "system_prompt", d.SystemPrompt,
			"guardrails", nullText(d.Guardrails)))
	}
	ms := make([]*jsonx.OrderedMap, 0, len(models))
	for _, m := range models {
		ms = append(ms, jsonx.Obj("id", m.ID, "code", m.Code, "title", m.Title, "provider", m.Provider,
			"upstream_model", m.UpstreamModel, "capabilities", credits.ModelCapabilities(m), "is_active", m.IsActive,
			"configured", slices.Contains(configured, m.Provider), "input_price_milli", m.InputPriceMilli,
			"output_price_milli", m.OutputPriceMilli))
	}
	ids := make([]uint64, 0, len(slot.Models))
	for _, m := range slot.Models {
		ids = append(ids, m.ID)
	}
	// The admin's dollar rate (plus_settings.ai_cost_usd_irr_rate, IRR per USD) for the toman column; null = unset.
	var fx any
	if v, err := h.usage.UsageFXRate(ctx); err == nil {
		if f, perr := strconv.ParseFloat(strings.TrimSpace(v), 64); perr == nil && f > 0 {
			fx = f
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("assistant playground: fx rate: %w", err)
	}
	provider := ""
	if h.client != nil {
		provider = h.client.Provider()
	}
	return httpadmin.OK(c, jsonx.Obj(
		"departments", jsonx.List(ds),
		"models", jsonx.List(ms),
		"default", jsonx.Obj("model_ids", ids, "usable", slot.Usable(), "credit_cost", slot.Cost),
		"provider", provider, "fake", provider == config.AIProviderFake, "fx_rate", fx,
		"limits", jsonx.Obj("turns", MaxPlaygroundTurns, "turn", MaxPlaygroundTurnRunes, "message", MaxMessageRunes,
			"system_prompt", MaxPromptLen, "guardrails", MaxGuardrailsLen),
	))
}

func playgroundRules() validation.Rules {
	return validation.Rules{
		validation.F("department_id", "required|integer|min:1"),
		validation.F("model_id", "nullable|integer|min:1"),
		validation.F("locale", "required|string|max:10|regex:/^[a-z]{2,3}(-[A-Za-z0-9]{2,8})?$/"),
		validation.F("draft", "nullable|boolean"),
		validation.F("system_prompt", "nullable|string|max:"+strconv.Itoa(MaxPromptLen)),
		validation.F("guardrails", "nullable|string|max:"+strconv.Itoa(MaxGuardrailsLen)),
		validation.F("messages", "required|array|min:1|max:"+strconv.Itoa(MaxPlaygroundTurns)),
		validation.F("messages.*.role", "required|string|in:user,assistant"),
		validation.F("messages.*.text", "required|string|max:"+strconv.Itoa(MaxPlaygroundTurnRunes)),
	}
}

// playgroundTurns reads the validated transcript: it must end with the admin's new message (a user turn of at most
// MaxMessageRunes, the user chat's limit).
func playgroundTurns(data phpval.Map) ([]ai.ChatMessage, error) {
	raw, _ := phpval.Get(data, "messages")
	n := phpval.Count(raw)
	msgs := make([]ai.ChatMessage, 0, n)
	for i := range n {
		p := "messages." + strconv.Itoa(i) + "."
		role, _ := phpval.Get(data, p+"role")
		text, _ := phpval.Get(data, p+"text")
		msgs = append(msgs, ai.ChatMessage{Role: ai.ChatRole(phpval.ToString(role)), Text: strings.TrimSpace(phpval.ToString(text))})
	}
	last := len(msgs) - 1
	if last < 0 || msgs[last].Role != ai.RoleUser {
		return nil, httpadmin.FieldError("messages", "The last message must be a user message.")
	}
	if utf8.RuneCountInString(msgs[last].Text) > MaxMessageRunes {
		return nil, httpadmin.FieldError(fmt.Sprintf("messages.%d.text", last),
			fmt.Sprintf("The new message may not be greater than %d characters.", MaxMessageRunes))
	}
	// Like Prepare: the window opens on a user turn.
	for len(msgs) > 0 && msgs[0].Role != ai.RoleUser {
		msgs = msgs[1:]
	}
	return msgs, nil
}

// routes are the routes to pin: the assistant slot's (modelID 0) or the one catalogue model picked.
func (h *Playground) routes(ctx context.Context, modelID uint64) ([]ai.Route, uint64, error) {
	if modelID == 0 {
		rs, err := h.catalog.Routes(ctx, ai.FeatureAssistant)
		if err != nil {
			return nil, 0, err
		}
		if len(rs) == 0 {
			return nil, 0, httpadmin.Fail(fiber.StatusUnprocessableEntity, CodePlaygroundNoModel,
				"The assistant has no usable model: pick a model to try.")
		}
		return rs, 0, nil
	}
	models, err := h.chatModels(ctx)
	if err != nil {
		return nil, 0, err
	}
	i := slices.IndexFunc(models, func(m creditstore.AiModel) bool { return m.ID == modelID })
	if i < 0 {
		return nil, 0, httpadmin.FieldError("model_id", "The selected model does not exist or cannot chat.")
	}
	m := models[i]
	if h.client != nil && h.client.Provider() != config.AIProviderFake && !slices.Contains(h.configured(), m.Provider) {
		return nil, 0, httpadmin.FieldError("model_id", "The provider of this model has no API key on the server.")
	}
	return []ai.Route{{Provider: m.Provider, Model: m.UpstreamModel, Priced: true, InputPriceMilli: m.InputPriceMilli,
		OutputPriceMilli: m.OutputPriceMilli, AudioPriceMilli: m.AudioPriceMilli}}, m.ID, nil
}

// aiFail maps a Client error to the admin envelope.
func aiFail(err error) error {
	switch {
	case errors.Is(err, ai.ErrBudgetExceeded):
		return httpadmin.Fail(fiber.StatusServiceUnavailable, CodeAIBudget, "Today's AI budget is spent.")
	case errors.Is(err, ai.ErrInvalidRequest):
		return httpadmin.FieldError("messages", "The conversation is too long for one request.")
	case errors.Is(err, ai.ErrUnavailable):
		return httpadmin.Fail(fiber.StatusServiceUnavailable, CodeAIUnavailable, "No AI provider can answer this model.")
	default:
		return httpadmin.Fail(fiber.StatusServiceUnavailable, CodeAIFailed, "The model failed to answer.")
	}
}

func usageJSON(u ai.Usage) *jsonx.OrderedMap {
	return jsonx.Obj("provider", u.Provider, "model", u.Model, "input_tokens", u.InputTokens, "output_tokens", u.OutputTokens,
		"cost_micros", u.CostMicros, "cost_usd", float64(u.CostMicros)/1e6, "latency_ms", u.Latency.Milliseconds(), "ok", u.OK,
		"estimated", u.Estimated)
}

// Chat is POST /assistant/playground/chat {department_id, model_id?, locale, draft?, system_prompt?, guardrails?,
// messages:[{role,text}…]} → {reply, usage, prompt}. With draft true the given system_prompt / guardrails replace the
// saved ones for this answer only (nothing is saved).
func (h *Playground) Chat(c fiber.Ctx) error {
	data, err := form.Validate(c, playgroundRules())
	if err != nil {
		return err
	}
	ctx := c.Context()
	deptID := uint64(form.Int(data, "department_id", 0)) //nolint:gosec // G115: validated min:1
	d, err := h.q.GetAdminDepartment(ctx, deptID)
	if errors.Is(err, sql.ErrNoRows) {
		return httpadmin.FieldError("department_id", "The selected department does not exist.")
	}
	if err != nil {
		return err
	}
	draft := httpadmin.Bool(data, "draft")
	if draft {
		if p := strings.TrimSpace(httpadmin.String(data, "system_prompt")); p != "" {
			d.SystemPrompt = p
		} else {
			return httpadmin.FieldError("system_prompt", "The system prompt field is required for a draft.")
		}
		d.Guardrails = form.Str(data, "guardrails")
	}
	msgs, err := playgroundTurns(data)
	if err != nil {
		return err
	}
	locale := httpadmin.String(data, "locale")
	terms, err := loadTerms(ctx, h.q)
	if err != nil {
		return err
	}
	text := msgs[len(msgs)-1].Text
	if terms.IsEmergency(text) {
		// The user chat answers this with the 115 card and never calls a model (PrepareMessage).
		httpadmin.Audit(c, h.logger, "assistant_playground.chat", "assistant_department", d.ID, slog.Bool("emergency", true))
		return httpadmin.OK(c, jsonx.Obj(
			"reply", jsonx.Obj("kind", CardEmergency, "text", T("emergency_body", locale), "triage", TriageEmergency,
				"chips", []string{}, "scope", nil, "guardrail", nil, "finish", nil, "emergency", true),
			"usage", jsonx.Obj("attempts", []any{}, "input_tokens", 0, "output_tokens", 0, "cost_micros", 0, "cost_usd", 0,
				"latency_ms", 0),
			"prompt", nil))
	}
	if h.client == nil {
		return aiFail(ai.ErrUnavailable)
	}
	routes, modelID, err := h.routes(ctx, uint64(form.Int(data, "model_id", 0))) //nolint:gosec // G115: validated min:1
	if err != nil {
		return err
	}
	all, err := h.q.ListActiveDepartments(ctx)
	if err != nil {
		return fmt.Errorf("assistant playground: departments: %w", err)
	}
	diagnosis := terms.AsksDiagnosis(text)
	req := ai.ChatRequest{System: systemPrompt(d, otherDepartments(all, d, locale), locale, diagnosis, nil),
		Messages: msgs, Language: locale}

	var (
		mu       sync.Mutex
		attempts []ai.Usage
	)
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), PlaygroundTimeout)
	defer cancel()
	cctx = ai.WithRoutes(ai.WithUsageObserver(cctx, func(u ai.Usage) {
		mu.Lock()
		attempts = append(attempts, u)
		mu.Unlock()
	}), routes)
	started := time.Now()
	stream, err := h.client.Chat(cctx, ai.FeatureAssistantPlayground, req)
	if err != nil {
		return aiFail(err)
	}
	var (
		b      strings.Builder
		finish string
		failed error
		done   bool
	)
	for ev := range stream.Events {
		if ev.Err != nil {
			failed = ev.Err
			break
		}
		b.WriteString(ev.Delta)
		if ev.Done {
			finish, done = ev.Finish, true
			break
		}
	}
	stream.Close()
	stream.Wait() // the usage of the stream is observed before Wait returns
	if failed != nil && b.Len() == 0 {
		return aiFail(failed)
	}
	visible, ctl := splitControls(b.String())

	mu.Lock()
	defer mu.Unlock()
	var in, out int
	var cost uint64
	list := make([]*jsonx.OrderedMap, 0, len(attempts))
	for _, u := range attempts {
		in, out, cost = in+u.InputTokens, out+u.OutputTokens, cost+u.CostMicros
		list = append(list, usageJSON(u))
	}
	httpadmin.Audit(c, h.logger, "assistant_playground.chat", "assistant_department", d.ID,
		slog.Uint64("model_id", modelID), slog.Bool("draft", draft), slog.Uint64("cost_micros", cost))

	guardrail := any(nil)
	if diagnosis {
		guardrail = GuardrailDiagnosis
	}
	scope := any(nil)
	if ctl.Scope != "" {
		scope = ctl.Scope
	}
	triage := any(nil)
	if ctl.Triage != "" {
		triage = ctl.Triage
	}
	chips := ctl.Chips
	if chips == nil {
		chips = []string{}
	}
	partial, finish := playgroundEnd(failed, done, finish)
	return httpadmin.OK(c, jsonx.Obj(
		"reply", jsonx.Obj("kind", RoleAssistant, "text", visible, "triage", triage, "chips", chips, "scope", scope,
			"guardrail", guardrail, "finish", finish, "emergency", ctl.Triage == TriageEmergency, "partial", partial,
			"raw", b.String()),
		"usage", jsonx.Obj("attempts", jsonx.List(list), "input_tokens", in, "output_tokens", out, "cost_micros", cost,
			"cost_usd", float64(cost)/1e6, "latency_ms", time.Since(started).Milliseconds()),
		"prompt", jsonx.Obj("system", req.System, "messages", len(msgs)),
	))
}

// playgroundEnd says how a playground answer ended: "error" when the stream failed, "timeout" when it closed without
// its Done event (PlaygroundTimeout cut it off), else the provider's finish. Both early ends are partial answers.
func playgroundEnd(failed error, done bool, finish string) (bool, string) {
	switch {
	case failed != nil:
		return true, "error"
	case !done:
		return true, "timeout"
	}
	return false, finish
}
