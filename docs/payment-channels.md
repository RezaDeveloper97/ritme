# Payment channels — one app, one gateway per store

Ritme sells the same things everywhere (Plus plans, AI credit packs); plans, packs and prices are admin data in our own
panel. What differs per build is **which payment service the money must go through**: the web app and a direct
download use the bank gateway, the Café Bazaar build must use Bazaar's own service, the Myket build Myket's, and
another store later will have its own rule. A *payment channel* is that one fact.

```
app build (channel "bazaar")
  └─ launch URL  …#nd=<secret>&nv=2&pc=bazaar            twa-native/java/NativeChannel.java
       └─ web app keeps it for the tab                    frontend/src/shared/pwa/notify/device.ts
            └─ every checkout sends {channel: "bazaar"}   frontend/src/features/purchase-plus/api/mutations.ts
                 └─ API: PAYMENT_CHANNELS bazaar:bazaarpay backend-go/internal/payments/channel.go
                      └─ provider BazaarPay                backend-go/internal/payments/bazaarpay.go
```

The Myket build is the same chain with `pc=myket`, `PAYMENT_CHANNELS …,myket:myket` and
`backend-go/internal/payments/myket.go` — plus one native screen, because Myket's payment is its billing SDK (see
*Myket* below).

The channel only picks the gateway. It never changes a price, a plan or what the user gets, so a client that lies
about it gains nothing.

## Rules

