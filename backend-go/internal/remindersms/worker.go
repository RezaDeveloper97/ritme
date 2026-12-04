package remindersms

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/ritme/backend-go/internal/care"
	"github.com/ritme/backend-go/internal/care/store"
	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/usertz"
)

const (
	// Every is how often the worker looks for due reminders.
	Every = time.Minute
	// Lookback is how late a reminder may still be texted (a restart, a slow tick); older ones are dropped.
	Lookback = 10 * time.Minute
	// LogKeep is how long reminder_sms rows are kept.
	LogKeep = 7 * 24 * time.Hour
	// maxRemindOffset is the longest appointment remind_before ("2d").
	maxRemindOffset = 48 * time.Hour
)

// Audience lists the users who get reminders by SMS now (plus.Service.PlusUsers).
type Audience func(ctx context.Context, now time.Time) ([]uint64, error)

// Prefs reads a user's notification settings and stored time zone (the profile store).
type Prefs interface {
	notifications.Getter
	usertz.Reader
}

// Worker texts the due reminders of the audience. Doses, quiet hours and the daily cap are on each user's own clock
// (her stored user_profiles.timezone, Asia/Tehran when none — T-M12-21d, like the Web Push sender of T-M12-21c);
// appointment reminders stay the stored Tehran wall-clock instant of the visit.
type Worker struct {
	q        *store.Queries
	prefs    Prefs
	zones    *usertz.Zones
	audience Audience
	sender   Sender
	locale   func(ctx context.Context) string // the wording language of the tokens (the default language)
	dailyCap int
	logger   *slog.Logger
	pruned   time.Time
}

// NewWorker wires the worker.
func NewWorker(db store.DBTX, prefs Prefs, audience Audience, sender Sender,
	locale func(ctx context.Context) string, dailyCap int, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{q: store.New(db), prefs: prefs, zones: usertz.NewZones(prefs), audience: audience, sender: sender, locale: locale,
		dailyCap: max(dailyCap, 1), logger: logger}
}

