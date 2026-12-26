using System;
using System.Collections.Generic;
using System.Linq;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;

namespace VpsMonitor;

// Keep the visual tree, keyboard focus and scroll offsets intact between
// samples. Only a change of keys or their order should move any children.
internal static class PanelRows
{
    public static void Refresh<T, TRow>(Panel panel, IEnumerable<T> items, Func<T, string> key,
        Func<string, TRow> create, Action<TRow, T> update) where TRow : FrameworkElement
    {
        var children = panel.Children;
        int index = 0;
        foreach (var item in items)
        {
            string id = key(item);
            if (index >= children.Count || children[index] is not TRow row || !id.Equals(row.Tag))
            {
                var existing = children.OfType<TRow>().Skip(index).FirstOrDefault(c => id.Equals(c.Tag));
                if (existing is { IsKeyboardFocusWithin: true })
                {
                    // A preceding row disappeared or moved. Keep the focused
                    // control attached while putting its siblings in order.
                    row = existing;
                    while (children[index] != row)
                    {
                        var sibling = children[index];
                        children.RemoveAt(index);
                        children.Add(sibling);
                    }
                }
                else
                {
                    if (existing != null) children.Remove(existing);
                    row = existing ?? create(id);
                    row.Tag = id;
                    children.Insert(index, row);
                }
            }
            update(row, item);
            index++;
        }
        if (index < children.Count) children.RemoveRange(index, children.Count - index);
    }
}

public partial class BarWindow : Window
{
    private readonly App app;
    private readonly Button waiting = new();
    internal AppBar Bar { get; }

    internal BarWindow(App app)
    {
        this.app = app;
        InitializeComponent();
        waiting.Click += (_, _) => app.ShowCard();
        Bar = new AppBar(this, () => app.Monitor);
        Closing += (_, args) =>
        {
            if (app.Exiting) Bar.Release();
            else
            {
                args.Cancel = true;
                Dispatcher.InvokeAsync(app.ToggleBar);
            }
        };
        PreviewMouseRightButtonUp += (_, _) => app.ShowMenu();
    }

    private Brush Color(string key) => (Brush)FindResource(key);

    private TextBlock Text(string text, string? color = null, double minWidth = 0) => new()
    {
        Text = text, Foreground = color == null ? Brushes.White : Color(color),
        Margin = new Thickness(11, 0, 11, 0), VerticalAlignment = VerticalAlignment.Center,
        TextTrimming = TextTrimming.CharacterEllipsis, MinWidth = minWidth, MaxWidth = 210
    };

    internal void Update(string? error)
    {
        Demo.Visibility = app.IsDemo ? Visibility.Visible : Visibility.Collapsed;
        if (app.Servers.Count == 0)
        {
            waiting.Content = error ?? "Обновление…";
            if (waiting.Parent == null)
            {
                Items.Children.Clear();
                Items.Children.Add(waiting);
            }
            return;
        }
        if (waiting.Parent != null) Items.Children.Remove(waiting);
        PanelRows.Refresh(Items, app.Servers.Values.OrderBy(s => s.Name), s => s.Id,
            id => new ServerRow(this, id), (row, server) => row.Update(server));
    }

    private sealed class ServerRow : Border
    {
        private readonly BarWindow bar;
        private readonly Button button;
        private readonly TextBlock dot, name, cpu, ram, online, status;
        private readonly StackPanel extra = new() { Orientation = Orientation.Horizontal };

        public ServerRow(BarWindow bar, string id)
        {
            this.bar = bar;
            var details = new StackPanel { Orientation = Orientation.Horizontal };
            details.Children.Add(dot = bar.Text("●"));
            details.Children.Add(name = bar.Text(""));
            name.FontWeight = FontWeights.SemiBold;
            name.Margin = new Thickness(0, 0, 14, 0);
            details.Children.Add(cpu = bar.Text("", "Mint", 80));
            details.Children.Add(ram = bar.Text("", "Lilac", 82));
            details.Children.Add(online = bar.Text("", minWidth: 90));
            details.Children.Add(status = bar.Text("", "Warn"));
            details.Children.Add(extra);
            button = new Button { Content = details, Padding = new Thickness(8, 0, 8, 2) };
            button.Click += (_, _) => bar.app.ShowCard(id);
            Child = button;
            BorderThickness = new Thickness(0, 2, 0, 0);
        }

        public void Update(Server server)
        {
            var m = server.Current;
            string state = Display.Status(server.Status);
            string time = Display.Time(server.LastSample);
            button.ToolTip = $"{server.Name}  ·  {state}  ·  {time}";
            BorderBrush = server == bar.app.Selected ? bar.Color("Mint") : Brushes.Transparent;
            name.Text = server.Name;
            dot.Foreground = bar.Color(m == null ? "Warn" : "Mint");
            cpu.Visibility = ram.Visibility = online.Visibility = m == null ? Visibility.Collapsed : Visibility.Visible;
            status.Visibility = m == null ? Visibility.Visible : Visibility.Collapsed;
            status.Text = m == null ? $"{state}   {time}" : "";
            cpu.Text = "CPU " + Display.Percent(m?.CpuPercent);
            ram.Text = "RAM " + Display.Percent(m?.Memory?.UsedPercent);
            online.Text = Display.Number(m?.Xray?.OnlineAccounts) + " онлайн";
            var pinned = bar.app.Settings.Order(server.Id)
                .Select(id => server.Extra.FirstOrDefault(metric => metric.Id == id)).OfType<Metric>();
            PanelRows.Refresh(extra, pinned, metric => metric.Id, _ => bar.Text("", "Muted", 210),
                (text, metric) => text.Text = metric.Label + " " + Display.Number(metric.Value, metric.Unit));
        }
    }

    private void OnScroll(object sender, ScrollChangedEventArgs e)
    {
        var overflow = Viewport.ScrollableWidth > 0;
        LeftButton.Visibility = Right.Visibility = overflow ? Visibility.Visible : Visibility.Collapsed;
        LeftButton.IsEnabled = Viewport.HorizontalOffset > 0;
        Right.IsEnabled = Viewport.HorizontalOffset < Viewport.ScrollableWidth;
    }

    private void Wheel(object sender, MouseWheelEventArgs e)
    {
        Viewport.ScrollToHorizontalOffset(Viewport.HorizontalOffset - Math.Sign(e.Delta) * 120);
        e.Handled = true;
    }
    private void ScrollLeft(object sender, RoutedEventArgs e) => Viewport.PageLeft();
    private void ScrollRight(object sender, RoutedEventArgs e) => Viewport.PageRight();
    private void Menu(object sender, RoutedEventArgs e) => app.ShowMenu();
    private void ChooseConfig(object sender, RoutedEventArgs e) => app.ChooseConfig();
}
