package care

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/ritme/backend-go/internal/care/store"
	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// The reminder feed's delivery (M13 BE07-5, BE10-4, BE10-5, FE15B-5, FE16B-10): the reminders of every
// notifications.Source — vitals plan items, the cycle reminders, to-do reminders and the legacy custom / doctor
// reminders (ReminderFeed) — reach the user on the same channels as medication doses:
//   - Web Push: Pusher.TickFeed, every PushEvery, claims each occurrence once in scheduled_pushes (INSERT IGNORE, the
//     same released-marker retry as doses, push_retry.go) and sends it to the user's browsers;
//   - the Android shell and the native poll: GET /care/upcoming lists them next to doses and appointments.
// A feed reminder inside quiet hours is deferred to the window's end (notifications.Fire), not dropped.

// UpcomingReminder is the GET /care/upcoming kind of a legacy custom / doctor reminder (ReminderFeed).
const UpcomingReminder = "reminder"

// BBTSource is the meta.source of the BBT screen's daily reminder (FE15B-5): its stable key, whatever its title.
const BBTSource = "fertility.bbt"

// SetFeed gives GET /care/upcoming (and the native poll) the reminder feed's sources.
func (h *Handlers) SetFeed(sources ...notifications.Source) { h.feed = sources }

// WithFeed gives the pusher the reminder feed's sources (TickFeed).
func (p *Pusher) WithFeed(sources ...notifications.Source) *Pusher { p.feed = sources; return p }

// feedItems collects what the sources list for users in [from, to), soonest first. A failing source is logged and
// skipped, so one broken source never silences the others.
func feedItems(ctx context.Context, logger *slog.Logger, sources []notifications.Source, users map[uint64]notifications.Preferences, from, to time.Time) []notifications.Scheduled {
	var out []notifications.Scheduled
	for _, src := range sources {
		items, err := src.Scheduled(ctx, users, from, to)
		if err != nil {
			if ctx.Err() != nil {
				return out
			}
			if logger == nil {
				logger = slog.Default()
			}
			logger.ErrorContext(ctx, "care: reminder feed source", slog.String("source", fmt.Sprintf("%T", src)), slog.String("error", err.Error()))
			continue
		}
		out = append(out, items...)
	}
	slices.SortStableFunc(out, func(a, b notifications.Scheduled) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Key(), b.Key()))
	})
	return out
}

// TickFeed pushes the feed reminders that came due in the last PushLookback and returns how many went out. Like
// Tick: each occurrence is claimed first (scheduled_pushes), a passing failure releases it for a later tick, at most
// PushAttempts tries. Settings and zones are each user's stored ones. Safe for concurrent use.
func (p *Pusher) TickFeed(ctx context.Context, now time.Time) (int, error) {
	if len(p.feed) == 0 {
		return 0, nil
	}
	now = now.In(civildate.Tehran)
	if p.pruneFeed(now) {
		if err := p.q.PruneScheduledPushes(ctx, now.Add(-PushLogKeep)); err != nil {
			return 0, fmt.Errorf("care: prune feed pushes: %w", err)
		}
	}
	ids, err := p.q.ListPushUserIDs(ctx)
	if err != nil {
		return 0, fmt.Errorf("care: push users: %w", err)
	}
	users := map[uint64]notifications.Preferences{}
	for _, id := range ids {
		prefs, err := notifications.Load(ctx, p.prefs, id)
		if err != nil {
			p.logger.WarnContext(ctx, "care: feed settings not read", slog.Uint64("user", id), slog.String("error", err.Error()))
			continue
		}
		loc, err := p.zones.For(ctx, id)
		if err != nil {
			p.logger.WarnContext(ctx, "care: feed zone not read", slog.Uint64("user", id), slog.String("error", err.Error()))
			continue
		}
		users[id] = prefs.InZone(loc)
	}
	due := feedItems(ctx, p.logger, p.feed, users, now.Add(-PushLookback), now.Add(time.Second))
	if len(due) == 0 {
		return 0, nil
	}
	keys := make([]string, 0, len(due))
	for _, s := range due {
		keys = append(keys, s.Key())
	}
	released := map[string]time.Time{}
	rows, err := p.q.ListReleasedScheduledPushes(ctx, store.ListReleasedScheduledPushesParams{
		PushKeys: keys, ReleasedBefore: releasedBefore(),
	})
	if err != nil {
		return 0, fmt.Errorf("care: released feed pushes: %w", err)
	}
	for _, r := range rows {
		released[r.PushKey] = r.SentAt
	}
	subs := map[uint64]*[]store.PushSubscription{}
	sent := 0
	for _, s := range due {
		key, tries, n := s.Key(), 0, int64(0)
		if at, ok := released[key]; ok {
			if tries, ok = releasedTries(at); !ok {
				continue
			}
			n, err = p.q.ReclaimScheduledPush(ctx, store.ReclaimScheduledPushParams{Now: now, PushKey: key, ReleasedAt: at})
		} else {
			n, err = p.q.ClaimScheduledPush(ctx, store.ClaimScheduledPushParams{UserID: s.UserID, PushKey: key, SentAt: now})
		}
		if err != nil {
			return sent, fmt.Errorf("care: claim feed push: %w", err)
		}
		if n == 0 {
			continue
		}
		list := subs[s.UserID]
		if list == nil {
			l, err := p.q.ListPushSubscriptions(ctx, s.UserID)
			if err != nil {
				p.logger.WarnContext(ctx, "care: feed subscriptions not read", slog.Uint64("user", s.UserID), slog.String("error", err.Error()))
				p.releaseFeed(ctx, key, tries)
				continue
			}
			list = &l
			subs[s.UserID] = list
		}
		prefs := users[s.UserID]
		res, err := p.deliver(ctx, list, key, func(locale string) notifications.Push {
			return notifications.Render(prefs, s.Message(locale), locale)
		})
		if err != nil {
			p.logger.WarnContext(ctx, "care: feed push failed", slog.String("kind", s.Kind), slog.String("error", err.Error()))
			continue
		}
		switch res {
		case delivered:
			sent++
		case retryLater:
			p.releaseFeed(ctx, key, tries)
		}
	}
	return sent, nil
}

