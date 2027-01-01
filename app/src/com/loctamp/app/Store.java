package com.loctamp.app;

import android.app.KeyguardManager;
import android.content.ContentValues;
import android.content.Context;
import android.content.SharedPreferences;
import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;
import android.database.sqlite.SQLiteOpenHelper;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** Everything the app remembers: the event log, devices, file snapshot and settings. */
final class Store extends SQLiteOpenHelper {
    static final String UNLOCK = "Unlock", DEBUG = "Debug", WIFI = "Wi-Fi", BT = "Bluetooth", NFC = "NFC",
            NET = "Hotspot and SIM", FILES = "Files", APPS = "Apps", ACCESS = "Access", SYSTEM = "Recording";
    static final String[] KINDS = {UNLOCK, DEBUG, WIFI, BT, NFC, NET, FILES, APPS, ACCESS};

    private static Store one;
    private final Context ctx;

    static synchronized Store get(Context c) {
        if (one == null) one = new Store(c.getApplicationContext());
        return one;
    }

    private Store(Context c) {
        super(c, "loctamp.db", null, 1);
        ctx = c;
        setWriteAheadLoggingEnabled(true); // the screen can read while a scan writes
    }

    @Override public void onCreate(SQLiteDatabase d) {
        d.execSQL("CREATE TABLE events(id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER, kind TEXT, title TEXT, info TEXT, net TEXT, locked INTEGER, look INTEGER, answer TEXT, note TEXT)");
        d.execSQL("CREATE TABLE devices(mac TEXT, name TEXT, seen INTEGER, src TEXT, PRIMARY KEY(mac, src))");
        d.execSQL("CREATE TABLE files(path TEXT PRIMARY KEY, size INTEGER, mtime INTEGER)");
    }

    @Override public void onUpgrade(SQLiteDatabase d, int a, int b) { }

    // ---- settings ----
    static SharedPreferences prefs(Context c) { return c.getSharedPreferences("loctamp", Context.MODE_PRIVATE); }
    static boolean on(Context c) { return prefs(c).getBoolean("on", false); }

    static Set<String> kinds(Context c) {
        return new HashSet<String>(prefs(c).getStringSet("kinds", new HashSet<String>(Arrays.asList(KINDS))));
    }

    static boolean wants(Context c, String kind) { return on(c) && (SYSTEM.equals(kind) || kinds(c).contains(kind)); }

    // ---- events ----
    void add(String kind, String title, String info, boolean look) { add(kind, title, info, "", look); }

    /** net holds a Wi-Fi name that also appears in info, so a report can hide it. */
    void add(String kind, String title, String info, String net, boolean look) {
        if (!SYSTEM.equals(kind) && !wants(ctx, kind)) return;
        KeyguardManager k = (KeyguardManager) ctx.getSystemService(Context.KEYGUARD_SERVICE);
        ContentValues v = new ContentValues();
        v.put("ts", System.currentTimeMillis());
        v.put("kind", kind);
        v.put("title", title);
        v.put("info", info);
        v.put("net", net);
        v.put("locked", k != null && k.isDeviceLocked() ? 1 : 0);
        v.put("look", look ? 1 : 0);
        getWritableDatabase().insert("events", null, v);
    }

    private List<Ev> query(String where, String[] args, String order) {
        List<Ev> out = new ArrayList<Ev>();
        Cursor c = getReadableDatabase().query("events", new String[]{"id", "ts", "kind", "title", "info", "net", "locked", "look", "answer", "note"}, where, args, null, null, order);
        try {
            while (c.moveToNext()) {
                Ev e = new Ev();
                e.id = c.getLong(0); e.ts = c.getLong(1); e.kind = c.getString(2); e.title = c.getString(3);
                e.info = str(c, 4); e.net = str(c, 5); e.locked = c.getInt(6) == 1; e.look = c.getInt(7) == 1;
                e.answer = str(c, 8); e.note = str(c, 9);
                out.add(e);
            }
        } finally { c.close(); }
        return out;
    }

