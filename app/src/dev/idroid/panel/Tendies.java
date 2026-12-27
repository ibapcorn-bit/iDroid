// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.widget.Toast;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.concurrent.TimeUnit;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** A wallpaper file (.tendies) the user picks in the settings, put into iOS by `fwprep wallpaper`. */
final class Tendies {
    private Tendies() {}

    private static final int PICK = 0x5444;
    private static final long MAX_BYTES = 512L << 20;
    private static final Pattern COUNT = Pattern.compile("(?m)^wallpapers (\\d+)$");
    private static boolean busy;  // main thread

    static void pick(Activity a) {
        if (busy) return;
        // No provider knows the type: fwprep looks at the contents.
        Intent pick = new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*");
        try {
            a.startActivityForResult(pick, PICK);
        } catch (android.content.ActivityNotFoundException e) {
            Toast.makeText(a, R.string.ipa_no_picker, Toast.LENGTH_LONG).show();
        }
    }

    static void picked(Activity a, int request, int result, Intent data) {
        if (request != PICK || result != Activity.RESULT_OK || data == null || data.getData() == null || busy) return;
        Uri uri = data.getData();
        Context c = a.getApplicationContext();
        Device device = Device.current(c);
        if (!device.iphone() || !device.installed(c)) return;
        busy = true;
        Toast.makeText(c, R.string.tendies_adding, Toast.LENGTH_SHORT).show();
        new Thread(() -> {
            int count = 0;
            String error = null;
            try {
                count = add(c, uri, new File(device.home(c), "root"));
            } catch (IOException | SecurityException e) {
                error = String.valueOf(e.getMessage());
            } catch (InterruptedException e) {
                error = String.valueOf(e.getMessage());
                Thread.currentThread().interrupt();
            }
            int added = count;
            String failure = error;
            a.runOnUiThread(() -> {
                busy = false;
                done(a, device, added, failure);
            });
        }, "idroid-tendies").start();
    }

    private static void done(Activity a, Device device, int added, String failure) {
        String text = failure == null ? a.getString(R.string.tendies_added, added)
                : a.getString(R.string.tendies_failed, failure);
        if (a.isFinishing() || a.isDestroyed()) {
            Toast.makeText(a.getApplicationContext(), text, Toast.LENGTH_LONG).show();
            return;
        }
        if (failure != null) {
            Dialogs.builder(a).setMessage(text).setPositiveButton(android.R.string.ok, null).show();
            return;
        }
        Context c = a.getApplicationContext();
        Dialogs.builder(a).setTitle(text).setMessage(R.string.tendies_restart)
                .setNegativeButton(R.string.tendies_later, null)
                .setPositiveButton(R.string.tendies_restart_now, (dialog, which) -> {
                    // An app being installed, or another device by now: a later start shows them.
                    if (Installer.busy() || Device.current(c) != device) return;
                    new Thread(() -> Kernel.restartPhone(c), "idroid-restart").start();
                }).show();
    }

    private static int add(Context c, Uri uri, File root) throws IOException, InterruptedException {
        File file = File.createTempFile("wallpaper", ".tendies", c.getCacheDir());
        File log = File.createTempFile("wallpaper", ".log", c.getCacheDir());
        try {
            try (InputStream in = c.getContentResolver().openInputStream(uri);
                    FileOutputStream out = new FileOutputStream(file)) {
                if (in == null) throw new IOException("cannot open the file");
                byte[] buffer = new byte[1 << 16];
                long total = 0;
                for (int n; (n = in.read(buffer)) > 0; ) {
                    if ((total += n) > MAX_BYTES) throw new IOException("the file is too large");
                    out.write(buffer, 0, n);
                }
            }
            File fwprep = new File(c.getApplicationInfo().nativeLibraryDir, "libfwprep.so");
            Process p = new ProcessBuilder(fwprep.getPath(), "wallpaper", "-root", root.getPath(), file.getPath())
                    .redirectErrorStream(true).redirectOutput(log).start();
            if (!p.waitFor(3, TimeUnit.MINUTES)) {
                p.destroyForcibly();
                throw new IOException("it took too long");
            }
            String said = new String(Files.readAllBytes(log.toPath()), StandardCharsets.UTF_8).trim();
            Matcher m = COUNT.matcher(said);
            if (p.exitValue() != 0 || !m.find())
                throw new IOException(said.isEmpty() ? "fwprep exited with " + p.exitValue() : said);
            return Integer.parseInt(m.group(1));
        } finally {
            file.delete();
            log.delete();
        }
    }
}
