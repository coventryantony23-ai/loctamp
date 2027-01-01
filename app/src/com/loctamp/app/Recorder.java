package com.loctamp.app;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.app.admin.DevicePolicyManager;
import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothDevice;
import android.content.BroadcastReceiver;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.database.ContentObserver;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.net.wifi.WifiInfo;
import android.net.wifi.WifiManager;
import android.nfc.NfcAdapter;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.IBinder;
import android.os.SystemClock;
import android.provider.Settings;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/** Runs in the background with a visible notification and writes what it sees to the log. */
public class Recorder extends Service {
    private static final String CHANNEL = "recording";
    private static final long MINUTE = 60000L;

    private Store store;
    private SharedPreferences sp;
    private HandlerThread thread, fileThread;
    private Handler h, fh;
    private FileWatch files;
    private boolean started;
    private long clockBase, lastScan;

    // ---- starting and stopping ----
    static void start(Context c, String why) {
        Intent i = new Intent(c, Recorder.class).setAction(why);
        try {
            Context.class.getMethod("startForegroundService", Intent.class).invoke(c, i);
        } catch (Exception e) {
            // Android can refuse a start from the background. The next wake-up tries again.
        }
    }

    static void begin(Context c, int days, Set<String> kinds) {
        long now = System.currentTimeMillis();
        SharedPreferences sp = Store.prefs(c);
        SharedPreferences.Editor e = sp.edit();
        for (String k : sp.getAll().keySet()) if (k.startsWith("st_")) e.remove(k);
        e.putBoolean("on", true).putInt("days", days).putLong("start", now).putLong("end", now + days * 86400000L)
                .putStringSet("kinds", kinds).putLong("alive", now).remove("files_base").remove("file_uri").commit();
        Store.get(c).clearFiles();
        Store.get(c).add(Store.SYSTEM, "Logging started", "For " + days + " days", false);
        start(c, "begin");
        Wake.schedule(c);
    }

    static void end(Context c, String title) {
        Store.get(c).add(Store.SYSTEM, title, "", false);
        Store.prefs(c).edit().putBoolean("on", false).commit();
        c.stopService(new Intent(c, Recorder.class));
    }

    @Override public IBinder onBind(Intent i) { return null; }

    @Override public void onCreate() {
        super.onCreate();
        try {
            startForeground(1, note(this, "Logging events in the background", true));
        } catch (RuntimeException e) {
            // Android refused after restarting us itself. Carry on; the hourly wake-up tries again.
        }
        store = Store.get(this);
        sp = Store.prefs(this);
        clockBase = System.currentTimeMillis() - SystemClock.elapsedRealtime();
        thread = new HandlerThread("events");
        thread.start();
        h = new Handler(thread.getLooper());
        fileThread = new HandlerThread("files");
        fileThread.start();
        fh = new Handler(fileThread.getLooper());
        files = new FileWatch(this, fh);
    }

    @Override public int onStartCommand(Intent i, int flags, int id) {
        if (!Store.on(this)) { stopSelf(); return START_NOT_STICKY; }
        final String why = i == null ? "restart" : String.valueOf(i.getAction());
        if (!started) {
            started = true;
            h.post(new Runnable() { public void run() { open(why); } });
        } else {
            h.post(new Runnable() { public void run() { check(); } });
        }
        return START_STICKY;
    }

