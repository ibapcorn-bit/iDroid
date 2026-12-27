// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

/**
 * Tells a shake of the phone from an accelerometer's readings, apart from Android: four hard
 * jolts (two strokes there and back) within 1.2 s. Steps are fewer in that time, and a knock or
 * the phone being turned is one. A shake is told once, then none for 1.5 s, so its last strokes
 * are not another.
 */
final class ShakeGesture {
    private static final float JOLT = 13f, STILL = 7f;  // m/s2 besides gravity: a jolt begins, and has ended
    private static final int JOLTS = 4;
    private static final long WITHIN = 1_200_000_000L, REST = 1_500_000_000L, GAP = 500_000_000L;
    private static final float SETTLE = 0.3f;  // seconds gravity's estimate follows the readings over

    private final long[] at = new long[JOLTS];  // the last jolts' times, a ring
    private int count;
    private float gx, gy, gz;  // gravity, as the readings average to
    private long last, restUntil;
    private boolean started, inJolt;

    void reset() {
        started = inJolt = false;
        count = 0;
    }

    /** A reading (m/s2, gravity in it) taken at `nanos`; true where it completes a shake. */
    boolean reading(long nanos, float x, float y, float z) {
        if (!started || nanos - last > GAP || nanos < last) {
            if (!started) restUntil = nanos;
            started = true;
            inJolt = false;
            count = 0;
            gx = x;
            gy = y;
            gz = z;
            last = nanos;
            return false;
        }
        float dt = (nanos - last) / 1e9f, k = dt / (SETTLE + dt);
        last = nanos;
        gx += (x - gx) * k;
        gy += (y - gy) * k;
        gz += (z - gz) * k;
        float dx = x - gx, dy = y - gy, dz = z - gz;
        float push = (float) Math.sqrt(dx * dx + dy * dy + dz * dz);
        if (inJolt) {
            if (push < STILL) inJolt = false;
            return false;
        }
        if (push < JOLT) return false;
        inJolt = true;
        if (nanos < restUntil) return false;
        at[count % JOLTS] = nanos;
        ++count;
        if (count < JOLTS || nanos - at[count % JOLTS] > WITHIN) return false;
        count = 0;
        restUntil = nanos + REST;
        return true;
    }
}
