package http

import (
	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/consent"
	"github.com/ritme/backend-go/internal/i18n"
	i18nstore "github.com/ritme/backend-go/internal/i18n/store"
	"github.com/ritme/backend-go/internal/platform/clock"
)

// Versioned consents (B-N6-05, internal/consent): every consent with its text in force, one consent, accept a
// version / withdraw. Go only — no Laravel route. auth:api, localized; writes are per-user throttled.
// The B-N1-12 toggles (GET/PUT /profile/consents) keep their routes; B-N6-05b made them version-aware (an AI grant
// names the version shown, `granted` only for the version in force).
func init() {
	Register("consent", func(r fiber.Router, d *Deps) {
		guard := auth.MustGuard(r, d.Config, d.DB, d.Logger).RequireUser
		locale := i18n.Middleware(i18n.NewRegistry(i18nstore.New(d.DB), d.Cache, d.Logger))
		h := consent.NewHandlers(consent.NewService(d.DB), clock.Real{})
		r.Get("/api/v1/consents", locale, guard, h.List)
		// T-M10-23 (D-174): the consent ledger — mandatory consents still to accept (one-time sheet, H-18) and the
		// user's own events. Static paths before /consents/:code.
		r.Get("/api/v1/consents/pending", locale, guard, h.Pending)
		r.Get("/api/v1/consents/history", locale, guard, h.History)
		r.Get("/api/v1/consents/:code", locale, guard, h.Show)
		r.Put("/api/v1/consents/:code", locale, guard, writeThrottle(d), h.Update)
	})
}