// releaseFeed gives a claimed feed reminder back after its (tries+1)-th failed try, unless that was the last one.
func (p *Pusher) releaseFeed(ctx context.Context, key string, tries int) {
	if tries+1 >= PushAttempts {
		return
	}
	if err := p.q.ReleaseScheduledPush(ctx, store.ReleaseScheduledPushParams{ReleasedAt: releasedAt(tries + 1), PushKey: key}); err != nil {
		p.logger.WarnContext(ctx, "care: release feed push", slog.String("error", err.Error()))
	}
}

// pruneFeed reports whether this tick prunes scheduled_pushes (at most once an hour).
func (p *Pusher) pruneFeed(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now.Sub(p.feedPruned) <= time.Hour {
		return false
	}
	p.feedPruned = now
	return true
}

// ── ReminderFeed: the legacy custom / doctor reminders ────────────────────────────────────────────────────────

// ReminderFeed is the Source of the reminders rows that are neither medications nor care appointments: `custom`
// (the «یادآورها» sheet, the BBT screen's daily reminder) and `doctor`. A one-off reminder fires at scheduled_at; a
// daily / weekly / monthly one at recurrence_time (else scheduled_at's time) on the user's clock, inside starts_on ..
// ends_on, weekly on the weekday and monthly on the day of its anchor (starts_on, else scheduled_at, else created_at;
// a day past the month's end fires on its last day). `doctor` follows the «نوبت پزشک» switch; `custom` has no switch
// of its own (the user set it herself), only quiet hours hold it back.
type ReminderFeed struct{ q *store.Queries }

// NewReminderFeed is the feed over db.
func NewReminderFeed(db store.DBTX) *ReminderFeed { return &ReminderFeed{q: store.New(db)} }

// feedCategory is the switch of a reminder type ("" = none).
func feedCategory(typ string) notifications.Category {
	if typ == "doctor" {
		return notifications.Appointments
	}
	return ""
}

// Scheduled implements notifications.Source.
func (f *ReminderFeed) Scheduled(ctx context.Context, users map[uint64]notifications.Preferences, from, to time.Time) ([]notifications.Scheduled, error) {
	if len(users) == 0 {
		return nil, nil
	}
	ids := slices.Sorted(maps.Keys(users))
	rows, err := f.q.ListFeedRemindersOfUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("care: feed reminders: %w", err)
	}
	var out []notifications.Scheduled
	for _, r := range rows {
		out = append(out, reminderOccurrences(r, users[r.UserID], from, to)...)
	}
	return out, nil
}

