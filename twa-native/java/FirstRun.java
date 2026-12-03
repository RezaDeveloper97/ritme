package web.ritme.app;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.NotificationManager;
import android.content.ComponentName;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.content.res.Resources;
import android.graphics.BitmapFactory;
import android.graphics.drawable.BitmapDrawable;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.LayerDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.PowerManager;
import android.provider.Settings;
import android.view.Gravity;

import java.util.Locale;

/**
 * What the app asks for before the web app loads, each thing once per install, one after the other:
 *
 *   1. notifications (a runtime permission since Android 13);
 *   2. leaving the app out of battery optimisation, so its poll timers (NativeChannel) run while it is closed;
 *   3. on the phones that keep a closed app from starting by itself (Xiaomi and a few more), a short note with a
 *      button to the vendor's autostart screen.
 *
 * 2 and 3 are only put when notifications are allowed: without them there is nothing to deliver. A step is marked
 * as asked before it is shown, so a step the app died under is never a second gate, and the web app opens after the
 * last step whatever the answers were. An install that answered the first question before the others existed gets
 * the others once.
 *
 * Microphone and location are not here on purpose: inside a Trusted Web Activity they belong to the browser, which
 * asks per site when the feature is first used, and an early "no" there blocks the later question for good.
 */
final class FirstRun {
    private static final String PREFS = "ritme_first_run";
    private static final String KEY_NOTIFICATIONS = "asked_notifications";
    private static final String KEY_BATTERY = "asked_battery";
    private static final String KEY_AUTOSTART = "asked_autostart";
    private static final int REQUEST_NOTIFICATIONS = 7310;
    private static final int REQUEST_BATTERY = 7311;
    private static final int REQUEST_AUTOSTART = 7312;

    private static final int NONE = 0;
    private static final int NOTIFICATIONS = 1;
    private static final int BATTERY = 2;
    private static final int AUTOSTART = 3;
    /** The user is on the vendor's autostart screen, opened from step 3's note. */
    private static final int AUTOSTART_SCREEN = 4;

    private static final String[][] XIAOMI = {
            {"com.miui.securitycenter", "com.miui.permcenter.autostart.AutoStartManagementActivity"},
    };
    private static final String[][] HUAWEI = {
            {"com.huawei.systemmanager", "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity"},
            {"com.huawei.systemmanager", "com.huawei.systemmanager.appcontrol.activity.StartupAppControlActivity"},
            {"com.huawei.systemmanager", "com.huawei.systemmanager.optimize.process.ProtectActivity"},
            {"com.hihonor.systemmanager", "com.hihonor.systemmanager.startupmgr.ui.StartupNormalAppListActivity"},
    };
    private static final String[][] OPPO = {
            {"com.coloros.safecenter", "com.coloros.safecenter.permission.startup.StartupAppListActivity"},
            {"com.coloros.safecenter", "com.coloros.safecenter.startupapp.StartupAppListActivity"},
            {"com.oppo.safe", "com.oppo.safe.permission.startup.StartupAppListActivity"},
    };
    private static final String[][] VIVO = {
            {"com.vivo.permissionmanager", "com.vivo.permissionmanager.activity.BgStartUpManagerActivity"},
            {"com.iqoo.secure", "com.iqoo.secure.ui.phoneoptimize.BgStartUpManager"},
            {"com.iqoo.secure", "com.iqoo.secure.ui.phoneoptimize.AddWhiteListActivity"},
    };

    // The launch the steps are being put on. Main thread only.
    private static Activity gated;
    private static Activity activity;
    private static Runnable open;
    private static int waiting = NONE;
    private static AlertDialog dialog;

    private FirstRun() {}

    /**
     * Whether this launch still has a step to put, so the web app must wait (LauncherActivity.shouldLaunchImmediately).
     * A launch that got "yes" here is opened by start(), always.
     */
    static boolean pending(Activity a) {
        boolean pending = false;
        try {
            pending = next(a) != NONE;
        } catch (RuntimeException ignored) {
            // A phone that cannot even be asked: open the web app.
        }
        gated = pending ? a : null;
        return pending;
    }

