package notifications

import (
	"time"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// Reasons a push is held back.
const (
	ReasonCategoryOff = "category_off"
	ReasonQuietHours  = "quiet_hours"
	ReasonWeeklyCap   = "weekly_cap"
)

// weeklyCapped are categories sent at most once per 7 days (board: «حداکثر هفته‌ای ۱ بار»).
var weeklyCapped = map[Category]bool{Articles: true}

// Decision is a sender's verdict for one push.
type Decision struct {
	Send   bool
	Reason string // empty when Send
	// DeferUntil is when a held push may go instead (quiet hours / weekly cap); zero = drop it.
	DeferUntil time.Time
}

// minuteOfDay is t's wall-clock minute in loc.
func minuteOfDay(t time.Time, loc *time.Location) int {
	t = t.In(loc)
	return t.Hour()*60 + t.Minute()
}

// InQuietHours reports whether now falls in the window [start, end) on the user's clock (p.Location()). start > end
// wraps midnight; start == end is an empty window (nothing is silenced).
func (p Preferences) InQuietHours(now time.Time) bool {
	if !p.QuietEnabled || p.QuietStart == p.QuietEnd {
		return false
	}
	m := minuteOfDay(now, p.Location())
	if p.QuietStart < p.QuietEnd {
		return m >= p.QuietStart && m < p.QuietEnd
	}
	return m >= p.QuietStart || m < p.QuietEnd
}

// QuietEndsAt is the first moment after now at which the quiet window is over (only meaningful inside it), on the
// user's clock: the end time today, else tomorrow (WallTime: an end inside a skipped DST hour is the transition).
func (p Preferences) QuietEndsAt(now time.Time) time.Time {
	loc := p.Location()
	day := civildate.FromTime(now.In(loc))
	end := WallTime(day, p.QuietEnd, loc)
	if !end.After(now) {
		end = WallTime(day.AddDays(1), p.QuietEnd, loc)
	}
	return end
}

// ignoresQuietHours are categories quiet hours never hold back (user decision 2026-12-03, BE10-2): a medication
// dose goes out at the time the user chose for it, on every channel (Web Push, /care/upcoming for the shell and
// native poll, reminder SMS), even at 23:30 inside the default 23:00–08:00 window.
var ignoresQuietHours = map[Category]bool{Medications: true}

// IgnoresQuietHours reports whether c is sent inside quiet hours (see ignoresQuietHours).
func IgnoresQuietHours(c Category) bool { return ignoresQuietHours[c] }

// Decide is the gate every push / web-push sender calls: the category must be on, capped categories go out at most
// weekly and, except for the categories in ignoresQuietHours (medications), now must be outside quiet hours.
// lastSent is the previous push of the same category (zero = never).
//
// A held push carries DeferUntil (quiet hours: the window's end; weekly cap: a week after lastSent); whether it is
// then sent late or dropped is each sender's choice, per category:
//   - medications: never held by quiet hours — sent at the dose time (care/push.go, care upcoming, remindersms);
//   - appointments: a reminder inside quiet hours is dropped (care/push.go, care upcoming, remindersms);
//   - the reminder feed (cycle, daily log, pill, vitals, to-do, custom: feed.go / care/scheduled.go) and inbox
//     pushes (DecideNotice) are deferred to DeferUntil;
//   - learning SMS (learning/dispatch.go) is deferred to DeferUntil.
func Decide(p Preferences, c Category, now, lastSent time.Time) Decision {
	if !p.Enabled(c) {
		return Decision{Reason: ReasonCategoryOff}
	}
	if weeklyCapped[c] && !lastSent.IsZero() {
		if next := lastSent.Add(7 * 24 * time.Hour); now.Before(next) {
			return Decision{Reason: ReasonWeeklyCap, DeferUntil: next}
		}
	}
	if !ignoresQuietHours[c] && p.InQuietHours(now) {
		return Decision{Reason: ReasonQuietHours, DeferUntil: p.QuietEndsAt(now)}
	}
	return Decision{Send: true}
}

// DecideSMS is the gate of a reminder SMS (internal/remindersms) of reminder category c (medications /
// appointments): the SMS switches (Preferences.SMSEnabled) — not the push switch of c, the SMS section of the settings
// is its own choice — then quiet hours as for the push (medications ignore them, BE10-2).
func DecideSMS(p Preferences, c Category, now time.Time) Decision {
	if !p.SMSEnabled(c) {
		return Decision{Reason: ReasonCategoryOff}
	}
	if !ignoresQuietHours[c] && p.InQuietHours(now) {
		return Decision{Reason: ReasonQuietHours, DeferUntil: p.QuietEndsAt(now)}
	}
	return Decision{Send: true}
}

// Message is what a sender wants to say; Title/Body may carry health data («پریودت ۲ روز دیگر است»).
type Message struct {
	Category Category
	Title    string
	Body     string
	URL      string // in-app path opened on tap; not shown on the lock screen
}

// Push is what actually leaves the server.
type Push struct {
	Title string
	Body  string
	URL   string
}

// Render applies «متن خنثی»: with NeutralCopy on, title and body are replaced by a generic line that says nothing
// about the user's health (lock-screen privacy). The deep link stays so a tap still lands on the right screen.
func Render(p Preferences, m Message, locale string) Push {
	if !p.NeutralCopy {
		return Push{Title: m.Title, Body: m.Body, URL: m.URL}
	}
	return Push{Title: T("push.neutral_title", locale), Body: T("push.neutral_body", locale), URL: m.URL}
}

// Discreet is the CB-PRIV-01 «اعلان‌های محرمانه» flag (discreet_notifications). It is the same stored preference as
// B-N1-11's «متن خنثی» (NeutralCopy) — one switch, shown on both the notification and the privacy screens — and it
// covers every channel that can reach a lock screen: push and web push (Render) and SMS (SMSTemplate).
func (p Preferences) Discreet() bool { return p.NeutralCopy }

// SMSTemplate picks the gateway (Kavenegar lookup) template of a templated SMS whose wording lives at the gateway:
// with the discreet flag on (Preferences.Discreet / Discreet), the deployment's neutral variant; off, the regular
// template. ok is false when the flag is on and no neutral variant is configured: the sender must then NOT send
// (no silent fallback to the regular wording).
func SMSTemplate(discreet bool, template, neutral string) (string, bool) {
	if !discreet {
		return template, true
	}
	return neutral, neutral != ""
}

// noticeCategories maps an inbox row's kind (user_notifications.type) to the switch that silences its push. Kinds
// that are not listed have no switch of their own: only quiet hours hold them back.
var noticeCategories = map[string]Category{
	"companion": Companion,
	"family":    Companion,
	"learning":  Learning,
}

// DecideNotice is Decide for the push of an inbox row of kind typ: its category must be on (when it has one) and
// now must be outside quiet hours (deferred to the window's end). The inbox row itself is written either way.
func DecideNotice(p Preferences, typ string, now time.Time) Decision {
	if c, ok := noticeCategories[typ]; ok {
		return Decide(p, c, now, time.Time{})
	}
	if p.InQuietHours(now) {
		return Decision{Reason: ReasonQuietHours, DeferUntil: p.QuietEndsAt(now)}
	}
	return Decision{Send: true}
}

// RenderNotice is Render for an inbox row: with «متن خنثی» on — or when the row has no title in any language — the
// push only says that there is something new in the app; the inbox shows the real text after the tap.
func RenderNotice(p Preferences, m Message, locale string) Push {
	if !p.NeutralCopy && m.Title != "" {
		return Push{Title: m.Title, Body: m.Body, URL: m.URL}
	}
	return Push{Title: T("push.notice_title", locale), Body: T("push.notice_body", locale), URL: m.URL}
}
