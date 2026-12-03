package care

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ritme/backend-go/internal/care/store"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// The in-app inbox (user_notifications, the bell) by Web Push: every row a domain writes there — companion and
// family notices, an opened course, the message engine's push slot, postpartum visits — also reaches the browsers
// the user subscribed. The writers stay unaware of push: the sender polls the rows whose pushed_at is NULL (goose
// 00123) and claims each one before it sends, so the API and the worker never announce a row twice.
//
// A row is announced once, when it is new, unread, its category is on (notifications.DecideNotice) and the user
// has a subscription. Inside quiet hours (on the user's stored zone) it waits for the end of the window; everything else is claimed and stays
// silent. «متن خنثی» replaces the text with «اعلان تازه» (notifications.RenderNotice).

const (
	// NoticeLookback is how old an inbox row may be and still be pushed: long enough to outlast a night of quiet
	// hours, short enough that a restart or a late subscription does not announce stale news.
	NoticeLookback = 12 * time.Hour
	// noticeBatch is the page size of one TickNotices read.
	noticeBatch = 200
	// noticeFallbackPath is opened by a tap when the row has no in-app path of its own (the home, with the bell).
	noticeFallbackPath = "/home"
)

// noticeText picks the text of a {lang: text} JSON column for locale: that language, else the default language def
// (the languages table, never a list in code), else the first language in code order. A bare JSON string is taken as
// is; anything else is "".
func noticeText(raw json.RawMessage, locale, def string) string {
	var byLang map[string]string
	if json.Unmarshal(raw, &byLang) != nil {
		var s string
		_ = json.Unmarshal(raw, &s)
		return strings.TrimSpace(s)
	}
	for _, code := range []string{locale, def} {
		if s := strings.TrimSpace(byLang[code]); s != "" {
			return s
		}
	}
	codes := make([]string, 0, len(byLang))
	for code := range byLang {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	for _, code := range codes {
		if s := strings.TrimSpace(byLang[code]); s != "" {
			return s
		}
	}
	return ""
}

// noticeURL is the page a tap opens: the row's in-app path under the subscription's language. Anything that is
// not a plain in-app path ("/x", never "//host" or a scheme) falls back to the home.
func noticeURL(action sql.NullString, locale string) string {
	path := noticeFallbackPath
	if a := action.String; action.Valid && strings.HasPrefix(a, "/") && !strings.HasPrefix(a, "//") && !strings.ContainsAny(a, "\\\r\n") {
		path = a
	}
	return "/" + locale + path
}

// noticeMessage is noticeMessageIn with the bootstrap default language, for a caller that has no languages registry
// at hand (the native poll; it should pass the request's default through noticeMessageIn).
func noticeMessage(row store.ListUnpushedNotificationsRow, locale string) notifications.Message {
	return noticeMessageIn(row, locale, i18n.Bootstrap.DefaultCode())
}

// noticeMessageIn is what the push of row says in locale (def = the default language), before RenderNotice.
func noticeMessageIn(row store.ListUnpushedNotificationsRow, locale, def string) notifications.Message {
	m := notifications.Message{Title: noticeText(row.Title, locale, def), URL: noticeURL(row.ActionUrl, locale)}
	if row.Body.Valid {
		m.Body = noticeText(row.Body.V, locale, def)
	}
	return m
}

// TickNotices pushes the inbox rows that are not handled yet and returns how many went out. A row no browser
// accepted because of a passing failure is released (pushed_at = the retry marker), so any process — after a restart
// too — tries it again on a later tick, at most PushAttempts tries inside NoticeLookback (push_retry.go). Safe for
// concurrent use.
func (p *Pusher) TickNotices(ctx context.Context, now time.Time) (int, error) {
	now = now.In(civildate.Tehran)
	users := map[uint64]*noticeUser{}
	sent := 0
	var after uint64
	for {
		rows, err := p.q.ListUnpushedNotifications(ctx, store.ListUnpushedNotificationsParams{
			ReleasedBefore: sql.NullTime{Time: releasedBefore(), Valid: true}, AfterID: after, Limit: noticeBatch,
		})
		if err != nil {
			return sent, fmt.Errorf("care: unpushed notifications: %w", err)
		}
		for _, row := range rows {
			after = row.ID
			var u *noticeUser
			// Stale, already seen in the app, or nowhere to send: handled without a push.
			silent := !row.CreatedAt.Valid || now.Sub(row.CreatedAt.Time) > NoticeLookback || row.ReadAt.Valid
			if !silent {
				if u, err = p.noticeUser(ctx, users, row.UserID, false); err != nil {
					return sent, err
				}
				silent = len(u.subs) == 0
			}
			if !silent {
				if u, err = p.noticeUser(ctx, users, row.UserID, true); err != nil {
					return sent, err
				}
				if d := notifications.DecideNotice(u.prefs, row.Type, now); !d.Send {
					if d.Reason == notifications.ReasonQuietHours {
						continue // not claimed: a later tick sends it when the window is over
					}
					silent = true
				}
			}
			tries, n := 0, int64(0)
			if row.PushedAt.Valid { // released after a passing failure: take it again (compare-and-set)
				var ok bool
				if tries, ok = releasedTries(row.PushedAt.Time); !ok {
					continue
				}
				n, err = p.q.ReclaimNotificationPush(ctx, store.ReclaimNotificationPushParams{
					Now: sql.NullTime{Time: now, Valid: true}, ID: row.ID, ReleasedAt: row.PushedAt,
				})
			} else {
				n, err = p.q.ClaimNotificationPush(ctx, store.ClaimNotificationPushParams{
					Now: sql.NullTime{Time: now, Valid: true}, ID: row.ID,
				})
			}
			if err != nil {
				return sent, fmt.Errorf("care: claim notification push: %w", err)
			}
			if n == 0 || silent {
				continue
			}
			ok, err := p.pushNotice(ctx, u, row, tries)
			if err != nil {
				return sent, err
			}
			if ok {
				sent++
			}
		}
		if len(rows) < noticeBatch {
			return sent, nil
		}
	}
}

// noticeUser is what one TickNotices reads once per user: her browsers and, when withPrefs, her settings on her
// stored zone (quiet hours on her clock, T-M12-21c).
type noticeUser struct {
	subs     []store.PushSubscription
	prefs    notifications.Preferences
	hasPrefs bool
}

func (p *Pusher) noticeUser(ctx context.Context, users map[uint64]*noticeUser, userID uint64, withPrefs bool) (*noticeUser, error) {
	u := users[userID]
	if u == nil {
		u = &noticeUser{}
		var err error
		if u.subs, err = p.q.ListPushSubscriptions(ctx, userID); err != nil {
			return nil, fmt.Errorf("care: push subscriptions: %w", err)
		}
		users[userID] = u
	}
	if withPrefs && !u.hasPrefs {
		prefs, err := notifications.Load(ctx, p.prefs, userID)
		if err != nil {
			return nil, err
		}
		loc, err := p.zones.For(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("care: notice zone: %w", err)
		}
		u.prefs, u.hasPrefs = prefs.InZone(loc), true
	}
	return u, nil
}

// pushNotice sends the claimed row (tries = its earlier failed tries, by any process) and reports whether a browser
// accepted it.
func (p *Pusher) pushNotice(ctx context.Context, u *noticeUser, row store.ListUnpushedNotificationsRow, tries int) (bool, error) {
	def := ""
	if p.langs != nil {
		def = p.langs.DefaultCode(ctx)
	}
	res, err := p.deliver(ctx, &u.subs, fmt.Sprintf("n:%d", row.ID), func(locale string) notifications.Push {
		return notifications.RenderNotice(u.prefs, noticeMessageIn(row, locale, def), locale)
	})
	if err != nil {
		return false, err
	}
	if res == retryLater && tries+1 < PushAttempts { // a passing failure: give it back for a later tick
		if err := p.q.ReleaseNotificationPush(ctx, store.ReleaseNotificationPushParams{
			ReleasedAt: sql.NullTime{Time: releasedAt(tries + 1), Valid: true}, ID: row.ID,
		}); err != nil {
			return false, fmt.Errorf("care: release notification push: %w", err)
		}
	}
	return res == delivered, nil
}
