package telemed

import (
	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/i18n"
)

// VisitsAvailable switches online doctor visits on: booking (slots, quote, hold, payment verify, reschedule) and the
// consultation itself (chat, video link). It is off for now (user decision 2026-12-03: «ویزیت آنلاین رو فعلاً لغو کن،
// ویزیت آنلاین و بازپرداخت نداریم»). While off, routes_telemed.go mounts VisitsClosed on those routes and the web app
// hides every entry point (frontend `DOCTOR_VISITS_AVAILABLE`). The doctor directory (list, filters, profile, reviews),
// the user's existing bookings (list, detail, consent revoke, prescription) and the tables stay. To switch it back on,
// set both constants to true together, put the web entry points' autopilot entries back, and decide the late-payment
// refund path in Verify first (Ritme has no refunds).
const VisitsAvailable = false

// ErrorCodeVisitsUnavailable is the error_code of the 403 the closed visit routes answer.
const ErrorCodeVisitsUnavailable = "visits_unavailable"

// VisitsClosed answers a booking / consultation route while VisitsAvailable is off: 403 visits_unavailable (never
// 401), nothing read or written. Mount it after the auth guard so an anonymous call is still the 401.
func VisitsClosed(c fiber.Ctx) error {
	return coded(fiber.StatusForbidden, "visits_unavailable", ErrorCodeVisitsUnavailable, i18n.Locale(c))
}
