package reminders

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/ritme/backend-go/internal/cycle/engine"
	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// FeedKind is the GET /care/upcoming kind of a cycle reminder.
const FeedKind = "cycle"

// FeedCategories are the timed reminders the feed delivers. The daily log reminder is not one of them: it gates the
// message engine's own push slot, so sending it here would announce it twice.
var FeedCategories = []notifications.Category{notifications.BeforePeriod, notifications.PMS, notifications.FertileWindow, notifications.Pill}

// States hands out a user's prepared v6 engine state for her local day (state.Source satisfies it).
type States interface {
	ForUser(ctx context.Context, uid uint64, today civildate.Date) (*engine.State, error)
}

// Feed is the cycle reminders' Source of the reminder feed (notifications.Source, BE10-4): Plan for each user-local
// day, each category behind its own switch at its own time. The engine is read only for a user with a cycle-bound
// reminder whose time falls in the window; with no engine (CYCLE_ENGINE=v1, states nil) only the daily pill fires.
type Feed struct {
	states States
	now    func() time.Time
}

// NewFeed is the feed over the engine states (nil = v1: the pill only).
func NewFeed(states States) *Feed { return &Feed{states: states, now: time.Now} }

// cycleBound reports whether category c needs the prediction.
func cycleBound(c notifications.Category) bool { return c != notifications.Pill }

// Scheduled implements notifications.Source.
func (f *Feed) Scheduled(ctx context.Context, users map[uint64]notifications.Preferences, from, to time.Time) ([]notifications.Scheduled, error) {
	var out []notifications.Scheduled
	for _, uid := range slices.Sorted(maps.Keys(users)) {
		p := users[uid]
		var state *engine.State
		stateRead := false
		for _, day := range notifications.FeedDays(p, from, to) {
			// Which categories can fire in the window on this day, before reading anything.
			var cats []notifications.Category
			for _, c := range FeedCategories {
				minute, _ := p.TimeOf(c)
				if _, ok := notifications.FireIn(p, c, notifications.WallTime(day, minute, p.Location()), from, to); ok {
					cats = append(cats, c)
				}
			}
			if len(cats) == 0 {
				continue
			}
			var cycle Cycle
			if slices.ContainsFunc(cats, cycleBound) && f.states != nil {
				if !stateRead {
					st, err := f.states.ForUser(ctx, uid, civildate.FromTime(f.now().In(p.Location())))
					if err != nil {
						return nil, fmt.Errorf("reminders: feed engine: %w", err)
					}
					state, stateRead = st, true
				}
				if state != nil {
					cycle = CycleFrom(state, day)
				}
			}
			for _, o := range Plan(p, cycle, day) {
				if !slices.Contains(cats, o.Category) {
					continue
				}
				at, ok := notifications.FireIn(p, o.Category, o.At, from, to)
				if !ok {
					continue
				}
				cat, slot := o.Category, o.At.In(p.Location()).Format("15:04")
				days := p.DaysBeforePeriod()
				out = append(out, notifications.Scheduled{
					UserID: uid, Kind: FeedKind, Ref: fmt.Sprintf("%s:%s", cat, day.String()),
					Day: day, Slot: slot, At: at, Category: cat,
					Message: func(locale string) notifications.Message { return cycleMessage(cat, days, locale) },
				})
			}
		}
	}
	return out, nil
}

// cycleMessage is the copy of a cycle reminder in locale; a tap opens the cycle screen (the pill: contraception).
func cycleMessage(c notifications.Category, daysBefore int, locale string) notifications.Message {
	url := "/" + locale + "/cycle"
	if c == notifications.Pill {
		url = "/" + locale + "/contraception"
	}
	params := map[string]string{"days": fmt.Sprint(daysBefore)}
	return notifications.Message{
		Category: c,
		Title:    notifications.Tp("push.cycle."+string(c)+"_title", params, locale),
		Body:     notifications.Tp("push.cycle."+string(c)+"_body", params, locale),
		URL:      url,
	}
}