    /** Put the steps of a launch pending() held back; open runs after the last one. Called right after super.onCreate. */
    static void start(Activity a, Runnable open) {
        if (gated != a) return; // nothing was pending: the web app is already opening
        gated = null;
        if (a.isFinishing()) return;
        if (activity != null && activity != a) {
            // A second launcher (a tapped notification, say) takes the steps over; the first has nothing left to do.
            Activity old = activity;
            reset();
            old.finish();
        }
        activity = a;
        FirstRun.open = open;
        advance();
    }

    static void onPermissionResult(Activity a, int requestCode) {
        if (requestCode == REQUEST_NOTIFICATIONS) done(a, NOTIFICATIONS);
    }

    static void onActivityResult(Activity a, int requestCode) {
        if (requestCode == REQUEST_BATTERY) done(a, BATTERY);
        if (requestCode == REQUEST_AUTOSTART) done(a, AUTOSTART_SCREEN);
    }

    /** Back from a full screen of another app. Only the autostart screen is one; it may not report a result. */
    static void onRestart(Activity a) {
        done(a, AUTOSTART_SCREEN);
    }

    /** The launcher is going away: drop the note with it. */
    static void onDestroy(Activity a) {
        if (gated == a) gated = null;
        if (activity == a) reset();
    }

    private static void done(Activity a, int step) {
        if (activity != a || waiting != step) return;
        waiting = NONE;
        advance();
    }

    /** Show the next step that is due; when none is left (or none can be shown), open the web app. */
    private static void advance() {
        Activity a = activity;
        if (a == null) return;
        try {
            while (!a.isFinishing()) {
                int step = next(a);
                if (step == NONE) break;
                // Asked once, whatever the answer and even if the app is closed under the step: never a second gate.
                prefs(a).edit().putBoolean(key(step), true).apply();
                if (show(a, step)) {
                    waiting = step;
                    return;
                }
            }
        } catch (RuntimeException ignored) {
            // Whatever a vendor ROM threw: open the web app.
        }
        Runnable then = open;
        reset();
        if (then != null) then.run();
    }

    private static void reset() {
        AlertDialog d = dialog;
        dialog = null;
        activity = null;
        open = null;
        waiting = NONE;
        if (d != null) {
            try {
                d.dismiss(); // its dismiss listener finds no step waiting and does nothing
            } catch (RuntimeException ignored) {
                // The window is already gone.
            }
        }
    }

