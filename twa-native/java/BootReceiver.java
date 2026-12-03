package web.ritme.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/** The phone restarted or the app was updated: both drop the alarms, so NativeChannel's timers are armed again. */
public class BootReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context ctx, Intent intent) {
        String action = intent == null ? null : intent.getAction();
        if (!Intent.ACTION_BOOT_COMPLETED.equals(action) && !Intent.ACTION_MY_PACKAGE_REPLACED.equals(action)) return;
        try {
            NativeChannel.rearm(ctx.getApplicationContext());
        } catch (RuntimeException ignored) {
            // The next launch arms them.
        }
    }
}
