package payments_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/payments"
	"github.com/ritme/backend-go/internal/platform/config"
	"github.com/ritme/backend-go/internal/platform/httpx"
)

// ---------------------------------------------------------------- bazaarpay (httptest only, never the network)

type bpCall struct {
	Path string
	Auth string
	Body map[string]any
}

type bpServer struct {
	mu    sync.Mutex
	calls []bpCall
}

func (s *bpServer) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.calls))
	for _, c := range s.calls {
		out = append(out, c.Path)
	}
	return out
}

// newBazaarPaySet builds a Set whose default provider is the fake and whose "bazaar" channel is BazaarPay answered
// by respond.
func newBazaarPaySet(t *testing.T, token string, respond func(path string, body map[string]any) (int, string)) (*payments.Set, *bpServer) {
	t.Helper()
	rec := &bpServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		_ = json.Unmarshal(raw, &body)
		rec.mu.Lock()
		rec.calls = append(rec.calls, bpCall{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Body: body})
		rec.mu.Unlock()
		status, out := respond(r.URL.Path, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, out)
	}))
	t.Cleanup(srv.Close)
	set := payments.NewSet(payments.Deps{
		App: config.App{Env: "testing", URL: apiBase},
		Config: config.Payment{
			Provider: "fake", ReturnURLs: []string{returnURL},
			Channels:  map[string]string{"bazaar": "bazaarpay"},
			BazaarPay: config.BazaarPay{Token: token, BaseURL: srv.URL},
		},
		Logger: quiet, FakeStore: payments.NewMemoryFakeStore(), HTTPClient: srv.Client(),
	})
	return set, rec
}

func TestSet_PicksTheProviderByChannelAndByName(t *testing.T) {
	set, _ := newBazaarPaySet(t, "", func(string, map[string]any) (int, string) { return 200, `{}` })

	assert.Equal(t, "fake", set.For("").Name())
	assert.Equal(t, "fake", set.For("direct").Name(), "a channel that is not mapped pays through the default provider")
	assert.Equal(t, "bazaarpay", set.For("bazaar").Name())
	assert.Equal(t, "bazaarpay", set.Named("bazaarpay").Name())
	assert.Nil(t, set.Named("zarinpal"))
	assert.False(t, set.Empty())

	assert.Equal(t, "bazaar", payments.ChannelFrom(payments.WithChannel(context.Background(), " Bazaar ")))
	assert.Empty(t, payments.ChannelFrom(payments.WithChannel(context.Background(), "ba zaar!")))
	assert.Empty(t, payments.ChannelFrom(context.Background()))
}

func TestSet_ChannelWithoutItsProviderIsUnavailableNotTheDefault(t *testing.T) {
	set := payments.NewSet(payments.Deps{
		App:    config.App{Env: "production", URL: apiBase},
		Config: config.Payment{Provider: "zarinpal", Zarinpal: config.Zarinpal{MerchantID: "m"}, Channels: map[string]string{"bazaar": "bazaarpay"}, ReturnURLs: []string{returnURL}},
		Logger: quiet,
	})
	assert.Equal(t, "zarinpal", set.For("").Name())
	assert.Nil(t, set.For("bazaar"), "production without BAZAARPAY_DESTINATION: the store build must not fall back to the bank gateway")
}

func TestBazaarPay_CreateSendsTheUserToBazaarWithOurReturnURL(t *testing.T) {
	set, rec := newBazaarPaySet(t, "", func(path string, _ map[string]any) (int, string) {
		require.Equal(t, "/badje/v1/checkout/init/", path)
		return 200, `{"checkout_token":"3258455376","payment_url":"https://app.bazaar-pay.ir/payment?token=3258455376"}`
	})
	sess, err := set.For("bazaar").Create(context.Background(), payments.Request{
		Reference: ref, AmountRials: 1_250_000, Description: "Ritme Plus plus_3m", CallbackURL: returnURL,
	})
	require.NoError(t, err)
	assert.Equal(t, "3258455376", sess.Authority)

	body := rec.calls[0].Body
	assert.InDelta(t, 1_250_000, body["amount"], 0)
	assert.Equal(t, payments.BazaarPayTestDestination, body["destination"], "no destination outside production: Bazaar's test merchant")
	assert.Equal(t, "Ritme Plus plus_3m", body["service_name"])
	assert.Empty(t, rec.calls[0].Auth)

	pay, err := url.Parse(sess.RedirectURL)
	require.NoError(t, err)
	assert.Equal(t, "app.bazaar-pay.ir", pay.Host)
	assert.Equal(t, "3258455376", pay.Query().Get("token"))
	back, err := url.Parse(pay.Query().Get("redirect_url"))
	require.NoError(t, err)
	assert.Equal(t, apiBase+"/api/v1/payments/bazaarpay/return", back.Scheme+"://"+back.Host+back.Path)
	assert.Equal(t, ref, back.Query().Get("reference"))
	assert.Equal(t, returnURL, back.Query().Get("next"))
	assert.Equal(t, "3258455376", back.Query().Get("authority"), "Bazaar's redirect carries no payment id: it rides on our URL")
}

