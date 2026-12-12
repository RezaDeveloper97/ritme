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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ritme/backend-go/internal/platform/cache"
)

// MyketBaseURL is the Myket developer API origin (docs: https://myket.ir/docs/technical/services/).
const MyketBaseURL = "https://developer.myket.ir"

// Myket product price bounds (rials).
const (
	myketMinAmount = 1_000
	myketMaxAmount = 2_000_000_000
)

// myketAuthorityPrefix marks a Myket authority: "MK-" + the order reference.
const myketAuthorityPrefix = "MK-"

// myketPurchaseTTL is how long a purchase the browser brought back is kept for verify / restore.
const myketPurchaseTTL = 180 * 24 * time.Hour

// MyketPurchase is a signed Myket purchase the browser brought back, kept until the invoice is settled.
type MyketPurchase struct {
	Authority string `json:"authority"`
	Token     string `json:"token"`
	SKU       string `json:"sku"`
	OrderID   string `json:"order_id"`
}

// MyketStore keeps the purchases the callback received. Myket verifies by purchase token and the token only ever
// arrives on the app's callback, so it has to be kept for verify and for a later restore.
type MyketStore interface {
	Load(ctx context.Context, authority string) (MyketPurchase, bool, error)
	Save(ctx context.Context, p MyketPurchase) error
}

// RedisMyketStore keeps purchases under ritme-go:payments:myket:{authority}.
type RedisMyketStore struct{ c *cache.Client }

// NewRedisMyketStore wraps the shared cache client.
func NewRedisMyketStore(c *cache.Client) *RedisMyketStore { return &RedisMyketStore{c: c} }

func myketKey(authority string) string { return "payments:myket:" + authority }

// Load implements MyketStore.
func (s *RedisMyketStore) Load(ctx context.Context, authority string) (MyketPurchase, bool, error) {
	raw, err := s.c.Get(ctx, myketKey(authority))
	if errors.Is(err, cache.ErrMiss) {
		return MyketPurchase{}, false, nil
	}
	if err != nil {
		return MyketPurchase{}, false, fmt.Errorf("payments: myket store: %w", err)
	}
	var p MyketPurchase
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return MyketPurchase{}, false, fmt.Errorf("payments: myket store: %w", err)
	}
	return p, true, nil
}

// Save implements MyketStore.
func (s *RedisMyketStore) Save(ctx context.Context, p MyketPurchase) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("payments: myket store: %w", err)
	}
	if err := s.c.Set(ctx, myketKey(p.Authority), raw, myketPurchaseTTL); err != nil {
		return fmt.Errorf("payments: myket store: %w", err)
	}
	return nil
}

// MemoryMyketStore is an in-process MyketStore (tests).
type MemoryMyketStore struct {
	mu sync.Mutex
	m  map[string]MyketPurchase
}

// NewMemoryMyketStore returns an empty store.
func NewMemoryMyketStore() *MemoryMyketStore { return &MemoryMyketStore{m: map[string]MyketPurchase{}} }

// Load implements MyketStore.
func (s *MemoryMyketStore) Load(_ context.Context, authority string) (MyketPurchase, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.m[authority]
	return p, ok, nil
}

// Save implements MyketStore.
func (s *MemoryMyketStore) Save(_ context.Context, p MyketPurchase) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[p.Authority] = p
	return nil
}

// Myket is Myket's in-app billing, the provider of the "myket" payment channel. The purchase itself happens on the
// phone: the Myket build of the app carries Myket's billing SDK, and the server's part is everything around it.
//
//	POST {base}/api/partners/applications/{package}/products {skuId, farsiTitle, price, isActive}   (once per amount)
//	the browser is sent to our own /api/v1/payments/myket/launch, which answers with the app's
//	  intent://pay?sku&ref&cb#Intent;scheme=ritme-native;package=…;end — the app's Myket purchase screen
//	the app buys {sku} with developerPayload {ref} through the SDK and POSTs the signed purchase
//	  (status, invoice, signature) to our return URL {cb}, then opens the web app at the page that answer names
//	POST {base}/api/partners/applications/{package}/purchases/products/{sku}/verify {tokenId} → {purchaseState, …}
//	PUT  {base}/api/partners/applications/{package}/purchases/products/{sku}/tokens/{token}/consume
//
// (Myket also has a web purchase start, purchases/iap/start; it answered 400 for this app on 2026-12-12, so the
// app's SDK is the route. The SDK itself falls back to Myket's web page when the Myket app is not installed.)
//
// Myket sells products, not amounts: a product has one fixed price. So every amount is its own product,
// ritme_<rials>, created through the product API the first time that amount is charged — a discounted total is just
// another amount.
//
// The authority is "MK-" + the order reference and the reference is the purchase's developerPayload. The purchase
// arrives signed with the app's RSA key: ReceiveCallback checks the signature and keeps the purchase token under
// the authority its signed developerPayload names, so a purchase can only ever settle the invoice it was started
// for. Verify then asks Myket about that token for the product of the invoice's amount and consumes it (a product
// that stays unconsumed cannot be bought again by that user). Verify is idempotent. A purchase the app could not
// hand over stays owned on the phone: the app's purchase screen finds it the next time and hands it over first.
type Myket struct {
	BaseURL     string
	packageName string
	token       string // X-Access-Token (secret)
	title       string // farsiTitle of the products this provider creates
	verifier    *StoreVerifier
	store       MyketStore
	client      *http.Client
	known       sync.Map // sku → struct{}: products already known to exist
}

