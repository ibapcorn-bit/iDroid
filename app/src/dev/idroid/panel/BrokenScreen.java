// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RadialGradient;
import android.graphics.Shader;
import android.view.MotionEvent;
import android.view.View;

import java.util.Random;

/**
 * A cracked-glass overlay drawn over the panel: a "Broken screen" gag (Gestalt.brokenScreen),
 * toggled in the Hidden features menu. It draws only lines over a transparent view, touches it
 * nothing (onTouchEvent returns false, so taps reach the panel below), and runs no GPU work of
 * the guest's, so it cannot disturb iOS's rendering.
 */
final class BrokenScreen extends View {
    private final Paint white = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint dark = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint glow = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path cracks = new Path();
    private float cx, cy;

    BrokenScreen(Context c) {
        super(c);
        setClickable(false);
        setFocusable(false);
        white.setStyle(Paint.Style.STROKE);
        white.setColor(Color.argb(217, 255, 255, 255));
        dark.setStyle(Paint.Style.STROKE);
        dark.setColor(Color.argb(46, 0, 0, 0));
    }

    @Override
    public boolean onTouchEvent(MotionEvent event) {
        return false;  // let every touch through to the panel
    }

    @Override
    protected void onSizeChanged(int w, int h, int ow, int oh) {
        super.onSizeChanged(w, h, ow, oh);
        if (w <= 0 || h <= 0) return;
        cracks.reset();
        Random rnd = new Random(7);
        cx = w * 0.42f;
        cy = h * 0.34f;
        float reach = Math.max(w, h);
        for (int i = 0; i < 9; i++) {
            float a = (float) (i / 9.0 * 2 * Math.PI) + (rnd.nextFloat() - 0.5f) * 0.4f;
            branch(cx, cy, a, reach * (0.45f + rnd.nextFloat() * 0.4f), 14, rnd);
        }
        float unit = Math.min(w, h) * 0.07f;
        for (float r : new float[] {unit * 0.5f, unit, unit * 1.7f}) {
            int n = 7 + rnd.nextInt(4);
            float fx = 0, fy = 0;
            for (int k = 0; k <= n; k++) {
                double a = k % n / (double) n * 2 * Math.PI;
                float rr = r * (0.8f + rnd.nextFloat() * 0.4f);
                float x = cx + (float) Math.cos(a) * rr, y = cy + (float) Math.sin(a) * rr;
                if (k == 0) { cracks.moveTo(x, y); fx = x; fy = y; } else cracks.lineTo(x, y);
            }
            cracks.lineTo(fx, fy);
        }
        glow.setShader(new RadialGradient(cx, cy, Math.max(1f, unit * 0.5f),
                Color.argb(230, 255, 255, 255), Color.argb(0, 255, 255, 255), Shader.TileMode.CLAMP));
    }

    private void branch(float x0, float y0, float ang, float length, int depth, Random rnd) {
        if (depth <= 0 || length < 6) return;
        float seg = Math.min(14 + rnd.nextFloat() * 20, length);
        ang += (rnd.nextFloat() - 0.5f) * 0.44f;
        float x1 = x0 + (float) Math.cos(ang) * seg, y1 = y0 + (float) Math.sin(ang) * seg;
        cracks.moveTo(x0, y0);
        cracks.lineTo(x1, y1);
        if (rnd.nextFloat() < 0.22f && depth > 1)
            branch(x1, y1, ang + (rnd.nextBoolean() ? 1 : -1) * (0.5f + rnd.nextFloat() * 0.6f),
                    length - seg, depth - 1, rnd);
        branch(x1, y1, ang, length - seg, depth - 1, rnd);
    }

    @Override
    protected void onDraw(Canvas canvas) {
        float density = getResources().getDisplayMetrics().density;
        dark.setStrokeWidth(3.2f * density);
        canvas.drawPath(cracks, dark);
        white.setStrokeWidth(1.6f * density);
        canvas.drawPath(cracks, white);
        float unit = Math.min(getWidth(), getHeight()) * 0.07f;
        canvas.drawCircle(cx, cy, Math.max(1f, unit * 0.5f), glow);
    }
}
