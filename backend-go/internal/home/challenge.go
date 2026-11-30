package home

import (
	"context"

	"github.com/ritme/backend-go/internal/challenges"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// «پیشنهاد امروز» (today's suggestion, D-219, user decision 2026-11-29): the `challenge` section is the day's
// suggestion of internal/challenges (challenges.Pick: conditions on mode / phase / PMS / today's symptoms, the most
// specific matching tier, crc32("{uid}:{Y-m-d}") % n) — the same pick as the feed's daily_challenge slot. The «انجام
// شد» tick lives on the user's device only, so is_completed is always false; the legacy cycle-day range is no longer
// read (cycle_day_from / cycle_day_to are always null).

// Suggestions is the daily suggestion picker (challenges.Service).
type Suggestions interface {
	Today(ctx context.Context, userID uint64, today civildate.Date) (challenges.Suggestion, bool, error)
}

// SuggestionPayload is the section data: nil when no suggestion matches (or no picker is wired). The keys are the
// ones the clients already parse: id, title, description, category, cycle_day, cycle_day_from, cycle_day_to,
// is_completed.
func SuggestionPayload(ctx context.Context, svc Suggestions, userID uint64, date civildate.Date, locale, defLocale string,
	cycleDay *int,
) (*jsonx.OrderedMap, error) {
	if svc == nil {
		return nil, nil
	}
	s, ok, err := svc.Today(ctx, userID, date)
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
