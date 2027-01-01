package com.loctamp.app;

import android.content.Context;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Build;
import android.provider.DocumentsContract;
import java.io.IOException;
import java.io.OutputStream;
import java.util.List;

/** Writes the report to the place the person chose. */
final class Saver {
    static String text(Context c, boolean onlyMarked) {
        Store s = Store.get(c);
        SharedPreferences sp = Store.prefs(c);
        String phone = Build.MANUFACTURER + " " + Build.MODEL + ", Android " + Build.VERSION.RELEASE
                + "\nRecording from " + Report.stamp(sp.getLong("start", 0)) + " to " + Report.stamp(sp.getLong("end", 0)) + " (planned end)";
        return Report.build(phone, System.currentTimeMillis(), s.all(), s.devices("bt"), s.devices("router"),
                sp.getBoolean("hide_wifi", true), onlyMarked);
    }

    static String fileName(Context c) {
        SharedPreferences sp = Store.prefs(c);
        long now = System.currentTimeMillis();
        return "loctamp-" + Report.compact(sp.getLong("start", now)) + "-to-" + Report.compact(sp.getLong("end", now)) + ".txt";
    }

    static void write(Context c, Uri to) throws IOException {
        OutputStream o = c.getContentResolver().openOutputStream(to, "wt");
        if (o == null) throw new IOException("Could not open the file");
        try { o.write(text(c, false).getBytes("UTF-8")); } finally { o.close(); }
    }

    /** Saves into the chosen folder, updating the same file each time. */
    static synchronized void toFolder(Context c) throws IOException {
        SharedPreferences sp = Store.prefs(c);
        String tree = sp.getString("tree", null), old = sp.getString("file_uri", null);
        if (tree == null) throw new IOException("No folder chosen");
        boolean done = false;
        if (old != null) {
            try { write(c, Uri.parse(old)); done = true; }
            catch (Exception e) { Store.get(c).add(Store.SYSTEM, "Saved recording was missing", "Loctamp made a new copy.", true); }
        }
        if (!done) {
            try {
                Uri t = Uri.parse(tree);
                Uri dir = DocumentsContract.buildDocumentUriUsingTree(t, DocumentsContract.getTreeDocumentId(t));
                Uri made = DocumentsContract.createDocument(c.getContentResolver(), dir, "text/plain", fileName(c));
                if (made == null) throw new IOException("Could not create the file");
                write(c, made);
                sp.edit().putString("file_uri", made.toString()).apply();
            } catch (RuntimeException e) { throw new IOException("Can't use that folder any more"); }
        }
        sp.edit().putLong("saved", System.currentTimeMillis()).remove("save_error").apply();
    }

    static void auto(Context c, boolean now) {
        SharedPreferences sp = Store.prefs(c);
        int every = sp.getInt("every", 1);
        if (every == 0 || sp.getString("tree", null) == null || sp.getInt("where", 0) == 2) return;
        long t = System.currentTimeMillis();
        if (!now && t - Math.max(sp.getLong("saved", 0), sp.getLong("tried", 0)) < every * 86400000L) return;
        sp.edit().putLong("tried", t).apply();
        try { toFolder(c); } catch (Exception e) { sp.edit().putString("save_error", String.valueOf(e.getMessage())).apply(); }
    }
}
