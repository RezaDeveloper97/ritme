package web.ritme.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/** A reminder alarm armed by NativeChannel went off: show it. */
public class ReminderReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context ctx, Intent intent) {
        String id = intent.getStringExtra(NativeChannel.EXTRA_ID);
        String title = intent.getStringExtra(NativeChannel.EXTRA_TITLE);
        if (id == null || title == null) return;
        String body = intent.getStringExtra(NativeChannel.EXTRA_BODY);
        String url = intent.getStringExtra(NativeChannel.EXTRA_URL);
        NativeChannel.show(ctx, "r:" + id, title, body == null ? "" : body, url == null ? "/" : url);
    }
}
