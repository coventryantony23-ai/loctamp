package com.loctamp.app;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.KeyguardManager;
import android.app.admin.DevicePolicyManager;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.nfc.NfcAdapter;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.provider.Settings;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.CompoundButton;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.RadioButton;
import android.widget.RadioGroup;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

public class MainActivity extends Activity {
    private static final int SETUP = 0, HOME = 1, LOG = 2, CONNECT = 3, REPORT = 4, EVENT = 5, SAVE = 6;
    private static final int R_STOP = 1, R_CLEAR = 2, R_FOLDER = 3, R_FILE = 4, R_PERMS = 5;
    private static final int INK = 0xFF222222, GREY = 0xFF555555, LINE = 0xFFBBBBBB, SOFT = 0xFFEEEEEE, WHITE = 0xFFFFFFFF;

    private SharedPreferences sp;
    private Store store;
    private int screen = HOME, limit = 200;
    private long eventId;
    private String filter;
    private EditText noteBox;
    private LinearLayout page;
    private Set<String> ticked;
    private int days = 30;

    private abstract class Tap implements View.OnClickListener {
        public void onClick(View v) { go(); }
        abstract void go();
    }

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        sp = Store.prefs(this);
        store = Store.get(this);
        days = sp.getInt("days", 30);
        ticked = Store.kinds(this);
        screen = sp.contains("start") ? HOME : SETUP;
        if (b != null) { screen = b.getInt("screen", screen); eventId = b.getLong("event"); }
    }

    @Override protected void onSaveInstanceState(Bundle b) {
        super.onSaveInstanceState(b);
        b.putInt("screen", screen);
        b.putLong("event", eventId);
    }

    @Override protected void onResume() {
        super.onResume();
        if (Store.on(this)) Recorder.start(this, "open");
        draw();
    }

    @Override protected void onPause() { keepNote(); super.onPause(); }

    @Override public void onBackPressed() {
        if (screen == EVENT) show(LOG);
        else if (screen == SAVE) show(REPORT);
        else if (screen == HOME || !sp.contains("start")) super.onBackPressed();
        else show(HOME);
    }

    private void show(int s) { keepNote(); screen = s; draw(); }

    private void keepNote() {
        if (noteBox != null) store.answer(eventId, "note", noteBox.getText().toString().trim());
    }

    private void draw() {
        noteBox = null;
        LinearLayout root = col();
        root.setBackgroundColor(WHITE);
        root.setFitsSystemWindows(true);
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        page = col();
        page.setPadding(dp(24), dp(28), dp(24), dp(24));
        scroll.addView(page, new ViewGroup.LayoutParams(-1, -2));
        root.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1));
        switch (screen) {
            case SETUP: setup(); break;
            case LOG: log(); break;
            case CONNECT: connections(); break;
            case REPORT: report(); break;
            case EVENT: event(); break;
            case SAVE: save(); break;
            default: home();
        }
        if (sp.contains("start") && screen != EVENT && screen != SAVE && screen != SETUP) root.addView(nav());
        setContentView(root);
    }

    // ---- 1 Setup ----
    private void setup() {
        title("Record this phone");
        text("Choose how long, and what to record.", 15, GREY);
        final int[] d = {7, 30, 365};
        LinearLayout r = row();
        String[] names = {"1 week", "1 month", "1 year"};
        for (int i = 0; i < 3; i++) {
            final int n = d[i];
            r.addView(pill(names[i], days == n, new Tap() { void go() { days = n; draw(); } }), cell(i));
        }
        page.addView(r, gap(18));

        LinearLayout box = box();
        String[][] items = {
                {Store.UNLOCK, "Unlocks and wrong PINs", "Wrong PINs need device admin access"},
                {Store.DEBUG, "USB and ADB debugging", "Connected to a computer, or switched on or off"},
                {Store.WIFI, "Wi-Fi", "Network changes. Needs location"},
                {Store.BT, "Bluetooth", "Devices that pair or connect, with MAC"},
                {Store.NFC, "NFC", "Switched on or off"},
                {Store.NET, "Hotspot and SIM", "Hotspot on or off, SIM changed"},
                {Store.FILES, "File changes", "Needs access to all files"},
                {Store.APPS, "App changes", "Installed, updated or removed"},
                {Store.ACCESS, "Sensitive access", "Apps that can read your screen or alerts"}};
        for (final String[] it : items) {
            CheckBox c = new CheckBox(this);
            c.setText(two(it[1], it[2]));
            c.setTextColor(INK);
            c.setPadding(dp(10), dp(8), 0, dp(8));
            c.setChecked(ticked.contains(it[0]));
            c.setOnCheckedChangeListener(new CompoundButton.OnCheckedChangeListener() {
                public void onCheckedChanged(CompoundButton b, boolean on) { if (on) ticked.add(it[0]); else ticked.remove(it[0]); }
            });
            box.addView(c, new LinearLayout.LayoutParams(-1, -2));
        }
        page.addView(box, gap(18));
        text("A notification always shows. Chats are never recorded.", 13, GREY);
        button("Log all events", true, new Tap() { void go() { begin(new HashSet<String>(Arrays.asList(Store.KINDS))); } });
        button("Log only what I ticked", false, new Tap() { void go() {
            if (ticked.isEmpty()) toast("Tick at least one thing to record"); else begin(new HashSet<String>(ticked));
        } });
    }

    private void begin(Set<String> kinds) {
        Recorder.begin(this, days, kinds);
        ticked = new HashSet<String>(kinds);
        show(HOME);
        List<String> ask = new ArrayList<String>();
        if (Build.VERSION.SDK_INT >= 33) want(ask, "android.permission.POST_NOTIFICATIONS");
        if (Build.VERSION.SDK_INT >= 31 && kinds.contains(Store.BT)) want(ask, "android.permission.BLUETOOTH_CONNECT");
        if (kinds.contains(Store.WIFI)) {
            want(ask, Manifest.permission.ACCESS_FINE_LOCATION);
            want(ask, Manifest.permission.ACCESS_COARSE_LOCATION);
        }
        if (Build.VERSION.SDK_INT < 30 && kinds.contains(Store.FILES)) want(ask, Manifest.permission.READ_EXTERNAL_STORAGE);
        if (!ask.isEmpty()) requestPermissions(ask.toArray(new String[0]), R_PERMS);
    }

    private boolean has(String p) { return checkSelfPermission(p) == PackageManager.PERMISSION_GRANTED; }
    private void want(List<String> l, String p) { if (!has(p)) l.add(p); }

    // ---- 2 Home ----
    private void home() {
        final boolean on = Store.on(this);
        text("Loctamp", 14, GREY);
        LinearLayout box = box();
        box.setPadding(dp(18), dp(18), dp(18), dp(18));
        boolean all = Store.kinds(this).size() == Store.KINDS.length;
        box.addView(tv(on ? (all ? "Logging all events" : "Logging chosen events") : "Logging is off", 26, true, INK));
        long start = sp.getLong("start", 0), end = sp.getLong("end", 0);
        int total = sp.getInt("days", 30);
        if (on) {
            int day = (int) Math.min(total, (System.currentTimeMillis() - start) / 86400000L + 1);
            box.addView(tv("In the background, day " + day + " of " + total, 15, false, INK), gap(8));
            ProgressBar bar = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
            bar.setMax(total);
            bar.setProgress(day);
            box.addView(bar, gap(8));
            box.addView(tv("Ends " + Report.stamp(end), 13, false, GREY), gap(4));
        } else box.addView(tv("Nothing is being recorded", 15, false, INK), gap(8));
        box.addView(btn(on ? "Stop logging" : "Log all events", !on, new Tap() { void go() {
            if (on) confirm(R_STOP, "Stop logging"); else begin(new HashSet<String>(Arrays.asList(Store.KINDS)));
        } }), gap(14));
        page.addView(box, gap(14));
        if (!on) button("Change length or what to record", false, new Tap() { void go() { show(SETUP); } });
        if (on) missing();

        heading("Right now");
        line("USB debugging", state(Recorder.global(this, "adb_enabled")));
        line("Wireless debugging", state(Recorder.global(this, "adb_wifi_enabled")));
        Set<String> readers = Recorder.secureList(this, "enabled_accessibility_services");
        line("Apps that can read the screen", readers == null ? "Not available" : String.valueOf(readers.size()));

        heading("Needs a look");
        List<Ev> look = store.needsLook();
        if (look.isEmpty()) text("Nothing so far.", 15, GREY);
        for (Ev e : look) page.addView(card(e), gap(10));
    }

    private static String state(String v) { return v == null ? "Not available" : "1".equals(v) ? "On" : "Off"; }

    /** One button for each permission that is still missing for what the person chose. */
    private void missing() {
        Set<String> k = Store.kinds(this);
        final List<Object[]> todo = new ArrayList<Object[]>();
        if (Build.VERSION.SDK_INT >= 33 && !has("android.permission.POST_NOTIFICATIONS"))
            todo.add(new Object[]{"Allow notifications", perm("android.permission.POST_NOTIFICATIONS")});
        if (!((PowerManager) getSystemService(POWER_SERVICE)).isIgnoringBatteryOptimizations(getPackageName()))
            todo.add(new Object[]{"Keep running in the background", new Tap() { void go() {
                open(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, me())); } }});
        if (k.contains(Store.UNLOCK) && !Admin.active(this))
            todo.add(new Object[]{"Allow device admin, for wrong PINs", new Tap() { void go() {
                open(new Intent(DevicePolicyManager.ACTION_ADD_DEVICE_ADMIN)
                        .putExtra(DevicePolicyManager.EXTRA_DEVICE_ADMIN, Admin.name(MainActivity.this))
                        .putExtra(DevicePolicyManager.EXTRA_ADD_EXPLANATION, "Lets Loctamp record wrong PIN attempts. To uninstall Loctamp later, turn this off first."));
            } }});
        if (k.contains(Store.FILES) && !FileWatch.allowed(this))
            todo.add(new Object[]{"Allow access to all files", Build.VERSION.SDK_INT >= 30 ? new Tap() { void go() {
                open(new Intent("android.settings.MANAGE_APP_ALL_FILES_ACCESS_PERMISSION", me())); } } : perm(Manifest.permission.READ_EXTERNAL_STORAGE)});
        if (k.contains(Store.BT) && Build.VERSION.SDK_INT >= 31 && !has("android.permission.BLUETOOTH_CONNECT"))
            todo.add(new Object[]{"Allow nearby devices, for Bluetooth", perm("android.permission.BLUETOOTH_CONNECT")});
        if (k.contains(Store.WIFI)) {
            if (!has(Manifest.permission.ACCESS_FINE_LOCATION))
                todo.add(new Object[]{"Allow precise location, for Wi-Fi names", perm(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)});
            else if (Build.VERSION.SDK_INT >= 29 && !has("android.permission.ACCESS_BACKGROUND_LOCATION"))
                todo.add(new Object[]{"Allow location all the time, for Wi-Fi names", perm("android.permission.ACCESS_BACKGROUND_LOCATION")});
        }
        if (todo.isEmpty()) return;
        heading("Finish setup");
        text("Logging is running, but it can't record everything until you allow these.", 14, GREY);
        for (Object[] t : todo) button((String) t[0], false, (Tap) t[1]);
        button("Nothing happens? Open app settings", false, new Tap() { void go() { open(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, me())); } });
    }

    private Uri me() { return Uri.parse("package:" + getPackageName()); }
    private Tap perm(final String... p) { return new Tap() { void go() { requestPermissions(p, R_PERMS); } }; }

    @Override public void onRequestPermissionsResult(int code, String[] p, int[] r) {
        if (Store.on(this)) Recorder.start(this, "permissions");
        draw();
    }

    // ---- 3 Event log ----
    private void log() {
        title("Event log");
        String[] f = {null, Store.DEBUG, Store.WIFI, Store.BT, Store.NFC, Store.UNLOCK, Store.APPS, Store.FILES, Store.ACCESS, Store.NET, Store.SYSTEM};
        LinearLayout r = null;
        for (int i = 0; i < f.length; i++) {
            if (i % 3 == 0) { r = row(); page.addView(r, gap(8)); }
            final String k = f[i];
            r.addView(pill(k == null ? "All" : k.equals(Store.NET) ? "SIM" : k, k == null ? filter == null : k.equals(filter),
                    new Tap() { void go() { filter = k; limit = 200; draw(); } }), cell(i % 3));
        }
        for (int i = f.length; i % 3 != 0; i++) r.addView(new View(this), cell(i % 3));
        List<Ev> l = store.latest(filter, limit);
        if (l.isEmpty()) text("No events yet.", 15, GREY);
        String day = "";
        for (final Ev e : l) {
            String d = Report.day(e.ts);
            if (!d.equals(day)) { day = d; TextView t = tv(d, 14, true, GREY); page.addView(t, gap(18)); }
            LinearLayout row = row();
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setMinimumHeight(dp(60));
            row.addView(tv(Report.time(e.ts), 13, false, GREY), new LinearLayout.LayoutParams(dp(74), -2));
            TextView t = tv("", 15, false, INK);
            t.setText(two(e.title, first(e.info)));
            row.addView(t, new LinearLayout.LayoutParams(0, -2, 1));
            row.setOnClickListener(new Tap() { void go() { eventId = e.id; show(EVENT); } });
            page.addView(row);
            rule();
        }
        if (l.size() == limit) button("Show more", false, new Tap() { void go() { limit += 300; draw(); } });
    }

    private static String first(String s) { int i = s.indexOf('\n'); return i < 0 ? s : s.substring(0, i); }

    // ---- 4 Event and file detail ----
    private void event() {
        link("Back to log", new Tap() { void go() { show(LOG); } });
        final Ev e = store.event(eventId);
        if (e == null) { text("This event is no longer in the log.", 15, GREY); return; }
        title(e.title);
        if (e.info.length() > 0) { TextView t = text(e.info, 15, INK); t.setTextIsSelectable(true); }
        line("Logged", Report.stamp(e.ts));
        line("Phone was", e.locked ? "Locked" : "Unlocked");
        line("Last unlocked", store.lastUnlock(e.ts));
        LinearLayout b = soft();
        b.addView(tv("What this means", 15, true, INK));
        b.addView(tv(meaning(e), 14, false, INK), gap(6));
        page.addView(b, gap(18));
        heading("Was this you?");
        LinearLayout r = row();
        String[] a = {"Yes", "No", "Not sure"};
        for (int i = 0; i < 3; i++) {
            final String v = a[i];
            r.addView(pill(v, v.equals(e.answer), new Tap() { void go() { keepNote(); store.answer(e.id, "answer", v); draw(); } }), cell(i));
        }
        page.addView(r, gap(10));
        heading("Your note");
        noteBox = new EditText(this);
        noteBox.setText(e.note);
        noteBox.setHint("What were you doing, and who was near the phone?");
        noteBox.setTextSize(15);
        noteBox.setMinLines(3);
        noteBox.setGravity(Gravity.TOP);
        noteBox.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE | InputType.TYPE_TEXT_FLAG_CAP_SENTENCES);
        noteBox.setBackground(shape(WHITE, INK));
        noteBox.setPadding(dp(12), dp(12), dp(12), dp(12));
        page.addView(noteBox, gap(8));
        final String s = e.kind.equals(Store.DEBUG) ? Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS
                : e.kind.equals(Store.BT) ? Settings.ACTION_BLUETOOTH_SETTINGS
                : e.kind.equals(Store.APPS) ? Settings.ACTION_APPLICATION_SETTINGS
                : e.kind.equals(Store.ACCESS) ? Settings.ACTION_SECURITY_SETTINGS
                : e.kind.equals(Store.WIFI) ? Settings.ACTION_WIFI_SETTINGS : null;
        if (s != null) button("Open phone settings", true, new Tap() { void go() { open(new Intent(s)); } });
    }

    private static String meaning(Ev e) {
        if (e.kind.equals(Store.DEBUG)) return e.title.startsWith("Wireless debugging turned on")
                ? "Another device can be paired to control this phone. Someone had to unlock it, or already have debugging access, to turn this on."
                : "Debugging lets a computer control this phone once it is approved. If you didn't do this, turn debugging off.";
        if (e.kind.equals(Store.FILES)) return "Apps change files on their own too. Android doesn't say which app or person did it.";
        if (e.kind.equals(Store.BT)) return "A MAC address identifies a device, not a person. Some devices use a random one that changes.";
        if (e.kind.equals(Store.UNLOCK)) return "Compare the time with where you were. A wrong PIN can also be you, or the phone in a pocket.";
        if (e.kind.equals(Store.APPS)) return "Apps update on their own. Look twice at an app you didn't install.";
        if (e.kind.equals(Store.ACCESS)) return "Spying apps often use this access, but so do password managers and accessibility tools.";
        if (e.kind.equals(Store.SYSTEM)) return "This is about the recording itself. Nothing is logged while the phone is off or Loctamp is stopped.";
        return "This is often normal. It matters if you didn't do it, or if it happened close to other odd events.";
    }

    // ---- 5 Connections ----
    private void connections() {
        title("Connections");
        heading("Wireless now");
        String[] w = Recorder.wifi(this);
        line("Wi-Fi network", w == null ? "Not connected" : w[0].length() == 0 ? "Hidden by Android" : w[0]);
        line("Router MAC", w == null || w[1].length() == 0 ? "Not available" : w[1]);
        NfcAdapter n = NfcAdapter.getDefaultAdapter(this);
        line("NFC", n == null ? "Not on this phone" : n.isEnabled() ? "On" : "Off");
        heading("Bluetooth devices");
        List<String[]> bt = store.devices("bt");
        if (bt.isEmpty()) text("None recorded yet.", 15, GREY);
        for (String[] d : bt) device(d, "last seen", false);
        LinearLayout b = soft();
        b.addView(tv("Wi-Fi and NFC devices", 15, true, INK));
        b.addView(tv("Android doesn't show apps their MAC addresses. For Wi-Fi, copy them from your router.", 14, false, INK), gap(6));
        page.addView(b, gap(18));
        heading("Devices you added from the router");
        List<String[]> ro = store.devices("router");
        if (ro.isEmpty()) text("None added.", 15, GREY);
        for (String[] d : ro) device(d, "added", true);
        button("Add a device from the router", true, new Tap() { void go() { addDevice(); } });
        button("Check paired debugging devices", false, new Tap() { void go() { open(new Intent(Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS)); } });
    }

    private void device(final String[] d, String word, boolean removable) {
        TextView t = tv("", 15, false, INK);
        t.setText(two(d[0], d[1] + ", " + word + " " + d[2]));
        t.setPadding(0, dp(12), 0, dp(12));
        if (removable) t.setOnClickListener(new Tap() { void go() {
            new AlertDialog.Builder(MainActivity.this).setMessage("Remove " + d[0] + "?").setNegativeButton("Keep", null)
                    .setPositiveButton("Remove", new DialogInterface.OnClickListener() {
                        public void onClick(DialogInterface x, int w) { store.removeDevice("router", d[1]); draw(); }
                    }).show();
        } });
        page.addView(t);
        rule();
    }

    private void addDevice() {
        LinearLayout l = col();
        l.setPadding(dp(24), dp(12), dp(24), 0);
        final EditText name = new EditText(this), mac = new EditText(this);
        name.setHint("Device name");
        name.setSingleLine();
        mac.setHint("MAC address, such as 1A:2B:3C:4D:5E:6F");
        mac.setSingleLine();
        mac.setTextSize(15);
        l.addView(name);
        l.addView(mac);
        new AlertDialog.Builder(this).setTitle("Add a device").setView(l).setNegativeButton("Cancel", null)
                .setPositiveButton("Add", new DialogInterface.OnClickListener() {
                    public void onClick(DialogInterface d, int x) {
                        String m = mac.getText().toString().trim().toUpperCase(java.util.Locale.ROOT).replace('-', ':');
                        if (!m.matches("([0-9A-F]{2}:){5}[0-9A-F]{2}")) { toast("That isn't a full MAC address"); return; }
                        String nm = name.getText().toString().trim();
                        store.device("router", m, nm.length() == 0 ? "No name" : nm);
                        draw();
                    }
                }).show();
    }

    // ---- 6 Report ----
    private void report() {
        title("Report for Claude");
        text("When recording ends, copy this and paste it into Claude. You can also make one earlier.", 15, GREY);
        LinearLayout b = box();
        b.setPadding(dp(16), dp(16), dp(16), dp(16));
        b.addView(tv("What it contains", 15, true, INK));
        b.addView(tv("A prompt asking Claude to look for signs of access or changes, then your phone model, every event with its date and time, your answers and notes, and the Bluetooth and router devices with their MAC addresses.", 14, false, INK), gap(8));
        page.addView(b, gap(18));
        check("Hide Wi-Fi names", "hide_wifi", true);
        check("When copying, only events I marked \"No\" or \"Not sure\"", "marked", false);
        button("Copy prompt and log", true, new Tap() { void go() { copy(); } });
        button("Save recording file", false, new Tap() { void go() { show(SAVE); } });
    }

    private void check(String label, final String key, boolean def) {
        CheckBox c = new CheckBox(this);
        c.setText(label);
        c.setTextSize(15);
        c.setTextColor(INK);
        c.setPadding(dp(10), dp(12), 0, dp(12));
        c.setChecked(sp.getBoolean(key, def));
        c.setOnCheckedChangeListener(new CompoundButton.OnCheckedChangeListener() {
            public void onCheckedChanged(CompoundButton b, boolean on) { sp.edit().putBoolean(key, on).apply(); }
        });
        page.addView(c, gap(8));
    }

    private void copy() {
        new Thread() { @Override public void run() {
            final String t = Saver.text(MainActivity.this, sp.getBoolean("marked", false));
            runOnUiThread(new Runnable() { public void run() {
                if (t.length() > 150000) { toast("The log is too long to copy. Save it as a file and attach that."); show(SAVE); return; }
                ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("Loctamp log", t));
                toast("Copied. Now paste it into Claude.");
            } });
        } }.start();
    }

    // ---- 8 Save recording ----
    private void save() {
        link("Back to report", new Tap() { void go() { show(REPORT); } });
        title("Save recording");
        heading("Where to save");
        final int where = sp.getInt("where", 0);
        String tree = sp.getString("tree", null);
        String folder = tree == null ? "No folder chosen yet" : Uri.decode(Uri.parse(tree).getLastPathSegment());
        LinearLayout box = box();
        RadioGroup g = new RadioGroup(this);
        String[][] o = {{"This phone", where == 0 ? folder : "A folder in phone storage"}, {"SD card", where == 1 ? folder : "If your phone has one"}, {"Ask me each time", "Includes cloud apps such as Google Drive"}};
        for (int i = 0; i < 3; i++) {
            final int n = i;
            RadioButton r = new RadioButton(this);
            r.setId(i + 1);
            r.setText(two(o[i][0], o[i][1]));
            r.setTextColor(INK);
            r.setPadding(dp(10), dp(10), 0, dp(10));
            r.setChecked(where == i);
            r.setOnClickListener(new Tap() { void go() {
                if (n == sp.getInt("where", 0)) return;
                sp.edit().putInt("where", n).remove("tree").remove("file_uri").apply();
                draw();
            } });
            g.addView(r, new RadioGroup.LayoutParams(-1, -2));
        }
        box.addView(g);
        page.addView(box, gap(10));
        if (where != 2) {
            button("Choose folder", false, new Tap() { void go() { pickFolder(); } });
            heading("Save automatically");
            LinearLayout r = row();
            String[] names = {"Daily", "Weekly", "Off"};
            final int[] v = {1, 7, 0};
            for (int i = 0; i < 3; i++) {
                final int n = v[i];
                r.addView(pill(names[i], sp.getInt("every", 1) == n, new Tap() { void go() { sp.edit().putInt("every", n).apply(); draw(); } }), cell(i));
            }
            page.addView(r, gap(10));
        }
        line("File name", Saver.fileName(this));
        long saved = sp.getLong("saved", 0);
        line("Last saved", saved == 0 ? "Never" : Report.stamp(saved));
        String err = sp.getString("save_error", null);
        if (err != null) text("The last automatic save failed: " + err + ". Choose the folder again.", 14, INK);
        LinearLayout b = soft();
        b.addView(tv("Keep a copy off this phone. Anyone who unlocks it could delete the file.", 14, false, INK));
        page.addView(b, gap(18));
        button("Save now", true, new Tap() { void go() { saveNow(); } });
        button("Delete the log in this app", false, new Tap() { void go() {
            new AlertDialog.Builder(MainActivity.this).setMessage("Delete every event in the log? This can't be undone. Files you already saved stay.")
                    .setNegativeButton("Keep", null).setPositiveButton("Delete", new DialogInterface.OnClickListener() {
                        public void onClick(DialogInterface d, int w) { confirm(R_CLEAR, "Delete the log"); }
                    }).show();
        } });
    }

    private void pickFolder() { openFor(new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE), R_FOLDER); }

    private void saveNow() {
        if (sp.getInt("where", 0) == 2) {
            openFor(new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("text/plain")
                    .putExtra(Intent.EXTRA_TITLE, Saver.fileName(this)), R_FILE);
        } else if (sp.getString("tree", null) == null) pickFolder();
        else write(null);
    }

    /** Saves to one chosen file, or to the chosen folder when to is null. */
    private void write(final Uri to) {
        new Thread() { @Override public void run() {
            String m;
            try {
                if (to == null) Saver.toFolder(MainActivity.this);
                else { Saver.write(MainActivity.this, to); sp.edit().putLong("saved", System.currentTimeMillis()).apply(); }
                m = "Recording saved";
            } catch (Exception e) { m = "Not saved: " + e.getMessage(); }
            final String msg = m;
            runOnUiThread(new Runnable() { public void run() { toast(msg); if (screen == SAVE) draw(); } });
        } }.start();
    }

    // ---- PIN check and results ----
    private void confirm(int code, String what) {
        KeyguardManager k = (KeyguardManager) getSystemService(KEYGUARD_SERVICE);
        Intent i = k.createConfirmDeviceCredentialIntent(what, "Confirm it's you");
        if (i == null) done(code); // the phone has no screen lock
        else openFor(i, code);
    }

    private void done(int code) {
        if (code == R_STOP) Recorder.end(this, "Logging stopped by someone with the phone's PIN or fingerprint");
        else if (code == R_CLEAR) { store.clearLog(); store.add(Store.SYSTEM, "Log deleted", "Earlier events were removed in the app.", false); }
        draw();
    }

    @Override protected void onActivityResult(int code, int result, Intent data) {
        if (result != RESULT_OK) return;
        if (code == R_STOP || code == R_CLEAR) { done(code); return; }
        if (data == null || data.getData() == null) return;
        if (code == R_FOLDER) {
            try {
                getContentResolver().takePersistableUriPermission(data.getData(), Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
                sp.edit().putString("tree", data.getData().toString()).remove("file_uri").remove("save_error").apply();
                write(null);
            } catch (SecurityException e) { toast("Android didn't allow that folder. Choose another."); }
        } else if (code == R_FILE) write(data.getData());
    }

    private void open(Intent i) {
        try { startActivity(i); } catch (RuntimeException e) { toast("This phone doesn't have that settings page"); }
    }
    private void openFor(Intent i, int code) {
        try { startActivityForResult(i, code); } catch (RuntimeException e) { toast("This phone can't open that"); }
    }

    // ---- look ----
    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }
    private LinearLayout col() { LinearLayout l = new LinearLayout(this); l.setOrientation(LinearLayout.VERTICAL); return l; }
    private LinearLayout row() { return new LinearLayout(this); }
    private LinearLayout.LayoutParams gap(int top) {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
        p.topMargin = dp(top);
        return p;
    }
    private LinearLayout.LayoutParams cell(int i) {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(0, dp(48), 1);
        if (i > 0) p.leftMargin = dp(8);
        return p;
    }
    private GradientDrawable shape(int fill, int edge) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(fill);
        g.setCornerRadius(dp(12));
        if (edge != 0) g.setStroke(Math.max(1, dp(3) / 2), edge);
        return g;
    }
    private LinearLayout box() { LinearLayout l = col(); l.setBackground(shape(WHITE, INK)); l.setPadding(dp(12), dp(6), dp(12), dp(6)); return l; }
    private LinearLayout soft() { LinearLayout l = col(); l.setBackground(shape(SOFT, 0)); l.setPadding(dp(16), dp(14), dp(16), dp(14)); return l; }
    private TextView tv(String s, int size, boolean bold, int color) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(size);
        t.setTextColor(color);
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        return t;
    }
    private static CharSequence two(String a, String b) {
        android.text.SpannableStringBuilder s = new android.text.SpannableStringBuilder(a);
        s.setSpan(new android.text.style.StyleSpan(Typeface.BOLD), 0, a.length(), 0);
        if (b.length() == 0) return s;
        int n = s.length();
        s.append("\n").append(b);
        s.setSpan(new android.text.style.RelativeSizeSpan(0.87f), n, s.length(), 0);
        s.setSpan(new android.text.style.ForegroundColorSpan(GREY), n, s.length(), 0);
        return s;
    }
    private void title(String s) { page.addView(tv(s, 28, true, INK), gap(0)); }
    private void heading(String s) { page.addView(tv(s, 18, true, INK), gap(22)); }
    private TextView text(String s, int size, int color) { TextView t = tv(s, size, false, color); page.addView(t, gap(10)); return t; }
    private void rule() { View v = new View(this); v.setBackgroundColor(LINE); page.addView(v, new LinearLayout.LayoutParams(-1, Math.max(1, dp(1)))); }
    private void line(String a, String b) {
        LinearLayout r = row();
        r.setPadding(0, dp(12), 0, dp(12));
        r.addView(tv(a, 15, false, GREY), new LinearLayout.LayoutParams(0, -2, 1));
        TextView t = tv(b, 15, true, INK);
        t.setGravity(Gravity.END);
        t.setTextIsSelectable(true);
        r.addView(t, new LinearLayout.LayoutParams(0, -2, 1));
        page.addView(r);
        rule();
    }
    private Button btn(String s, boolean dark, Tap t) {
        Button b = new Button(this);
        b.setText(s);
        b.setAllCaps(false);
        b.setTextSize(15);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setTextColor(dark ? WHITE : INK);
        b.setBackground(shape(dark ? INK : WHITE, INK));
        b.setStateListAnimator(null);
        b.setMinHeight(dp(50));
        b.setOnClickListener(t);
        return b;
    }
    private Button pill(String s, boolean on, Tap t) { Button b = btn(s, on, t); b.setSelected(on); b.setPadding(0, 0, 0, 0); b.setTextSize(14); b.setMinHeight(0); return b; }
    private void button(String s, boolean dark, Tap t) { page.addView(btn(s, dark, t), gap(12)); }
    private void link(String s, Tap t) {
        TextView v = tv(s, 15, true, INK);
        v.setMinHeight(dp(44));
        v.setGravity(Gravity.CENTER_VERTICAL);
        v.setPaintFlags(v.getPaintFlags() | android.graphics.Paint.UNDERLINE_TEXT_FLAG);
        v.setOnClickListener(t);
        page.addView(v, new LinearLayout.LayoutParams(-2, -2));
    }
    private View card(final Ev e) {
        LinearLayout b = soft();
        b.addView(tv(e.title, 15, true, INK));
        b.addView(tv(Report.stamp(e.ts), 13, false, GREY), gap(4));
        b.setOnClickListener(new Tap() { void go() { eventId = e.id; show(EVENT); } });
        return b;
    }
    private View nav() {
        LinearLayout outer = col();
        View top = new View(this);
        top.setBackgroundColor(INK);
        outer.addView(top, new LinearLayout.LayoutParams(-1, Math.max(1, dp(1))));
        LinearLayout r = row();
        String[] n = {"Home", "Log", "Connections", "Report"};
        int[] to = {HOME, LOG, CONNECT, REPORT};
        for (int i = 0; i < 4; i++) {
            final int s = to[i];
            TextView t = tv(n[i], 13, screen == s, INK);
            t.setGravity(Gravity.CENTER);
            if (screen == s) t.setBackgroundColor(SOFT);
            t.setOnClickListener(new Tap() { void go() { show(s); } });
            r.addView(t, new LinearLayout.LayoutParams(0, dp(60), 1));
        }
        outer.addView(r);
        return outer;
    }
    private void toast(String s) { Toast.makeText(this, s, Toast.LENGTH_LONG).show(); }
}
