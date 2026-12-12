// Package payments is the payment-gateway adapter (B-N2-05): one Provider interface, a registry that picks the
// provider from config (PAYMENT_PROVIDER), and a Gateway wrapper that every domain talks to.
//
// Providers:
//   - fake (default outside production): a local TEST gateway. Create sends the user to a success/fail page served
//     by this API (/api/v1/payments/fake/pay/{authority}); Verify asks the fake's own state (Redis), never the
//     callback. It supports refunds. PAYMENT_PROVIDER=fake with APP_ENV=production is refused at start-up.
//   - zarinpal: the Zarinpal v4 REST web gateway (payment.zarinpal.com/pg/v4). Disabled — payments answer 503 —
//     until ZARINPAL_MERCHANT_ID exists in the server's .env. Refunds are not supported through this adapter.
//   - bazaarpay: Café Bazaar's web payment service (bazaarpay.go), the provider of the "bazaar" channel. Disabled
//     in production until BAZAARPAY_DESTINATION exists; elsewhere it falls back to Bazaar's test merchant.
//   - myket: Myket's in-app billing (myket.go), the provider of the "myket" channel. Disabled until
//     MYKET_ACCESS_TOKEN and MYKET_RSA_PUBLIC_KEY exist. The purchase happens in the app (Myket's SDK), started
//     through /api/v1/payments/myket/launch, and arrives as a signed form POST on the return URL.
//   - none (default in production): no provider; checkout/verify answer 503 payment_unavailable.
//
// Channels (channel.go): a store build of the Android app sends its payment channel with every checkout and
// PAYMENT_CHANNELS maps the channel to the provider that store requires (bazaar:bazaarpay). Everything else pays
// through PAYMENT_PROVIDER. Set holds all configured gateways; an invoice is always settled by the provider that
// created it.
//
// Café Bazaar / Myket in-app billing (signed store purchases, store.go) is a separate route used by the store
// builds of android-shell.
//
// Flow: Gateway.Create → the user pays at RedirectURL → the provider redirects the browser to
// /api/v1/payments/{provider}/return, which only normalizes the parameters and 303-redirects to an allow-listed
// web-app page (?reference&authority&status) — it changes no domain state (a CallbackReceiver such as Myket keeps
// the signed purchase the provider posted, nothing else). The web app then calls the domain's
// authenticated verify endpoint, which settles server-to-server through Gateway.Verify with the amount stored on
// the invoice (never a query parameter).
//
// Payment log: every Create/Verify/Refund writes one structured slog record ("payments: <op>") with provider,
// reference, authority, amount, outcome and duration. Durable state lives with the domain (plus_invoices /
// plus_receipts). Card numbers (other than the provider's masked PAN, which is never logged), phone numbers and
// merchant ids are never logged.
package payments

import (
	"context"
	"errors"
)

// Provider ids (PAYMENT_PROVIDER values).
const (
	FakeName      = "fake"
	ZarinpalName  = "zarinpal"
	BazaarPayName = "bazaarpay"
	MyketName     = "myket"
)

// Currency is the only currency the adapter charges: integer Iranian rials.
const Currency = "IRR"

// Errors.
var (
	// ErrRefundNotSupported is returned by providers whose API this adapter cannot refund through.
	ErrRefundNotSupported = errors.New("payments: refund not supported by this provider")
	// ErrInvalidRequest is a request the adapter refuses before calling the provider.
	ErrInvalidRequest = errors.New("payments: invalid request")
	// ErrRefundRejected is a refund the provider refused (unpaid, already refunded, over the paid amount).
	ErrRefundRejected = errors.New("payments: refund rejected")
)

// Request is one payment to register. Amounts are rials; domains always send the total they computed.
type Request struct {
	Reference   string // the domain's public order reference (unique per payment)
	AmountRials uint64
	Description string
	// CallbackURL is the web-app page the user finally returns to; it must be on the PLUS_CALLBACK_URL /
	// PAYMENT_RETURN_URLS allow-list. Providers receive the API's own return URL here instead.
	CallbackURL string
}

// Session is where to send the user.
type Session struct {
	Authority   string // provider payment id; the user brings it back to verify
	RedirectURL string
}

// VerifyRequest asks the provider whether Authority was paid AmountRials (the domain's stored total).
type VerifyRequest struct {
	Authority   string
	AmountRials uint64
	// Callback holds the parameters the user came back with (lower-case keys), or nil on a re-check. Real providers
	// and the fake ignore it for the verdict: Verify always asks the provider.
	Callback map[string]string
}

// Result is the provider's verdict. A declined/cancelled payment is Result{Paid: false}, not an error; errors are
// transport or provider failures (the payment stays pending and can be verified again). Verify is idempotent: a
// second verify of a settled payment returns the same RefID.
type Result struct {
	Paid        bool
	RefID       string // the provider's unique payment reference
	CardPAN     string // masked (first 6 / last 4), when the provider reports it
	AmountRials uint64 // what the provider settled
}

// RefundRequest refunds (part of) a verified payment.
type RefundRequest struct {
	Authority   string
	RefID       string
	AmountRials uint64
	Reason      string
}

// RefundResult is an accepted refund.
type RefundResult struct {
	RefundID    string
	AmountRials uint64
}

// Provider is one gateway implementation.
type Provider interface {
	Name() string
	Create(ctx context.Context, req Request) (Session, error)
	Verify(ctx context.Context, req VerifyRequest) (Result, error)
	Refund(ctx context.Context, req RefundRequest) (RefundResult, error)
	// ReturnParams extracts the payment id and the OK/NOK status from the query the provider sent the browser back
	// with (keys lower-cased). The values are untrusted hints for the web app, never a verdict.
	ReturnParams(query map[string]string) (authority, status string)
}

// Launcher is a Provider whose payment starts in the Android app instead of on a web page (Myket's billing SDK).
// LaunchURL turns the launch hop's query into the URL that opens the app's purchase screen — an intent:// URL the
// browser hands to the app — for the given order reference and provider-facing return URL; false = not a launch.
type Launcher interface {
	LaunchURL(query map[string]string, reference, returnURL string) (string, bool)
}

// CallbackReceiver is a Provider whose payment is POSTed to the return URL as a form instead of arriving as query
// parameters on a redirect (Myket: the app posts the signed purchase). ReceiveCallback gets the return URL's query and the posted form (keys as sent),
// may keep what Verify will need, and returns the same untrusted hints as ReturnParams.
type CallbackReceiver interface {
	ReceiveCallback(ctx context.Context, query, form map[string]string) (authority, status string)
}
