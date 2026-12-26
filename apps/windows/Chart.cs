using System;
using System.Linq;
using System.Windows;
using System.Windows.Media;

namespace VpsMonitor;

public sealed class Chart : FrameworkElement
{
    public bool Percentage { get; set; }
    public SolidColorBrush Stroke { get; set; } = Brushes.White;
    private Sample[] samples = [];
    private DateTimeOffset viewport;

    internal void Update(History? data)
    {
        var now = DateTimeOffset.UtcNow;
        data?.Trim(now);
        if (data == null || data.Samples.Count == 0)
        {
            if (samples.Length == 0) return;
            samples = [];
        }
        else if (samples.Length != data.Samples.Count || !data.Samples.SequenceEqual(samples))
            samples = data.Samples.ToArray();
        else if (now >= viewport && now - viewport < TimeSpan.FromSeconds(5))
            return; // A sibling VPS or the pin menu refreshed the card.
        viewport = now;
        InvalidateVisual();
    }

    protected override void OnRender(DrawingContext dc)
    {
        if (samples.Length == 0 || ActualHeight < 8 || ActualWidth < 8)
            return;

        var low = Percentage ? 0 : Math.Min(0, samples.Min(s => s.Value));
        var high = Percentage ? 100 : Math.Max(0, samples.Max(s => s.Value));
        var scale = high - low;
        if (!double.IsFinite(scale))
            return;
        var pen = new Pen(Stroke, 2) { LineJoin = PenLineJoin.Round };
        var color = Stroke.Color;
        var fill = new LinearGradientBrush(Color.FromArgb(95, color.R, color.G, color.B),
            Color.FromArgb(0, color.R, color.G, color.B), new Point(0, 0), new Point(0, 1));
        var baseline = ActualHeight - 3;
        Point Position(Sample s)
        {
            double fraction = scale == 0 ? 0 : Math.Clamp((s.Value - low) / scale, 0, 1);
            double age = Math.Clamp((viewport - s.Received) / History.Span, 0, 1);
            return new Point(3 + (ActualWidth - 6) * (1 - age),
                baseline - fraction * (ActualHeight - 6));
        }

        // Draw one filled path per uninterrupted segment. Gaps are never
        // interpolated, and a single observation is visible as a dot.
        for (var start = 0; start < samples.Length;)
        {
            var geometry = new StreamGeometry();
            var point = Position(samples[start]);
            int next = start + 1;
            using (var path = geometry.Open())
            {
                // Fill closes implicitly. An explicit close strokes the baseline.
                path.BeginFigure(new Point(point.X, baseline), true, false);
                path.LineTo(point, false, false);
                while (next < samples.Length && !samples[next].IsStart)
                {
                    point = Position(samples[next++]);
                    path.LineTo(point, true, true);
                }
                path.LineTo(new Point(point.X, baseline), false, false);
            }
            dc.DrawGeometry(fill, pen, geometry);
            dc.DrawEllipse(Stroke, null, point, 3, 3);
            start = next;
        }
    }
}
