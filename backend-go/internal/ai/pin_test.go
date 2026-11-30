package ai

// The admin assistant playground's hooks: pinned routes (WithRoutes) replace the Router for one call, and the usage
// observer (WithUsageObserver) sees every metered attempt with its cost.

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingRouter struct {
	mu    sync.Mutex
	calls int
	route Route
}

func (r *countingRouter) Routes(context.Context, Feature) ([]Route, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	return []Route{r.route}, nil
}

// meteredChatter answers "hi" and reports 1000 input / 500 output tokens without naming itself (the route does).
type meteredChatter struct{ fail bool }

func (m meteredChatter) ChatStream(context.Context, ChatRequest) (<-chan ChatChunk, error) {
	if m.fail {
		return nil, ErrUpstream
	}
	ch := make(chan ChatChunk, 2)
	ch <- ChatChunk{Delta: "hi"}
	ch <- ChatChunk{Done: true, Finish: FinishStop, Usage: Usage{InputTokens: 1000, OutputTokens: 500}}
	close(ch)
	return ch, nil
}

func drainChat(t *testing.T, c *Client, ctx context.Context) {
	t.Helper()
	s, err := c.Chat(ctx, FeatureAssistantPlayground, ChatRequest{Messages: []ChatMessage{{Role: RoleUser, Text: "hello"}}})
	require.NoError(t, err)
	for range s.Events { //nolint:revive // drain
	}
	s.Wait()
}

func TestWithRoutes_PinsTheModelAndObserverSeesTheCost(t *testing.T) {
	router := &countingRouter{route: Route{Provider: ProviderGemini, Model: "slot-model", Priced: true, InputPriceMilli: 1, OutputPriceMilli: 1}}
	c := NewClientWith(Options{Provider: ProviderGemini, Router: router, Adapters: map[string]Adapter{
		ProviderGemini: {Chatter: meteredChatter{}}, ProviderArvan: {Chatter: meteredChatter{fail: true}},
	}})

	var mu sync.Mutex
	var seen []Usage
	observe := func(u Usage) { mu.Lock(); seen = append(seen, u); mu.Unlock() }
	pinned := Route{Provider: ProviderGemini, Model: "pinned-model", Priced: true, InputPriceMilli: 1000, OutputPriceMilli: 2000}
	drainChat(t, c, WithRoutes(WithUsageObserver(context.Background(), observe), []Route{pinned}))

	assert.Equal(t, 0, router.calls, "a pinned call never asks the Router")
	mu.Lock()
	require.Len(t, seen, 1)
	u := seen[0]
	mu.Unlock()
	assert.Equal(t, ProviderGemini, u.Provider)
	assert.Equal(t, "pinned-model", u.Model)
	assert.Equal(t, FeatureAssistantPlayground, u.Feature)
	assert.True(t, u.OK)
	assert.Equal(t, uint64(2000), u.CostMicros, "1000 × 1000 + 500 × 2000 milli-USD per 1M tokens = 2000 micro-USD")

	// A failed primary is observed too, then the fallback answers.
	seen = nil
	drainChat(t, c, WithRoutes(WithUsageObserver(context.Background(), observe),
		[]Route{{Provider: ProviderArvan, Model: "down"}, pinned}))
	mu.Lock()
	require.Len(t, seen, 2)
	assert.False(t, seen[0].OK)
	assert.Equal(t, "down", seen[0].Model)
	assert.Equal(t, "pinned-model", seen[1].Model)
	mu.Unlock()

	// Without a pin the Router decides.
	drainChat(t, c, context.Background())
	assert.Equal(t, 1, router.calls)

	// An empty pin pins nothing usable.
	_, err := c.Chat(WithRoutes(context.Background(), nil), FeatureAssistantPlayground,
		ChatRequest{Messages: []ChatMessage{{Role: RoleUser, Text: "hello"}}})
	assert.ErrorIs(t, err, ErrUnavailable)
}
