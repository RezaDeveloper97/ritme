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
import android.os.SystemClock;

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
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * Ritme's own notification channel: no push service, no browser. The app keeps a random secret, hands it to the web
 * app it opens (the launch URL's hash) so the signed-in user binds it to the account, and asks the API on a timer
 * for new notifications and the reminders of the coming hours. Contract: POST /push/native/poll in
 * backend-go/api/openapi.yaml. Nothing a poll returns is logged or stored beyond the cursor and the armed alarm ids.
 *
 * The timer has two paths, because neither is kept on every phone: JobScheduler jobs (PollJobService; some vendor
 * ROMs never run the periodic one) and a chain of alarms (PollReceiver: each alarm polls and arms the next). After a
 * launch the chain polls in a burst, so a reminder made in the first minutes is armed without waiting a whole period,
 * and a poll that did not get through is tried again a few times within minutes before the chain is back on the period.
 */
final class NativeChannel {
    static final int JOB_PERIODIC = 7301;
    static final int JOB_NOW = 7302;
    private static final int REQUEST_POLL_ALARM = 7303;
    /** The native channel's version, told to the web app in the launch URL (nv): 2 = the app answers a poke (PokeActivity). */
    private static final int VERSION = 2;
    private static final String PREFS = "ritme_native";
    private static final String KEY_TOKEN = "token";
    private static final String KEY_CURSOR = "cursor";
    private static final String KEY_PERIOD = "period_s";
    private static final String KEY_ALARMS = "alarms";
    private static final String KEY_LAUNCH = "launch_ms";
    private static final String KEY_POKE = "poke_ms";
    private static final String KEY_RETRY = "retry";
    private static final String CHANNEL_ID = "ritme_general";
    private static final int DEFAULT_PERIOD_S = 1800;
    private static final int MIN_PERIOD_S = 900; // Android's floor for a periodic job
    private static final int MAX_PERIOD_S = 86400;
    private static final int TIMEOUT_MS = 20000;
    /** For a poll inside a broadcast (PollReceiver), which has to be over in well under ten seconds. */
    static final int BROADCAST_TIMEOUT_MS = 4000;
    /** When the alarm chain polls, counted from the last launch; after the last one it is every period. */
    private static final long[] LAUNCH_BURST_MS = {20000, 60000, 120000, 240000, 480000, 900000};
    /** The same, counted from a poke by the web app. */
    private static final long[] POKE_BURST_MS = {3000, 20000};
    private static final long MIN_ALARM_GAP_MS = 2000;
    private static final long MIN_POKE_GAP_MS = 10000;
    /**
     * How long the chain waits after a poll that did not get through, by how many in a row there were: tried again
     * 1, 3 and 7 minutes after the first one. One more failure ends the run and the chain is back on the period.
     */
    private static final long[] RETRY_GAP_MS = {60000, 120000, 240000};
    /** What a poll came to. */
    static final int POLL_OK = 0;
    /** 404: the secret is not bound to an account yet. An answer, so nothing to try again. */
    static final int POLL_UNBOUND = 1;
    /** No network, a timeout, a server error, an unreadable answer. */
    static final int POLL_FAILED = 2;
    /** Another poll was running in the process; that one has the result. */
    static final int POLL_BUSY = 3;
    /** One poll at a time in the process: the job and the alarm may come due together. */
    private static final AtomicBoolean POLLING = new AtomicBoolean();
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

    /**
     * The launch URL with the secret and the channel's version in its hash (#nd=<secret>&nv=<version>), for the web
     * app to bind. A store build adds its payment channel (&pc=bazaar): the web app sends it with every checkout and
     * the API picks that store's payment service. A URL that has a hash of its own is left alone.
     */
    static Uri withToken(Context ctx, Uri uri) {
        if (uri == null || uri.getFragment() != null) return uri;
        String hash = "nd=" + token(ctx) + "&nv=" + VERSION;
        if (!NativeConfig.PAY_CHANNEL.isEmpty()) hash += "&pc=" + NativeConfig.PAY_CHANNEL;
        return uri.buildUpon().encodedFragment(hash).build();
    }

    /** Called on every launch: keep both timers armed and ask soon (the user may have just signed in). */
    static void start(Context ctx) {
        try {
            prefs(ctx).edit().putLong(KEY_LAUNCH, System.currentTimeMillis()).apply();
            arm(ctx);
        } catch (RuntimeException ignored) {
            // As below: never in the way of a launch.
        }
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

    /** The web app asked for a poll now (PokeActivity): it has just made something this phone should know about. */
    static void poke(Context ctx) {
        try {
            SharedPreferences p = prefs(ctx);
            long now = System.currentTimeMillis();
            long last = p.getLong(KEY_POKE, 0);
            if (last <= now && now - last < MIN_POKE_GAP_MS) return; // the poll already on its way covers this one
            p.edit().putLong(KEY_POKE, now).apply();
            arm(ctx);
        } catch (RuntimeException ignored) {
            // The job below is the other path.
        }
        try {
            JobScheduler js = (JobScheduler) ctx.getSystemService(Context.JOB_SCHEDULER_SERVICE);
            if (js == null) return;
            js.schedule(new JobInfo.Builder(JOB_NOW, new ComponentName(ctx, PollJobService.class))
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                    .setOverrideDeadline(5000)
                    .build());
        } catch (RuntimeException ignored) {
            // The alarm above is the other path.
        }
    }

    /**
     * After a reboot or an app update, which both drop the alarms (the reminders' too, until a poll gets through): arm
     * the chain again with the burst of a launch, and check the periodic job.
     */
    static void rearm(Context ctx) {
        try {
            prefs(ctx).edit().putLong(KEY_LAUNCH, System.currentTimeMillis()).putInt(KEY_RETRY, 0).apply();
        } catch (RuntimeException ignored) {
            // Armed below all the same, on the period.
        }
        arm(ctx);
        try {
            schedule(ctx, prefs(ctx).getInt(KEY_PERIOD, DEFAULT_PERIOD_S), false);
        } catch (RuntimeException ignored) {
            // The alarm chain is armed either way.
        }
    }

    /** Arm the chain's next alarm (PollReceiver). There is one alarm at a time: arming again moves it. */
    static void arm(Context ctx) {
        long delay = DEFAULT_PERIOD_S * 1000L;
        try {
            delay = nextDelay(ctx);
        } catch (RuntimeException ignored) {
            // Unreadable prefs: the default period.
        }
        armIn(ctx, delay);
    }

    /** Arm the chain only when it has no alarm, for a poll that came by the other path (it must not push the alarm away). */
    static void armIfMissing(Context ctx) {
        try {
            if (pollIntent(ctx, false) == null) arm(ctx);
        } catch (RuntimeException ignored) {
            // Left to the next launch.
        }
    }

    /**
     * Arm the chain for a poll that is about to start, as if it were going to fail (PollReceiver). A poll cut off
     * half way (the broadcast's time is up, the process killed) then still has its retry; settle() puts it right when
     * the poll does answer.
     */
    static void armBeforePoll(Context ctx) {
        settle(ctx, POLL_FAILED);
        arm(ctx);
    }

    /** Arm the chain after a poll that PollReceiver started with armBeforePoll. */
    static void armAfterPoll(Context ctx, int result) {
        if (result == POLL_OK || result == POLL_UNBOUND) settle(ctx, result); // a failure is already counted
        arm(ctx); // the period may have changed with the answer
    }

    /**
     * Arm the chain after a poll that came by the other path (PollJobService). It must not push the chain's alarm
     * away, so the alarm is only moved to bring a retry in, or armed when there is none.
     */
    static void armAfterJob(Context ctx, int result) {
        settle(ctx, result);
        try {
            if (result == POLL_FAILED && prefs(ctx).getInt(KEY_RETRY, 0) > 0) {
                arm(ctx);
                return;
            }
        } catch (RuntimeException ignored) {
            // As without a retry.
        }
        armIfMissing(ctx);
    }

    /**
     * Keep count of the polls that failed in a row, which is what nextDelay() takes the retry from. An answer (also
     * "not bound") ends the run; so does the failure after the last retry, and the one after that starts a new run.
     */
    private static void settle(Context ctx, int result) {
        if (result == POLL_BUSY) return;
        try {
            SharedPreferences p = prefs(ctx);
            int failed = p.getInt(KEY_RETRY, 0);
            int next = 0;
            if (result == POLL_FAILED && failed >= 0 && failed < RETRY_GAP_MS.length) next = failed + 1;
            if (next != failed) p.edit().putInt(KEY_RETRY, next).apply();
        } catch (RuntimeException ignored) {
            // Without the count the chain is on the period.
        }
    }

    /**
     * How long until the chain's next poll: the retry after a failed poll or the next burst step after a launch or a
     * poke, whichever is sooner, else one period.
     */
    private static long nextDelay(Context ctx) {
        SharedPreferences p = prefs(ctx);
        long now = System.currentTimeMillis();
        long delay = period(p.getInt(KEY_PERIOD, DEFAULT_PERIOD_S)) * 1000L;
        int failed = p.getInt(KEY_RETRY, 0);
        if (failed > 0 && failed <= RETRY_GAP_MS.length) delay = Math.min(delay, RETRY_GAP_MS[failed - 1]);
        delay = burstStep(delay, now, p.getLong(KEY_LAUNCH, 0), LAUNCH_BURST_MS);
        return burstStep(delay, now, p.getLong(KEY_POKE, 0), POKE_BURST_MS);
    }

    private static long burstStep(long delay, long now, long from, long[] steps) {
        if (from <= 0 || from > now) return delay; // never happened, or the clock was set back
        for (long step : steps) {
            long left = from + step - now;
            if (left >= MIN_ALARM_GAP_MS) return Math.min(delay, left);
        }
        return delay;
    }

    private static int period(int seconds) {
        return Math.max(MIN_PERIOD_S, Math.min(MAX_PERIOD_S, seconds));
    }

    private static void armIn(Context ctx, long delayMs) {
        try {
            AlarmManager am = (AlarmManager) ctx.getSystemService(Context.ALARM_SERVICE);
            if (am == null) return;
            // Elapsed time, not the wall clock: a changed date must not stall the chain.
            setAlarm(am, AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + delayMs, pollIntent(ctx, true));
        } catch (RuntimeException ignored) {
            // A phone that refuses the alarm still has the jobs.
        }
    }

    private static PendingIntent pollIntent(Context ctx, boolean create) {
        Context app = ctx.getApplicationContext();
        int flags = PendingIntent.FLAG_IMMUTABLE | (create ? PendingIntent.FLAG_UPDATE_CURRENT : PendingIntent.FLAG_NO_CREATE);
        return PendingIntent.getBroadcast(app, REQUEST_POLL_ALARM, new Intent(app, PollReceiver.class), flags);
    }

    /** As exact as the phone allows, and also while it is idle. Without the exact-alarm right it is within a few minutes. */
    private static void setAlarm(AlarmManager am, int type, long at, PendingIntent pi) {
        if (Build.VERSION.SDK_INT < 23) {
            am.setExact(type, at, pi);
            return;
        }
        if (Build.VERSION.SDK_INT < 31 || am.canScheduleExactAlarms()) {
            try {
                am.setExactAndAllowWhileIdle(type, at, pi);
                return;
            } catch (SecurityException ignored) {
                // The right was taken away in between.
            }
        }
        am.setAndAllowWhileIdle(type, at, pi);
    }

    /** Arm the periodic poll. An already armed timer with the same period is left alone: re-arming restarts it. */
    private static void schedule(Context ctx, int seconds, boolean force) {
        int period = period(seconds);
        SharedPreferences p = prefs(ctx);
        int stored = p.getInt(KEY_PERIOD, DEFAULT_PERIOD_S);
        if (stored != period) p.edit().putInt(KEY_PERIOD, period).apply(); // the alarm chain reads it too
        JobScheduler js = (JobScheduler) ctx.getSystemService(Context.JOB_SCHEDULER_SERVICE);
        if (js == null) return;
        boolean armed = false;
        for (JobInfo job : js.getAllPendingJobs()) {
            if (job.getId() == JOB_PERIODIC) armed = true;
        }
        if (armed && !force && stored == period) return;
        js.schedule(new JobInfo.Builder(JOB_PERIODIC, new ComponentName(ctx, PollJobService.class))
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setPeriodic(period * 1000L)
                .setPersisted(true) // survives a reboot (RECEIVE_BOOT_COMPLETED)
                .build());
    }

    /**
     * One poll, on the caller's (background) thread. Any failure is silent: the next poll starts from the same cursor.
     * Returns one of the POLL_ results, for the caller to arm the chain with.
     */
    static int poll(Context ctx) {
        return poll(ctx, TIMEOUT_MS);
    }

    /** The same with its own connect and read timeout. A poll that finds another one running leaves it to that one. */
    static int poll(Context ctx, int timeoutMs) {
        if (!POLLING.compareAndSet(false, true)) return POLL_BUSY;
        HttpURLConnection conn = null;
        try {
            SharedPreferences p = prefs(ctx);
            long cursor = p.getLong(KEY_CURSOR, 0);
            conn = (HttpURLConnection) new URL(NativeConfig.API_BASE + "/api/v1/push/native/poll").openConnection();
            conn.setConnectTimeout(timeoutMs);
            conn.setReadTimeout(timeoutMs);
            conn.setRequestMethod("POST");
            conn.setDoOutput(true);
            conn.setRequestProperty("Content-Type", "application/json");
            conn.setRequestProperty("Accept", "application/json");
            conn.setRequestProperty("X-Device-Token", token(ctx));
            try (OutputStream out = conn.getOutputStream()) {
                out.write(new JSONObject().put("ack", cursor).toString().getBytes(StandardCharsets.UTF_8));
            }
            int status = conn.getResponseCode();
            if (status == 404) return POLL_UNBOUND;
            if (status != 200) return POLL_FAILED;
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
            return POLL_OK;
        } catch (Exception ignored) {
            return POLL_FAILED; // no network, a bad answer: the chain tries again soon, from the same cursor
        } finally {
            if (conn != null) conn.disconnect();
            POLLING.set(false);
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
            setAlarm(am, AlarmManager.RTC_WAKEUP, when, pi);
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
