package home

import (
	"context"

	"github.com/ritme/backend-go/internal/challenges"
	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/messages/manager"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// «پیشنهاد امروز» (today's suggestion, D-219, user decision 2026-11-29): the `challenge` section is the day's
// suggestion of internal/challenges (challenges.Pick: conditions on mode / phase / PMS / today's symptoms, the most
// specific matching tier, crc32("{uid}:{Y-m-d}") % n) — the same pick as the feed's daily_challenge slot. The «انجام
// شد» tick lives on the user's device only, so is_completed is always false; the legacy cycle-day range is no longer
// read (cycle_day_from / cycle_day_to are always null).

// Suggestions is the daily suggestion picker (challenges.Service). known are the facts the home already has, which
// the picker does not read again.
type Suggestions interface {
	TodayWith(ctx context.Context, userID uint64, today civildate.Date, known rules.Facts) (challenges.Suggestion, bool, error)
}

// SuggestionPayload is the section data: nil when no suggestion matches (or no picker is wired). The keys are the
// ones the clients already parse: id, title, description, category, cycle_day, cycle_day_from, cycle_day_to,
// is_completed.
func SuggestionPayload(ctx context.Context, svc Suggestions, userID uint64, date civildate.Date, locale, defLocale string,
	cycleDay *int, known rules.Facts,
) (*jsonx.OrderedMap, error) {
	if svc == nil {
		return nil, nil
	}
	s, ok, err := svc.TodayWith(ctx, userID, date, known)
	if err != nil || !ok {
		return nil, err
	}
	return jsonx.Obj(
		"id", s.ID,
		"title", localized(s.Title, locale, defLocale),
		"description", localizedNull(s.Description, locale, defLocale),
		"category", nullString(s.Category),
		"cycle_day", intOrNil(cycleDay),
		"cycle_day_from", nil,
		"cycle_day_to", nil,
		"is_completed", false,
	), nil
}

// suggestionFacts are the picker's facts this request already holds (query budget, T-M12-30): the life mode
// (enums.ResolveLifeMode over the snapshot's profile row, its joined life_mode and the pregnancy profile — what
// healthlog.Service.LifeMode reads in three queries) and the main phase (the v6 state, or the v1 resolver over the
// snapshot's history); under v6 also the engine mode and the PMS window the message registry would resolve off a
// second state read. Only for today: a ?date page lets the picker read that day itself. Without a profile row the
// stored life mode is unknown here, so the picker reads it.
func (hc *Context) suggestionFacts() rules.Facts {
	known := rules.Facts{}
	if hc.Snapshot == nil || hc.Date != hc.Today {
		return known
	}
	if p := hc.Profile(); p != nil {
		pregnant := hc.Pregnancy != nil && hc.Pregnancy.PregnancyMode
		known[challenges.FactLifeMode] = string(enums.ResolveLifeMode(string(hc.Snapshot.LifeMode), pregnant, p.UserGoal))
	}
	if hc.v6 == nil {
		known[challenges.FactMainPhase] = challenges.PhaseV1(hc.Snapshot, hc.Date)
		return known
	}
	d := engine.DayOf(hc.Date)
	st := hc.v6.st.Resolve(d, d) // challenges.Service.phase: the day resolved for itself
	known[challenges.FactMainPhase] = st.MainPhase.String()
	known[challenges.FactMode] = hc.v6.st.Mode().String()
	day := manager.EngineDay{Status: st, Mode: hc.v6.st.Mode(), HasAnchor: hc.v6.hasAnchor()}
	pms, _ := manager.EngineFacts(&day, false)["is_pms_window"].(bool)
	known[challenges.FactPMS] = pms
	return known
}