// ReminderSource is the reminder row's meta.source ("" = none), e.g. BBTSource.
func ReminderSource(r store.Reminder) string {
	if !r.Meta.Valid {
		return ""
	}
	var m struct {
		Source string `json:"source"`
	}
	if json.Unmarshal(r.Meta.V, &m) != nil {
		return ""
	}
	return m.Source
}

// reminderOccurrences are row r's occurrences that fire in [from, to) under p.
func reminderOccurrences(r store.Reminder, p notifications.Preferences, from, to time.Time) []notifications.Scheduled {
	cat := feedCategory(r.Type)
	loc := p.Location()
	var out []notifications.Scheduled
	add := func(planned time.Time, ref string) {
		at, ok := notifications.FireIn(p, cat, planned, from, to)
		if !ok {
			return
		}
		local := planned.In(loc)
		out = append(out, notifications.Scheduled{
			UserID: r.UserID, Kind: UpcomingReminder, Ref: ref, RefID: r.ID,
			Day: civildate.FromTime(local), Slot: local.Format("15:04"), At: at, Category: cat,
			Message: func(locale string) notifications.Message { return reminderMessage(r, cat, locale) },
		})
	}
	if r.Recurrence == "none" || r.Recurrence == "" {
		if r.ScheduledAt.Valid {
			visit := r.ScheduledAt.Time.In(civildate.Tehran)
			add(visit, fmt.Sprintf("%d:%s", r.ID, visit.Format("2006-01-02 15:04")))
		}
		return out
	}
	minute, ok := recurrenceMinute(r)
	if !ok {
		return out
	}
	anchor, hasAnchor := recurrenceAnchor(r)
	for _, day := range notifications.FeedDays(p, from, to) {
		if r.StartsOn.Valid && day.Before(r.StartsOn.Date) || r.EndsOn.Valid && day.After(r.EndsOn.Date) {
			continue
		}
		switch r.Recurrence {
		case "daily":
		case "weekly":
			if !hasAnchor || day.Weekday() != anchor.Weekday() {
				continue
			}
		case "monthly":
			if !hasAnchor || day.Day != min(anchor.Day, daysIn(day)) {
				continue
			}
		default:
			continue
		}
		planned := notifications.WallTime(day, minute, loc)
		add(planned, fmt.Sprintf("%d:%s:%s", r.ID, day.String(), notifications.FormatClock(minute)))
	}
	return out
}

// recurrenceMinute is the time of day a recurring reminder fires: recurrence_time, else scheduled_at's.
func recurrenceMinute(r store.Reminder) (int, bool) {
	if r.RecurrenceTime.Valid {
		if m, ok := notifications.ParseClock(r.RecurrenceTime.String); ok {
			return m, true
		}
	}
	if r.ScheduledAt.Valid {
		t := r.ScheduledAt.Time.In(civildate.Tehran)
		return t.Hour()*60 + t.Minute(), true
	}
	return 0, false
}

// recurrenceAnchor is the day a weekly / monthly reminder repeats from.
func recurrenceAnchor(r store.Reminder) (civildate.Date, bool) {
	switch {
	case r.StartsOn.Valid:
		return r.StartsOn.Date, true
	case r.ScheduledAt.Valid:
		return civildate.InTehran(r.ScheduledAt.Time), true
	case r.CreatedAt.Valid:
		return civildate.InTehran(r.CreatedAt.Time), true
	}
	return civildate.Date{}, false
}

// daysIn is the length of d's month.
func daysIn(d civildate.Date) int {
	return time.Date(d.Year, d.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// reminderMessage is the copy of a custom / doctor reminder: «یادآورت رسید» + its title (and subtitle); the BBT
// screen's reminder has its own copy and opens the BBT screen.
func reminderMessage(r store.Reminder, cat notifications.Category, locale string) notifications.Message {
	if ReminderSource(r) == BBTSource {
		return notifications.Message{Category: cat, Title: T("push.bbt_title", locale), Body: T("push.bbt_body", locale),
			URL: "/" + locale + "/fertility/bbt"}
	}
	title := T("push.reminder_title", locale)
	if cat == notifications.Appointments {
		title = T("push.appointment_title", locale)
	}
	body := r.Title
	if r.Subtitle.Valid && r.Subtitle.String != "" {
		body += " · " + r.Subtitle.String
	}
	return notifications.Message{Category: cat, Title: title, Body: body, URL: "/" + locale + "/reminders"}
}
