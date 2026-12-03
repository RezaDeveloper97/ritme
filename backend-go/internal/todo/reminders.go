package todo

import (
	"time"

	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// ReminderCategory is the notification category of task reminders: a reminder the user set on a dated, timed task
// («یادآور» in Todo_Add) is a personal appointment, so it follows the «قرارها» switch and the quiet hours.
const ReminderCategory = notifications.Appointments

// Occurrence is one task reminder due on a day.
type Occurrence struct {
	Task     Task
	At       time.Time // the due time on the user's clock (p.Location())
	Decision notifications.Decision
	Message  notifications.Message
}

// minuteOf parses HH:MM (strict, notifications.ParseHHMM).
func minuteOf(hhmm string) (int, bool) { return notifications.ParseHHMM(hhmm) }

// PlanReminders lists the reminders of day: open tasks with remind on, due that day at a time. Each goes through
// notifications.Decide (switched-off category, quiet hours) and its copy is rendered later through
// notifications.Render, so «متن خنثی» hides the title on the lock screen. The reminder feed (feed.go → care's Web
// Push and GET /care/upcoming) delivers them.
func PlanReminders(p notifications.Preferences, tasks []Task, day civildate.Date, locale string) []Occurrence {
	var out []Occurrence
	for _, t := range tasks {
		minute, ok := minuteOf(t.DueTime)
		if !t.Remind || t.Done() || t.DueDate != day || !ok {
			continue
		}
		at := notifications.WallTime(day, minute, p.Location()) // on the user's clock (BE10-5)
		out = append(out, Occurrence{
			Task: t, At: at,
			Decision: notifications.Decide(p, ReminderCategory, at, time.Time{}),
			Message: notifications.Message{
				Category: ReminderCategory,
				Title:    T("reminder.title", locale),
				Body:     Tp("reminder.body", map[string]string{"title": t.Title}, locale),
				URL:      "/" + locale + "/todo",
			},
		})
	}
	return out
}
