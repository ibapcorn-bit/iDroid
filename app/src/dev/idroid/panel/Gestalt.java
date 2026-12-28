// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.content.Context;
import android.content.SharedPreferences;
import android.util.Log;

import java.io.File;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/**
 * Features of other iPhones that iOS shows where MobileGestalt says the device has them. The
 * settings keep the choice for each device. `fwprep gestalt` sets it before each boot, and a safe
 * start leaves all of them out.
 */
final class Gestalt {
    private Gestalt() {}

    private static final String PREF = "gestalt_";
    /** The names fwprep has for them (tools/fwprep/gestalt.go), and the labels, in the same order. */
    static final String[] FEATURES = {"action-button", "always-on", "boot-chime", "camera-control", "charge-limit",
            "crash-detection", "pencil", "tap-to-wake", "no-parallax", "stage-manager"};
    static final int[] LABELS = {R.string.gestalt_action_button, R.string.gestalt_always_on, R.string.gestalt_boot_chime,
            R.string.gestalt_camera_control, R.string.gestalt_charge_limit, R.string.gestalt_crash_detection,
            R.string.gestalt_pencil, R.string.gestalt_tap_to_wake, R.string.gestalt_no_parallax,
            R.string.gestalt_stage_manager};

    private static final String ISLAND = "island_";
    private static final String BROKEN = "broken_";

    /** The cracked-glass overlay (BrokenScreen): a gag, per device. */
    static boolean brokenScreen(Context c, Device d) {
        return prefs(c).getBoolean(BROKEN + d.model, false);
    }

    static void brokenScreen(Context c, Device d, boolean on) {
        prefs(c).edit().putBoolean(BROKEN + d.model, on).apply();
    }

    /**
     * Whether the Dynamic Island is on. The kernel makes it, with the screen shape it needs
     * (--dynamic-island), and an iPhone 14 has the display setting's modes of it: this is that setting.
     */
    static boolean island(Context c, Device d) {
        return d == Device.PHONE ? !"off".equals(prefs(c).getString(Kernel.DYNAMIC_ISLAND, "off"))
                : prefs(c).getBoolean(ISLAND + d.model, false);
    }

    static void island(Context c, Device d, boolean on) {
        if (on == island(c, d)) return;  // an iPhone 14's mode stays the one chosen
        if (d == Device.PHONE) prefs(c).edit().putString(Kernel.DYNAMIC_ISLAND, on ? "always" : "off").apply();
        else prefs(c).edit().putBoolean(ISLAND + d.model, on).apply();
    }

    private static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences("panel", Context.MODE_PRIVATE);
    }

    static boolean[] chosen(Context c, Device d) {
        List<String> on = Arrays.asList(prefs(c).getString(PREF + d.model, "").split(","));
        boolean[] out = new boolean[FEATURES.length];
        for (int i = 0; i < out.length; i++) out[i] = on.contains(FEATURES[i]);
        return out;
    }

    static void choose(Context c, Device d, boolean[] on) {
        prefs(c).edit().putString(PREF + d.model, joined(on)).apply();
    }

    private static String joined(boolean[] on) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < on.length; i++)
            if (on[i]) b.append(b.length() == 0 ? "" : ",").append(FEATURES[i]);
        return b.toString();
    }

    /** What the settings row says: the features that are on. */
    static String summary(Context c, Device d) {
        boolean[] on = chosen(c, d);
        StringBuilder b = new StringBuilder();
        if (d != Device.DUO && island(c, d)) b.append(c.getString(R.string.settings_dynamic_island));
        if (brokenScreen(c, d)) {
            if (b.length() != 0) b.append(", ");
            b.append(c.getString(R.string.gestalt_broken_summary));
        }
        for (int i = 0; i < on.length; i++)
            if (on[i]) b.append(b.length() == 0 ? "" : ", ").append(c.getString(LABELS[i]));
        return b.length() == 0 ? c.getString(R.string.gestalt_none) : c.getString(R.string.gestalt_on, b);
    }

    /** Before launchd. A failure leaves iOS as it was. */
    static void apply(Context c, File root, Device d, boolean safe) {
        String set = safe ? "" : joined(chosen(c, d));
        // Nothing is on and nothing was: the ordinary boot starts no process for this.
        if (set.isEmpty() && !new File(root, "System/Library/Caches/idroid/gestalt.json").exists()) return;
        try {
            File fwprep = new File(c.getApplicationInfo().nativeLibraryDir, "libfwprep.so");
            List<String> command = new ArrayList<>(Arrays.asList(fwprep.getPath(), "gestalt",
                    "-root", root.getPath(), "-set", set));
            Pin.wrap(command);
            Process p = new ProcessBuilder(command).redirectErrorStream(true)
                    .redirectOutput(new File(root.getParentFile(), "fwprep-gestalt.log")).start();
            if (!BootWait.exited(p, 10)) p.destroy();
            else if (p.exitValue() != 0) Log.w("iDroid", "fwprep gestalt failed (files/fwprep-gestalt.log)");
        } catch (IOException e) {
            Log.w("iDroid", "cannot set the MobileGestalt features", e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }
}