func TestBazaarPay_CreateRejected(t *testing.T) {
	set, _ := newBazaarPaySet(t, "", func(string, map[string]any) (int, string) { return 400, `{"detail":"bad"}` })
	_, err := set.For("bazaar").Create(context.Background(), payments.Request{Reference: ref, AmountRials: 1000, CallbackURL: returnURL})
	require.Error(t, err)

	_, err = set.For("bazaar").Create(context.Background(), payments.Request{Reference: ref, AmountRials: 1_000_000_001, CallbackURL: returnURL})
	require.ErrorIs(t, err, payments.ErrInvalidRequest)
}

func TestBazaarPay_VerifyOutcomes(t *testing.T) {
	cases := []struct {
		name       string
		trace      string
		traceHTTP  int
		commit     int
		paid       bool
		wantErr    bool
		wantCommit bool
	}{
		{name: "paid, not committed yet: commit then paid", trace: "paid_not_committed", commit: 204, paid: true, wantCommit: true},
		{name: "already committed (verify replay)", trace: "paid_committed", paid: true},
		{name: "commit refused: stays pending", trace: "paid_not_committed", commit: 500, wantErr: true, wantCommit: true},
		{name: "unpaid", trace: "unpaid"},
		{name: "token expired", trace: "timed_out"},
		{name: "unknown token (Bazaar answers 404 with the status)", trace: "invalid_token", traceHTTP: 404},
		{name: "Bazaar is down", trace: "", traceHTTP: 502, wantErr: true},
		{name: "refunded after commit", trace: "refunded"},
		{name: "refunded because never committed", trace: "paid_not_committed_refunded"},
		{name: "a status this adapter does not know", trace: "on_hold", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set, rec := newBazaarPaySet(t, "", func(path string, body map[string]any) (int, string) {
				assert.Equal(t, "tok-1", body["checkout_token"])
				if path == "/badje/v1/commit/" {
					return tc.commit, ``
				}
				code := tc.traceHTTP
				if code == 0 {
					code = 200
				}
				return code, `{"status":"` + tc.trace + `"}`
			})
			res, err := set.For("bazaar").Verify(context.Background(), payments.VerifyRequest{Authority: "tok-1", AmountRials: 500_000})
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.paid, res.Paid)
			}
			if tc.paid {
				assert.Equal(t, "tok-1", res.RefID)
				assert.Equal(t, uint64(500_000), res.AmountRials)
			}
			want := []string{"/badje/v1/trace/"}
			if tc.wantCommit {
				want = append(want, "/badje/v1/commit/")
			}
			assert.Equal(t, want, rec.paths())
		})
	}
}

func TestBazaarPay_Refund(t *testing.T) {
	set, _ := newBazaarPaySet(t, "", func(string, map[string]any) (int, string) { return 204, `` })
	_, err := set.For("bazaar").Refund(context.Background(), payments.RefundRequest{Authority: "tok-1", AmountRials: 1000})
	require.ErrorIs(t, err, payments.ErrRefundNotSupported, "no merchant token: refund from Bazaar's panel")

	set, rec := newBazaarPaySet(t, "secret-token", func(string, map[string]any) (int, string) { return 204, `` })
	out, err := set.For("bazaar").Refund(context.Background(), payments.RefundRequest{Authority: "tok-1", AmountRials: 1000})
	require.NoError(t, err)
	assert.Equal(t, uint64(1000), out.AmountRials)
	assert.Equal(t, "Token secret-token", rec.calls[0].Auth)

	set, _ = newBazaarPaySet(t, "secret-token", func(string, map[string]any) (int, string) { return 400, `{}` })
	_, err = set.For("bazaar").Refund(context.Background(), payments.RefundRequest{Authority: "tok-1", AmountRials: 1000})
	require.ErrorIs(t, err, payments.ErrRefundRejected)
}

func TestSet_ReturnServesEveryProvider(t *testing.T) {
	set, _ := newBazaarPaySet(t, "", func(string, map[string]any) (int, string) { return 200, `{}` })
	a := setApp(set)

	resp, _ := send(t, a, http.MethodGet, "/api/v1/payments/bazaarpay/return?reference="+ref+"&next="+url.QueryEscape(returnURL)+"&authority=3258455376", "")
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	loc, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "3258455376", loc.Query().Get("authority"))
	assert.Equal(t, "OK", loc.Query().Get("status"), "only a hint: verify asks Bazaar")
	assert.Equal(t, ref, loc.Query().Get("reference"))

	resp, _ = send(t, a, http.MethodGet, "/api/v1/payments/fake/return?reference="+ref+"&authority=FAKE-"+ref+"&status=OK", "")
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)

	resp, _ = send(t, a, http.MethodGet, "/api/v1/payments/zarinpal/return?reference="+ref, "")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "a provider that is not configured has no return route")
}

func setApp(set *payments.Set) *fiber.App {
	a := fiber.New(fiber.Config{ErrorHandler: httpx.ErrorHandler(quiet)})
	a.Get("/api/v1/payments/:provider/return", set.Return)
	return a
}
