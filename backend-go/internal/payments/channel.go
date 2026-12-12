package payments

import (
	"context"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/platform/httpx"
)

// A payment channel is where the client was installed from: the web app and direct downloads send none, a store
// build of the Android app sends its store's id ("bazaar", "myket", …). PAYMENT_CHANNELS maps a channel to the
// provider that store requires. A channel that is not mapped is unavailable: a store build never pays through the
// default gateway, even when its server has not been told about that store yet.
//
// Adding a store later is a new Provider (when the store has its own payment service), one line in
// PAYMENT_CHANNELS and a build of the app with that channel — no domain code changes.

// ChannelPattern is the shape of a channel id.
var ChannelPattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// NormalizeChannel lower-cases and trims a client-sent channel; anything malformed is "" (the default channel).
func NormalizeChannel(raw string) string {
	ch := strings.ToLower(strings.TrimSpace(raw))
	if !ChannelPattern.MatchString(ch) {
		return ""
	}
	return ch
}

type channelKey struct{}

// WithChannel returns ctx carrying the request's payment channel.
func WithChannel(ctx context.Context, channel string) context.Context {
	return context.WithValue(ctx, channelKey{}, NormalizeChannel(channel))
}

// ChannelFrom is the payment channel of ctx ("" = default).
func ChannelFrom(ctx context.Context) string {
	ch, _ := ctx.Value(channelKey{}).(string)
	return ch
}

// Set is every configured Gateway: the default one and the ones the channels use. Checkout picks by channel (For),
// settlement by the provider name stored on the invoice (Named), so a payment is always verified by the provider
// that created it, whatever the default is today.
type Set struct {
	def      string
	byName   map[string]*Gateway
	channels map[string]string // channel → provider name
}

// NewSet builds the default provider and every provider PAYMENT_CHANNELS names. A provider that cannot be built
// (missing keys) is left out: its channel then answers 503 instead of falling back to another gateway.
func NewSet(d Deps) *Set {
	s := &Set{def: defaultProvider(d), byName: map[string]*Gateway{}, channels: map[string]string{}}
	if g := build(d, s.def); g != nil {
		s.byName[s.def] = g
	}
	for channel, provider := range d.Config.Channels {
		s.channels[channel] = provider
		if _, ok := s.byName[provider]; ok {
			continue
		}
		if g := build(d, provider); g != nil {
			s.byName[provider] = g
		}
	}
	return s
}

// For returns the gateway of a payment channel, nil when it is unavailable. Only the default channel ("") uses the
// default provider; a named channel uses the provider it is mapped to or nothing.
func (s *Set) For(channel string) *Gateway {
	if s == nil {
		return nil
	}
	if provider, ok := s.channels[channel]; ok {
		return s.byName[provider]
	}
	if channel != "" {
		return nil
	}
	return s.byName[s.def]
}

// Named returns the gateway of a provider id, nil when that provider is not configured.
func (s *Set) Named(name string) *Gateway {
	if s == nil {
		return nil
	}
	return s.byName[name]
}

// Default is the gateway of the default channel (PAYMENT_PROVIDER), nil when there is none.
func (s *Set) Default() *Gateway { return s.For("") }

// Empty reports whether no provider is configured at all.
func (s *Set) Empty() bool { return s == nil || len(s.byName) == 0 }

// Launch is GET /api/v1/payments/{provider}/launch for the providers whose payment starts in the app (see
// Gateway.Launch).
func (s *Set) Launch(c fiber.Ctx) error {
	g := s.Named(c.Params("provider"))
	if g == nil {
		return httpx.NotFound()
	}
	return g.Launch(c)
}

// Return is GET|POST /api/v1/payments/{provider}/return for every configured provider (see Gateway.Return).
func (s *Set) Return(c fiber.Ctx) error {
	g := s.Named(c.Params("provider"))
	if g == nil {
		return httpx.NotFound()
	}
	return g.Return(c)
}
