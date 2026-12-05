package plus_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/plus"
)

// storeGateway is the fake under another provider id (a store's payment service).
type storeGateway struct{ plus.FakeGateway }

func (storeGateway) Name() string { return "bazaarpay" }

// channelGateways maps the "bazaar" channel to its own provider, "myket" to a provider that is not configured and
// everything else to the default fake.
type channelGateways struct{}

func (channelGateways) For(channel string) plus.Gateway {
	switch channel {
	case "bazaar":
		return storeGateway{}
	case "myket":
		return nil
	}
	return plus.FakeGateway{}
}

func (channelGateways) Named(name string) plus.Gateway {
	switch name {
	case "bazaarpay":
		return storeGateway{}
	case plus.FakeName:
		return plus.FakeGateway{}
	}
	return nil
}

// A store build's checkout goes through its channel's provider, and the invoice is settled by that provider — not
// by whatever the default gateway is.
func TestCheckout_PaymentChannelPicksTheGateway(t *testing.T) {
	e := setup(t, nil)
	e.svc.WithGateways(channelGateways{})
	_, tok := e.user(t, "09120000851")

	// The store build: channel "bazaar" (case and spaces are the client's, the server normalizes).
	ref, authority, r := e.checkout(t, now, tok, `{"plan_id":1,"channel":" Bazaar "}`)
	assert.Equal(t, "bazaarpay", r.obj("payment")["gateway"])
	assert.Equal(t, "bazaarpay", r.obj("invoice")["gateway"])
	r = e.do(t, http.MethodPost, "/api/v1/plus/verify", tok, "en", verifyBody(ref, authority, "OK"))
	require.Equal(t, http.StatusOK, r.status, r.raw)
	assert.Equal(t, "paid", r.obj("invoice")["status"])
	assert.Equal(t, 1, e.count(t, `SELECT COUNT(*) FROM plus_receipts WHERE gateway = 'bazaarpay'`))

	// No channel, and a channel nobody mapped: the default gateway.
	_, _, r = e.checkout(t, now, tok, `{"plan_id":1}`)
	assert.Equal(t, "fake", r.obj("payment")["gateway"])
	_, _, r = e.checkout(t, now, tok, `{"plan_id":1,"channel":"direct"}`)
	assert.Equal(t, "fake", r.obj("payment")["gateway"])

	// A channel whose provider is not configured never falls back to the default gateway.
	before := e.count(t, `SELECT COUNT(*) FROM plus_invoices`)
	r = e.do(t, http.MethodPost, "/api/v1/plus/checkout", tok, "en", `{"plan_id":1,"channel":"myket"}`)
	require.Equal(t, http.StatusServiceUnavailable, r.status, r.raw)
	assert.Equal(t, "payment_unavailable", r.body["error_code"])
	assert.Equal(t, before, e.count(t, `SELECT COUNT(*) FROM plus_invoices`))
}
