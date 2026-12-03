package cityservices

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/catalog"
	"github.com/ritme/backend-go/internal/content"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Handlers serve /api/v1/city-services/* (localized). The bookings routes are auth:api and every booking query is
// scoped to the caller; options / listings / listing / slots are public since CB-DIR-02 (directory_handlers.go).
type Handlers struct {
	store    *Store
	notifier BookingNotifier
	appURL   string
	clock    clock.Clock
	logger   *slog.Logger
	catalog  *catalog.Reader // CB-DIR-02: dir_amenities / dir_age_ranges (WithCatalog), nil = none
}

// NewHandlers wires the handlers; notifier may be nil (fake), clock nil (real).
func NewHandlers(store *Store, notifier BookingNotifier, appURL string, base clock.Clock, logger *slog.Logger) *Handlers {
	if base == nil {
		base = clock.Real{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	if notifier == nil {
		notifier = FakeNotifier{Logger: logger}
	}
	return &Handlers{store: store, notifier: notifier, appURL: appURL, clock: base, logger: logger}
}

// TooManyReads is the localized 429 of the public directory reads' IP throttle (CB-DIR-13): the controller envelope
// {success:false, message, error_code:"too_many_requests", retry_after} plus the Retry-After / X-RateLimit-* headers.
func TooManyReads(locale string, retryAfter int, headers map[string]string) *httpx.FailError {
	e := httpx.Fail(fiber.StatusTooManyRequests, msg("too_many_reads", locale),
		"error_code", "too_many_requests", "retry_after", retryAfter)
	for k, v := range headers {
		e = e.WithHeader(k, v)
	}
	return e
}

func (h *Handlers) user(c fiber.Ctx) (uint64, error) {
	id, ok := auth.CurrentUserID(c)
	if !ok {
		return 0, &auth.UnauthenticatedError{Code: auth.CodeUnauthenticated}
	}
	return id, nil
}

func (h *Handlers) now(c fiber.Ctx) time.Time {
	return clock.FromContext(c, h.clock).Now().In(civildate.Tehran).Truncate(time.Second)
}

func (h *Handlers) labeler(c fiber.Ctx) Labeler {
	return Labeler{Locale: i18n.ResolveLocale(c, ""), Default: i18n.LanguagesOf(c).DefaultCode(), AppURL: h.appURL, URL: content.PublicURL,
		Now: h.now(c)} // CB-DIR-03
}

func notFound(c fiber.Ctx) error {
	return httpx.Fail(fiber.StatusNotFound, msg("not_found", i18n.Locale(c)))
}

func fieldFail(c fiber.Ctx, field, text string) error {
	return httpx.Fail(fiber.StatusUnprocessableEntity, msg("validation_failed", i18n.Locale(c)), "errors", jsonx.Obj(field, []string{text}))
}

func parseID(s string) (uint64, bool) {
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil && n > 0 && len(s) < 20
}

// persian digits → ASCII, then separators out; the phone is validated on the normalised value.
var digitFold = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	" ", "", "-", "", "(", "", ")", "")
