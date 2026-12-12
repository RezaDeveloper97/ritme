package payments_test

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/payments"
	"github.com/ritme/backend-go/internal/platform/config"
	"github.com/ritme/backend-go/internal/platform/httpx"
)

// ---------------------------------------------------------------- myket (httptest only, never the network)

const myketApp = "/api/partners/applications/web.ritme.app"

type mkCall struct {
	Method, Path, Token string
	Body                map[string]any
}

type mkServer struct {
	mu    sync.Mutex
	calls []mkCall
}

func (s *mkServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.calls))
	for _, c := range s.calls {
		out = append(out, c.Method+" "+strings.TrimPrefix(c.Path, myketApp))
	}
	return out
}

// newMyketSet builds a Set whose default provider is the fake and whose "myket" channel is Myket answered by
// respond. It returns the key Myket would sign purchases with.
func newMyketSet(t *testing.T, respond func(method, path string, body map[string]any) (int, string)) (*payments.Set, *mkServer, *rsa.PrivateKey) {
	t.Helper()
	key, pub := storeKey(t)
	rec := &mkServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		_ = json.Unmarshal(raw, &body)
		rec.mu.Lock()
		rec.calls = append(rec.calls, mkCall{Method: r.Method, Path: r.URL.Path, Token: r.Header.Get("X-Access-Token"), Body: body})
		rec.mu.Unlock()
		status, out := respond(r.Method, strings.TrimPrefix(r.URL.Path, myketApp), body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, out)
	}))
	t.Cleanup(srv.Close)
	set := payments.NewSet(payments.Deps{
		App: config.App{Env: "production", URL: apiBase},
		Config: config.Payment{
			Provider: "none", ReturnURLs: []string{returnURL},
			Channels: map[string]string{"myket": "myket"},
			Myket:    config.StoreBilling{PackageName: "web.ritme.app", RSAPublicKey: pub},
			MyketPay: config.MyketPay{AccessToken: "secret-token", ProductTitle: "ریتمی", BaseURL: srv.URL},
		},
		Logger: quiet, MyketStore: payments.NewMemoryMyketStore(), HTTPClient: srv.Client(),
	})
	return set, rec, key
}

func myketInvoice(reference, sku, token string) string {
	return `{"orderId":"MK-ORDER-1","packageName":"web.ritme.app","productId":"` + sku + `","purchaseTime":1765500000000,"developerPayload":"` +
		reference + `","purchaseToken":"` + token + `","purchaseState":0,"autoRenew":false}`
}

func myketRoutes(set *payments.Set) *fiber.App {
	a := fiber.New(fiber.Config{ErrorHandler: httpx.ErrorHandler(quiet)})
	a.Get("/api/v1/payments/:provider/return", set.Return)
	a.Post("/api/v1/payments/:provider/return", set.Return)
	return a
}

// postCallback posts Myket's form to the return URL and returns the web-app redirect's query.
func postCallback(t *testing.T, a *fiber.App, reference string, form url.Values) url.Values {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/payments/myket/return?reference="+reference+"&next="+url.QueryEscape(returnURL), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.Test(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	loc, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, returnURL, loc.Scheme+"://"+loc.Host+loc.Path)
	return loc.Query()
}

func TestMyket_ChannelNeedsTheTokenAndTheKey(t *testing.T) {
	_, pub := storeKey(t)
	for name, cfg := range map[string]config.Payment{
		"no token": {Myket: config.StoreBilling{RSAPublicKey: pub}},
		"no key":   {MyketPay: config.MyketPay{AccessToken: "t"}},
		"bad key":  {Myket: config.StoreBilling{RSAPublicKey: "AAAA"}, MyketPay: config.MyketPay{AccessToken: "t"}},
	} {
		cfg.Provider, cfg.Zarinpal, cfg.Channels = "zarinpal", config.Zarinpal{MerchantID: "m"}, map[string]string{"myket": "myket"}
		cfg.ReturnURLs = []string{returnURL}
		set := payments.NewSet(payments.Deps{App: config.App{Env: "production", URL: apiBase}, Config: cfg, Logger: quiet, MyketStore: payments.NewMemoryMyketStore()})
		assert.Equal(t, "zarinpal", set.For("").Name(), name)
		assert.Nil(t, set.For("myket"), name+": the Myket build must not fall back to the bank gateway")
	}
}

