package web.ritme.app;

import android.app.AlarmManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.job.JobInfo;
import android.app.job.JobScheduler;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Build;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.util.HashSet;
import java.util.Set;

/**
 * Ritme's own notification channel: no push service, no browser. The app keeps a random secret, hands it to the web
 * app it opens (the launch URL's hash) so the signed-in user binds it to the account, and asks the API on a timer
 * (PollJobService) for new notifications and the reminders of the coming hours. Contract: POST /push/native/poll in
 * backend-go/api/openapi.yaml. Nothing a poll returns is logged or stored beyond the cursor and the armed alarm ids.
 */
final class NativeChannel {
    static final int JOB_PERIODIC = 7301;
    static final int JOB_NOW = 7302;
    private static final String PREFS = "ritme_native";
    private static final String KEY_TOKEN = "token";
    private static final String KEY_CURSOR = "cursor";
    private static final String KEY_PERIOD = "period_s";
    private static final String KEY_ALARMS = "alarms";
    private static final String CHANNEL_ID = "ritme_general";
    private static final int DEFAULT_PERIOD_S = 1800;
    private static final int MIN_PERIOD_S = 900; // Android's floor for a periodic job
    private static final int MAX_PERIOD_S = 86400;
    private static final int TIMEOUT_MS = 20000;
    static final String EXTRA_ID = "id";
    static final String EXTRA_TITLE = "title";
    static final String EXTRA_BODY = "body";
    static final String EXTRA_URL = "url";

    private NativeChannel() {}

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getApplicationContext().getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    /** The device secret: 32 random bytes in lower-case hex, made once per install. */
    static synchronized String token(Context ctx) {
        SharedPreferences p = prefs(ctx);
        String token = p.getString(KEY_TOKEN, null);
        if (token != null && token.length() == 64) return token;
        byte[] raw = new byte[32];
        new SecureRandom().nextBytes(raw);
        StringBuilder hex = new StringBuilder(64);
        for (byte b : raw) hex.append(String.format("%02x", b));
        token = hex.toString();
        p.edit().putString(KEY_TOKEN, token).apply();
        return token;
    }

    /** The launch URL with the secret in its hash, for the web app to bind. A URL that has a hash of its own is left alone. */
    static Uri withToken(Context ctx, Uri uri) {
        if (uri == null || uri.getFragment() != null) return uri;
        return uri.buildUpon().encodedFragment("nd=" + token(ctx)).build();
    }

    /** Called on every launch: keep the timer armed and ask once now (the user may have just signed in). */
    static void start(Context ctx) {
        try {
            schedule(ctx, prefs(ctx).getInt(KEY_PERIOD, DEFAULT_PERIOD_S), false);
            JobScheduler js = (JobScheduler) ctx.getSystemService(Context.JOB_SCHEDULER_SERVICE);
            if (js == null) return;
            js.schedule(new JobInfo.Builder(JOB_NOW, new ComponentName(ctx, PollJobService.class))
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                    .setMinimumLatency(15000) // after the web app had time to bind the secret
                    .setOverrideDeadline(60000)
                    .build());
        } catch (RuntimeException ignored) {
            // The channel is an extra: a phone that refuses the job must still open the app.
        }
    }

    /** Arm the periodic poll. An already armed timer with the same period is left alone: re-arming restarts it. */
    private static void schedule(Context ctx, int seconds, boolean force) {
        JobScheduler js = (JobScheduler) ctx.getSystemService(Context.JOB_SCHEDULER_SERVICE);
        if (js == null) return;
        int period = Math.max(MIN_PERIOD_S, Math.min(MAX_PERIOD_S, seconds));
        SharedPreferences p = prefs(ctx);
        boolean armed = false;
        for (JobInfo job : js.getAllPendingJobs()) {
            if (job.getId() == JOB_PERIODIC) armed = true;
        }
        if (armed && !force && p.getInt(KEY_PERIOD, DEFAULT_PERIOD_S) == period) return;
        p.edit().putInt(KEY_PERIOD, period).apply();
        js.schedule(new JobInfo.Builder(JOB_PERIODIC, new ComponentName(ctx, PollJobService.class))
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setPeriodic(period * 1000L)
                .setPersisted(true) // survives a reboot (RECEIVE_BOOT_COMPLETED)
                .build());
    }

