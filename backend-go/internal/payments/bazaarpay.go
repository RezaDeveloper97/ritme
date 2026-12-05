package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// BazaarPayBaseURL is the BazaarPay API origin
// (docs: https://developers.cafebazaar.ir/fa/guidelines/in-app-billing/implementation/bazaarpay).
const BazaarPayBaseURL = "https://api.bazaar-pay.ir"

// BazaarPayTestDestination is the destination BazaarPay accepts without a merchant token, for testing.
const BazaarPayTestDestination = "developers"

// bazaarPayMaxAmount is the largest amount checkout/init accepts.
const bazaarPayMaxAmount = 1_000_000_000

// BazaarPay trace statuses.
const (
	bpPaidCommitted    = "paid_committed"     // paid and committed by us: settled
	bpPaidNotCommitted = "paid_not_committed" // paid, waiting for our commit (refunded to the wallet if we never do)
)

// bpNotPaid are the trace statuses that mean "no money to settle": still unpaid, an unknown or expired token, or a
// payment that went back to the user's wallet.
var bpNotPaid = map[string]bool{
	"unpaid": true, "invalid_token": true, "timed_out": true, "refunded": true, "paid_not_committed_refunded": true,
}

// BazaarPay is Café Bazaar's web payment service, the route Bazaar gives apps that cannot use its in-app billing SDK
// (a TWA runs in Chrome). It is the provider of the "bazaar" payment channel:
//
//	POST {base}/badje/v1/checkout/init/ {amount, destination, service_name} → {checkout_token, payment_url}
//	the user pays at {payment_url}&redirect_url=<our return URL>
//	POST {base}/badje/v1/trace/  {checkout_token} → {status}
//	POST {base}/badje/v1/commit/ {checkout_token} → 204 (without it Bazaar refunds the user after a few minutes)
//	POST {base}/badje/v1/refund/ {checkout_token, amount?} → 204 (needs the merchant token)
//
// The checkout token is the authority and the receipt's RefID. Bazaar's redirect carries no payment id, so Create
// puts the token on the return URL itself. Verify traces the token, commits a paid checkout and reports the
// requested amount: trace returns no amount, and the token was created for exactly the invoice total by Create.
// Verify is idempotent — a committed checkout traces as paid_committed.
type BazaarPay struct {
	BaseURL     string
	destination string
	token       string // merchant token ("Authorization: Token …"); empty = none (refunds unsupported)
	client      *http.Client
}

// NewBazaarPay builds the provider. baseURL "" means production.
func NewBazaarPay(destination, token, baseURL string, client *http.Client) *BazaarPay {
	if baseURL == "" {
		baseURL = BazaarPayBaseURL
	}
	return &BazaarPay{BaseURL: strings.TrimRight(baseURL, "/"), destination: destination, token: token, client: client}
}

// Name implements Provider.
func (*BazaarPay) Name() string { return BazaarPayName }

// Create implements Provider. No PII is sent: service_name is the order description.
func (b *BazaarPay) Create(ctx context.Context, req Request) (Session, error) {
	if req.AmountRials > bazaarPayMaxAmount {
		return Session{}, fmt.Errorf("%w: amount above the BazaarPay limit", ErrInvalidRequest)
	}
	name := req.Description
	if name == "" {
		name = req.Reference
	}
	var out struct {
		CheckoutToken string `json:"checkout_token"`
		PaymentURL    string `json:"payment_url"`
	}
	status, err := b.call(ctx, "/badje/v1/checkout/init/", map[string]any{
		"amount": req.AmountRials, "destination": b.destination, "service_name": clipRunes(name, 512),
	}, &out)
	if err != nil {
		return Session{}, err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return Session{}, fmt.Errorf("bazaarpay: init rejected (HTTP %d)", status)
	}
	pay, err := url.Parse(out.PaymentURL)
	if err != nil || out.CheckoutToken == "" || pay.Host == "" || (pay.Scheme != "https" && pay.Scheme != "http") {
		return Session{}, errors.New("bazaarpay: init returned an invalid session")
	}
	back, err := url.Parse(req.CallbackURL)
	if err != nil {
		return Session{}, fmt.Errorf("%w: callback URL", ErrInvalidRequest)
	}
	bq := back.Query()
	bq.Set("authority", out.CheckoutToken)
	back.RawQuery = bq.Encode()
	pq := pay.Query()
	pq.Set("redirect_url", back.String())
	pay.RawQuery = pq.Encode()
	return Session{Authority: out.CheckoutToken, RedirectURL: pay.String()}, nil
}