// NewMyket builds the provider. baseURL "" means production.
func NewMyket(packageName, token, title, baseURL string, verifier *StoreVerifier, store MyketStore, client *http.Client) *Myket {
	if baseURL == "" {
		baseURL = MyketBaseURL
	}
	if title == "" {
		title = "Ritme"
	}
	return &Myket{
		BaseURL: strings.TrimRight(baseURL, "/"), packageName: packageName, token: token, title: clipRunes(title, 150),
		verifier: verifier, store: store, client: client,
	}
}

// Name implements Provider.
func (*Myket) Name() string { return MyketName }

// MyketSKU is the product id of an amount.
func MyketSKU(amountRials uint64) string { return "ritme_" + strconv.FormatUint(amountRials, 10) }

func (m *Myket) app() string {
	return "/api/partners/applications/" + url.PathEscape(m.packageName)
}

// Create implements Provider: the product of the amount must exist, then the browser is sent to this API's launch
// hop (the return URL with /launch for /return, plus the product), which opens the app's purchase screen.
func (m *Myket) Create(ctx context.Context, req Request) (Session, error) {
	if req.AmountRials < myketMinAmount || req.AmountRials > myketMaxAmount {
		return Session{}, fmt.Errorf("%w: amount outside the Myket product price range", ErrInvalidRequest)
	}
	back, err := url.Parse(req.CallbackURL)
	if err != nil || !strings.HasSuffix(back.Path, "/return") {
		return Session{}, fmt.Errorf("%w: callback URL", ErrInvalidRequest)
	}
	sku := MyketSKU(req.AmountRials)
	if err := m.ensureProduct(ctx, sku, req.AmountRials); err != nil {
		return Session{}, err
	}
	back.Path = strings.TrimSuffix(back.Path, "/return") + "/launch"
	q := back.Query()
	q.Set("sku", sku)
	back.RawQuery = q.Encode()
	return Session{Authority: myketAuthorityPrefix + req.Reference, RedirectURL: back.String()}, nil
}

// myketSKUPattern is the shape of the products this provider creates.
var myketSKUPattern = regexp.MustCompile(`^ritme_[0-9]{4,10}$`)

// LaunchURL implements Launcher: the intent that opens the app's Myket purchase screen for one product, carrying
// the order reference (the purchase's developerPayload) and the return URL the app posts the signed purchase to.
func (m *Myket) LaunchURL(query map[string]string, reference, returnURL string) (string, bool) {
	sku := query["sku"]
	if !myketSKUPattern.MatchString(sku) {
		return "", false
	}
	q := url.Values{"sku": {sku}, "ref": {reference}, "cb": {returnURL}}
	return "intent://pay?" + q.Encode() + "#Intent;scheme=ritme-native;package=" + m.packageName + ";end", true
}

// ensureProduct creates the product of an amount unless it is known to exist. A duplicate is success.
func (m *Myket) ensureProduct(ctx context.Context, sku string, amountRials uint64) error {
	if _, ok := m.known.Load(sku); ok {
		return nil
	}
	status, code, err := m.call(ctx, http.MethodPost, m.app()+"/products", map[string]any{
		"skuId": sku, "farsiTitle": m.title, "price": amountRials, "isActive": true,
	}, nil)
	switch {
	case err != nil:
		return err
	case status >= 200 && status <= 299, status == http.StatusBadRequest && code == "SkuIdIsDuplicate":
		m.known.Store(sku, struct{}{})
		return nil
	}
	return fmt.Errorf("myket: product create rejected (HTTP %d %s)", status, clip(code))
}

