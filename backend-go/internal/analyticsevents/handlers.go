package analyticsevents

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/consent"
	"github.com/ritme/backend-go/internal/i18n"
	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/httpx"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Handlers serve POST /analytics/events (auth:api, per-user throttled).
type Handlers struct {
	store    *Store
	consents *consent.Service
	clock    clock.Clock
}

// NewHandlers wires the handlers.
func NewHandlers(store *Store, consents *consent.Service, base clock.Clock) *Handlers {
	if base == nil {
		base = clock.Real{}
	}
	return &Handlers{store: store, consents: consents, clock: base}
}

// The refusal copy is data: lang/<code>/analytics.json (English fallback), as in platform/idempotency.
//
//go:embed lang/*/*.json
var langFS embed.FS

var translator = sync.OnceValue(func() *lang.Translator {
	sub, err := fs.Sub(langFS, "lang")
	if err != nil {
		panic(err)
	}
	tr, err := lang.New(sub, lang.FallbackLocale)
	if err != nil {
		panic(err) // embedded files are checked by the package tests
	}
	return tr
})

func msg(locale, code string) string { return translator().Trans("analytics."+code, nil, locale) }

// Ingest is POST /analytics/events {events:[{name, props?, occurred_at?}]} → {accepted, tracking}. 422 on any unknown
// name/prop (the whole batch is refused, nothing is stored). A user without the `anonymous_stats` consent gets
// {accepted:0, tracking:false} (200): nothing is stored and the client stops sending.
func (h *Handlers) Ingest(c fiber.Ctx) error {
	uid, ok := auth.CurrentUserID(c)
	if !ok {
		return &auth.UnauthenticatedError{Code: auth.CodeUnauthenticated}
	}
	locale := i18n.Locale(c)
	body := c.Body()
	if len(body) > MaxBodyBytes {
		return httpx.Fail(fiber.StatusRequestEntityTooLarge, msg(locale, "failed"))
	}
	now := clock.FromContext(c, h.clock).Now().In(civildate.Tehran)
	evs, probs := Parse(body, now)
	if len(probs) > 0 {
		ve := httpx.NewValidationError()
		for _, p := range probs {
			ve.Add(p.Field, msg(locale, p.Code))
		}
		return ve
	}
	st, err := h.consents.Get(c, uid, consent.AnonymousStats)
	if err != nil {
		return err
	}
	if !st.Valid() {
		return httpx.OK(c, jsonx.Obj("accepted", 0, "tracking", false))
	}
	if err := h.store.Insert(c, uid, evs, now); err != nil {
		return err
	}
	return httpx.OK(c, jsonx.Obj("accepted", len(evs), "tracking", true))
}
