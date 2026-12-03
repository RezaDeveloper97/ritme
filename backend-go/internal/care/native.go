package care

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/care/store"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// The Android app's own notification channel (goose 00142), for phones where a push service is not an option: no
// FCM, no browser. The app makes a random secret and hands it to the web app it opens; the signed-in web app binds
// it to the account (BindDevice); from then on the app asks NativePoll every NativePollSeconds for the inbox rows
// after its cursor and the reminders of the coming hours, and shows them as Android notifications itself.
//
// The secret is the only credential of a poll, so it is 256 random bits, travels in a header and is stored as its
// sha256. What a poll returns is exactly what a Web Push of the same row would say (DecideNotice / RenderNotice:
// categories, quiet hours, «متن خنثی»), so the secret opens nothing the lock screen would not show anyway.

const (
	// NativeTokenHeader carries the device secret of a poll.
	NativeTokenHeader = "X-Device-Token" //nolint:gosec // G101: a header name, not a credential
	// NativeTokenLen is the secret's length: 32 random bytes in lower-case hex.
	NativeTokenLen = 64
	// MaxNativeDevices caps the installed apps one user binds (the oldest goes first).
	MaxNativeDevices = 10
	// nativeNoticeBatch is how many inbox rows one poll returns; the rest come with the next one.
	nativeNoticeBatch = 20
	// NativeUpcomingHours is how far ahead a poll lists reminders: the app re-arms its alarms on every poll, so two
	// days outlast a long stretch without one (battery saver, no network).
	NativeUpcomingHours = 48
	// NativeNoticeLookback is how old an inbox row may be and still be handed to a poll. Longer than the Web Push
	// sender's NoticeLookback on purpose: the server cannot reach the app, the app asks only when the phone lets it
	// run (some makers stop background work for as long as the app stays closed), so a row must survive until the
	// next time the app is opened.
	NativeNoticeLookback = 72 * time.Hour
	// The outcomes of a poll in the log line (logNativePoll).
	nativePollBound   = "bound"
	nativePollUnknown = "unknown_device"
	// ErrorCodeUnknownDevice is the 404 of a poll whose secret is bound to no account (never bound, or signed out).
	ErrorCodeUnknownDevice = "unknown_device"
)

