using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Linq;
using System.Runtime.InteropServices;
using System.Windows.Forms;

namespace VpsMonitor;

internal sealed class Tray : IDisposable
{
    [DllImport("user32.dll")]
    private static extern bool DestroyIcon(nint icon);

    private readonly Icon normal = Pulse(Color.FromArgb(116, 245, 214));
    private readonly Icon warning = Pulse(Color.FromArgb(255, 170, 105));
    private readonly Icon waiting = Pulse(Color.FromArgb(190, 208, 235));
    private Icon? badge;
    private string? badgeText;
    private bool badgeWarning;
    private readonly ContextMenuStrip menu = new();
    private readonly NotifyIcon icon;
    private readonly App app;

    public Tray(App app)
    {
        this.app = app;
        icon = new NotifyIcon { Text = "VPS Monitoring", Icon = waiting, ContextMenuStrip = menu, Visible = true };
        icon.MouseClick += (_, e) => { if (e.Button == MouseButtons.Left) app.ShowCard(); };
        menu.Opening += (_, e) =>
        {
            e.Cancel = false;
            BuildMenu();
        };
    }

    private static Icon Pulse(Color color)
    {
        using var bitmap = new Bitmap(32, 32);
        using var graphics = Graphics.FromImage(bitmap);
        graphics.SmoothingMode = SmoothingMode.AntiAlias;
        graphics.ScaleTransform(0.25f, 0.25f);
        var bounds = new Rectangle(0, 0, 128, 128);
        using var background = new LinearGradientBrush(bounds, Color.FromArgb(28, 89, 98),
            Color.FromArgb(11, 25, 52), LinearGradientMode.ForwardDiagonal);
        using var tile = new GraphicsPath();
        tile.AddRoundedRectangle(bounds, new Size(32, 32));
        graphics.FillPath(background, tile);
        using var pen = new Pen(color, 10) { LineJoin = LineJoin.Round, StartCap = LineCap.Round, EndCap = LineCap.Round };
        graphics.DrawLines(pen, new Point[] { new(18, 65), new(38, 65), new(52, 30), new(73, 98), new(87, 60), new(106, 60) });
        using var dot = new SolidBrush(color);
        graphics.FillEllipse(dot, 96, 50, 20, 20);
        return CopyIcon(bitmap);
    }

    internal static Icon CpuIcon(string text, bool warn)
    {
        using var bitmap = new Bitmap(32, 32);
        using var graphics = Graphics.FromImage(bitmap);
        graphics.SmoothingMode = SmoothingMode.AntiAlias;
        using var background = new SolidBrush(warn ? Color.FromArgb(255, 170, 105) : Color.FromArgb(114, 239, 211));
        using var tile = new GraphicsPath();
        tile.AddRoundedRectangle(new Rectangle(0, 0, 32, 32), new Size(6, 6));
        graphics.FillPath(background, tile);

        // Fit the actual glyphs, including "<1" and "100", to the tiny tray tile.
        using var font = new FontFamily("Segoe UI");
        using var digits = new GraphicsPath();
        using var format = StringFormat.GenericTypographic;
        digits.AddString(text, font, (int)FontStyle.Bold, 24, Point.Empty, format);
        var box = digits.GetBounds();
        float sx = Math.Min(28 / box.Width, 20 / box.Height);
        float sy = Math.Min(20 / box.Height, sx * 1.65f);
        using var transform = new Matrix(sx, 0, 0, sy,
            16 - (box.Left + box.Width / 2) * sx, 16 - (box.Top + box.Height / 2) * sy);
        digits.Transform(transform);
        using var ink = new SolidBrush(Color.FromArgb(10, 28, 47));
        graphics.FillPath(ink, digits);
        return CopyIcon(bitmap);
    }

    private static Icon CopyIcon(Bitmap bitmap)
    {
        var handle = bitmap.GetHicon();
        try { return (Icon)Icon.FromHandle(handle).Clone(); }
        finally { DestroyIcon(handle); }
    }