// Loop runs Tick every Every until ctx ends.
func (w *Worker) Loop(ctx context.Context, now func() time.Time) {
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		if _, err := w.Tick(ctx, now()); err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "remindersms: tick", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func nullTime(t time.Time) sql.NullTime { return sql.NullTime{Time: t, Valid: true} }

// due is one reminder occurrence to text.
type due struct {
	userID, reminderID uint64
	key                string
	at                 time.Time
	category           notifications.Category
	dose               *care.Occurrence // medications: to skip a dose already ticked
	todo               bool             // a to-do task (reminderID = todo_tasks.id, claimed in todo_reminder_sms)
	sms                SMS
}

// claim records the occurrence in its log table (reminder_sms, or todo_reminder_sms for a to-do task).
func (w *Worker) claim(ctx context.Context, d due, now time.Time) (int64, error) {
	if d.todo {
		return w.q.ClaimTodoSMS(ctx, store.ClaimTodoSMSParams{UserID: d.userID, TaskID: d.reminderID, Occurrence: d.key, SentAt: now})
	}
	return w.q.ClaimReminderSMS(ctx, store.ClaimReminderSMSParams{
		UserID: d.userID, ReminderID: d.reminderID, Occurrence: d.key, SentAt: now,
	})
}

func (w *Worker) markSent(ctx context.Context, d due) error {
	if d.todo {
		return w.q.MarkTodoSMSSent(ctx, store.MarkTodoSMSSentParams{TaskID: d.reminderID, Occurrence: d.key})
	}
	return w.q.MarkReminderSMSSent(ctx, store.MarkReminderSMSSentParams{ReminderID: d.reminderID, Occurrence: d.key})
}

// todoDue lists the to-do task reminders (todo_tasks.sms, goose 00151) due in [from, to): an open task with «یادآور»
// and «پیامک» on fires at its due date and time on the user's own clock, under the same category as its push
// (todo.ReminderCategory = «قرارها»).
func (w *Worker) todoDue(ctx context.Context, users []uint64, from, to time.Time, zone func(uint64) (*time.Location, error)) ([]due, error) {
	// A user's clock is at most a day away from Tehran's: one day either side covers every zone.
	rows, err := w.q.ListSMSTasksOfUsers(ctx, store.ListSMSTasksOfUsersParams{
		UserIds:  users,
		DateFrom: civildate.NullDate{Date: civildate.FromTime(from).AddDays(-1), Valid: true},
		DateTo:   civildate.NullDate{Date: civildate.FromTime(to).AddDays(1), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("remindersms: tasks: %w", err)
	}
	var out []due
	for _, r := range rows {
		minute, ok := notifications.ParseHHMM(r.DueTime.String)
		if !r.DueDate.Valid || !ok {
			continue
		}
		loc, err := zone(r.UserID)
		if err != nil {
			return nil, err
		}
		at := notifications.WallTime(r.DueDate.Date, minute, loc)
		if at.Before(from) || !at.Before(to) {
			continue
		}
		out = append(out, due{
			userID: r.UserID, reminderID: r.ID, key: r.DueDate.Date.String() + " " + r.DueTime.String, at: at,
			category: notifications.Appointments, todo: true,
			sms: SMS{Kind: KindTodo, Name: r.Title, Clock: r.DueTime.String},
		})
	}
	return out, nil
}

// Tick texts the reminders that came due in the last Lookback and returns how many SMS went out. Only a medication
// or an appointment whose own «یادآور پیامکی» tick is on (meta.sms), or a to-do task with sms on, is texted. Each occurrence
// is claimed in reminder_sms first, so several processes never text it twice; one that is switched off, ticked,
// over the day's cap or (appointments only: doses ignore them, BE10-2) inside quiet hours stays claimed and silent. The day of the cap starts at the user's local
// midnight.
func (w *Worker) Tick(ctx context.Context, now time.Time) (int, error) {
	now = now.In(civildate.Tehran)
	if now.Sub(w.pruned) > time.Hour {
		if err := w.q.PruneReminderSMS(ctx, now.Add(-LogKeep)); err != nil {
			return 0, fmt.Errorf("remindersms: prune: %w", err)
		}
		if err := w.q.PruneTodoSMS(ctx, now.Add(-LogKeep)); err != nil {
			return 0, fmt.Errorf("remindersms: prune tasks: %w", err)
		}
		w.pruned = now
	}
	users, err := w.audience(ctx, now)
	if err != nil {
		return 0, err
	}
	if len(users) == 0 {
		return 0, nil
	}
	from, to := now.Add(-Lookback), now.Add(time.Second)
	locale := w.locale(ctx)

	meds, err := w.q.ListActiveMedicationsOfUsers(ctx, users)
	if err != nil {
		return 0, fmt.Errorf("remindersms: medications: %w", err)
	}
	appts, err := w.q.ListActiveAppointmentsOfUsers(ctx, store.ListActiveAppointmentsOfUsersParams{
		UserIds: users, FromAt: nullTime(from), ToAt: nullTime(to.Add(maxRemindOffset)),
	})
	if err != nil {
		return 0, fmt.Errorf("remindersms: appointments: %w", err)
	}
	zones := map[uint64]*time.Location{}
	zone := func(userID uint64) (*time.Location, error) {
		if loc, ok := zones[userID]; ok {
			return loc, nil
		}
		loc, err := w.zones.For(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("remindersms: zone: %w", err)
		}
		zones[userID] = loc
		return loc, nil
	}
	byUser := map[uint64][]store.Reminder{}
	for _, r := range meds {
		byUser[r.UserID] = append(byUser[r.UserID], r)
	}
	var doses []care.Occurrence
	for userID, rows := range byUser {
		loc, err := zone(userID)
		if err != nil {
			return 0, err
		}
		doses = append(doses, care.OccurrencesWhere(rows, from, to, loc, smsTicked)...)
	}
	var list []due
	for _, o := range doses {
		list = append(list, due{
			userID: o.Med.Row.UserID, reminderID: o.Med.Row.ID, key: o.Key(), at: o.At,
			category: notifications.Medications, dose: &o,
			sms: SMS{Kind: KindMedication, Name: o.Med.Row.Title, Clock: o.Slot},
		})
	}
	for _, d := range care.AppointmentsDue(appts, from, to) {
		if !d.A.Meta.SMS { // the appointment's own «یادآور پیامکی» tick
			continue
		}
		list = append(list, due{
			userID: d.A.Row.UserID, reminderID: d.A.Row.ID, key: d.Key(), at: d.At,
			category: notifications.Appointments,
			sms:      SMS{Kind: KindAppointment, Name: d.A.Row.Title, Clock: d.Visit.Format("15:04"), When: d.When(locale)},
		})
	}
	tasks, err := w.todoDue(ctx, users, from, to, zone)
	if err != nil {
		return 0, err
	}
	list = append(list, tasks...)
	slices.SortStableFunc(list, func(a, b due) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.reminderID, b.reminderID)) })

	type userState struct {
		prefs  notifications.Preferences
		mobile string
		sent   int // SMS of today, this tick included
		recent int // SMS of the last 24 hours, this tick included (zone-independent ceiling)
		taken  map[civildate.Date][]store.ListIntakesOnDateRow
	}
	states := map[uint64]*userState{}
	sent := 0
	for _, d := range list {
		n, err := w.claim(ctx, d, now)
		if err != nil {
			return sent, fmt.Errorf("remindersms: claim: %w", err)
		}
		if n == 0 {
			continue
		}
		u := states[d.userID]
		if u == nil {
			u = &userState{taken: map[civildate.Date][]store.ListIntakesOnDateRow{}}
			if u.prefs, err = notifications.Load(ctx, w.prefs, d.userID); err != nil {
				return sent, err
			}
			loc, err := zone(d.userID)
			if err != nil {
				return sent, err
			}
			u.prefs = u.prefs.InZone(loc)
			mobile, err := w.q.GetUserMobile(ctx, d.userID)
			if err != nil {
				return sent, fmt.Errorf("remindersms: mobile: %w", err)
			}
			u.mobile = mobile.String
			count, err := w.q.CountReminderSMSSince(ctx, store.CountReminderSMSSinceParams{
				UserID: d.userID, SentAt: localMidnight(now, loc),
			})
			if err != nil {
				return sent, fmt.Errorf("remindersms: count: %w", err)
			}
			u.sent = int(count)
			// The local day follows the stored zone, which the client's X-Timezone sets: hopping between +14 and
			// -12 would move "today" and reopen the cap. A rolling 24 h ceiling of twice the cap (the legitimate
			// maximum around one local midnight) bounds it whatever the zone does (M12 re-audit).
			recent, err := w.q.CountReminderSMSSince(ctx, store.CountReminderSMSSinceParams{
				UserID: d.userID, SentAt: now.Add(-24 * time.Hour).In(civildate.Tehran),
			})
			if err != nil {
				return sent, fmt.Errorf("remindersms: count 24h: %w", err)
			}
			u.recent = int(recent)
			states[d.userID] = u
		}
		if u.mobile == "" || u.sent >= w.dailyCap || u.recent >= 2*w.dailyCap ||
			!notifications.DecideSMS(u.prefs, d.category, d.at).Send {
			continue
		}
		if d.dose != nil {
			taken, ok := u.taken[d.dose.Day]
			if !ok {
				if taken, err = w.q.ListIntakesOnDate(ctx, store.ListIntakesOnDateParams{UserID: d.userID, IntakeDate: d.dose.Day}); err != nil {
					return sent, fmt.Errorf("remindersms: intakes: %w", err)
				}
				u.taken[d.dose.Day] = taken
			}
			if slices.ContainsFunc(taken, func(t store.ListIntakesOnDateRow) bool {
				return t.ReminderID == d.reminderID && t.Slot == d.dose.Slot
			}) {
				continue
			}
		}
		d.sms.Discreet = u.prefs.Discreet()
		switch err := w.sender.Send(ctx, u.mobile, d.sms); {
		case errors.Is(err, ErrNotSent):
			continue
		case err != nil:
			w.logger.WarnContext(ctx, "remindersms: not delivered", slog.Uint64("reminder", d.reminderID), slog.String("error", err.Error()))
			continue
		}
		if err := w.markSent(ctx, d); err != nil {
			return sent, fmt.Errorf("remindersms: mark sent: %w", err)
		}
		u.sent++
		u.recent++
		sent++
	}
	return sent, nil
}

// localMidnight is the start of now's day on the user's clock loc, as the Tehran wall-clock instant reminder_sms.sent_at
// is stored in. A midnight skipped by a daylight-saving change is the first valid instant of the day
// (notifications.WallTime); for Asia/Tehran it is the Tehran midnight the cap always used.
func localMidnight(now time.Time, loc *time.Location) time.Time {
	return notifications.WallTime(civildate.FromTime(now.In(loc)), 0, loc).In(civildate.Tehran)
}

// smsTicked keeps the medications whose own «یادآور پیامکی» tick is on — independent of their notification switch
// («اعلان روی گوشی» off + SMS on = the dose by SMS only).
func smsTicked(m care.Medication) bool { return m.Meta.SMS }