// Verify implements Provider: trace, then commit a paid checkout.
func (b *BazaarPay) Verify(ctx context.Context, req VerifyRequest) (Result, error) {
	var out struct {
		Status string `json:"status"`
	}
	body := map[string]any{"checkout_token": req.Authority}
	status, err := b.call(ctx, "/badje/v1/trace/", body, &out)
	switch {
	case err != nil:
		return Result{}, err
	case bpNotPaid[out.Status]: // an unknown token is HTTP 404 with {status: invalid_token}
		return Result{}, nil
	case status != http.StatusOK:
		return Result{}, fmt.Errorf("bazaarpay: trace failed (HTTP %d)", status)
	case out.Status == bpPaidCommitted:
	case out.Status == bpPaidNotCommitted:
		status, err := b.call(ctx, "/badje/v1/commit/", body, nil)
		if err != nil {
			return Result{}, err
		}
		if status < 200 || status > 299 {
			return Result{}, fmt.Errorf("bazaarpay: commit failed (HTTP %d)", status)
		}
	default:
		return Result{}, fmt.Errorf("bazaarpay: unknown trace status %q", clip(out.Status))
	}
	return Result{Paid: true, RefID: req.Authority, AmountRials: req.AmountRials}, nil
}

// Refund implements Provider. BazaarPay refunds a checkout once, to the user's Bazaar wallet; it needs the merchant
// token.
func (b *BazaarPay) Refund(ctx context.Context, req RefundRequest) (RefundResult, error) {
	if b.token == "" {
		return RefundResult{}, ErrRefundNotSupported
	}
	status, err := b.call(ctx, "/badje/v1/refund/", map[string]any{"checkout_token": req.Authority, "amount": req.AmountRials}, nil)
	switch {
	case err != nil:
		return RefundResult{}, err
	case status >= 400 && status < 500:
		return RefundResult{}, fmt.Errorf("%w: bazaarpay HTTP %d", ErrRefundRejected, status)
	case status < 200 || status > 299:
		return RefundResult{}, fmt.Errorf("bazaarpay: refund failed (HTTP %d)", status)
	}
	return RefundResult{RefundID: req.Authority, AmountRials: req.AmountRials}, nil
}

// ReturnParams implements Provider. The authority is the one Create put on the return URL; Bazaar reports no
// outcome on the redirect, so the hint is always OK and Verify decides.
func (*BazaarPay) ReturnParams(q map[string]string) (string, string) {
	return q["authority"], "OK"
}

// call POSTs body as JSON and decodes a JSON answer into out (nil = the body is not read). It returns the HTTP
// status; only transport failures and a 2xx answer that is not JSON are errors (an error status may carry a JSON
// body too — trace does — so it is decoded when it parses).
func (b *BazaarPay) call(ctx context.Context, path string, body any, out any) (int, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, fmt.Errorf("bazaarpay: encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, errors.New("bazaarpay: build request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if b.token != "" {
		req.Header.Set("Authorization", "Token "+b.token)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("bazaarpay: transport: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return 0, fmt.Errorf("bazaarpay: read: %w", err)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	if err := json.Unmarshal(data, out); err != nil && resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return 0, fmt.Errorf("bazaarpay: HTTP %d, not JSON", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// clipRunes cuts s to at most n runes.
func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