    private static String str(Cursor c, int i) { return c.isNull(i) ? "" : c.getString(i); }

    List<Ev> latest(String kind, int limit) {
        return kind == null ? query(null, null, "id DESC LIMIT " + limit)
                : query("kind=?", new String[]{kind}, "id DESC LIMIT " + limit);
    }
    List<Ev> needsLook() { return query("look=1 AND answer IS NULL", null, "id DESC LIMIT 3"); }
    List<Ev> all() { return query(null, null, "id ASC"); }
    Ev event(long id) {
        List<Ev> l = query("id=?", new String[]{String.valueOf(id)}, null);
        return l.isEmpty() ? null : l.get(0);
    }
    String lastUnlock(long before) {
        List<Ev> l = query("kind=? AND title='Phone unlocked' AND ts<=" + before, new String[]{UNLOCK}, "id DESC LIMIT 1");
        return l.isEmpty() ? "Not recorded" : Report.time(l.get(0).ts);
    }

    void answer(long id, String col, String value) {
        ContentValues v = new ContentValues();
        v.put(col, value);
        getWritableDatabase().update("events", v, "id=?", new String[]{String.valueOf(id)});
    }

    void clearLog() {
        SQLiteDatabase d = getWritableDatabase();
        d.delete("events", null, null);
        d.delete("devices", "src='bt'", null);
    }

    // ---- devices: src is "bt" or "router" ----
    /** Returns true the first time this device is seen. */
    boolean device(String src, String mac, String name) {
        SQLiteDatabase d = getWritableDatabase();
        ContentValues v = new ContentValues();
        v.put("name", name);
        v.put("seen", System.currentTimeMillis());
        if (d.update("devices", v, "mac=? AND src=?", new String[]{mac, src}) > 0) return false;
        v.put("mac", mac);
        v.put("src", src);
        d.insert("devices", null, v);
        return true;
    }
    void removeDevice(String src, String mac) {
        getWritableDatabase().delete("devices", "mac=? AND src=?", new String[]{mac, src});
    }
    /** Each entry is {name, mac, last seen}. */
    List<String[]> devices(String src) {
        List<String[]> out = new ArrayList<String[]>();
        Cursor c = getReadableDatabase().query("devices", new String[]{"name", "mac", "seen"}, "src=?", new String[]{src}, null, null, "seen DESC");
        try {
            while (c.moveToNext()) out.add(new String[]{str(c, 0), c.getString(1), Report.stamp(c.getLong(2))});
        } finally { c.close(); }
        return out;
    }

    // ---- file snapshot ----
    Map<String, long[]> files() {
        Map<String, long[]> m = new HashMap<String, long[]>();
        Cursor c = getReadableDatabase().query("files", new String[]{"path", "size", "mtime"}, null, null, null, null, null);
        try {
            while (c.moveToNext()) m.put(c.getString(0), new long[]{c.getLong(1), c.getLong(2)});
        } finally { c.close(); }
        return m;
    }
    void file(String path, long[] now) {
        SQLiteDatabase d = getWritableDatabase();
        if (now == null) { d.delete("files", "path=?", new String[]{path}); return; }
        ContentValues v = new ContentValues();
        v.put("path", path);
        v.put("size", now[0]);
        v.put("mtime", now[1]);
        d.insertWithOnConflict("files", null, v, SQLiteDatabase.CONFLICT_REPLACE);
    }
    /** Saves the first snapshot in small steps, so nothing else waits long. */
    void files(Map<String, long[]> all) {
        List<String> paths = new ArrayList<String>(all.keySet());
        SQLiteDatabase d = getWritableDatabase();
        for (int i = 0; i < paths.size(); i += 300) {
            d.beginTransactionNonExclusive();
            try {
                for (String p : paths.subList(i, Math.min(paths.size(), i + 300))) file(p, all.get(p));
                d.setTransactionSuccessful();
            } finally { d.endTransaction(); }
        }
    }
    void clearFiles() { getWritableDatabase().delete("files", null, null); }
}
