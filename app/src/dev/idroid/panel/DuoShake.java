// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

import android.content.Context;
import android.hardware.Sensor;
import android.hardware.SensorEvent;
import android.hardware.SensorEventListener;
import android.hardware.SensorManager;

/** Runs `shaken` on the main thread as the phone is shaken (ShakeGesture): an iPhone Duo unfolds or folds by it. */
final class DuoShake implements SensorEventListener {
    private final SensorManager manager;
    private final Sensor sensor;
    private final Runnable shaken;
    private final ShakeGesture gesture = new ShakeGesture();
    private boolean listening;

    DuoShake(Context c, Runnable shaken) {
        this.shaken = shaken;
        manager = c.getSystemService(SensorManager.class);
        sensor = manager != null ? manager.getDefaultSensor(Sensor.TYPE_ACCELEROMETER) : null;
    }

    void start() {
        if (sensor == null || listening) return;
        gesture.reset();
        listening = manager.registerListener(this, sensor, SensorManager.SENSOR_DELAY_GAME);
    }

    void stop() {
        if (!listening) return;
        manager.unregisterListener(this);
        listening = false;
    }

    @Override
    public void onSensorChanged(SensorEvent e) {
        if (listening && gesture.reading(e.timestamp, e.values[0], e.values[1], e.values[2])) shaken.run();
    }

    @Override
    public void onAccuracyChanged(Sensor s, int accuracy) {}
}
