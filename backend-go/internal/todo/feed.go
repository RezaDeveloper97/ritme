package todo

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/todo/store"
)

// FeedKind is the GET /care/upcoming kind of a task reminder.
const FeedKind = "todo"

// Feed is the task reminders' Source of the reminder feed (notifications.Source, BE10-5): an open task with «یادآور»
// on, a due date and a time fires at that time on the user's clock (notifications.WallTime), under the «نوبت پزشک /
// قرارها» switch (ReminderCategory).
type Feed struct{ q *store.Queries }

// NewFeed is the feed over db.
func NewFeed(db store.DBTX) *Feed { return &Feed{q: store.New(db)} }

// Scheduled implements notifications.Source.
func (f *Feed) Scheduled(ctx context.Context, users map[uint64]notifications.Preferences, from, to time.Time) ([]notifications.Scheduled, error) {
	ids := []uint64{}
	var first, last civildate.Date
	for id, p := range users {
		if !p.Enabled(ReminderCategory) {
			continue
		}
		ids = append(ids, id)
		days := notifications.FeedDays(p, from, to)
		if first.IsZero() || days[0].Before(first) {
			first = days[0]
		}
		if l := days[len(days)-1]; last.IsZero() || l.After(last) {
			last = l
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	slices.Sort(ids)
	rows, err := f.q.ListRemindedTasksOfUsers(ctx, store.ListRemindedTasksOfUsersParams{
		UserIds: ids, DateFrom: civildate.NullDate{Date: first, Valid: true}, DateTo: civildate.NullDate{Date: last, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("todo: feed tasks: %w", err)
	}
	byUser := map[uint64][]Task{}
	for _, r := range rows {
		byUser[r.UserID] = append(byUser[r.UserID], taskOf(r, 0, 0))
	}
	var out []notifications.Scheduled
	for _, uid := range slices.Sorted(maps.Keys(byUser)) {
		p := users[uid]
		for _, day := range notifications.FeedDays(p, from, to) {
			for _, o := range PlanReminders(p, byUser[uid], day, "") {
				at, ok := notifications.FireIn(p, ReminderCategory, o.At, from, to)
				if !ok {
					continue
				}
				task := o.Task
				out = append(out, notifications.Scheduled{
					UserID: uid, Kind: FeedKind, Ref: fmt.Sprintf("%d:%s:%s", task.ID, day.String(), task.DueTime),
					RefID: task.ID, Day: day, Slot: task.DueTime, At: at, Category: ReminderCategory,
					Message: func(locale string) notifications.Message {
						return PlanReminders(p, []Task{task}, day, locale)[0].Message
					},
				})
			}
		}
	}
	return out, nil
}
