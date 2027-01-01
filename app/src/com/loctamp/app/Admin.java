package com.loctamp.app;

import android.app.admin.DeviceAdminReceiver;
import android.app.admin.DevicePolicyManager;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;

/** Device admin is used only to be told about wrong PINs. It asks for no other power. */
public class Admin extends DeviceAdminReceiver {
    static ComponentName name(Context c) { return new ComponentName(c, Admin.class); }
    static boolean active(Context c) {
        return ((DevicePolicyManager) c.getSystemService(Context.DEVICE_POLICY_SERVICE)).isAdminActive(name(c));
    }

    @Override public void onPasswordFailed(Context c, Intent i) {
        int n = 0;
        try { n = getManager(c).getCurrentFailedPasswordAttempts(); } catch (RuntimeException e) { /* count not available */ }
        Store.get(c).add(Store.UNLOCK, "Wrong PIN entered", n > 0 ? "Wrong tries in a row: " + n : "", true);
    }

    @Override public void onDisabled(Context c, Intent i) {
        if (Store.on(c)) Store.get(c).add(Store.SYSTEM, "Loctamp lost device admin access", "Wrong PINs are no longer recorded.", true);
    }
}
