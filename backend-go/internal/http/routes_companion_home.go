package http

import (
	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/catalog"
	catalogstore "github.com/ritme/backend-go/internal/catalog/store"
	"github.com/ritme/backend-go/internal/children"
	companionhome "github.com/ritme/backend-go/internal/companion/home"
	"github.com/ritme/backend-go/internal/companion/shared"
	"github.com/ritme/backend-go/internal/i18n"
	i18nstore "github.com/ritme/backend-go/internal/i18n/store"
	"github.com/ritme/backend-go/internal/platform/clock"
)

// Companion panel home (bloom B-N4-03, D-49), Go only. auth:api, localized by Accept-Language, read-only. A male
// (companion) account's home: per active link the granted, audited section views, phase tips (message_contents
// group companion_tip), reading and the shared child card; GET /companion/articles is his phase-aware blog
// (articles.audience = companion); 403 not_companion_account for a woman's account.
func init() {
	Register("companion_home", func(r fiber.Router, d *Deps) {
		guard := auth.MustGuard(r, d.Config, d.DB, d.Logger).RequireUser
		locale := i18n.Middleware(i18n.NewRegistry(i18nstore.New(d.DB), d.Cache, d.Logger))
		reader := shared.NewReader(d.DB).WithEngine(engineStates(r, d))
		h := companionhome.NewHandlers(d.DB, clock.Real{}, companionhome.Options{
			Reader:   reader,
			Forecast: reader, // GET /companion/calendar: her likely period days, only with her consent
			AppURL:   d.Config.App.URL,
			Logger:   d.Logger,
			// shared children card (bloom B-N5-02)
			Children: children.NewService(d.DB, catalog.NewReader(catalogstore.New(d.DB), d.Cache, 0, d.Logger)),
		})
		r.Get("/api/v1/companion/home", locale, guard, companionReadThrottle(d), h.Show)         // CMP-L1
		r.Get("/api/v1/companion/calendar", locale, guard, companionReadThrottle(d), h.Calendar) // his calendar overlay
		r.Get("/api/v1/companion/articles", locale, guard, companionReadThrottle(d), h.Articles) // «یادگیری» blog
	})
}
