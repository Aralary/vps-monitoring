using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Text;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Interop;
using System.Windows.Media;
using VpsMonitor;

internal static class Program
{
    [STAThread]
    private static void Main()
    {
        var app = new App();
        app.InitializeComponent();
        var card = new CardWindow(app);
        _ = new WindowInteropHelper(card).EnsureHandle();
        CheckMetrics(app, card);
        CheckOnline(card);
        CheckNames();
        Console.WriteLine("OK  WPF rows, width, panel spacing, private list refresh and name isolation");
    }

    private static void Require(bool ok, string description)
    {
        if (!ok) throw new InvalidOperationException(description);
    }

    private static void CheckMetrics(App app, CardWindow card)
    {
        var server = new Server("test");
        app.Servers.Add(server.Id, server);
        app.Settings.Order(server.Id).Clear();
        var bar = new BarWindow(app);
        void Refresh(int value, bool remove = false)
        {
            var now = DateTimeOffset.UtcNow;
            Metric[] extras = remove ? [] : [new("disk", "Диск", "%", value, "bar", now)];
            var metrics = new Snapshot(now, value, new Memory(value, 0, 100), null, new Xray(1, value, now), extras);
            server.Accept(new Update(server.Id, "Тест", "ok", metrics), now);
            card.Update(server, null);
            bar.Update(null);
        }
        Refresh(1);
        var row = (DockPanel)card.Rows.Children[0];
        var pin = (Button)row.Children[0];
        var valueText = (TextBlock)row.Children[1];
        var item = (Border)bar.Items.Children[0];
        var button = (Button)item.Child;
        var available = new Size(double.PositiveInfinity, 40);
        button.Measure(available);
        var width = button.DesiredSize.Width;
        Refresh(100);
        button.UpdateLayout();
        button.Measure(available);
        Require(item == bar.Items.Children[0] && item.Child == button, "Panel button replaced");
        Require(width > 0 && width == button.DesiredSize.Width, "Panel width changed");
        Require(card.Rows.Children[0] == row && pin == row.Children[0] && valueText == row.Children[1] &&
            valueText.Text.Contains("100"), "Metric controls replaced or stale");
        app.Settings.Order(server.Id).Add("disk");
        Refresh(50);
        Require(pin.Content as string == "✓" && item.Child == button, "Pin state");
        button.UpdateLayout();
        button.Measure(available);
        var pinnedWidth = button.DesiredSize.Width;
        CheckPanelLayout(app, server, bar, button, pinnedWidth);
        Require(width == button.DesiredSize.Width, "Unpin did not restore original width");
        Refresh(10, remove: true);
        Require(card.Rows.Children.Count == 0, "Metric not removed");
        server.Fail("offline");
        bar.Update(null);
        Require(item.Child == button && bar.Items.Children[0] == item, "Reconnect replaced button");
    }

    private static IEnumerable<TextBlock> Labels(DependencyObject parent)
    {
        for (int i = 0; i < VisualTreeHelper.GetChildrenCount(parent); i++)
        {
            var child = VisualTreeHelper.GetChild(parent, i);
            if (child is UIElement element && (element.Visibility != Visibility.Visible || element.Opacity == 0))
                continue;
            if (child is TextBlock text)
            {
                if (!string.IsNullOrWhiteSpace(text.Text)) yield return text;
            }
            else
                foreach (var label in Labels(child)) yield return label;
        }
    }

