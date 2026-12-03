package care

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/care/store"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Per-user row caps (security audit M3-M7 #5). Without them one account could script
// unlimited rows, and /care/today and the lists compute over all of a user's rows. The caps
// sit far above real use; the per-user write throttle (internal/http) bounds the rate.
const (
	// MaxMedications caps a user's medication reminders, active or paused (a paused one is
	// still listed and can be switched back on).
	MaxMedications = 100
	// MaxUpcomingAppointments caps the scheduled (not cancelled) appointments still ahead.
	MaxUpcomingAppointments = 100
	// MaxAppointments is the hard ceiling on all appointment rows, past visits included
	// (scheduled_at may be in the past, so the upcoming cap alone doesn't bound the table).
	MaxAppointments = 1000
)

// ErrorCodeLimitReached is the 422's error_code when a cap is hit.
const ErrorCodeLimitReached = "limit_reached"

// limitReached is the controller-style 422 {success:false, message, errors:{field:[msg]},
// error_code:"limit_reached"}; message and the field error carry the same localized line.
func limitReached(locale, key string) error {
	msg := T(key, locale)
	return httpx.Fail(fiber.StatusUnprocessableEntity, msg,
		"errors", jsonx.Obj("limit", []string{msg}), "error_code", ErrorCodeLimitReached)
}

// checkMedicationCap refuses a new medication once the user has MaxMedications.
func (h *Handlers) checkMedicationCap(c fiber.Ctx, userID uint64, locale string) error {
	return medicationCap(c, h.q, userID, locale)
}

func medicationCap(ctx context.Context, q *store.Queries, userID uint64, locale string) error {
	rows, err := q.ListMedications(ctx, userID)
	if err != nil {
		return fmt.Errorf("care: count medications: %w", err)
	}
	if len(rows) >= MaxMedications {
		return limitReached(locale, "messages.medication_limit")
	}
	return nil
}

// checkAppointmentCap refuses a new appointment once the user has MaxAppointments rows, or
// MaxUpcomingAppointments still ahead when the new one is itself ahead.
func (h *Handlers) checkAppointmentCap(c fiber.Ctx, userID uint64, at, now time.Time, locale string) error {
	return appointmentCap(c, h.q, userID, at, now, locale)
}

func appointmentCap(ctx context.Context, q *store.Queries, userID uint64, at, now time.Time, locale string) error {
	rows, err := q.ListAppointments(ctx, userID)
	if err != nil {
		return fmt.Errorf("care: count appointments: %w", err)
	}
	if len(rows) >= MaxAppointments {
		return limitReached(locale, "messages.appointment_limit")
	}
	if at.Before(now) {
		return nil
	}
	if upcomingCount(rows, now) >= MaxUpcomingAppointments {
		return limitReached(locale, "messages.appointment_limit")
	}
	return nil
}

// MaxFeedReminders caps a user's custom and doctor reminders (each type), which the reminder feed reads on every
// push tick (scheduled.go). Far above real use, like the other caps.
const MaxFeedReminders = 100

// ReminderCaps are the care row caps for the legacy /reminders write routes (BE10-9): a row created or switched to
// a care type there counts against the same caps as the care routes, so the legacy route cannot bypass them.
type ReminderCaps struct{ q *store.Queries }

// NewReminderCaps is the caps over db.
func NewReminderCaps(db store.DBTX) *ReminderCaps { return &ReminderCaps{q: store.New(db)} }

// Check refuses (422 limit_reached, the care routes' body) a new row of type typ for userID once its cap is reached;
// at is the row's scheduled_at (zero = none). Types without a cap pass.
func (c *ReminderCaps) Check(ctx context.Context, userID uint64, typ string, at, now time.Time, locale string) error {
	switch typ {
	case "medication":
		return medicationCap(ctx, c.q, userID, locale)
	case "appointment":
		if at.IsZero() {
			at = now
		}
		return appointmentCap(ctx, c.q, userID, at, now, locale)
	case "custom", "doctor":
		n, err := c.q.CountUserRemindersOfType(ctx, store.CountUserRemindersOfTypeParams{UserID: userID, Type: typ})
		if err != nil {
			return fmt.Errorf("care: count reminders: %w", err)
		}
		if n >= MaxFeedReminders {
			return limitReached(locale, "messages.reminder_limit")
		}
	}
	return nil
}

func upcomingCount(rows []store.Reminder, now time.Time) int {
	n := 0
	for _, r := range rows {
		if ParseAppointment(r).Upcoming(now) {
			n++
		}
	}
	return n
}

// ErrorCodeTooManyRequests is the error_code of the per-user write throttle's 429.
const ErrorCodeTooManyRequests = "too_many_requests"

// TooManyWrites is the per-user write throttle's 429 (internal/http writeThrottle) for the
// Go-only care / checkups / fertility writes: the controller envelope in the request language,
// {success:false, message, error_code:"too_many_requests", retry_after}, with headers (the
// Retry-After / X-RateLimit-* set). Not the framework's English "Too Many Attempts.": no
// Laravel route shares this throttle, so no golden pins it (T-M7-23).
func TooManyWrites(locale string, retryAfter int, headers map[string]string) *httpx.FailError {
	e := httpx.Fail(fiber.StatusTooManyRequests, T("messages.too_many_writes", locale),
		"error_code", ErrorCodeTooManyRequests, "retry_after", retryAfter)
	for k, v := range headers {
		e = e.WithHeader(k, v)
	}
	return e
}