    private void open(String why) {
        long now = System.currentTimeMillis(), alive = sp.getLong("alive", now);
        if (now - alive > 10 * MINUTE)
            store.add(Store.SYSTEM, "Gap in logging", "Nothing was recorded for some or all of " + Report.stamp(alive) + " to " + Report.stamp(now), false);
        if ("boot".equals(why)) store.add(Store.SYSTEM, "Phone started", "", false);

        IntentFilter f = new IntentFilter();
        for (String a : new String[]{Intent.ACTION_USER_PRESENT, Intent.ACTION_SHUTDOWN, Intent.ACTION_TIME_CHANGED,
                Intent.ACTION_TIMEZONE_CHANGED, Intent.ACTION_AIRPLANE_MODE_CHANGED,
                "android.hardware.usb.action.USB_STATE", WifiManager.WIFI_STATE_CHANGED_ACTION,
                "android.net.wifi.WIFI_AP_STATE_CHANGED", "android.intent.action.SIM_STATE_CHANGED",
                BluetoothAdapter.ACTION_STATE_CHANGED, BluetoothDevice.ACTION_ACL_CONNECTED,
                BluetoothDevice.ACTION_ACL_DISCONNECTED, BluetoothDevice.ACTION_BOND_STATE_CHANGED,
                NfcAdapter.ACTION_ADAPTER_STATE_CHANGED}) f.addAction(a);
        registerReceiver(rx, f, null, h);
        IntentFilter p = new IntentFilter();
        p.addAction(Intent.ACTION_PACKAGE_ADDED);
        p.addAction(Intent.ACTION_PACKAGE_REMOVED);
        p.addAction(Intent.ACTION_PACKAGE_REPLACED);
        p.addDataScheme("package");
        registerReceiver(rx, p, null, h);

        for (String k : new String[]{"adb_enabled", "adb_wifi_enabled", "development_settings_enabled"})
            observe(Settings.Global.getUriFor(k));
        for (String k : new String[]{"enabled_accessibility_services", "enabled_notification_listeners"})
            observe(Settings.Secure.getUriFor(k));

        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
            cm.registerNetworkCallback(new NetworkRequest.Builder().addTransportType(NetworkCapabilities.TRANSPORT_WIFI).build(), net);
        } catch (RuntimeException e) { /* the regular check still runs */ }
        check();
        h.postDelayed(tick, MINUTE);
    }

    private void observe(android.net.Uri u) {
        try { getContentResolver().registerContentObserver(u, false, settings); } catch (RuntimeException e) { /* checked by tick */ }
    }

    @Override public void onDestroy() {
        try { unregisterReceiver(rx); } catch (RuntimeException e) { /* was not registered */ }
        getContentResolver().unregisterContentObserver(settings);
        try { ((ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE)).unregisterNetworkCallback(net); } catch (RuntimeException e) { /* same */ }
        files.stop();
        thread.quitSafely();
        fileThread.quitSafely();
        super.onDestroy();
    }

    // ---- regular check ----
    private final Runnable tick = new Runnable() {
        public void run() {
            check();
            h.postDelayed(this, MINUTE);
        }
    };

    private void check() {
        if (!Store.on(this)) return;
        long now = System.currentTimeMillis();
        sp.edit().putLong("alive", now).apply();
        checkDebug();
        checkAccess();
        checkWifi();
        checkNfc();
        if (FileWatch.allowed(this) && (lastScan == 0 || SystemClock.elapsedRealtime() - lastScan > 30 * MINUTE)) {
            lastScan = SystemClock.elapsedRealtime();
            fh.post(new Runnable() { public void run() { files.scan(); } });
        }
        if (now >= sp.getLong("end", Long.MAX_VALUE)) {
            end(this, "Logging finished");
            Saver.auto(this, true);
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            nm.notify(2, note(this, "Recording finished. Your report is ready.", false));
            return;
        }
        Saver.auto(this, false);
    }

    /** True if a value we already knew has changed, including while the app was not running. */
    private boolean changed(String key, String value) {
        String was = sp.getString("st_" + key, null);
        if (value.equals(was)) return false;
        sp.edit().putString("st_" + key, value).apply();
        return was != null;
    }

    private void onOff(String kind, String key, String what, boolean isOn, boolean lookWhenOn) {
        if (changed(key, String.valueOf(isOn)))
            store.add(kind, what + (isOn ? " turned on" : " turned off"), "Was " + (isOn ? "off" : "on") + " before", isOn && lookWhenOn);
    }

    /** "1", "0", or null when this phone does not let apps read the setting. */
    static String global(Context c, String key) {
        try {
            String v = Settings.Global.getString(c.getContentResolver(), key);
            return v == null ? "0" : v;
        } catch (RuntimeException e) { return null; }
    }

    private void checkDebug() {
        String[][] all = {{"development_settings_enabled", "Developer options"}, {"adb_enabled", "USB debugging"}, {"adb_wifi_enabled", "Wireless debugging"}};
        for (String[] k : all) {
            String v = global(this, k[0]);
            if (v != null) onOff(Store.DEBUG, k[0], k[1], "1".equals(v), true);
        }
    }

    static Set<String> secureList(Context c, String key) {
        try {
            String v = Settings.Secure.getString(c.getContentResolver(), key);
            Set<String> s = new HashSet<String>();
            if (v != null) for (String x : v.split(":")) if (x.contains("/")) s.add(x.substring(0, x.indexOf('/')));
            return s;
        } catch (RuntimeException e) { return null; }
    }

    private void checkAccess() {
        diff("acc", "read the screen", secureList(this, "enabled_accessibility_services"));
        diff("lis", "read notifications", secureList(this, "enabled_notification_listeners"));
        Set<String> admins = new HashSet<String>();
        List<ComponentName> l = ((DevicePolicyManager) getSystemService(DEVICE_POLICY_SERVICE)).getActiveAdmins();
        if (l != null) for (ComponentName n : l) if (!n.getPackageName().equals(getPackageName())) admins.add(n.getPackageName());
        diff("adm", "act as device admin", admins);
    }

    private void diff(String key, String can, Set<String> now) {
        if (now == null) return;
        String was = sp.getString("st_" + key, null);
        Set<String> old = new HashSet<String>();
        if (was != null) old.addAll(Arrays.asList(was.split(",")));
        old.remove("");
        if (was != null && old.equals(now)) return;
        StringBuilder b = new StringBuilder();
        for (String p : now) b.append(b.length() > 0 ? "," : "").append(p);
        sp.edit().putString("st_" + key, b.toString()).apply();
        if (was == null) return;
        for (String p : now) if (!old.contains(p)) store.add(Store.ACCESS, "App can now " + can, app(p), true);
        for (String p : old) if (!now.contains(p)) store.add(Store.ACCESS, "App can no longer " + can, app(p), false);
    }

    private String app(String pkg) {
        try {
            PackageManager pm = getPackageManager();
            return pm.getApplicationInfo(pkg, 0).loadLabel(pm) + " (" + pkg + ")";
        } catch (PackageManager.NameNotFoundException e) { return pkg; }
    }

    /** {name, router MAC}; null when not on Wi-Fi; name is "" when Android hides it. */
    static String[] wifi(Context c) {
        try {
            ConnectivityManager cm = (ConnectivityManager) c.getSystemService(CONNECTIVITY_SERVICE);
            boolean up = false;
            for (Network n : cm.getAllNetworks()) {
                NetworkCapabilities nc = cm.getNetworkCapabilities(n);
                if (nc != null && nc.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) up = true;
            }
            if (!up) return null;
            WifiInfo i = ((WifiManager) c.getApplicationContext().getSystemService(WIFI_SERVICE)).getConnectionInfo();
            String name = i == null || i.getSSID() == null ? "" : i.getSSID().replaceAll("^\"|\"$", "");
            if (name.equals("<unknown ssid>") || name.equals("0x")) name = "";
            String mac = i == null || i.getBSSID() == null || i.getBSSID().startsWith("02:00:00:00:00") ? "" : i.getBSSID();
            return new String[]{name, mac};
        } catch (RuntimeException e) { return null; }
    }

    private void checkWifi() {
        String[] w = wifi(this);
        String was = sp.getString("st_wifi", null);
        if (w == null) {
            if (changed("wifi", "none")) store.add(Store.WIFI, "Left Wi-Fi", "", false);
            return;
        }
        if (w[0].length() == 0) { // connected, but Android hides the name
            if (was == null || "none".equals(was)) {
                changed("wifi", "hidden");
                if (was != null) store.add(Store.WIFI, "Joined a Wi-Fi network", "Name hidden by Android. Allow location all the time to record it.", false);
            }
            return;
        }
        if (changed("wifi", w[0] + "|" + w[1]) && !"hidden".equals(was)) {
            boolean same = was != null && was.startsWith(w[0] + "|");
            store.add(Store.WIFI, same ? "Wi-Fi access point changed" : "Joined a Wi-Fi network", w[0] + "\nRouter MAC: " + w[1], w[0], false);
        }
    }

    private void checkNfc() {
        NfcAdapter a = NfcAdapter.getDefaultAdapter(this);
        if (a != null) try { onOff(Store.NFC, "nfc", "NFC", a.isEnabled(), false); } catch (RuntimeException e) { /* NFC service busy */ }
    }

    private final ConnectivityManager.NetworkCallback net = new ConnectivityManager.NetworkCallback() {
        @Override public void onAvailable(Network n) { soon(); }
        @Override public void onLost(Network n) { soon(); }
        private void soon() {
            h.postDelayed(new Runnable() { public void run() { if (Store.on(Recorder.this)) checkWifi(); } }, 1500);
        }
    };

    private final ContentObserver settings = new ContentObserver(new Handler(android.os.Looper.getMainLooper())) {
        @Override public void onChange(boolean self) {
            h.post(new Runnable() { public void run() { if (Store.on(Recorder.this)) { checkDebug(); checkAccess(); } } });
        }
    };

    // ---- system notices ----
    private final BroadcastReceiver rx = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) {
            try { handle(i); } catch (RuntimeException e) { /* one odd notice must not stop the log */ }
        }
    };

    private void handle(Intent i) {
        if (!Store.on(this) || i.getAction() == null) return;
        String a = i.getAction();
        if (a.equals(Intent.ACTION_USER_PRESENT)) {
            store.add(Store.UNLOCK, "Phone unlocked", "", false);
        } else if (a.equals(Intent.ACTION_SHUTDOWN)) {
            sp.edit().putLong("alive", System.currentTimeMillis()).commit();
            store.add(Store.SYSTEM, "Phone turned off or restarted", "", false);
        } else if (a.equals(Intent.ACTION_TIME_CHANGED)) {
            long base = System.currentTimeMillis() - SystemClock.elapsedRealtime(), moved = base - clockBase;
            clockBase = base;
            if (Math.abs(moved) > MINUTE)
                store.add(Store.SYSTEM, "Phone clock changed", "Moved by " + moved / 1000 + " seconds. Times before and after may not line up.", true);
        } else if (a.equals(Intent.ACTION_TIMEZONE_CHANGED)) {
            store.add(Store.SYSTEM, "Time zone changed", java.util.TimeZone.getDefault().getID(), false);
        } else if (a.equals(Intent.ACTION_AIRPLANE_MODE_CHANGED)) {
            onOff(Store.NET, "air", "Airplane mode", i.getBooleanExtra("state", false), false);
        } else if (a.equals("android.hardware.usb.action.USB_STATE")) {
            boolean up = i.getBooleanExtra("connected", false);
            if (changed("usb", String.valueOf(up)))
                store.add(Store.DEBUG, up ? "Connected to a computer by USB" : "USB computer connection ended",
                        up ? "USB debugging " + (i.getBooleanExtra("adb", false) ? "on" : "off") : "", up);
        } else if (a.equals(WifiManager.WIFI_STATE_CHANGED_ACTION)) {
            int s = i.getIntExtra(WifiManager.EXTRA_WIFI_STATE, -1);
            if (s == WifiManager.WIFI_STATE_ENABLED || s == WifiManager.WIFI_STATE_DISABLED)
                onOff(Store.WIFI, "wifion", "Wi-Fi", s == WifiManager.WIFI_STATE_ENABLED, false);
        } else if (a.equals("android.net.wifi.WIFI_AP_STATE_CHANGED")) {
            int s = i.getIntExtra("wifi_state", -1);
            if (s == 13 || s == 11) onOff(Store.NET, "ap", "Hotspot", s == 13, true);
        } else if (a.equals("android.intent.action.SIM_STATE_CHANGED")) {
            String s = i.getStringExtra("ss");
            int slot = i.getIntExtra("slot", i.getIntExtra("phone", 0));
            if (("ABSENT".equals(s) || "LOADED".equals(s)) && changed("sim" + slot, s))
                store.add(Store.NET, "ABSENT".equals(s) ? "SIM removed or turned off" : "SIM inserted or turned on", "SIM slot " + (slot + 1), true);
        } else if (a.equals(BluetoothAdapter.ACTION_STATE_CHANGED)) {
            int s = i.getIntExtra(BluetoothAdapter.EXTRA_STATE, -1);
            if (s == BluetoothAdapter.STATE_ON || s == BluetoothAdapter.STATE_OFF)
                onOff(Store.BT, "bt", "Bluetooth", s == BluetoothAdapter.STATE_ON, false);
        } else if (a.startsWith("android.bluetooth.device")) {
            bluetooth(a, i);
        } else if (a.equals(NfcAdapter.ACTION_ADAPTER_STATE_CHANGED)) {
            int s = i.getIntExtra(NfcAdapter.EXTRA_ADAPTER_STATE, -1);
            if (s == NfcAdapter.STATE_ON || s == NfcAdapter.STATE_OFF) onOff(Store.NFC, "nfc", "NFC", s == NfcAdapter.STATE_ON, false);
        } else if (a.startsWith("android.intent.action.PACKAGE_") && i.getData() != null) {
            packageChange(a, i.getData().getSchemeSpecificPart(), i.getBooleanExtra(Intent.EXTRA_REPLACING, false));
        }
    }

    private void bluetooth(String a, Intent i) {
        if (!Store.wants(this, Store.BT)) return;
        BluetoothDevice d = i.getParcelableExtra(BluetoothDevice.EXTRA_DEVICE);
        if (d == null) return;
        String name = null;
        try { name = d.getName(); } catch (SecurityException e) { /* no permission yet */ }
        if (name == null) name = "No name";
        String info = name + "\nMAC: " + d.getAddress();
        if (a.equals(BluetoothDevice.ACTION_ACL_CONNECTED)) {
            boolean isNew = store.device("bt", d.getAddress(), name);
            store.add(Store.BT, "Bluetooth device connected", info + (isNew ? "\nFirst time seen" : ""), isNew);
        } else if (a.equals(BluetoothDevice.ACTION_ACL_DISCONNECTED)) {
            store.add(Store.BT, "Bluetooth device disconnected", info, false);
        } else if (a.equals(BluetoothDevice.ACTION_BOND_STATE_CHANGED)) {
            int s = i.getIntExtra(BluetoothDevice.EXTRA_BOND_STATE, -1);
            if (s == BluetoothDevice.BOND_BONDED) {
                store.device("bt", d.getAddress(), name);
                store.add(Store.BT, "Bluetooth device paired", info, true);
            } else if (s == BluetoothDevice.BOND_NONE) store.add(Store.BT, "Bluetooth device unpaired", info, false);
        }
    }

    private void packageChange(String a, String pkg, boolean replacing) {
        if (a.equals(Intent.ACTION_PACKAGE_REPLACED)) {
            store.add(Store.APPS, "App updated", app(pkg), false);
        } else if (a.equals(Intent.ACTION_PACKAGE_ADDED) && !replacing) {
            String from = null;
            try { from = getPackageManager().getInstallerPackageName(pkg); } catch (RuntimeException e) { /* already gone */ }
            store.add(Store.APPS, "App installed", app(pkg) + "\nInstalled by: " + (from == null ? "unknown, possibly ADB or a file" : app(from)),
                    !"com.android.vending".equals(from));
        } else if (a.equals(Intent.ACTION_PACKAGE_REMOVED) && !replacing) {
            store.add(Store.APPS, "App removed", pkg, false);
        }
    }

    // ---- notification ----
    static Notification note(Context c, String text, boolean ongoing) {
        NotificationManager nm = (NotificationManager) c.getSystemService(NOTIFICATION_SERVICE);
        PendingIntent open = PendingIntent.getActivity(c, 0, new Intent(c, MainActivity.class), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification.Builder b;
        try { // notification channels are newer than the library this is compiled against
            Class<?> ch = Class.forName("android.app.NotificationChannel");
            Object channel = ch.getConstructor(String.class, CharSequence.class, int.class).newInstance(CHANNEL, "Recording", 2);
            NotificationManager.class.getMethod("createNotificationChannel", ch).invoke(nm, channel);
            b = Notification.Builder.class.getConstructor(Context.class, String.class).newInstance(c, CHANNEL);
        } catch (Exception e) { b = new Notification.Builder(c); }
        return b.setSmallIcon(R.drawable.ic_note).setContentTitle("Loctamp").setContentText(text)
                .setOngoing(ongoing).setAutoCancel(!ongoing).setContentIntent(open).build();
    }
}
