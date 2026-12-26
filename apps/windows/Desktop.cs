using System;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Forms;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Threading;
using Rectangle = System.Drawing.Rectangle;

namespace VpsMonitor;

// Keep native coordinates in physical pixels, including negative positions on
// monitors to the left of the primary display. WPF sizes are in DIPs.
internal static class Desktop
{
    [StructLayout(LayoutKind.Sequential)]
    internal struct Rect
    {
        public int Left, Top, Right, Bottom;
        public readonly int Width => Right - Left;
        public readonly int Height => Bottom - Top;
        public readonly Rectangle Bounds => Rectangle.FromLTRB(Left, Top, Right, Bottom);
    }

    [DllImport("user32.dll")]
    internal static extern bool GetWindowRect(nint hwnd, out Rect rect);

    [DllImport("user32.dll")]
    internal static extern bool SetWindowPos(nint hwnd, nint after, int x, int y, int width, int height, uint flags);

    private const uint NoSize = 1, NoZOrder = 4, NoActivate = 16;

    public static void Remember(Window card, Preferences settings)
    {
        if (GetWindowRect(new WindowInteropHelper(card).Handle, out var rect))
            (settings.Left, settings.Top) = (rect.Left, rect.Top);
    }

    public static void Fit(Window window, int? savedX = null, int? savedY = null, Window? beside = null)
    {
        if (!window.IsVisible) return;
        var hwnd = new WindowInteropHelper(window).Handle;
        if (!GetWindowRect(hwnd, out var current)) return;
        var screen = savedX is int left && savedY is int top
            ? Screen.FromPoint(new System.Drawing.Point(left, top))
            : Screen.FromHandle(new WindowInteropHelper(beside ?? window).Handle);
        var area = screen.WorkingArea;
        var dpi = VisualTreeHelper.GetDpi(window);
        window.MaxHeight = Math.Min(beside == null ? 600 : 430, area.Height / dpi.DpiScaleY);
        window.MaxWidth = area.Width / dpi.DpiScaleX;
        int x = savedX ?? current.Left, y = savedY ?? current.Top;
        if (beside != null && GetWindowRect(new WindowInteropHelper(beside).Handle, out var anchor))
        {
            int margin = (int)Math.Round(14 * dpi.DpiScaleX);
            x = anchor.Right + margin;
            if (x + current.Width > area.Right)
                x = anchor.Left - margin - current.Width;
            y = anchor.Top + 2 * margin;
        }
        x = Math.Clamp(x, area.Left, Math.Max(area.Left, area.Right - current.Width));
        y = Math.Clamp(y, area.Top, Math.Max(area.Top, area.Bottom - current.Height));
        if (current.Left != x || current.Top != y)
            SetWindowPos(hwnd, 0, x, y, 0, 0, NoSize | NoZOrder | NoActivate);
    }
}

internal sealed class AppBar
{
    private const uint New = 0, Remove = 1, QueryPos = 2, SetPos = 3, Activate = 6, WindowPosChanged = 9,
        GetAutoHideBarEx = 11, Bottom = 3;
    private const int WmActivate = 6, WmWindowPosChanged = 0x47, WmDpiChanged = 0x02E0;
    private const int StateChanged = 0, FullScreen = 2, PositionChanged = 1;
    private const int Callback = 0x8001; // WM_APP + 1
    private static readonly int TaskbarCreated = RegisterWindowMessage("TaskbarCreated");

    [StructLayout(LayoutKind.Sequential)]
    private struct AppBarData
    {
        public uint Size;
        public nint Window;
        public uint Callback, Edge;
        public Desktop.Rect Rect;
        public nint Parameter;
    }

    [DllImport("shell32.dll")]
    private static extern nuint SHAppBarMessage(uint message, ref AppBarData data);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    private static extern int RegisterWindowMessage(string name);

    private readonly Window window;
    private readonly Func<Screen> screen;
    private readonly AppBarData data;
    private bool registered, positioning, queued;
    private Rectangle? reserved;

    public AppBar(Window window, Func<Screen> screen)
    {
        this.window = window;
        this.screen = screen;
        var handle = new WindowInteropHelper(window).EnsureHandle();
        data = new AppBarData { Size = (uint)Marshal.SizeOf<AppBarData>(), Window = handle,
            Callback = Callback, Edge = Bottom };
        HwndSource.FromHwnd(handle).AddHook(Receive);
    }

    public bool Dock()
    {
        var request = data;
        if (!registered)
            registered = SHAppBarMessage(New, ref request) != 0;
        if (!registered) return false;
        window.Show();
        Position();
        // The first WPF layout and a per-monitor DPI change can still move
        // the HWND after Show returns. Reconcile once after loading/rendering.
        QueuePosition();
        return true;
    }

    public void Release()
    {
        if (!registered) return;
        registered = false;
        reserved = null;
        var request = data;
        SHAppBarMessage(Remove, ref request);
    }

    private nint Receive(nint hwnd, int msg, nint wParam, nint lParam, ref bool handled)
    {
        if (!registered) return 0;
        var request = data;
        if (msg == TaskbarCreated)
        {
            registered = false;
            reserved = null;
            if (window.IsVisible) Dock();
        }
        else if (msg == WmActivate)
            SHAppBarMessage(Activate, ref request);
        else if (msg == WmWindowPosChanged && reserved is { } target)
        {
            SHAppBarMessage(WindowPosChanged, ref request);
            if (!positioning && Desktop.GetWindowRect(hwnd, out var actual) && actual.Bounds != target)
                QueuePosition();
        }
        else if (msg == Callback && wParam == FullScreen)
            window.Topmost = lParam == 0;
        else if (msg == WmDpiChanged || (msg == Callback && !positioning &&
            (wParam == StateChanged || wParam == PositionChanged)))
            QueuePosition();
        return 0;
    }

    private void QueuePosition()
    {
        if (queued) return;
        queued = true;
        window.Dispatcher.InvokeAsync(() =>
        {
            queued = false;
            Position();
        }, DispatcherPriority.ContextIdle);
    }

    public void Position()
    {
        if (!registered || positioning) return;
        positioning = true;
        try
        {
            var request = data;
            var bounds = screen().Bounds;
            request.Rect = new Desktop.Rect { Left = bounds.Left, Top = bounds.Top,
                Right = bounds.Right, Bottom = bounds.Bottom };
            bool autoHide = SHAppBarMessage(GetAutoHideBarEx, ref request) != 0;
            var height = BarLayout.Height(VisualTreeHelper.GetDpi(window).DpiScaleY);
            request.Rect.Top = bounds.Bottom - height;
            SHAppBarMessage(QueryPos, ref request);
            var anchored = BarLayout.Anchor(request.Rect.Bounds, bounds.Bottom, height, autoHide);
            request.Rect.Top = anchored.Top;
            request.Rect.Bottom = anchored.Bottom;
            SHAppBarMessage(SetPos, ref request);
            var r = request.Rect;
            if (r.Height <= 0 || r.Width <= 0) return;
            reserved = r.Bounds;
            if (!Desktop.GetWindowRect(data.Window, out var current) || current.Bounds != reserved)
                Desktop.SetWindowPos(data.Window, 0, r.Left, r.Top, r.Width, r.Height, 4 | 16);
        }
        finally { positioning = false; }
    }
}
