package http

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/ai"
	"github.com/ritme/backend-go/internal/ai/access"
	"github.com/ritme/backend-go/internal/assistant"
	"github.com/ritme/backend-go/internal/auth"
	"github.com/ritme/backend-go/internal/catalog"
	catalogstore "github.com/ritme/backend-go/internal/catalog/store"
	"github.com/ritme/backend-go/internal/consent"
	"github.com/ritme/backend-go/internal/healthrecord"
	"github.com/ritme/backend-go/internal/i18n"
	i18nstore "github.com/ritme/backend-go/internal/i18n/store"
	"github.com/ritme/backend-go/internal/labs"
	"github.com/ritme/backend-go/internal/loss"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/ratelimit"
	"github.com/ritme/backend-go/internal/telemed"
	"github.com/ritme/backend-go/resources/translations"
)

// AI assistant clinic «کلینیک دستیار ریتمی» (bloom B-N7-06, internal/assistant, D-83), Go only — no Laravel route.
// All auth:api, localized, writes per-user throttled. POST …/messages streams SSE: PrepareMessage (validation,
// ownership, server-side emergency check → 115 card without the model) runs before the AI gate (throttles → slot on +
// running subscription + enough credits → consent ai_assistant, cost caps, concurrency → the use's credits reserved,
// docs/ai-credits.md); summaries pass the gate's Gate (subscription required, no credits spent).
func init() {
	Register("assistant", func(r fiber.Router, d *Deps) {
		box, err := loss.NewNoteBox(d.Config.PrivateNotes.Key, d.Config.PrivateNotes.PreviousKeys, d.Config.PrivateNotes.Missing(d.Config.App))
		if err != nil {
			panic(err) // config.Load already checked the key length
		}
		// B-N7-06b: bodies and summaries sealed with the PRIVATE_NOTE_KEY box; without a key (outside local / testing)
		// every assistant route answers 503 before auth (fail closed).
		guard := assistant.SealGate(box, auth.MustGuard(r, d.Config, d.DB, d.Logger).RequireUser)
		locale := i18n.Middleware(i18n.NewRegistry(i18nstore.New(d.DB), d.Cache, d.Logger))
		writes := writeThrottle(d)
		platform := newAIPlatform(d, nil)
		// The health profile shared with the model: record sections + the current pregnancy / postpartum status, the
		// last two weeks of logs and the latest lab results (internal/assistant/sources.go), symptom and marker labels
		// from the translation bundles.
		labsSvc := labs.NewService(labs.Options{
			DB: d.DB, Catalog: catalog.NewReader(catalogstore.New(d.DB), d.Cache, 0, d.Logger), Logger: d.Logger,
		})
		bundles := i18n.NewTranslationStore(translations.FS, d.Config.StoragePath)
		profile := assistant.RecordProfile(healthrecord.NewService(d.DB, nil).WithEngine(engineStates(r, d)),
			assistant.NewSources(d.DB, labsSvc, bundles))
		svc := assistant.NewService(assistant.Options{
			DB:              d.DB,
			AI:              platform.client,
			Consents:        consent.NewService(d.DB),
			Profile:         profile, // T-M9-35
			Photos:          recordShareFiles(d),
			Bookings:        telemedBookings(d, false),
			Box:             box,
			BookingNotFound: telemed.ErrBookingNotFound,
			HistoryTurns:    d.Config.AI.AssistantHistoryTurns, // T-M12-32
			Logger:          d.Logger,
		})
		h := assistant.NewHandlers(svc, assistantQuota(platform), clock.Real{})

		const p = "/api/v1/assistant"
		// The emergency path answers before the AI gate's throttles: a messages throttle of its own bounds it (B-N7-06b M2).
		chat := append([]any{guard, writes, messagesThrottle(d), h.PrepareMessage}, platform.guard.Chain(ai.FeatureAssistant)...)
		r.Get(p, locale, guard, h.Hub)
		r.Get(p+"/departments/:code", locale, guard, h.ShowDepartment)
		r.Get(p+"/profile", locale, guard, h.ShowProfile)
		r.Put(p+"/profile", locale, guard, writes, h.UpdateProfile)
		r.Post(p+"/photos", locale, guard, writes, h.StorePhoto)
		r.Get(p+"/conversations", locale, guard, h.Index)
		r.Post(p+"/conversations", locale, guard, writes, h.Store)
		r.Delete(p+"/conversations", locale, guard, writes, h.DestroyAll)
		r.Get(p+"/conversations/:id", locale, guard, h.Show)
		r.Delete(p+"/conversations/:id", locale, guard, writes, h.Destroy)
		r.Post(p+"/conversations/:id/messages", locale, append(chat, h.StreamMessage)...)
		// Summaries spend no credits but still pass the feature's throttles and need the subscription (B-N7-06b M2).
		summary := append(append([]any{guard, writes}, platform.guard.Gate(ai.FeatureAssistant)...), h.Summary)
		r.Post(p+"/conversations/:id/summary", locale, summary...)
		// «ارسال برای پزشک» is closed until a doctor side reads handoffs (BE06-5): no client can create a "sent" row.
		handoff := h.Handoff
		if !assistant.HandoffAvailable {
			handoff = assistant.HandoffClosed
		}
		r.Post(p+"/conversations/:id/handoff", locale, guard, writes, handoff)
	})
}

// assistantMessagesMax: every assistant message per user and minute, emergency ones included (B-N7-06b M2) — the
// emergency path answers before the AI gate's throttles.
const assistantMessagesMax = 20

func messagesThrottle(d *Deps) fiber.Handler {
	if d.Cache == nil {
		return func(c fiber.Ctx) error { return c.Next() }
	}
	return ratelimit.New(d.Cache, clock.Real{}).
		NamedWith("assistant-messages", assistantMessagesMax, time.Minute, auth.ThrottleIdentity, access.Throttled)
}
