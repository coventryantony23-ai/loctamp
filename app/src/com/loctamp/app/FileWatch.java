package com.loctamp.app;

import android.Manifest;
import android.content.Context;
import android.content.pm.PackageManager;
import android.os.Build;
import android.os.Environment;
import android.os.FileObserver;
import android.os.Handler;
import java.io.File;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * Notices files that were added, changed or deleted in shared storage.
 * Live notices come from FileObserver; a regular scan catches anything they miss.
 * Everything here runs on the one handler thread it is given.
 */
final class FileWatch {
    private static final int MAX_DIRS = 1500, MAX_FILES = 40000;
    private static final int MASK = FileObserver.CREATE | FileObserver.CLOSE_WRITE | FileObserver.DELETE
            | FileObserver.MOVED_FROM | FileObserver.MOVED_TO;

    private final Context ctx;
    private final Handler h;
    private final Store store;
    private final Map<String, FileObserver> watchers = new HashMap<String, FileObserver>();
    private final Set<String> pending = new HashSet<String>();
    private Map<String, long[]> known;

    FileWatch(Context c, Handler handler) {
        ctx = c;
        h = handler;
        store = Store.get(c);
    }

    static boolean allowed(Context c) {
        if (Build.VERSION.SDK_INT >= 30) {
            try {
                return (Boolean) Environment.class.getMethod("isExternalStorageManager").invoke(null);
            } catch (Exception e) { return false; }
        }
        return c.checkSelfPermission(Manifest.permission.READ_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED;
    }

    void stop() {
        for (FileObserver o : watchers.values()) o.stopWatching();
        watchers.clear();
    }

    void scan() {
        if (!Store.wants(ctx, Store.FILES) || !allowed(ctx)) return;
        if (known == null) known = store.files();
        boolean first = !Store.prefs(ctx).getBoolean("files_base", false);
        Set<String> seen = new HashSet<String>();
        boolean complete = walk(Environment.getExternalStorageDirectory(), seen, first);
        if (complete && !first) {
            List<String> gone = new ArrayList<String>();
            for (String p : known.keySet()) if (!seen.contains(p)) gone.add(p);
            for (String p : gone) check(p, false);
        }
        if (first) store.files(known);
        if (first) Store.prefs(ctx).edit().putBoolean("files_base", true).apply();
    }

    /** Returns false if it could not read everything, so nothing is reported as deleted by mistake. */
    private boolean walk(File start, Set<String> seen, boolean silent) {
        boolean complete = true;
        String skip = new File(Environment.getExternalStorageDirectory(), "Android").getPath();
        ArrayDeque<File> todo = new ArrayDeque<File>();
        todo.add(start);
        while (!todo.isEmpty()) {
            File dir = todo.remove();
            File[] in = dir.listFiles();
            if (in == null) { complete = false; continue; }
            watch(dir.getPath());
            for (File f : in) {
                if (f.getName().startsWith(".")) continue;
                if (f.isDirectory()) {
                    if (!f.getPath().equals(skip)) todo.add(f);
                } else if (known.containsKey(f.getPath()) || known.size() < MAX_FILES) {
                    seen.add(f.getPath());
                    check(f.getPath(), silent);
                }
            }
        }
        return complete;
    }

    private void watch(final String dir) {
        if (watchers.containsKey(dir) || watchers.size() >= MAX_DIRS) return;
        FileObserver o = new FileObserver(dir, MASK) {
            @Override public void onEvent(int event, final String name) {
                if (name == null || name.startsWith(".")) return;
                h.post(new Runnable() { public void run() { changed(dir + "/" + name); } });
            }
        };
        o.startWatching();
        watchers.put(dir, o);
    }

    /** Waits two seconds so that one save makes one entry. */
    private void changed(final String path) {
        if (!pending.add(path)) return;
        h.postDelayed(new Runnable() {
            public void run() {
                pending.remove(path);
                if (known == null || !Store.wants(ctx, Store.FILES)) return;
                File f = new File(path);
                if (f.isDirectory()) {
                    if (!f.equals(new File(Environment.getExternalStorageDirectory(), "Android")))
                        walk(f, new HashSet<String>(), false);
                } else check(path, false);
            }
        }, 2000);
    }

    private void check(String path, boolean silent) {
        File f = new File(path);
        long[] old = known.get(path);
        long[] now = f.isFile() ? new long[]{f.length(), f.lastModified()} : null;
        if (now == null && old == null) return;
        if (now != null && old != null && now[0] == old[0] && now[1] == old[1]) return;
        if (now == null) known.remove(path); else known.put(path, now);
        if (silent) return; // the first snapshot is saved in one go
        store.file(path, now);
        boolean mine = f.getName().startsWith("loctamp-") && f.getName().endsWith(".txt");
        if (mine && now != null) return; // our own saved recording
        String where = f.getName() + "\nFolder: " + f.getParent();
        if (now == null) {
            store.add(Store.FILES, "File deleted", where + "\nSize was: " + size(old[0]) + "\nLast modified: " + Report.stamp(old[1]), mine);
        } else {
            store.add(Store.FILES, old == null ? "File added" : "File modified",
                    where + "\nModified: " + Report.stamp(now[1]) + "\nSize: " + (old == null ? "" : size(old[0]) + " to ") + size(now[0]), false);
        }
    }

    private static String size(long b) { return String.format(java.util.Locale.UK, "%,d bytes", b); }
}
