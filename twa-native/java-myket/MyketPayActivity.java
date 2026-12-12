package web.ritme.app;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;

import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.util.Collections;
import java.util.regex.Pattern;

import ir.myket.billingclient.IabHelper;
import ir.myket.billingclient.util.Purchase;

/**
 * The Myket build's purchase screen (only this build has it: twa-native/apply.sh adds it with Myket's billing SDK).
 * The web app cannot talk to Myket itself, so the API sends the browser to
 * intent://pay?sku=…&ref=…&cb=…#Intent;scheme=ritme-native;package=<this app>;end, which lands here:
 *
 *   1. buy {sku} through Myket with developerPayload {ref} (the order reference);
 *   2. POST the purchase exactly as Myket signed it (status, invoice, signature) to {cb}, the API's return URL —
 *      the API trusts nothing but that signature;
 *   3. open the web app at the page the API answers with, where the purchase is verified and delivered.
 *
 * A purchase that was paid but never handed over (the app died, no network) stays owned in Myket and would block
 * buying the same product again, so an owned purchase is handed over first: it then opens the page of the order it
 * was bought for. Nothing is shown here; a cancelled or failed purchase just returns to the web app as it was.
 */
public class MyketPayActivity extends Activity {
    private static final Pattern SKU = Pattern.compile("[A-Za-z0-9_.-]{1,100}");
    private static final Pattern REFERENCE = Pattern.compile("[A-Za-z0-9_-]{1,64}");
    private static final String RETURN_PATH = "/api/v1/payments/myket/return";

    private IabHelper helper;
    private String sku;
    private String reference;
    private Uri callback;
    private boolean done;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        Uri uri = getIntent() == null ? null : getIntent().getData();
        if (uri == null || !read(uri)) {
            finish();
            return;
        }
        try {
            helper = new IabHelper(this, NativeConfig.MYKET_KEY);
            helper.startSetup(result -> {
                if (result.isSuccess()) restoreOrBuy();
                else close();
            });
        } catch (RuntimeException e) {
            close();
        }
    }

    /** Takes the three parameters; the callback must be this build's own API return URL. */
    private boolean read(Uri uri) {
        try {
            sku = uri.getQueryParameter("sku");
            reference = uri.getQueryParameter("ref");
            String cb = uri.getQueryParameter("cb");
            if (sku == null || reference == null || cb == null) return false;
            if (!SKU.matcher(sku).matches() || !REFERENCE.matcher(reference).matches()) return false;
            if (!cb.startsWith(NativeConfig.API_BASE + RETURN_PATH + "?")) return false;
            callback = Uri.parse(cb);
            return true;
        } catch (RuntimeException e) {
            return false;
        }
    }

    private void restoreOrBuy() {
        try {
            helper.queryInventoryAsync(false, Collections.singletonList(sku), (result, inventory) -> {
                Purchase owned = result.isSuccess() && inventory != null ? inventory.getPurchase(sku) : null;
                if (owned != null) handOver(owned, true);
                else buy();
            });
        } catch (RuntimeException e) {
            buy();
        }
    }

    private void buy() {
        try {
            helper.launchPurchaseFlow(this, sku, (result, purchase) -> {
                if (result.isSuccess() && purchase != null) handOver(purchase, false);
                else close();
            }, reference);
        } catch (RuntimeException e) {
            close();
        }
    }

    /**
     * Posts the signed purchase to the API and opens the page it answers with. An owned purchase of another order
     * is consumed here once the API has it (the API verifies by its token whether or not it is consumed), so that
     * order's page can never leave the product blocked.
     */
    private void handOver(Purchase purchase, boolean owned) {
        String payload = purchase.getDeveloperPayload();
        boolean other = payload == null || !payload.equals(reference);
        if (other && (payload == null || !REFERENCE.matcher(payload).matches())) {
            // Not an order of ours: nothing to hand over, and it must not block the product.
            consumeThen(purchase, this::buy);
            return;
        }
        new Thread(() -> {
            String page = post(other ? payload : reference, purchase);
            runOnUiThread(() -> {
                if (page == null) {
                    close();
                } else if (owned && other) {
                    consumeThen(purchase, () -> open(page));
                } else {
                    open(page);
                }
            });
        }, "myket-handover").start();
    }

    private void consumeThen(Purchase purchase, Runnable next) {
        try {
            helper.consumeAsync(purchase, (consumed, result) -> next.run());
        } catch (RuntimeException e) {
            next.run();
        }
    }

    /** POSTs the purchase to the return URL of {@code orderReference}; the web-app page to open, or null. */
    private String post(String orderReference, Purchase purchase) {
        HttpURLConnection conn = null;
        try {
            Uri.Builder target = callback.buildUpon().clearQuery();
            for (String name : callback.getQueryParameterNames()) {
                target.appendQueryParameter(name, "reference".equals(name) ? orderReference : callback.getQueryParameter(name));
            }
            byte[] body = ("status=Successful&invoice=" + URLEncoder.encode(purchase.getOriginalJson(), "UTF-8")
                    + "&signature=" + URLEncoder.encode(purchase.getSignature(), "UTF-8")).getBytes("UTF-8");
            conn = (HttpURLConnection) new URL(target.build().toString()).openConnection();
            conn.setInstanceFollowRedirects(false);
            conn.setConnectTimeout(15000);
            conn.setReadTimeout(20000);
            conn.setRequestMethod("POST");
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "application/x-www-form-urlencoded");
            conn.setFixedLengthStreamingMode(body.length);
            try (OutputStream out = conn.getOutputStream()) {
                out.write(body);
            }
            String location = conn.getHeaderField("Location");
            if (conn.getResponseCode() != 303 || location == null) return null;
            return location.startsWith("https://" + NativeConfig.HOST + "/") ? location : null;
        } catch (Exception e) {
            return null;
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    /** Opens the web app at {@code page} (the launcher adds the app's own launch parameters). */
    private void open(String page) {
        try {
            startActivity(new Intent(this, LauncherActivity.class)
                    .setAction(Intent.ACTION_VIEW)
                    .setData(Uri.parse(page))
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP));
        } catch (RuntimeException ignored) {
            // The web app is still where the user left it.
        }
        close();
    }

    private void close() {
        if (done) return;
        done = true;
        finish();
    }

    @Override
    protected void onDestroy() {
        try {
            if (helper != null) helper.dispose();
        } catch (RuntimeException ignored) {
            // Already gone.
        }
        helper = null;
        super.onDestroy();
    }
}
