using System;
using System.Drawing;

namespace VpsMonitor;

internal readonly record struct TaskbarMetrics(string Title, string? CpuBadge)
{
    public static TaskbarMetrics For(Server? server, bool demo)
    {
        if (server == null) return new("VPS Monitoring", null);
        string suffix = demo ? " · Демо" : "";
        if (server.Current is not { } m)
            return new($"{server.Name} · {Display.Status(server.Status)}{suffix}", null);

        string cpu = Display.Percent(m.CpuPercent).Replace(" ", "");
        string ram = Display.Percent(m.Memory?.UsedPercent).Replace(" ", "");
        return new($"{server.Name} · CPU {cpu} · RAM {ram}{suffix}",
            m.CpuPercent is >= 0 and <= 100 ? cpu.TrimEnd('%') : null);
    }
}

internal static class BarLayout
{
    public static int Height(double scale) => (int)Math.Round(40 * scale);

    // Explorer has already subtracted the taskbar and other appbars. Keep its
    // bottom edge, even if the remaining proposed rectangle has zero height.
    public static Rectangle Anchor(Rectangle allowed, int screenBottom, int height, bool autoHide)
    {
        int bottom = autoHide ? Math.Min(allowed.Bottom, screenBottom - 2) : allowed.Bottom;
        return Rectangle.FromLTRB(allowed.Left, bottom - height, allowed.Right, bottom);
    }
}
