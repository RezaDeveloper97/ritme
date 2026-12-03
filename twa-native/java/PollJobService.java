package web.ritme.app;

import android.app.job.JobParameters;
import android.app.job.JobService;

/** Runs one NativeChannel.poll off the main thread, for the periodic job and the poll right after a launch or a poke. */
public class PollJobService extends JobService {
    @Override
    public boolean onStartJob(final JobParameters params) {
        new Thread(new Runnable() {
            @Override
            public void run() {
                int polled = NativeChannel.POLL_FAILED;
                try {
                    polled = NativeChannel.poll(getApplicationContext());
                } finally {
                    NativeChannel.armAfterJob(getApplicationContext(), polled); // the alarm chain is the other timer
                    jobFinished(params, false);
                }
            }
        }, "ritme-poll").start();
        return true;
    }

    @Override
    public boolean onStopJob(JobParameters params) {
        return false; // the next period asks again from the same cursor
    }
}
