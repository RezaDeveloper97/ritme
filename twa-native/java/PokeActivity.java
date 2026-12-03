package web.ritme.app;

import android.app.Activity;
import android.os.Bundle;

/**
 * The web app's way to say "ask the server now" (it has just saved a reminder, for one): it navigates to
 * intent://poll#Intent;scheme=ritme-native;package=<this app>;end, which lands here. Shows nothing and is gone before
 * it would be drawn; the poll runs off the main thread (NativeChannel.poke). The web app only does this when the
 * launch URL said nv >= 2, because an older app has no such screen.
 */
public class PokeActivity extends Activity {
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        try {
            NativeChannel.poke(getApplicationContext());
        } catch (RuntimeException ignored) {
            // The timers poll anyway.
        }
        finish(); // Theme.NoDisplay: must be finished before onCreate returns
    }
}
