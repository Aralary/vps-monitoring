import Cairo from 'cairo';
import Clutter from 'gi://Clutter';
import St from 'gi://St';

import {WINDOW} from './model.js';

const mint = [0.46, 0.94, 0.83];
const iris = [0.81, 0.73, 1];

function drawing(style, paint) {
    const area = new St.DrawingArea({
        style_class: style,
        x_expand: style !== 'vps-pulse',
        y_align: Clutter.ActorAlign.CENTER,
    });
    area.connect('repaint', actor => {
        const cr = actor.get_context();
        try {
            const [width, height] = actor.get_surface_size();
            if (width > 0 && height > 0)
                paint(cr, width, height);
        } finally {
            cr.$dispose();
        }
    });
    return area;
}

export function pulse() {
    return drawing('vps-pulse', (cr, w, h) => {
        cr.setSourceRGB(...mint);
        cr.setLineJoin(Cairo.LineJoin.ROUND);
        cr.setLineWidth(h / 8);
        cr.moveTo(0, h * 0.5);
        for (const [x, y] of [[0.26, 0.5], [0.4, 0.1], [0.61, 0.9], [0.75, 0.5], [1, 0.5]])
            cr.lineTo(w * x, h * y);
        cr.stroke();
    });
}

export function bar(value) {
    return drawing('vps-bar', (cr, w, h) => {
        cr.setSourceRGBA(...mint, 0.15);
        cr.paint();
        if (value !== null) {
            cr.setSourceRGB(...mint);
            cr.rectangle(0, 0, w * value / 100, h);
            cr.fill();
        }
    });
}

export function chart(server, id) {
    const color = id === 'ram' ? iris : mint;
    const percent = id === 'ram' || id === 'cpu';
    return drawing(percent ? 'vps-chart' : 'vps-sparkline', (cr, w, h) => {
        const now = Date.now();
        const points = server.points(id, now);
        const scale = Math.max(1, h / (percent ? 44 : 26));
        const pad = 3.5 * scale;
        if (w <= 2 * pad || h <= 2 * pad)
            return;
        const low = Math.min(0, ...points.map(p => p.value));
        const high = percent ? 100 : Math.max(1, ...points.map(p => p.value));
        const x = t => pad + (w - 2 * pad) * Math.min(1, 1 - (now - t) / WINDOW);
        const y = v => pad + (h - 2 * pad) * (high - v) / (high - low);

        cr.setLineWidth(scale);
        cr.setSourceRGBA(...color, 0.15);
        cr.moveTo(0, h - scale);
        cr.lineTo(w, h - scale);
        cr.stroke();

        const gradient = new Cairo.LinearGradient(0, 0, 0, h);
        gradient.addColorStopRGBA(0, ...color, 0.5);
        gradient.addColorStopRGBA(1, ...color, 0);
        cr.setLineWidth(2 * scale);
        cr.setLineJoin(Cairo.LineJoin.ROUND);
        cr.setLineCap(Cairo.LineCap.ROUND);
        let start = 0;
        for (let i = 0; i < points.length; i++) {
            const p = points[i];
            const px = x(p.at);
            const py = y(p.value);
            if (i === start)
                cr.moveTo(px, py);
            else
                cr.lineTo(px, py);
            if (i + 1 < points.length && !points[i + 1].gap)
                continue;
            cr.setSourceRGB(...color);
            cr.strokePreserve();
            cr.lineTo(px, h);
            cr.lineTo(x(points[start].at), h);
            cr.closePath();
            cr.setSource(gradient);
            cr.fill();
            cr.setSourceRGB(...color);
            cr.arc(px, py, 3 * scale, 0, 2 * Math.PI);
            cr.fill();
            start = i + 1;
        }
    });
}