func TestMyket_CreateMakesTheProductOfTheAmountOnceAndStartsThePurchase(t *testing.T) {
	set, rec, _ := newMyketSet(t, func(method, path string, _ map[string]any) (int, string) {
		if path == "/products" {
			return 200, `{}`
		}
		require.Equal(t, "POST /purchases/iap/start", method+" "+path)
		return 200, `{"url":"https://iap.myket.ir/purchases/abc123/start"}`
	})
	gw := set.For("myket")
	require.NotNil(t, gw)
	for range 2 {
		sess, err := gw.Create(context.Background(), payments.Request{Reference: ref, AmountRials: 2_607_000, Description: "Ritme Plus plus_3m", CallbackURL: returnURL})
		require.NoError(t, err)
		assert.Equal(t, "MK-"+ref, sess.Authority)
		assert.Equal(t, "https://iap.myket.ir/purchases/abc123/start", sess.RedirectURL, "Myket's URL is used as given")
	}
	assert.Equal(t, []string{"POST /products", "POST /purchases/iap/start", "POST /purchases/iap/start"}, rec.seen(), "the product is created once")

	product, start := rec.calls[0], rec.calls[1]
	assert.Equal(t, "secret-token", product.Token)
	assert.Equal(t, "ritme_2607000", product.Body["skuId"])
	assert.InDelta(t, 2_607_000, product.Body["price"], 0)
	assert.Equal(t, "ریتمی", product.Body["farsiTitle"])
	assert.Equal(t, true, product.Body["isActive"])

	assert.Equal(t, "ritme_2607000", start.Body["skuId"])
	assert.Equal(t, ref, start.Body["developerPayload"], "the reference binds the purchase to its invoice; no PII")
	back, err := url.Parse(start.Body["callbackUrl"].(string))
	require.NoError(t, err)
	assert.Equal(t, apiBase+"/api/v1/payments/myket/return", back.Scheme+"://"+back.Host+back.Path)
	assert.Equal(t, ref, back.Query().Get("reference"))
}

func TestMyket_CreateOutcomes(t *testing.T) {
	ctx := context.Background()
	req := payments.Request{Reference: ref, AmountRials: 500_000, CallbackURL: returnURL}

	set, rec, _ := newMyketSet(t, func(_, path string, _ map[string]any) (int, string) {
		if path == "/products" {
			return 400, `{"code":400,"messageCode":"SkuIdIsDuplicate"}`
		}
		return 200, `{"url":"https://iap.myket.ir/purchases/x/start"}`
	})
	_, err := set.For("myket").Create(ctx, req)
	require.NoError(t, err, "a product that already exists is fine")
	assert.Len(t, rec.calls, 2)

	set, rec, _ = newMyketSet(t, func(string, string, map[string]any) (int, string) { return 401, `{"messageCode":"Unauthorized"}` })
	_, err = set.For("myket").Create(ctx, req)
	require.Error(t, err)
	assert.Len(t, rec.calls, 1, "no purchase is started without its product")

	set, _, _ = newMyketSet(t, func(_, path string, _ map[string]any) (int, string) {
		if path == "/products" {
			return 200, `{}`
		}
		return 200, `{"url":"http://evil.test/pay"}`
	})
	_, err = set.For("myket").Create(ctx, req)
	require.Error(t, err, "only an https payment page")

	for _, amount := range []uint64{999, 2_000_000_001} {
		_, err = set.For("myket").Create(ctx, payments.Request{Reference: ref, AmountRials: amount, CallbackURL: returnURL})
		require.ErrorIs(t, err, payments.ErrInvalidRequest)
	}
}

func TestMyket_CallbackKeepsASignedPurchaseAndVerifySettlesAndConsumesIt(t *testing.T) {
	consumed := false
	set, rec, key := newMyketSet(t, func(method, path string, body map[string]any) (int, string) {
		switch method + " " + path {
		case "POST /purchases/products/ritme_2607000/verify":
			require.Equal(t, "tok-1", body["tokenId"])
			state := 0
			if consumed {
				state = 1
			}
			return 200, `{"kind":"androidpublisher#productPurchase","purchaseTime":1765500000000,"developerPayload":"` + ref + `","purchaseState":0,"consumptionState":` + string(rune('0'+state)) + `}`
		case "PUT /purchases/products/ritme_2607000/tokens/tok-1/consume":
			consumed = true
			return 200, `{"code":200,"messageCode":"Successful"}`
		}
		t.Fatalf("unexpected call %s %s", method, path)
		return 500, ``
	})
	gw, a, ctx := set.For("myket"), myketRoutes(set), context.Background()

	res, err := gw.Verify(ctx, payments.VerifyRequest{Authority: "MK-" + ref, AmountRials: 2_607_000})
	require.NoError(t, err)
	assert.False(t, res.Paid, "nothing came back yet")
	assert.Empty(t, rec.calls)

	invoice := myketInvoice(ref, "ritme_2607000", "tok-1")
	q := postCallback(t, a, ref, url.Values{"status": {"Successful"}, "invoice": {invoice}, "signature": {sign(t, key, invoice)}})
	assert.Equal(t, "MK-"+ref, q.Get("authority"))
	assert.Equal(t, "OK", q.Get("status"))
	assert.Equal(t, ref, q.Get("reference"))

	res, err = gw.Verify(ctx, payments.VerifyRequest{Authority: "MK-" + ref, AmountRials: 2_600_000})
	require.NoError(t, err)
	assert.False(t, res.Paid, "the purchase is for another amount's product")

	for range 2 { // idempotent: the second verify finds it consumed
		res, err = gw.Verify(ctx, payments.VerifyRequest{Authority: "MK-" + ref, AmountRials: 2_607_000})
		require.NoError(t, err)
		assert.Equal(t, payments.Result{Paid: true, RefID: "MK-ORDER-1", AmountRials: 2_607_000}, res)
	}
	assert.Equal(t, []string{
		"POST /purchases/products/ritme_2607000/verify", "PUT /purchases/products/ritme_2607000/tokens/tok-1/consume",
		"POST /purchases/products/ritme_2607000/verify",
	}, rec.seen())
}

