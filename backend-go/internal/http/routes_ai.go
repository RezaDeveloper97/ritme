package http

import (
	"context"
	"sync"
	"time"

	"github.com/ritme/backend-go/internal/ai"
	"github.com/ritme/backend-go/internal/ai/access"
	"github.com/ritme/backend-go/internal/ai/credits"
	"github.com/ritme/backend-go/internal/ai/usage"
	"github.com/ritme/backend-go/internal/assistant"
	"github.com/ritme/backend-go/internal/consent"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/clock"
	"github.com/ritme/backend-go/internal/platform/ratelimit"
)

// aiPlatform is the AI adapter platform a feature route needs (B-N6-05): the client for the configured provider
// with the durable usage + cost log and the global + per-user daily cost caps, and the gate (throttles, consent,
// caps, concurrency, the subscription + reserve-first credits of goose 00125) its routes pass first. The model of each
// feature comes from the admin catalogue (credits.Catalog is the client's ai.Router). Features: guard.Chain(ai.Feature…) after auth, then the handler calls client.* with c.Context().
type aiPlatform struct {
	client  *ai.Client
	budget  *usage.Budget
	guard   *access.Guard
	credits *credits.Service
	catalog *credits.Catalog
}

func newAIPlatform(d *Deps, rejects map[ai.Feature]ratelimit.Reject) aiPlatform {
	catalog, creditSvc := credits.NewCatalog(d.DB), credits.NewService(d.DB)
	budget := usage.NewBudget(d.DB, d.Config.AI.DailyCostCapUSD, clock.Real{}, d.Logger).WithUserCap(d.Config.AI.UserDailyCostCapUSD)
	client := ai.New(ai.Deps{App: d.Config.App, Config: d.Config.AI, Logger: d.Logger,
		Recorder: usage.NewRecorder(d.DB, clock.Real{}, d.Logger), Limiter: budget, Router: catalog})
	var limiter *ratelimit.Limiter
	if d.Cache != nil {
		limiter = ratelimit.New(d.Cache, clock.Real{})
	}
	guard := access.NewGuard(access.Options{Client: client, Consents: consent.NewService(d.DB), Budget: budget,
		Credits: creditSvc, Catalog: catalog, Limiter: limiter, Throttled: rejects, Logger: d.Logger,
		Inflight: aiInflightOf(d)})
	return aiPlatform{client: client, budget: budget, guard: guard, credits: creditSvc, catalog: catalog}
}

// aiInflight holds the one per-user AI concurrency counter of each Deps (one per process in production), so every
// route file's guard shares it and access.MaxConcurrentPerUser holds across all AI routes (BE06-4).
var aiInflight sync.Map // *Deps → *access.Inflight

func aiInflightOf(d *Deps) *access.Inflight {
	v, _ := aiInflight.LoadOrStore(d, access.NewInflight(access.MaxConcurrentPerUser))
	return v.(*access.Inflight) //nolint:forcetypeassert // only *access.Inflight is stored
}

// assistantQuota is the assistant hub's `quota`: what the user can still spend on a message.
func assistantQuota(p aiPlatform) assistant.Quota {
	return func(ctx context.Context, userID uint64, now time.Time) (assistant.QuotaState, error) {
		b, err := p.credits.Balance(ctx, userID, now.In(civildate.Tehran).Truncate(time.Second))
		if err != nil {
			return assistant.QuotaState{}, err
		}
		// The same slot check as the gate: a switched-off or model-less assistant is not allowed (403 on send).
		f, usable, err := p.catalog.Runnable(ctx, ai.FeatureAssistant, p.client.External())
		if err != nil {
			return assistant.QuotaState{}, err
		}
		var cost uint32 = 1
		if f.Key != "" {
			cost = f.Cost
		}
		return assistant.QuotaState{Allowed: usable && b.Active && b.Spendable() >= cost, Limit: b.PlanTotal,
			Used: b.PlanTotal - b.PlanRemaining, Remaining: b.Spendable()}, nil
	}
}
