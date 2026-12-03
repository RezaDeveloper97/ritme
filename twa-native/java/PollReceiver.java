package web.ritme.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.os.Handler;
import android.os.Looper;

import java.util.concurrent.atomic.AtomicBoolean;

/**
 * One link of NativeChannel's alarm chain: arm the next alarm, then poll. The next alarm is armed first, as the retry
 * of a poll that fails, and again after the poll with what it came to, so the chain goes on whatever the poll does
 * (no network, not bound yet, the process killed half way).
 */
public class PollReceiver extends BroadcastReceiver {
    /** A broadcast has to be over in ten seconds; the poll's own timeouts normally end it well before this. */
    private static final long BUDGET_MS = 8000;

    @Override
    public void onReceive(Context context, Intent intent) {
        final Context ctx = context.getApplicationContext();
        NativeChannel.armBeforePoll(ctx);
        final PendingResult result = goAsync();
        final AtomicBoolean finished = new AtomicBoolean();
        final Handler main = new Handler(Looper.getMainLooper());
        final Runnable finish = new Runnable() {
            @Override
            public void run() {
                if (result == null || !finished.compareAndSet(false, true)) return;
                try {
                    result.finish();
                } catch (RuntimeException ignored) {
                    // Already finished by the system.
                }
            }
        };
        main.postDelayed(finish, BUDGET_MS);
        try {
            new Thread(new Runnable() {
                @Override
                public void run() {
                    int polled = NativeChannel.POLL_FAILED;
                    try {
                        polled = NativeChannel.poll(ctx, NativeChannel.BROADCAST_TIMEOUT_MS);
                    } finally {
                        NativeChannel.armAfterPoll(ctx, polled);
                        main.removeCallbacks(finish);
                        finish.run();
                    }
                }
            }, "ritme-poll-alarm").start();
        } catch (Throwable e) {
            main.removeCallbacks(finish);
            finish.run();
        }
    }
}