    private static void CheckPanelLayout(App app, Server server, BarWindow bar, Button button, double pinnedWidth)
    {
        var now = DateTimeOffset.UtcNow;
        var snapshot = new Snapshot(now, 1, new Memory(57, 57, 100), null, new Xray(4, 4, now),
            [new("disk", "Диск", "%", 86.3, "bar", now), new("uptime", "Время", "с", 42, "number", now)]);
        server.Accept(new Update(server.Id, "Тест", "ok", snapshot), now);
        var pins = app.Settings.Order(server.Id);
        const string disk = "Диск 86,3 %", uptime = "Время 42 с";
        void Check(params string[] extra)
        {
            bar.Update(null);
            Require(((Border)bar.Items.Children[0]).Child == button, "Pin action replaced server button");
            bar.Items.UpdateLayout();
            bar.Items.Measure(new Size(double.PositiveInfinity, 40));
            bar.Items.Arrange(new Rect(bar.Items.DesiredSize));
            bar.Items.UpdateLayout();
            CheckRow(button, ["Тест", "CPU 1 %", "RAM 57 %", "4 онлайн", .. extra]);
        }

        static void CheckRow(Button button, string[] expected)
        {
            var cells = Labels(button).Where(text => text.Text != "●").Select(text => (Text: text,
                Bounds: text.TransformToAncestor(button).TransformBounds(new Rect(text.RenderSize))))
                .OrderBy(cell => cell.Bounds.Left).ToArray();
            Require(cells.Select(cell => cell.Text.Text).SequenceEqual(expected), "Panel labels or pin order");
            var gaps = cells.Zip(cells.Skip(1), (left, right) => right.Bounds.Left - left.Bounds.Right).ToArray();
            Require(gaps.Min() >= 12 && gaps.Max() <= 29 && gaps.Max() - gaps.Min() <= 1.5,
                "Unequal or excessive panel gaps in DIP: " + string.Join(", ", gaps));
            Require(Math.Abs(button.ActualWidth - cells[^1].Bounds.Right - button.Padding.Right) <= 1.5,
                "Unnecessary space after last metric");
            foreach (var (text, bounds) in cells)
            {
                Require(bounds.Width > 0 && bounds.Height > 0 && bounds.Right <= button.ActualWidth + 1,
                    "Panel label outside button");
                if (text.Text != disk) continue;
                var natural = new TextBlock { Text = disk, FontFamily = text.FontFamily, FontSize = text.FontSize,
                    FontWeight = text.FontWeight, FontStyle = text.FontStyle, FontStretch = text.FontStretch };
                natural.Measure(new Size(double.PositiveInfinity, 40));
                Require(Math.Abs(bounds.Width - natural.DesiredSize.Width) <= 1.5, "Disk column reserves empty space");
            }
        }

        Check(disk);
        Require(button.DesiredSize.Width == pinnedWidth, "Panel width changed between whole and fractional disk values");
        pins.Add("uptime");
        Check(disk, uptime);
        pins.Reverse();
        Check(uptime, disk);
        pins.Remove("disk");
        Check(uptime);
        pins.Clear();
        Check();

        var other = new Server("test2");
        app.Servers.Add(other.Id, other);
        other.Accept(new Update(other.Id, "Тест 2", "ok", snapshot with
            { Memory = new Memory(33, 33, 100), Xray = new Xray(0, 0, now) }), now);
        var otherPins = app.Settings.Order(other.Id);
        otherPins.Clear();
        foreach (bool onFirst in new[] { true, false })
        {
            (onFirst ? pins : otherPins).Add("disk");
            Check(onFirst ? [disk] : []);
            var second = (Button)((Border)bar.Items.Children[1]).Child;
            string[] right = ["Тест 2", "CPU 1 %", "RAM 33 %", "0 онлайн"];
            CheckRow(second, onFirst ? right : [.. right, disk]);
            var last = Labels(button).Last();
            var dot = Labels(second).First();
            double gap = dot.TranslatePoint(new Point(), bar.Items).X -
                last.TranslatePoint(new Point(last.ActualWidth, 0), bar.Items).X;
            Require(Math.Abs(gap - button.Padding.Right - second.Padding.Left) <= 1.5,
                "Unexpected space between servers");
            pins.Clear();
        }
        otherPins.Clear();
        app.Servers.Remove(other.Id);
    }