func TestMyket_CallbackTrustsOnlyTheSignature(t *testing.T) {
	set, rec, key := newMyketSet(t, func(string, string, map[string]any) (int, string) { return 500, `{}` })
	gw, a, ctx := set.For("myket"), myketRoutes(set), context.Background()
	other, _ := storeKey(t)
	invoice := myketInvoice(ref, "ritme_2607000", "tok-1")
	paid := func(authority string) bool {
		res, err := gw.Verify(ctx, payments.VerifyRequest{Authority: authority, AmountRials: 2_607_000})
		return err != nil || res.Paid || len(rec.calls) > 0 // a kept purchase makes Verify call Myket
	}

	for name, form := range map[string]url.Values{
		"failed":          {"status": {"Failed"}, "invoice": {""}, "signature": {""}},
		"unsigned":        {"status": {"Successful"}, "invoice": {invoice}, "signature": {""}},
		"another key":     {"status": {"Successful"}, "invoice": {invoice}, "signature": {sign(t, other, invoice)}},
		"changed invoice": {"status": {"Successful"}, "invoice": {strings.Replace(invoice, "tok-1", "tok-2", 1)}, "signature": {sign(t, key, invoice)}},
	} {
		q := postCallback(t, a, ref, form)
		assert.Equal(t, "NOK", q.Get("status"), name)
		assert.False(t, paid("MK-"+ref), name+": nothing is kept")
	}

	// A well-signed purchase of another order (Myket's AlreadyPaid) is kept for that order, never for this one.
	const older = "RPOLDERORDER00001"
	old := myketInvoice(older, "ritme_2607000", "tok-old")
	q := postCallback(t, a, ref, url.Values{"status": {"AlreadyPaid"}, "invoice": {old}, "signature": {sign(t, key, old)}})
	assert.Equal(t, "NOK", q.Get("status"))
	assert.Equal(t, "MK-"+ref, q.Get("authority"))
	assert.False(t, paid("MK-"+ref))
	assert.True(t, paid("MK-"+older), "the older order can still be settled (restore)")

	// A plain GET on the return URL carries no purchase.
	resp, err := a.Test(httptest.NewRequest(http.MethodGet, "/api/v1/payments/myket/return?reference="+ref+"&status=OK&authority=MK-x", nil))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	loc, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "NOK", loc.Query().Get("status"))
	assert.Equal(t, "MK-"+ref, loc.Query().Get("authority"))
}

func TestMyket_VerifyOutcomes(t *testing.T) {
	cases := []struct {
		name          string
		status        int
		body          string
		consumeStatus int
		paid, fails   bool
	}{
		{"unknown token", 404, `{"messageCode":"PurchasedSkuNotFound"}`, 200, false, false},
		{"failed purchase", 200, `{"purchaseState":1,"consumptionState":0}`, 200, false, false},
		{"another order's payload", 200, `{"purchaseState":0,"consumptionState":0,"developerPayload":"RPOTHER"}`, 200, false, false},
		{"myket down", 500, `{"messageCode":"InternalError"}`, 200, false, true},
		{"token refused", 401, `{}`, 200, false, true},
		{"consume down: retried later", 200, `{"purchaseState":0,"consumptionState":0}`, 500, false, true},
		{"already consumed elsewhere", 200, `{"purchaseState":0,"consumptionState":0}`, 400, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set, _, key := newMyketSet(t, func(method, _ string, _ map[string]any) (int, string) {
				if method == http.MethodPut {
					return tc.consumeStatus, `{"messageCode":"SkuAlreadyConsumed"}`
				}
				return tc.status, tc.body
			})
			invoice := myketInvoice(ref, "ritme_10000", "tok-1")
			postCallback(t, myketRoutes(set), ref, url.Values{"status": {"Successful"}, "invoice": {invoice}, "signature": {sign(t, key, invoice)}})
			res, err := set.For("myket").Verify(context.Background(), payments.VerifyRequest{Authority: "MK-" + ref, AmountRials: 10_000})
			assert.Equal(t, tc.fails, err != nil)
			assert.Equal(t, tc.paid, res.Paid)
		})
	}
}

func TestMyket_RefundIsNotSupported(t *testing.T) {
	set, _, _ := newMyketSet(t, func(string, string, map[string]any) (int, string) { return 200, `{}` })
	_, err := set.For("myket").Refund(context.Background(), payments.RefundRequest{Authority: "MK-" + ref, AmountRials: 10_000})
	require.ErrorIs(t, err, payments.ErrRefundNotSupported)
}
