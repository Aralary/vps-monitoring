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

    private readonly Icon normal = Pulse(Color.FromArgb(114, 239, 211));
    private readonly Icon warning = Pulse(Color.FromArgb(255, 170, 105));
    private readonly Icon waiting = Pulse(Color.FromArgb(190, 208, 235));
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
        using var background = new SolidBrush(Color.FromArgb(16, 33, 56));
        graphics.FillEllipse(background, 0, 0, 32, 32);
        using var pen = new Pen(color, 3) { LineJoin = LineJoin.Round, StartCap = LineCap.Round, EndCap = LineCap.Round };
        graphics.DrawLines(pen, new Point[] { new(4, 16), new(10, 16), new(14, 6), new(19, 26), new(23, 16), new(28, 16) });
        var handle = bitmap.GetHicon();
        try { return (Icon)Icon.FromHandle(handle).Clone(); }
        finally { DestroyIcon(handle); }
    }

    public void ShowMenu() => menu.Show(Cursor.Position);

    private void BuildMenu()
    {
        foreach (var item in menu.Items.Cast<ToolStripItem>().ToArray()) item.Dispose();
        menu.Items.Add("Открыть карточку", null, (_, _) => app.ShowCard());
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
        menu.Items.Add("Выбрать конфигурацию…", null, (_, _) => app.ChooseConfig());
        menu.Items.Add(new ToolStripMenuItem("Демонстрация", null, (_, _) => app.SwitchTo(null)) { Checked = app.IsDemo });
        menu.Items.Add("Обновить сейчас", null, (_, _) => app.Retry());
        menu.Items.Add(new ToolStripSeparator());
        menu.Items.Add("Выход", null, (_, _) => app.Quit());
    }

    public void Update(string? error)
    {
        var servers = app.Servers.Values;
        icon.Icon = error != null || servers.Any(s => s.Status != "ok") ? warning : servers.Count > 0 ? normal : waiting;
        var title = app.IsDemo ? "VPS Monitoring · Демо" : "VPS Monitoring";
        string summary = error ?? string.Join("\n", servers.OrderBy(s => s.Name).Select(s => s.Current is { } m
            ? $"{s.Name} · CPU {Display.Percent(m.CpuPercent)} · RAM {Display.Percent(m.Memory?.UsedPercent)} · {Display.Number(m.Xray?.OnlineAccounts)} онлайн"
            : $"{s.Name} · {Display.Status(s.Status)} · {Display.Time(s.LastSample)}"));
        string text = (title + "\n" + summary).Trim();
        icon.Text = text.Length <= 120 ? text : text[..119] + "…";
    }

    public void Dispose()
    {
        icon.Visible = false;
        icon.Dispose();
        menu.Dispose();
        normal.Dispose();
        warning.Dispose();
        waiting.Dispose();
    }
}
