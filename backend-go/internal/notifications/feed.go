package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// The reminder feed (M13 BE07-5, BE10-4, BE10-5, FE15B-5): one delivery path for every reminder that is not a
// medication dose or a care appointment — vitals plan items, the cycle reminders (before period, PMS, fertile window,
// daily pill), to-do reminders and the legacy custom / doctor reminders. Each owner package implements Source; the care
// package (internal/care/scheduled.go) pushes what the sources list by Web Push and lists it in GET /care/upcoming,
// which the Android shell and the native poll arm as local alarms.
//
// Unlike medication doses (dropped inside quiet hours, a pending product decision), a feed reminder inside quiet
// hours is deferred to the window's end, as Decide says and as inbox pushes behave (DecideNotice).

// Scheduled is one reminder of a Source at the moment it fires.
type Scheduled struct {
	UserID uint64
	// Kind is the GET /care/upcoming `kind` ("vitals", "cycle", "todo", "reminder").
	Kind string
	// Ref identifies the occurrence inside its kind ("<row id>:<Y-m-d>:<HH:MM>", "before_period:<Y-m-d>"): with
	// UserID and Kind it is the stable key the sender claims once.
	Ref string
	// RefID is the row behind it (0 = none, e.g. a cycle reminder).
	RefID uint64
	// Day and Slot are the planned wall-clock day and time on the user's clock.
	Day  civildate.Date
	Slot string
	// At is when it fires: the planned instant, or the end of quiet hours when that falls inside them (Fire).
	At       time.Time
	Category Category // "" = no switch of its own: only quiet hours hold it back
	// Message is the copy before Render, in a language.
	Message func(locale string) Message
}

// Key is the occurrence's stable id "<user>:<kind>:<ref>".
func (s Scheduled) Key() string { return fmt.Sprintf("%d:%s:%s", s.UserID, s.Kind, s.Ref) }

// Source lists the feed reminders of users that fire in [from, to). users maps each user to her settings on her
// zone (Preferences.Location()); a source reads the user's planned times on that clock and keeps only the ones Fire
// lets through inside the window. A planned time may lie up to FeedLookbehind before from (a quiet-hours deferral).
type Source interface {
	Scheduled(ctx context.Context, users map[uint64]Preferences, from, to time.Time) ([]Scheduled, error)
}

// FeedLookbehind is how far before a window a planned reminder may still fire inside it: the longest quiet-hours
// deferral (a window is shorter than a day).
const FeedLookbehind = 24 * time.Hour

// Fire is when a reminder of category c planned at planned fires under p: planned itself, or the end of quiet hours
// when planned falls inside them. ok is false when the category is switched off (c == "" has no switch).
func Fire(p Preferences, c Category, planned time.Time) (time.Time, bool) {
	if c != "" && !p.Enabled(c) {
		return time.Time{}, false
	}
	if p.InQuietHours(planned) {
		return p.QuietEndsAt(planned), true
	}
	return planned, true
}

// FireIn is Fire limited to the window: ok when the reminder fires in [from, to).
func FireIn(p Preferences, c Category, planned, from, to time.Time) (time.Time, bool) {
	at, ok := Fire(p, c, planned)
	if !ok || at.Before(from) || !at.Before(to) {
		return time.Time{}, false
	}
	return at, true
}

// FeedDays are the user-local days whose planned times can fire in [from, to) on p's clock (FeedLookbehind included).
func FeedDays(p Preferences, from, to time.Time) []civildate.Date {
	loc := p.Location()
	first, last := civildate.FromTime(from.Add(-FeedLookbehind).In(loc)), civildate.FromTime(to.In(loc))
	var out []civildate.Date
	for d := first; !d.After(last); d = d.AddDays(1) {
		out = append(out, d)
	}
	return out
}