    private static void CheckOnline(Window owner)
    {
        var now = DateTimeOffset.UtcNow;
        Require(OnlineWindow.Remaining(now.AddSeconds(25), now, TimeSpan.Zero) == TimeSpan.FromSeconds(30) &&
            OnlineWindow.Remaining(now.AddSeconds(25), now, TimeSpan.FromSeconds(24)) == TimeSpan.FromSeconds(6),
            "Clock skew or repeat extended the privacy timeout");
        var dialog = new OnlineWindow(owner, "Тест", 2);
        var handle = new WindowInteropHelper(dialog).EnsureHandle();
        var initialHeight = dialog.Height;
        var sample = new Accounts(DateTimeOffset.UtcNow.AddSeconds(-2), 2, ["a", "b"], 0);
        dialog.Render(sample, ["one@example.invalid", "two@example.invalid"]);
        var row = (DockPanel)dialog.List.Children[0];
        var label = (TextBlock)row.Children[row.Children.Count - 1];
        dialog.BeginRefresh(2);
        Require(row == dialog.List.Children[0] && dialog.Summary.Visibility == Visibility.Visible &&
            dialog.Message.Visibility == Visibility.Collapsed, "List cleared before reply");
        dialog.Render(sample with { AccountsSampledAt = DateTimeOffset.UtcNow }, ["other@example.invalid", "two@example.invalid"]);
        Require(dialog.List.Children[0] == row && label.Text == "other@example.invalid", "Same-count update");
        Require(dialog.Height == initialHeight && new WindowInteropHelper(dialog).Handle == handle, "Frame changed");
        dialog.BeginRefresh(0);
        Require(dialog.List.Children.Count == 0, "Zero retained private rows");
        dialog.Render(new Accounts(DateTimeOffset.UtcNow, 0, [], 0), []);
        dialog.BeginRefresh(0);
        Require(dialog.Total.Text == "0" && dialog.Summary.Visibility == Visibility.Visible, "Empty state flickered");
        dialog.Render(sample, sample.Aliases);
        dialog.Clear(Display.Status("forbidden"));
        Require(dialog.List.Children.Count == 0, "Rejected request retained names");
        dialog.Render(sample with { AccountsSampledAt = DateTimeOffset.UtcNow.AddSeconds(-40) }, sample.Aliases);
        Require(dialog.List.Children.Count == 0, "Expired list");
        dialog.Render(sample, sample.Aliases);
        dialog.Close();
        Require(dialog.List.Children.Count == 0, "Names retained on close");
    }

    private static void CheckNames()
    {
        var folder = Directory.CreateTempSubdirectory("widget-test-");
        try
        {
            var path = Path.Combine(folder.FullName, "servers.json");
            var profile = """{"servers":[{"id":"a","certificate_der":"AQID"},{"id":"b","certificate_der":"AQID"}]}"""u8.ToArray();
            File.WriteAllBytes(path, profile);
            string revision = Convert.ToHexStringLower(SHA256.HashData(profile)[..16]);
            using var auto = DesktopSession.Default("unused", folder.FullName);
            using var manual = new DesktopSession("unused", path);
            const string alias = "VPN-01";
            var scope = auto.AccountScope("a", revision)!.Value;
            byte[] data = """{"VPN-01":"name@example.invalid"}"""u8.ToArray();
            var entropy = Encoding.UTF8.GetBytes("VpsMonitor.xray:a:" + scope.Fingerprint);
            var blob = ProtectedData.Protect(data, entropy, DataProtectionScope.CurrentUser);
            File.WriteAllBytes(scope.File, blob);
            File.WriteAllBytes(auto.AccountScope("b", revision)!.Value.File, blob);
            string Name(DesktopSession s, string id, string rev) => AccountNames.Resolve(s, id, rev, [alias])[0];
            Require(Name(auto, "a", revision) == "name@example.invalid", "Full local label");
            Require(Name(auto, "b", revision) == alias && Name(auto, "a", "old") == alias, "Wrong scope");
            Require(Name(manual, "a", revision) == alias, "Imported profile must not use local labels");
            File.WriteAllText(path, """{"servers":[{"id":"a","certificate_der":"AQIE"}]}""");
            var changed = Convert.ToHexStringLower(SHA256.HashData(File.ReadAllBytes(path))[..16]);
            Require(Name(auto, "a", changed) == alias, "Changed certificate");
            File.WriteAllBytes(path, profile);
            File.WriteAllBytes(scope.File, [1]);
            Require(Name(auto, "a", revision) == alias, "Damaged label store");
        }
        finally { folder.Delete(recursive: true); }
    }
}
