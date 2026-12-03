package vitals

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/vitals/store"
)

// FeedKind is the GET /care/upcoming kind of a plan reminder.
const FeedKind = "vitals"

// Feed is the plan reminders' Source of the reminder feed (notifications.Source, BE07-5): every plan item with a
// reminder time fires on its planned weekdays at that time on the user's clock, under the «علائم حیاتی» switch, unless
// a timed reading already fulfils it that day (PlanReminders).
type Feed struct{ s *Service }

// NewFeed is the feed over the service.
func NewFeed(s *Service) *Feed { return &Feed{s: s} }

// Scheduled implements notifications.Source.
func (f *Feed) Scheduled(ctx context.Context, users map[uint64]notifications.Preferences, from, to time.Time) ([]notifications.Scheduled, error) {
	ids := []uint64{}
	for id, p := range users {
		if p.Enabled(ReminderCategory) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	slices.Sort(ids)
	rows, err := f.s.q.ListRemindedPlanItemsOfUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("vitals: feed plan items: %w", err)
	}
	byUser := map[uint64][]store.VitalPlanItem{}
	for _, r := range rows {
		byUser[r.UserID] = append(byUser[r.UserID], r)
	}
	var out []notifications.Scheduled
	for _, uid := range slices.Sorted(maps.Keys(byUser)) {
		p := users[uid]
		items := PlanFromRows(byUser[uid])
		for _, day := range notifications.FeedDays(p, from, to) {
			var readings []Reading // read once per day, only when an item of that day fires in the window
			loaded := false
			for _, o := range PlanReminders(p, items, nil, day, "") {
				at, ok := notifications.FireIn(p, ReminderCategory, o.At, from, to)
				if !ok {
					continue
				}
				if !loaded {
					if readings, err = f.s.timed(ctx, uid, "", day, day); err != nil {
						return nil, err
					}
					loaded = true
				}
				if done(o.Item, day, readings) {
					continue
				}
				item, slot := o.Item, o.At.In(p.Location()).Format("15:04")
				if hhmm := item.RemindAt; hhmm != "" {
					slot = hhmm
				}
				out = append(out, notifications.Scheduled{
					UserID: uid, Kind: FeedKind, Ref: fmt.Sprintf("%s.%s:%s:%s", item.Type, item.Slot, day.String(), slot),
					Day: day, Slot: slot, At: at, Category: ReminderCategory,
					Message: func(locale string) notifications.Message { return planMessage(item, locale) },
				})
			}
		}
	}
	return out, nil
}

// planMessage is the plan reminder's copy in locale («وقت اندازه‌گیری فشار · صبح»).
func planMessage(it PlanItem, locale string) notifications.Message {
	params := map[string]string{"what": Tp("labels.type."+it.Type, nil, locale), "slot": Tp("labels.slot."+it.Slot, nil, locale)}
	return notifications.Message{
		Category: ReminderCategory,
		Title:    Tp("reminder.title", params, locale),
		Body:     Tp("reminder.body", params, locale),
		URL:      "/" + locale + "/vitals",
	}
}