- **No channel = the default gateway** (`PAYMENT_PROVIDER`). The web app, the PWA and the default APK send none.
- **A channel that is mapped pays only through its provider.** If that provider is not configured the checkout
  answers 503 `payment_unavailable` — it never falls back to the bank gateway (a store build paying outside its
  store breaks the store's rules).
- **A channel that is not mapped** is unavailable too (503 `payment_unavailable`): only a client that sends no
  channel uses the default gateway, so a store build cannot reach the bank gateway by talking to a server that does
  not know its store yet.
- **An invoice is settled by the provider that created it** (`plus_invoices.gateway`), whatever the default is at
  that moment. `payments.Set.For(channel)` at checkout, `payments.Set.Named(invoice.gateway)` at verify / restore.
- The return hop `GET /api/v1/payments/{provider}/return` serves every configured provider.

## Config (backend-go)

| Env | Meaning |
|---|---|
| `PAYMENT_PROVIDER` | Default gateway: `fake` \| `zarinpal` \| `bazaarpay` \| `myket` \| `none` |
| `PAYMENT_CHANNELS` | Comma separated `channel:provider`, e.g. `bazaar:bazaarpay,myket:myket` |
| `BAZAARPAY_DESTINATION` | The merchant name Bazaar issues by support ticket. Empty: Bazaar's test merchant `developers` outside production, channel off in production |
| `BAZAARPAY_TOKEN` | Secret (server `.env` only). Needed for refunds; Bazaar can also require it for commit |
| `MYKET_ACCESS_TOKEN` | Secret (server `.env` only): the access token from <https://developer.myket.ir/fa/tokens>. Empty: the Myket channel is off |
| `MYKET_RSA_PUBLIC_KEY` | The app's public key from Myket's in-app products page (public). The Myket channel needs it too |
| `MYKET_PACKAGE_NAME` | The package Myket knows the app by (default `web.ritme.app`) |
| `MYKET_PRODUCT_TITLE` | Title of the products the provider creates in Myket (default «ریتمی») |

## BazaarPay

Café Bazaar's web payment service — the route Bazaar itself gives TWA apps, which cannot use its in-app billing SDK.
Docs: <https://developers.cafebazaar.ir/fa/guidelines/in-app-billing/implementation/bazaarpay>.

1. `POST /badje/v1/checkout/init/ {amount, destination, service_name}` → `{checkout_token, payment_url}`.
2. The user pays at `payment_url&redirect_url=<our return URL>` (phone number + one-time code, then the payment).
   Bazaar's redirect carries no payment id, so the token rides on our return URL as `authority`.
3. `POST /badje/v1/trace/ {checkout_token}` → `{status}`; `paid_not_committed` is then committed with
   `POST /badje/v1/commit/` and counts as paid. **Without the commit Bazaar refunds the user after a few minutes**,
   so a payment whose verify never ran is not lost money for the user — «بازیابی خرید» (`POST /plus/restore`)
   re-checks pending invoices while they are still open.
4. Refund: `POST /badje/v1/refund/` (merchant token), once per checkout, to the user's Bazaar wallet.

Merchant issued 2026-12-10: destination `ritme_bazaar` plus a token. Bazaar accepts the token only from the
server's IP (any other address gets 403 `Access denied from this IP address`), so live calls can be tried from the
server only; a wrong token is 401. Beta runs on this merchant since that day.

The share Bazaar takes is the same as its in-app billing; there is no auto-renewal — every purchase is one payment.

Checked against the live test merchant on 2026-12-05: init answers `{checkout_token, payment_url}`, trace answers
`unpaid`, and an unknown token is HTTP 404 with `{status: "invalid_token"}`. Not yet seen live: a real payment through
commit, and whether `amount` is rials or tomans (the adapter sends rials, like every other provider — confirm with one
real payment before going live).

## Myket

Myket's in-app billing through its SDK (`ir.myket:billing`), inside the Myket build of the TWA. Docs:
<https://myket.ir/docs/technical/iab/android/>, products:
<https://myket.ir/docs/technical/services/manage-products/>, validation:
<https://myket.ir/docs/technical/services/purchase-validation/>. Server calls carry `X-Access-Token`.

The web app cannot talk to Myket, so the purchase itself happens in a native screen and the server does the rest:

1. Myket sells **products with one fixed price**, not amounts. So every amount is its own product, `ritme_<rials>`,
   created through the product API the first time that amount is charged
   (`POST /api/partners/applications/{package}/products`; a duplicate is fine). A discounted total is just another
   amount, so discount codes work. Nobody has to define products in Myket's panel.
2. Checkout answers `redirect_url` = this API's launch hop, `GET /api/v1/payments/myket/launch?sku&reference&next`,
   which 303s to `intent://pay?sku&ref&cb#Intent;scheme=ritme-native;package=web.ritme.app;end`. The web app needs
   no change: it follows the URL like any gateway.
3. The intent opens `MyketPayActivity` (`twa-native/java-myket/`, only in the myket build): it buys `sku` through
   the SDK with `developerPayload` = the order reference, then POSTs the purchase exactly as Myket signed it
   (`status`, `invoice`, `signature`) to `cb` — `POST /api/v1/payments/myket/return` — and opens the web app at the
   page that answer (303 `Location`) names. `cb` must be this build's own API return URL.
4. The API keeps a purchase whose signature verifies (SHA1withRSA, the app's Myket key) in Redis
   (`payments:myket:<authority>`, 180 days) under the reference its signed `developerPayload` names — a purchase can
   only settle the invoice it was started for. The authority is `MK-<reference>`. This is the only state the return
   hop writes.
5. Verify: `POST …/purchases/products/{sku}/verify {tokenId}` (paid = `purchaseState` 0) for the product of the
   invoice's amount, then `PUT …/tokens/{token}/consume` — a product that stays unconsumed cannot be bought again by
   that user.
6. A purchase that was paid but not handed over (app killed, no network) stays owned in Myket. The purchase screen
   looks for an owned purchase of the product first and hands that over instead of buying again; when it belongs to
   an older order it opens that order's page and consumes it on the phone once the API has it.
7. No refund API: refunds are Myket's.

Myket's own web start (`purchases/iap/start`) was tried first and answered `400 {"messageCode":"Fa"}` for this app
on 2026-12-12 with a valid token and product; that is why the SDK route is used. (Without the Myket app on the
phone the SDK falls back to that same web page by itself.)

Seen live on 2026-12-12 (beta, real phone with Myket 10.3.0): the token lists and creates products
(`ritme_2607000`), a duplicate is `400 SkuIdIsDuplicate`, and pressing pay in the Myket build opens Myket's purchase
sheet for the app. Not yet seen live: a real payment through hand-over, verify and consume.

## Building the app per channel

```bash
twa-native/build.sh twa bazaar            # → twa/dist/ritme-<version>-<code>-bazaar-universal.apk + .aab
twa-native/build.sh twa default bazaar    # the direct-download build and the Bazaar build
twa-native/build.sh twa myket             # the Myket build
twa-native/build.sh twa/beta bazaar       # the same against beta.ritme.app
```

The only difference between two builds is `NativeConfig.PAY_CHANNEL`; package id, signing key and version are the
same. The myket build alone also carries Myket's billing SDK, its permission and `MyketPayActivity`
(`twa-native/apply.sh` adds them for that channel and removes them for every other); its public key is
`twa-native/myket-public-key.txt`. The project is left on the default channel afterwards.

## Adding a store later

1. Its payment service as a `Provider` in `backend-go/internal/payments` (skip when the store allows a gateway we
   already have), registered in `registry.go` `build` and in the config's provider list.
2. `PAYMENT_CHANNELS=…,<channel>:<provider>` on the server.
3. `twa-native/build.sh twa <channel>`.

No domain, frontend or app code changes when the store has a web payment page (BazaarPay): they only pass the
channel along. A store that only has a billing SDK (Myket) also needs its purchase screen in `twa-native/`.

## Not covered

- A server that does not run this version yet (before 2026-12-12) still sends an unmapped channel to the default
  gateway: deploy the API before handing out a new store's build.

- Telemed visit bookings (`internal/telemed`) still use the default gateway only. Visits are switched off
  (`VisitsAvailable = false`); give `Bookings` the `payments.Set` before they reopen.
- The checkout screen hides the «درگاه بانکی» row for a store channel but has no line naming the store's payment
  service yet (a new translation key).
- `android-shell/` store builds use the older route — the store's in-app billing through `window.RitmeNative` and
  `/plus/store/*` — and are unchanged.
