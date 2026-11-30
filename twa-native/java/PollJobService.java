package web.ritme.app;

import android.app.job.JobParameters;
import android.app.job.JobService;

/** Runs one NativeChannel.poll off the main thread, for the periodic timer and the poll right after a launch. */
public class PollJobService extends JobService {
    @Override
    public boolean onStartJob(final JobParameters params) {
        new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    NativeChannel.poll(getApplicationContext());
                } finally {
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