    private static SharedPreferences prefs(Context ctx) {
        return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private static String key(int step) {
        return step == NOTIFICATIONS ? KEY_NOTIFICATIONS : step == BATTERY ? KEY_BATTERY : KEY_AUTOSTART;
    }

    /** The first step that is due and was not put yet. */
    private static int next(Context ctx) {
        SharedPreferences p = prefs(ctx);
        if (Build.VERSION.SDK_INT >= 33 && !p.getBoolean(KEY_NOTIFICATIONS, false)
                && ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            return NOTIFICATIONS;
        }
        boolean battery = Build.VERSION.SDK_INT >= 23 && !p.getBoolean(KEY_BATTERY, false);
        boolean autostart = !p.getBoolean(KEY_AUTOSTART, false) && autostartScreens() != null;
        if (!battery && !autostart) return NONE;
        if (!notificationsAllowed(ctx)) return NONE; // kept for the launch after the user allows them
        if (battery && !batteryExempt(ctx)) return BATTERY;
        return autostart ? AUTOSTART : NONE;
    }

    private static boolean notificationsAllowed(Context ctx) {
        if (Build.VERSION.SDK_INT < 24) return true; // cannot be asked; they are on unless the user dug for the switch
        NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
        return nm != null && nm.areNotificationsEnabled();
    }

    private static boolean batteryExempt(Context ctx) {
        if (Build.VERSION.SDK_INT < 23) return true;
        PowerManager pm = (PowerManager) ctx.getSystemService(Context.POWER_SERVICE);
        return pm == null || pm.isIgnoringBatteryOptimizations(ctx.getPackageName());
    }

    /** The autostart screens of this phone's maker, or null where a closed app may start by itself anyway. */
    private static String[][] autostartScreens() {
        String maker = (Build.MANUFACTURER + " " + Build.BRAND).toLowerCase(Locale.ROOT);
        if (maker.contains("xiaomi") || maker.contains("redmi") || maker.contains("poco")) return XIAOMI;
        if (maker.contains("huawei") || maker.contains("honor")) return HUAWEI;
        if (maker.contains("oppo") || maker.contains("realme")) return OPPO;
        if (maker.contains("vivo") || maker.contains("iqoo")) return VIVO;
        return null;
    }

    /** Put one step on the screen. False when the phone would not show it: the caller moves on. */
    private static boolean show(Activity a, int step) {
        try {
            backdrop(a);
            if (step == NOTIFICATIONS) {
                if (Build.VERSION.SDK_INT < 33) return false;
                a.requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, REQUEST_NOTIFICATIONS);
                return true;
            }
            if (step == BATTERY) {
                if (Build.VERSION.SDK_INT < 23) return false;
                a.startActivityForResult(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                        Uri.parse("package:" + a.getPackageName())), REQUEST_BATTERY);
                return true;
            }
            return showAutostartNote(a);
        } catch (RuntimeException e) {
            return false;
        }
    }

    private static boolean showAutostartNote(final Activity a) {
        boolean fa = "fa".equals(language(a));
        final boolean[] toScreen = {false};
        AlertDialog d = new AlertDialog.Builder(a, dialogTheme(a))
                .setTitle(fa ? "رسیدن یادآورها" : "Getting your reminders")
                .setMessage(fa
                        ? "برای اینکه یادآورها و اعلان‌ها وقتی برنامه بسته است هم به‌موقع برسند، «شروع خودکار» (Autostart) را برای این برنامه روشن کن."
                        : "For reminders and notifications to arrive on time while the app is closed, turn on Autostart for this app.")
                .setPositiveButton(fa ? "باز کردن تنظیمات" : "Open settings", new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface which, int button) {
                        toScreen[0] = true;
                    }
                })
                .setNegativeButton(fa ? "بعداً" : "Later", null)
                .create();
        // One way out for both buttons, the back key and a tap outside.
        d.setOnDismissListener(new DialogInterface.OnDismissListener() {
            @Override
            public void onDismiss(DialogInterface which) {
                if (activity != a || waiting != AUTOSTART) return; // dropped with the launcher
                dialog = null;
                if (toScreen[0] && openAutostartScreen(a)) {
                    waiting = AUTOSTART_SCREEN;
                    return;
                }
                waiting = NONE;
                advance();
            }
        });
        d.show();
        dialog = d;
        return true;
    }

    /** The vendor's autostart screen, or the app's own settings page when none of the known ones opens. */
    private static boolean openAutostartScreen(Activity a) {
        String[][] screens = autostartScreens();
        for (int i = 0; screens != null && i < screens.length; i++) {
            try {
                a.startActivityForResult(new Intent().setComponent(new ComponentName(screens[i][0], screens[i][1])),
                        REQUEST_AUTOSTART);
                return true;
            } catch (RuntimeException ignored) {
                // Not on this phone, or not open to other apps: try the next.
            }
        }
        try {
            a.startActivityForResult(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                    Uri.parse("package:" + a.getPackageName())), REQUEST_AUTOSTART);
            return true;
        } catch (RuntimeException ignored) {
            return false;
        }
    }

    private static String language(Context ctx) {
        Configuration c = ctx.getResources().getConfiguration();
        Locale locale = Build.VERSION.SDK_INT >= 24 ? c.getLocales().get(0) : c.locale;
        return locale == null ? "" : locale.getLanguage();
    }

    /** The launcher's own theme is a bare translucent one; the note takes the phone's dialog look, light or dark. */
    private static int dialogTheme(Context ctx) {
        int night = ctx.getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK;
        if (Build.VERSION.SDK_INT < 22) return AlertDialog.THEME_DEVICE_DEFAULT_LIGHT;
        return night == Configuration.UI_MODE_NIGHT_YES
                ? android.R.style.Theme_DeviceDefault_Dialog_Alert
                : android.R.style.Theme_DeviceDefault_Light_Dialog_Alert;
    }

    /** The launcher is see-through; without this a step would float over the home screen. */
    private static void backdrop(Activity activity) {
        Resources res = activity.getResources();
        BitmapDrawable logo = new BitmapDrawable(res, BitmapFactory.decodeResource(res, R.drawable.splash));
        logo.setGravity(Gravity.CENTER);
        int color = Build.VERSION.SDK_INT >= 23
                ? res.getColor(R.color.backgroundColor, activity.getTheme())
                : res.getColor(R.color.backgroundColor);
        activity.getWindow().setBackgroundDrawable(new LayerDrawable(new Drawable[] {new ColorDrawable(color), logo}));
    }
}