// ReceiveCallback implements CallbackReceiver: the app POSTs status, invoice (the purchase JSON, exactly as Myket
// signed it) and signature. A purchase whose signature verifies is kept under the authority of the reference it was started for
// (its signed developerPayload); the hint is OK only when that is this return's reference.
func (m *Myket) ReceiveCallback(ctx context.Context, query, form map[string]string) (string, string) {
	reference := query["reference"]
	authority := ""
	if referencePattern.MatchString(reference) {
		authority = myketAuthorityPrefix + reference
	}
	if form["invoice"] == "" || form["signature"] == "" {
		return authority, "NOK"
	}
	p, err := m.verifier.Verify(form["invoice"], form["signature"])
	if err != nil || !referencePattern.MatchString(p.DeveloperPayload) {
		return authority, "NOK"
	}
	err = m.store.Save(ctx, MyketPurchase{
		Authority: myketAuthorityPrefix + p.DeveloperPayload, Token: p.PurchaseToken, SKU: p.ProductID, OrderID: p.OrderID,
	})
	if err != nil || p.DeveloperPayload != reference {
		return authority, "NOK"
	}
	return authority, "OK"
}

// ReturnParams implements Provider: a GET on the return URL carries no purchase (the app posts it), so the hint is
// NOK and Verify decides from what the callback kept.
func (*Myket) ReturnParams(q map[string]string) (string, string) {
	if referencePattern.MatchString(q["reference"]) {
		return myketAuthorityPrefix + q["reference"], "NOK"
	}
	return "", "NOK"
}

// Verify implements Provider: the kept purchase must be for the product of the invoice's amount; Myket is asked
// about its token, and a paid purchase is consumed.
func (m *Myket) Verify(ctx context.Context, req VerifyRequest) (Result, error) {
	p, ok, err := m.store.Load(ctx, req.Authority)
	if err != nil {
		return Result{}, err
	}
	if !ok || p.SKU != MyketSKU(req.AmountRials) || p.Token == "" {
		return Result{}, nil
	}
	product := m.app() + "/purchases/products/" + url.PathEscape(p.SKU)
	var out struct {
		PurchaseState    *int   `json:"purchaseState"`
		ConsumptionState *int   `json:"consumptionState"`
		DeveloperPayload string `json:"developerPayload"`
	}
	status, code, err := m.call(ctx, http.MethodPost, product+"/verify", map[string]any{"tokenId": p.Token}, &out)
	switch {
	case err != nil:
		return Result{}, err
	case status == http.StatusNotFound || status == http.StatusBadRequest:
		return Result{}, nil
	case status != http.StatusOK:
		return Result{}, fmt.Errorf("myket: verify failed (HTTP %d %s)", status, clip(code))
	case out.PurchaseState == nil || *out.PurchaseState != 0:
		return Result{}, nil
	case out.DeveloperPayload != "" && myketAuthorityPrefix+out.DeveloperPayload != req.Authority:
		return Result{}, nil
	}
	if out.ConsumptionState == nil || *out.ConsumptionState == 0 {
		status, code, err := m.call(ctx, http.MethodPut, product+"/tokens/"+url.PathEscape(p.Token)+"/consume", nil, nil)
		if err != nil {
			return Result{}, err
		}
		if status >= 500 {
			return Result{}, fmt.Errorf("myket: consume failed (HTTP %d %s)", status, clip(code))
		}
	}
	ref := p.OrderID
	if ref == "" {
		ref = p.Token
	}
	return Result{Paid: true, RefID: ref, AmountRials: req.AmountRials}, nil
}

// Refund implements Provider: Myket's developer API has no refund call.
func (*Myket) Refund(context.Context, RefundRequest) (RefundResult, error) {
	return RefundResult{}, ErrRefundNotSupported
}

// call sends body as JSON (nil = no body) and decodes a JSON answer into out (nil = not read). It returns the HTTP
// status and, for an error status, Myket's messageCode; only transport failures and a 2xx answer that is not JSON
// are errors.
func (m *Myket) call(ctx context.Context, method, path string, body any, out any) (int, string, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, "", fmt.Errorf("myket: encode: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.BaseURL+path, reader)
	if err != nil {
		return 0, "", errors.New("myket: build request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Access-Token", m.token)
	resp, err := m.client.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("myket: transport: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return 0, "", fmt.Errorf("myket: read: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var fail struct {
			MessageCode string `json:"messageCode"`
		}
		_ = json.Unmarshal(data, &fail)
		return resp.StatusCode, fail.MessageCode, nil
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return 0, "", fmt.Errorf("myket: HTTP %d, not JSON", resp.StatusCode)
		}
	}
	return resp.StatusCode, "", nil
}
