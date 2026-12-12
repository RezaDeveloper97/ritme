package payments

import (
	"log/slog"
	"net/http"

	"github.com/ritme/backend-go/internal/platform/cache"
	"github.com/ritme/backend-go/internal/platform/config"
)

// Deps are what the registry needs to build a provider.
type Deps struct {
	App    config.App
	Config config.Payment
	Plus   config.Plus
	Cache  *cache.Client // the fake's state (Redis)
	Logger *slog.Logger
	// FakeStore / MyketStore override the Redis stores (tests). HTTPClient overrides the gateway client (tests).
	FakeStore  FakeStore
	MyketStore MyketStore
	HTTPClient *http.Client
}

// New builds the Gateway of the default channel (PAYMENT_PROVIDER), or nil when payments are unavailable (provider
// none, or a real provider whose keys are missing — then checkout/verify answer 503 payment_unavailable). The fake
// is never built in production, whatever the config says (config.Load already refuses that combination).
// Domains that serve several channels use NewSet.
func New(d Deps) *Gateway { return build(d, defaultProvider(d)) }

func defaultProvider(d Deps) string { return config.DefaultPaymentProvider(d.Config.Provider, d.App) }

// build makes the Gateway of one provider id, nil when it is unknown or cannot run.
func build(d Deps, provider string) *Gateway {
	cfg := d.Config
	base := cfg.CallbackBaseURL
	if base == "" {
		base = d.App.URL
	}
	returns := cfg.ReturnURLs
	if len(returns) == 0 && d.Plus.CallbackURL != "" {
		returns = []string{d.Plus.CallbackURL}
	}
	client := d.HTTPClient
	if client == nil {
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = defaultTimeout
		}
		client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	var p Provider
	switch provider {
	case FakeName:
		if d.App.IsProduction() {
			d.Logger.Error("payments: the fake provider is disabled in production; payments unavailable")
			return nil
		}
		store := d.FakeStore
		if store == nil {
			if d.Cache == nil {
				d.Logger.Error("payments: the fake provider needs Redis; payments unavailable")
				return nil
			}
			store = NewRedisFakeStore(d.Cache)
		}
		p = NewFake(store, base)
	case ZarinpalName:
		if cfg.Zarinpal.MerchantID == "" {
			d.Logger.Error("payments: the zarinpal provider is selected but ZARINPAL_MERCHANT_ID is empty; payments unavailable")
			return nil
		}
		p = NewZarinpal(cfg.Zarinpal.MerchantID, cfg.Zarinpal.BaseURL, cfg.Zarinpal.Sandbox, client)
	case BazaarPayName:
		destination := cfg.BazaarPay.Destination
		if destination == "" && !d.App.IsProduction() {
			destination = BazaarPayTestDestination // Bazaar's token-less test merchant
		}
		if destination == "" {
			d.Logger.Error("payments: the bazaarpay provider is selected but BAZAARPAY_DESTINATION is empty; its channel is unavailable")
			return nil
		}
		p = NewBazaarPay(destination, cfg.BazaarPay.Token, cfg.BazaarPay.BaseURL, client)
	case MyketName:
		if cfg.MyketPay.AccessToken == "" || cfg.Myket.RSAPublicKey == "" {
			d.Logger.Error("payments: the myket provider is selected but MYKET_ACCESS_TOKEN or MYKET_RSA_PUBLIC_KEY is empty; its channel is unavailable")
			return nil
		}
		verifier, err := NewStoreVerifier(StoreMyket, cfg.Myket.PackageName, cfg.Myket.RSAPublicKey)
		if err != nil {
			d.Logger.Error("payments: the myket RSA key is invalid; its channel is unavailable", "error", err.Error())
			return nil
		}
		store := d.MyketStore
		if store == nil {
			if d.Cache == nil {
				d.Logger.Error("payments: the myket provider needs Redis; its channel is unavailable")
				return nil
			}
			store = NewRedisMyketStore(d.Cache)
		}
		p = NewMyket(cfg.Myket.PackageName, cfg.MyketPay.AccessToken, cfg.MyketPay.ProductTitle, cfg.MyketPay.BaseURL, verifier, store, client)
	default:
		return nil
	}
	return NewGateway(p, base, NewAllowList(returns), d.Logger)
}

// NewStoreVerifiers builds the configured Android store verifiers (Café Bazaar, Myket). A store without an RSA key
// is left out; a key that does not parse is logged and left out (store verify then answers 503).
func NewStoreVerifiers(cfg config.Payment, logger *slog.Logger) StoreVerifiers {
	out := StoreVerifiers{}
	for name, sb := range map[string]config.StoreBilling{StoreBazaar: cfg.Bazaar, StoreMyket: cfg.Myket} {
		v, err := NewStoreVerifier(name, sb.PackageName, sb.RSAPublicKey)
		if err != nil {
			logger.Error("payments: store billing key invalid; store billing unavailable", "store", name, "error", err.Error())
			continue
		}
		if v != nil {
			out[name] = v
		}
	}
	return out
}
