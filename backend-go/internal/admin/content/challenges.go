package content

import (
	"context"
	"database/sql"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/admin/content/form"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/admin/store"
	"github.com/ritme/backend-go/internal/challenges"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// «پیشنهادهای امروز» (daily suggestions, D-219, user decision 2026-11-29): the `challenges` table edited as one-day
// suggestions with conditions on the user's mode, cycle phase / PMS and today's logged symptoms (internal/challenges
// picks one per user and day). The legacy cycle-day range, the v2 programs and the completions report are gone; the
// cycle_day_from / cycle_day_to columns are left as they are for production Laravel.

// conditionLists are the conditions' lists with their allowed codes.
func conditionLists() []struct {
	key    string
	values []string
} {
	return []struct {
		key    string
		values []string
	}{{"modes", challenges.Modes}, {"phases", challenges.Phases}, {"symptoms", challenges.Symptoms()}}
}

// conditionsJSON is the conditions object of a row: every list present (NULL column = empty lists).
func conditionsJSON(raw db.NullRawJSON) *jsonx.OrderedMap {
	c := challenges.ParseConditions(raw).Normalized()
	return jsonx.Obj("modes", c.Modes, "phases", c.Phases, "symptoms", c.Symptoms)
}

func challengeJSON(ch *store.Challenge) *jsonx.OrderedMap {
	return jsonx.Obj(
		"id", ch.ID,
		"title", form.Raw(ch.Title),
		"description", form.NullRaw(ch.Description),
		"category", httpadmin.NullString(ch.Category),
		"is_active", ch.IsActive,
		"sort_order", ch.SortOrder,
		"conditions", conditionsJSON(ch.Conditions),
		"created_at", httpadmin.Time(ch.CreatedAt),
		"updated_at", httpadmin.Time(ch.UpdatedAt),
	)
}

func (h *Handlers) challenges() resource[store.Challenge] {
	return resource[store.Challenge]{
		name: "Challenge", key: "challenge", get: h.q.GetChallenge, json: challengeJSON,
		id: func(ch *store.Challenge) uint64 { return ch.ID },
		toggle: func(ctx context.Context, now sql.NullTime, id uint64) error {
			return h.q.ToggleChallenge(ctx, store.ToggleChallengeParams{Now: now, ID: id})
		},
		del: h.q.DeleteChallenge,
	}
}

// ListChallenges is GET /challenges?q=&status=all|active|inactive&page=&per_page=.
func (h *Handlers) ListChallenges(c fiber.Ctx) error {
	search := strings.TrimSpace(c.Query("q"))
	status := c.Query("status")
	var only *bool
	switch status {
	case "active":
		only = new(bool)
		*only = true
	case "inactive":
		only = new(bool)
	default:
		status = "all"
	}
	lo, hi := form.BoolRange(only)
	pattern, jsonPattern := form.Contains(search), form.ContainsJSON(search)
	total, err := h.q.CountAdminChallenges(c.Context(), store.CountAdminChallengesParams{
		Pattern: pattern, JsonPattern: jsonPattern, ActiveMin: lo, ActiveMax: hi,
	})
	if err != nil {
		return err
	}
	p := httpadmin.PageOf(c)
	rows, err := h.q.ListAdminChallenges(c.Context(), store.ListAdminChallengesParams{
		Pattern: pattern, JsonPattern: jsonPattern, ActiveMin: lo, ActiveMax: hi,
		Limit: int32(p.PerPage), Offset: int32(min(p.Offset(), 1<<30)), //nolint:gosec // G115: bounded by PageOf
	})
	if err != nil {
		return err
	}
	items := make([]*jsonx.OrderedMap, 0, len(rows))
	for i := range rows {
		items = append(items, challengeJSON(&rows[i]))
	}
	page := httpadmin.Page(items, p, int(total))
	page.Set("filters", jsonx.Obj("q", search, "status", status))
	return httpadmin.OK(c, page)
}

// ChallengeOptions is GET /challenges/options: the category suggestions and the condition codes (codes only; the
// admin panel owns the labels).
func (h *Handlers) ChallengeOptions(c fiber.Ctx) error {
	out := jsonx.Obj("categories", enums.TaskCategoryValues())
	for _, l := range conditionLists() {
		out.Set(l.key, l.values)
	}
	return httpadmin.OK(c, out)
}

// ShowChallenge is GET /challenges/:id.
func (h *Handlers) ShowChallenge(c fiber.Ctx) error {
	return h.challenges().show(c)
}

func challengeRules(c fiber.Ctx) validation.Rules {
	rules := form.Translatable(c, "title", true)
	rules = append(rules, form.Translatable(c, "description", false)...)
	rules = append(rules,
		validation.F("category", "nullable|string|max:255"),
		validation.F("sort_order", "nullable|integer"),
		validation.F("is_active", "nullable"),
		validation.F("conditions", "nullable|array"),
	)
	for _, l := range conditionLists() {
		f := "conditions." + l.key
		rules = append(rules, validation.F(f, "nullable|array"), validation.F(f+".*", validation.In(l.values...)))
	}
	return rules
}

// conditionsColumn is the validated conditions as stored: the lists de-duplicated, NULL when every list is empty.
func conditionsColumn(data phpval.Map) db.NullRawJSON {
	var cond challenges.Conditions
	for _, l := range conditionLists() {
		v, _ := phpval.Get(data, "conditions."+l.key)
		_, vals := phpval.Entries(v)
		list := make([]string, 0, len(vals))
		for _, x := range vals {
			list = append(list, phpval.ToString(x))
		}
		switch l.key {
		case "modes":
			cond.Modes = list
		case "phases":
			cond.Phases = list
		case "symptoms":
			cond.Symptoms = list
		}
	}
	cond = cond.Normalized()
	if cond.Specificity() == 0 {
		return db.NullRawJSON{}
	}
	return db.NullRawJSON{V: form.JSON(cond), Valid: true}
}

// StoreChallenge is POST /challenges.
func (h *Handlers) StoreChallenge(c fiber.Ctx) error {
	data, err := form.Validate(c, challengeRules(c))
	if err != nil {
		return err
	}
	res, err := h.q.CreateChallenge(c.Context(), store.CreateChallengeParams{
		Title: form.ReqJSON(data, "title"), Description: form.NullJSON(data, "description"),
		Category: form.Str(data, "category"), Conditions: conditionsColumn(data),
		IsActive: httpadmin.Bool(data, "is_active"), SortOrder: form.Int32(data, "sort_order", 0), Now: h.now(c),
	})
	if err != nil {
		return err
	}
	id, err := insertedID(res)
	if err != nil {
		return err
	}
	httpadmin.Audit(c, h.logger, "challenge.create", "challenge", id)
	return h.challenges().respond(c, id, true, "Challenge created.")
}

// UpdateChallenge is PUT /challenges/:id. description, category, conditions and sort_order left out of the body keep
// their stored value; null clears description, category and conditions.
func (h *Handlers) UpdateChallenge(c fiber.Ctx) error {
	cur, err := find(c, "Challenge", h.q.GetChallenge)
	if err != nil {
		return err
	}
	data, err := form.Validate(c, challengeRules(c))
	if err != nil {
		return err
	}
	cond := cur.Conditions
	if _, ok := data.Get("conditions"); ok {
		cond = conditionsColumn(data)
	}
	if err := h.q.UpdateChallenge(c.Context(), store.UpdateChallengeParams{
		Title: form.ReqJSON(data, "title"), Description: form.KeepJSON(data, "description", cur.Description),
		Category: form.KeepStr(data, "category", cur.Category), Conditions: cond,
		IsActive: httpadmin.Bool(data, "is_active"), SortOrder: form.Int32(data, "sort_order", int64(cur.SortOrder)),
		Now: h.now(c), ID: cur.ID,
	}); err != nil {
		return err
	}
	httpadmin.Audit(c, h.logger, "challenge.update", "challenge", cur.ID)
	return h.challenges().respond(c, cur.ID, false, "Challenge updated.")
}

// DestroyChallenge is DELETE /challenges/:id.
func (h *Handlers) DestroyChallenge(c fiber.Ctx) error {
	return h.challenges().destroy(c, h.logger, "Challenge deleted.")
}

// ToggleChallenge is POST /challenges/:id/toggle (is_active).
func (h *Handlers) ToggleChallenge(c fiber.Ctx) error {
	return h.challenges().doToggle(c, h.logger, "Status changed.")
}
