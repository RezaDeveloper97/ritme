package messages

import (
	"slices"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/messages/rules"
	mstore "github.com/ritme/backend-go/internal/messages/store"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Engine view and simulator (bloom B-N9-06): GET /messages/rules/engine lists the live rules per placement in the
// engine's order with conflict counts. The simulator is the v6 one, POST /messages/simulate (simulate.go:
// health-access grant + audit, real facts and history, every slot's winners and dropped candidates); the pre-v6
// POST /messages/rules/simulate is gone (BE02-4). A real user's facts are reachable only there and through
// /messages/rules/preview, both behind a health-access grant. GET /messages/rules/conflicts lists every conflicting
// pair (conflicts.go, check v2).

func (h *Handlers) engineRoutes(route func(method, path string, chain httpadmin.Chain), kit *httpadmin.Kit) {
	route(fiber.MethodGet, "/messages/rules/engine", kit.Admin(h.EngineView))
	route(fiber.MethodGet, "/messages/rules/conflicts", kit.Admin(h.ConflictPairs)) // T-M10-11: every pair, v2
	route(fiber.MethodPost, "/messages/simulate", kit.Admin(h.SimulateV6))          // T-M10-11: real user or synthetic
}

func (h *Handlers) activeByPlacement(c fiber.Ctx, only []string) (map[string][]rules.Rule, map[uint64]string, error) {
	rows, err := h.mq.ListActiveMessageRules(c.Context(), mstore.ListActiveMessageRulesParams{})
	if err != nil {
		return nil, nil, err
	}
	by := map[string][]rules.Rule{}
	titles := map[uint64]string{}
	for i := range rows {
		if len(only) > 0 && !slices.Contains(only, rows[i].Placement) {
			continue
		}
		by[rows[i].Placement] = append(by[rows[i].Placement], rules.FromRow(&rows[i]))
		titles[rows[i].ID] = rows[i].Title
	}
	return by, titles, nil
}

// EngineView is GET /messages/rules/engine.
func (h *Handlers) EngineView(c fiber.Ctx) error {
	by, titles, err := h.activeByPlacement(c, nil)
	if err != nil {
		return err
	}
	places := make([]*jsonx.OrderedMap, 0, len(rules.Placements))
	for _, p := range rules.Placements {
		list := by[p]
		slices.SortStableFunc(list, func(a, b rules.Rule) int {
			if a.Priority != b.Priority {
				return b.Priority - a.Priority
			}
			return int(a.ID) - int(b.ID) //nolint:gosec // small ids
		})
		items := make([]*jsonx.OrderedMap, 0, len(list))
		for i := range list {
			r := &list[i]
			o := jsonx.Obj("rule_id", r.ID, "title", titles[r.ID], "kind", r.Kind, "level", r.Level, "priority", r.Priority,
				"served", r.Served(), "unlimited", r.Unlimited(), "cooldown_days", r.CooldownDays,
				"audience_percent", r.AudiencePercent, "variants", r.VariantsEnabled && r.Content.B != nil,
				"conflicts", len(rules.FindConflicts(r, list)))
			if r.CapCount > 0 {
				o.Set("cap", jsonx.Obj("count", r.CapCount, "period", r.CapPeriod))
			} else {
				o.Set("cap", nil)
			}
			items = append(items, o)
		}
		places = append(places, jsonx.Obj("placement", p, "urgent", slices.Contains(rules.UrgentPlacements, p),
			"count", len(items), "rules", items))
	}
	return httpadmin.OK(c, jsonx.Obj("placements", places, "bands", bands()))
}
