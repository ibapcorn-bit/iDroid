// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

public final class ShakeGestureTest {
    private static final long MS = 1_000_000L;

    /** Shakes told in `ms` of readings 20 ms apart: gravity on z, `push` at `hz` along x. */
    private static int run(ShakeGesture g, long fromMs, long ms, double push, double hz) {
        int told = 0;
        for (long t = 0; t < ms; t += 20)
            if (g.reading((fromMs + t) * MS, (float) (push * Math.sin(2 * Math.PI * hz * t / 1000.0)), 0f, 9.81f)) ++told;
        return told;
    }

    private static void check(boolean ok, String what) {
        if (!ok) throw new AssertionError(what);
    }

    public static void main(String[] args) {
        check(run(new ShakeGesture(), 0, 5000, 0, 1) == 0, "lying still");
        check(run(new ShakeGesture(), 0, 1200, 30, 4) == 1, "a shake is told once");
        check(run(new ShakeGesture(), 0, 5000, 8, 2) == 0, "walking");
        check(run(new ShakeGesture(), 0, 5000, 9.8, 0.5) == 0, "turning the phone");

        ShakeGesture g = new ShakeGesture();
        check(run(g, 0, 1000, 30, 4) == 1, "the first shake");
        check(run(g, 1000, 2000, 0, 1) == 0, "at rest after it");
        check(run(g, 3000, 1000, 30, 4) == 1, "the second shake");

        // One knock: a single jolt.
        ShakeGesture k = new ShakeGesture();
        check(run(k, 0, 1000, 0, 1) == 0, "before the knock");
        check(!k.reading(1000 * MS, 60f, 0f, 9.81f), "a knock");
        check(run(k, 1020, 2000, 0, 1) == 0, "after the knock");

        // Readings that stop and start again (the app left and opened) join no jolts.
        ShakeGesture s = new ShakeGesture();
        check(run(s, 0, 300, 30, 4) == 0, "half a shake");
        check(run(s, 2000, 300, 30, 4) == 0, "and the other half later");
        System.out.println("ShakeGestureTest: ok");
    }
}
