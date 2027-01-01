package com.loctamp.app;

import android.app.AlarmManager;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.os.SystemClock;

/** Brings the recorder back after a restart or an app update, and checks on it about once an hour. */
public class Wake extends BroadcastReceiver {
    @Override public void onReceive(Context c, Intent i) {
        if (!Store.on(c)) return;
        Recorder.start(c, Intent.ACTION_BOOT_COMPLETED.equals(i.getAction()) ? "boot" : "wake");
        if (i.getAction() != null) schedule(c);
    }

    static void schedule(Context c) {
        PendingIntent p = PendingIntent.getBroadcast(c, 0, new Intent(c, Wake.class), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        ((AlarmManager) c.getSystemService(Context.ALARM_SERVICE)).setInexactRepeating(AlarmManager.ELAPSED_REALTIME_WAKEUP,
                SystemClock.elapsedRealtime() + AlarmManager.INTERVAL_HOUR, AlarmManager.INTERVAL_HOUR, p);
    }
}