    public void ShowMenu() => menu.Show(Cursor.Position);

    private void BuildMenu()
    {
        foreach (var item in menu.Items.Cast<ToolStripItem>().ToArray()) item.Dispose();
        menu.Items.Add("Открыть карточку", null, (_, _) => app.ShowCard());
        menu.Items.Add(new ToolStripMenuItem("Метрики на панели задач", null, (_, _) =>
        {
            app.Settings.ShowTaskbarMetrics = !app.Settings.ShowTaskbarMetrics;
            app.Repaint();
        }) { Checked = app.Settings.ShowTaskbarMetrics });
        menu.Items.Add(new ToolStripMenuItem("Нижняя панель", null, (_, _) => app.ToggleBar())
            { Checked = app.Settings.ShowBar });
        var monitors = new ToolStripMenuItem("Монитор для панели");
        int index = 1;
        foreach (var screen in Screen.AllScreens)
        {
            var title = $"Экран {index++}  ·  {screen.Bounds.Width} × {screen.Bounds.Height}" +
                (screen.Primary ? "  ·  основной" : "");
            monitors.DropDownItems.Add(new ToolStripMenuItem(title, null, (_, _) => app.SetMonitor(screen.DeviceName))
                { Checked = app.Monitor.DeviceName == screen.DeviceName });
        }
        menu.Items.Add(monitors);
        menu.Items.Add(new ToolStripSeparator());
        menu.Items.Add("Мои серверы", null, (_, _) => app.SwitchTo(null, useDefault: true));
        menu.Items.Add("Выбрать конфигурацию…", null, (_, _) => app.ChooseConfig());
        menu.Items.Add(new ToolStripMenuItem("Демонстрация", null, (_, _) => app.SwitchTo(null)) { Checked = app.IsDemo });
        menu.Items.Add("Обновить сейчас", null, (_, _) => app.Retry());
        menu.Items.Add(new ToolStripSeparator());
        menu.Items.Add(new ToolStripMenuItem($"VPS Monitoring · {App.Version}") { Enabled = false });
        menu.Items.Add("Проверить обновления", null, (_, _) => app.CheckForUpdates());
        menu.Items.Add("Выход", null, (_, _) => app.Quit());
    }

    public void Update(string? error, string? cpuBadge)
    {
        var servers = app.Servers.Values;
        bool warn = error != null || servers.Any(s => s.Status != "ok");
        var fallback = warn ? warning : servers.Count > 0 ? normal : waiting;
        if (cpuBadge != badgeText || cpuBadge != null && warn != badgeWarning)
        {
            var old = badge;
            badge = cpuBadge == null ? null : CpuIcon(cpuBadge, warn);
            badgeText = cpuBadge;
            badgeWarning = warn;
            icon.Icon = badge ?? fallback;
            old?.Dispose();
        }
        else if (badge == null && icon.Icon != fallback)
            icon.Icon = fallback;
        var title = app.IsDemo ? "VPS Monitoring · Демо" : "VPS Monitoring";
        string summary = error ?? string.Join("\n", servers.OrderByDescending(s => s == app.Selected)
            .ThenBy(s => s.Name).Select(s => s.Current is { } m
            ? $"{s.Name} · CPU {Display.Percent(m.CpuPercent)} · RAM {Display.Percent(m.Memory?.UsedPercent)} · {Display.Number(m.Xray?.OnlineAccounts)} онлайн"
            : $"{s.Name} · {Display.Status(s.Status)} · {Display.Time(s.LastSample)}"));
        string text = (title + "\n" + summary).Trim();
        icon.Text = text.Length <= 120 ? text : text[..119] + "…";
    }

    public void Dispose()
    {
        icon.Visible = false;
        icon.Dispose();
        badge?.Dispose();
        menu.Dispose();
        normal.Dispose();
        warning.Dispose();
        waiting.Dispose();
    }
}