    /** One poll, on the caller's (background) thread. Any failure is silent: the next poll starts from the same cursor. */
    static void poll(Context ctx) {
        HttpURLConnection conn = null;
        try {
            SharedPreferences p = prefs(ctx);
            long cursor = p.getLong(KEY_CURSOR, 0);
            conn = (HttpURLConnection) new URL(NativeConfig.API_BASE + "/api/v1/push/native/poll").openConnection();
            conn.setConnectTimeout(TIMEOUT_MS);
            conn.setReadTimeout(TIMEOUT_MS);
            conn.setRequestMethod("POST");
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "application/json");
            conn.setRequestProperty("Accept", "application/json");
            conn.setRequestProperty("X-Device-Token", token(ctx));
            try (OutputStream out = conn.getOutputStream()) {
                out.write(new JSONObject().put("ack", cursor).toString().getBytes(StandardCharsets.UTF_8));
            }
            if (conn.getResponseCode() != 200) return; // 404 = not bound to an account yet
            JSONObject data = new JSONObject(read(conn.getInputStream())).getJSONObject("data");

            JSONArray notices = data.optJSONArray("notifications");
            for (int i = 0; notices != null && i < notices.length(); i++) {
                JSONObject n = notices.getJSONObject(i);
                show(ctx, "n:" + n.getLong("id"), n.optString("title"), n.optString("body"), n.optString("url", "/"));
            }
            // Confirmed with the next poll, once these are on the screen.
            p.edit().putLong(KEY_CURSOR, Math.max(cursor, data.optLong("cursor", cursor))).apply();

            armReminders(ctx, data.optJSONArray("reminders"));
            schedule(ctx, data.optInt("next_poll_seconds", DEFAULT_PERIOD_S), false);
        } catch (Exception ignored) {
            // No network, a bad answer: try again at the next poll.
        } finally {
            if (conn != null) conn.disconnect();
        }
    }

    private static String read(InputStream in) throws java.io.IOException {
        try (InputStream src = in; ByteArrayOutputStream buf = new ByteArrayOutputStream()) {
            byte[] chunk = new byte[4096];
            int n;
            while ((n = src.read(chunk)) > 0) {
                buf.write(chunk, 0, n);
                if (buf.size() > 512 * 1024) throw new java.io.IOException("answer too large");
            }
            return new String(buf.toByteArray(), StandardCharsets.UTF_8);
        }
    }

    /** Replace the armed reminder alarms with the server's list (it is already filtered and rendered). */
    private static void armReminders(Context ctx, JSONArray reminders) throws org.json.JSONException {
        AlarmManager am = (AlarmManager) ctx.getSystemService(Context.ALARM_SERVICE);
        if (am == null || reminders == null) return;
        SharedPreferences p = prefs(ctx);
        Set<String> before = p.getStringSet(KEY_ALARMS, new HashSet<String>());
        Set<String> now = new HashSet<>();
        long at = System.currentTimeMillis();
        for (int i = 0; i < reminders.length(); i++) {
            JSONObject r = reminders.getJSONObject(i);
            String id = r.optString("id");
            long when = r.optLong("at_ms", 0);
            if (id.isEmpty() || when <= at) continue;
            now.add(id);
            PendingIntent pi = reminderIntent(ctx, id, r.optString("title"), r.optString("body"), r.optString("url", "/"), true);
            if (Build.VERSION.SDK_INT >= 31 && !am.canScheduleExactAlarms()) {
                am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, when, pi); // within a few minutes
            } else if (Build.VERSION.SDK_INT >= 23) {
                am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, when, pi);
            } else {
                am.setExact(AlarmManager.RTC_WAKEUP, when, pi);
            }
        }
        for (String id : before) {
            if (now.contains(id)) continue;
            PendingIntent stale = reminderIntent(ctx, id, "", "", "/", false);
            if (stale != null) {
                am.cancel(stale);
                stale.cancel();
            }
        }
        p.edit().putStringSet(KEY_ALARMS, now).apply();
    }

    private static PendingIntent reminderIntent(Context ctx, String id, String title, String body, String url, boolean create) {
        Intent intent = new Intent(ctx, ReminderReceiver.class)
                .setData(Uri.parse("ritme-reminder:" + Uri.encode(id))) // one PendingIntent per reminder
                .putExtra(EXTRA_ID, id).putExtra(EXTRA_TITLE, title).putExtra(EXTRA_BODY, body).putExtra(EXTRA_URL, url);
        int flags = PendingIntent.FLAG_IMMUTABLE | (create ? PendingIntent.FLAG_UPDATE_CURRENT : PendingIntent.FLAG_NO_CREATE);
        return PendingIntent.getBroadcast(ctx, 0, intent, flags);
    }

    /** Post one Android notification; a tap opens the app on url. The same tag replaces itself instead of stacking. */
    static void show(Context ctx, String tag, String title, String body, String url) {
        NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null || title == null || title.isEmpty()) return;
        if (!url.startsWith("/") || url.startsWith("//")) url = "/";
        Intent open = new Intent(Intent.ACTION_VIEW, Uri.parse("https://" + NativeConfig.HOST + url))
                .setClass(ctx, LauncherActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        PendingIntent tap = PendingIntent.getActivity(ctx, tag.hashCode(), open,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= 26) {
            nm.createNotificationChannel(new NotificationChannel(CHANNEL_ID,
                    ctx.getString(R.string.appName), NotificationManager.IMPORTANCE_DEFAULT));
            b = new Notification.Builder(ctx, CHANNEL_ID);
        } else {
            b = new Notification.Builder(ctx);
        }
        b.setSmallIcon(R.drawable.ic_notification_icon)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(new Notification.BigTextStyle().bigText(body))
                .setContentIntent(tap)
                .setAutoCancel(true)
                .setShowWhen(true);
        try {
            nm.notify(tag, 1, b.build());
        } catch (SecurityException ignored) {
            // Notifications are off for the app: nothing to show.
        }
    }
}