// ValidDeviceToken reports whether s has the shape of a device secret.
func ValidDeviceToken(s string) bool {
	if len(s) != NativeTokenLen {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}

// deviceToken reads and checks the `token` field of a bind / unbind (body, else query).
func deviceToken(c fiber.Ctx, locale string) (string, error) {
	in := validation.Input(c)
	x, _ := in.Get("token")
	if x == nil {
		x, _ = validation.Query(c).Get("token")
	}
	token := phpval.ToString(x)
	if !ValidDeviceToken(token) {
		return "", fieldError(locale, "token", T("validation.device_token", locale))
	}
	return token, nil
}

// BindDevice is POST /push/native-devices {token}: this installed app now belongs to the signed-in user.
// Idempotent; an app that changes account moves to the new user and starts from her newest notification.
func (h *Handlers) BindDevice(c fiber.Ctx) error {
	userID, err := h.user(c)
	if err != nil {
		return err
	}
	locale, now := i18n.Locale(c), h.now(c)
	token, err := deviceToken(c, locale)
	if err != nil {
		return err
	}
	newest, err := h.q.NewestNotificationID(c, userID)
	if err != nil {
		return fmt.Errorf("care: newest notification: %w", err)
	}
	if err := h.q.UpsertNativeDevice(c, store.UpsertNativeDeviceParams{
		UserID: userID, TokenHash: endpointHash(token), Locale: locale,
		CursorID: uint64(max(newest, 0)), Now: sql.NullTime{Time: now, Valid: true},
	}); err != nil {
		return fmt.Errorf("care: bind native device: %w", err)
	}
	for range MaxNativeDevices { // bounded: drop the oldest ones over the cap
		n, err := h.q.CountNativeDevices(c, userID)
		if err != nil {
			return fmt.Errorf("care: count native devices: %w", err)
		}
		if n <= MaxNativeDevices {
			break
		}
		if err := h.q.DeleteOldestNativeDevice(c, userID); err != nil {
			return fmt.Errorf("care: trim native devices: %w", err)
		}
	}
	return httpx.OK(c, jsonx.Obj("bound", true), T("messages.push_subscribed", locale))
}

// UnbindDevice is DELETE /push/native-devices {token} (body or query): idempotent.
func (h *Handlers) UnbindDevice(c fiber.Ctx) error {
	userID, err := h.user(c)
	if err != nil {
		return err
	}
	locale := i18n.Locale(c)
	token, err := deviceToken(c, locale)
	if err != nil {
		return err
	}
	if _, err := h.q.DeleteNativeDevice(c, store.DeleteNativeDeviceParams{UserID: userID, TokenHash: endpointHash(token)}); err != nil {
		return fmt.Errorf("care: unbind native device: %w", err)
	}
	return httpx.OK(c, jsonx.Obj("bound", false), T("messages.push_unsubscribed", locale))
}

// NativePoll is POST /push/native/poll with the device secret in X-Device-Token and {ack} in the body: ack is the
// `cursor` of the previous answer, sent once those notifications are on the screen. The answer has the inbox rows
// after it that may be shown now (`notifications`), where to continue (`cursor`), the reminders to arm as local
// alarms (`reminders`, the items of GET /care/upcoming) and when to ask again (`next_poll_seconds`).
//
// A row is listed until the app confirms it, so a poll whose answer was lost shows nothing twice and loses nothing.
// A row inside quiet hours stops the list: it and the ones after it come when the window is over. An unknown
// secret is 404 unknown_device, never 401 (that code is the session's).
func (h *Handlers) NativePoll(c fiber.Ctx) error {
	token := c.Get(NativeTokenHeader)
	if !ValidDeviceToken(token) {
		h.logNativePoll(c, nativePollUnknown, 0)
		return unknownDevice()
	}
	dev, err := h.q.GetNativeDeviceByToken(c, endpointHash(token))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			h.logNativePoll(c, nativePollUnknown, 0)
			return unknownDevice()
		}
		return fmt.Errorf("care: native device: %w", err)
	}
	h.logNativePoll(c, nativePollBound, dev.ID)
	now := h.now(c)
	newest, err := h.q.NewestNotificationID(c, dev.UserID)
	if err != nil {
		return fmt.Errorf("care: newest notification: %w", err)
	}
	// The app may confirm only what exists: a made-up ack cannot skip rows that are not written yet.
	ack, _ := validation.Input(c).Get("ack")
	cursor := max(dev.CursorID, min(uint64(max(phpval.ToFloat(ack), 0)), uint64(max(newest, 0))))
	if err := h.q.TouchNativeDevice(c, store.TouchNativeDeviceParams{
		CursorID: cursor, Now: sql.NullTime{Time: now, Valid: true}, ID: dev.ID,
	}); err != nil {
		return fmt.Errorf("care: touch native device: %w", err)
	}

	notices, reminders := []*jsonx.OrderedMap{}, []*jsonx.OrderedMap{}
	if h.prefs != nil && h.zones != nil {
		prefs, err := notifications.Load(c, h.prefs, dev.UserID)
		if err != nil {
			return err
		}
		loc, err := h.zones.For(c, dev.UserID)
		if err != nil {
			return fmt.Errorf("care: native zone: %w", err)
		}
		prefs = prefs.InZone(loc)
		rows, err := h.q.ListNativeNotices(c, store.ListNativeNoticesParams{
			UserID: dev.UserID, AfterID: cursor, Limit: nativeNoticeBatch,
			CreatedAfter: sql.NullTime{Time: now.Add(-NativeNoticeLookback), Valid: true},
		})
		if err != nil {
			return fmt.Errorf("care: native notices: %w", err)
		}
		for _, row := range rows {
			d := notifications.DecideNotice(prefs, row.Type, now)
			if !d.Send && d.Reason == notifications.ReasonQuietHours {
				break
			}
			cursor = row.ID
			if !d.Send {
				continue // its category is off: passed over for good
			}
			p := notifications.RenderNotice(prefs, noticeMessage(store.ListUnpushedNotificationsRow(row), dev.Locale), dev.Locale)
			notices = append(notices, jsonx.Obj(
				"id", row.ID, "tag", fmt.Sprintf("n:%d", row.ID), "title", p.Title, "body", p.Body, "url", p.URL))
		}
		if reminders, err = h.upcomingItems(c, dev.UserID, dev.Locale, loc, now, NativeUpcomingHours); err != nil {
			return err
		}
	}
	return httpx.OK(c, jsonx.Obj(
		"cursor", cursor,
		"notifications", notices,
		"reminders", reminders,
		"next_poll_seconds", h.nativePollSeconds(),
		"generated_at", now.In(civildate.Tehran).Format(wallClock),
	))
}

// nativePollSeconds is the poll interval the app is told (config.Push.NativePollSeconds; 30 minutes when unset).
func (h *Handlers) nativePollSeconds() int {
	if s := h.push.NativePollSeconds; s > 0 {
		return s
	}
	return int((30 * time.Minute).Seconds())
}

// SetLogger gives the handlers a logger (slog.Default when unset).
func (h *Handlers) SetLogger(logger *slog.Logger) { h.logger = logger }

// logNativePoll writes the one line that shows a phone is still asking: the outcome and, when the secret is bound,
// the device row's id. Nothing else — never the secret, the account or what the answer carries.
func (h *Handlers) logNativePoll(c fiber.Ctx, outcome string, deviceID uint64) {
	logger := h.logger
	if logger == nil {
		logger = slog.Default()
	}
	attrs := []slog.Attr{slog.String("outcome", outcome)}
	if outcome == nativePollBound {
		attrs = append(attrs, slog.Uint64("device", deviceID))
	}
	logger.LogAttrs(c, slog.LevelInfo, "care: native poll", attrs...)
}

func unknownDevice() error {
	return httpx.Fail(fiber.StatusNotFound, "Unknown device.", "error_code", ErrorCodeUnknownDevice)
}
