using System;
using System.Linq;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Media;

namespace VpsMonitor;

public partial class CardWindow : Window
{
    private readonly App app;

    internal CardWindow(App app)
    {
        this.app = app;
        InitializeComponent();
        UpdatePin();
        Closing += (_, args) =>
        {
            if (app.Exiting) return;
            args.Cancel = true;
            Dispatcher.InvokeAsync(app.HideCard);
        };
        SizeChanged += (_, _) => app.KeepVisible();
    }

    private Brush Color(string key) => (Brush)FindResource(key);

    internal void Update(Server? server, string? problem)
    {
        var m = server?.Current;
        var state = server?.Status ?? (problem == null ? "waiting" : "stopped");
        Demo.Visibility = app.IsDemo ? Visibility.Visible : Visibility.Collapsed;
        ServerName.Text = server?.Name ?? "VPS Monitoring";
        Status.Text = "●  " + Display.Status(state);
        Status.Foreground = Color(state == "ok" ? "Mint" : "Warn");
        SampleTime.Text = Display.Time(server?.LastSample);
        Problem.Visibility = problem == null ? Visibility.Collapsed : Visibility.Visible;
        Explanation.Text = problem;
        CpuText.Text = Display.Percent(m?.CpuPercent);
        RamText.Text = Display.Percent(m?.Memory?.UsedPercent);
        SizeText.Text = Display.Size(m?.Memory);
        Cpu.Update(server?.Cpu);
        Ram.Update(server?.Ram);
        Rx.Text = Display.Rate(m?.Network?.RxBytesPerSec);
        Tx.Text = Display.Rate(m?.Network?.TxBytesPerSec);
        Interface.Text = "Интерфейс  " + (m?.Network?.Interface ?? "—") + "  ·  " +
            Display.InterfaceState(m?.Network?.State);
        Tcp.Text = Display.Number(m?.Xray?.EstablishedTcp, "TCP");
        Online.Content = Display.Number(m?.Xray?.OnlineAccounts) + " онлайн     ›";
        Online.IsEnabled = m?.Xray?.OnlineAccounts != null && m.Xray.AccountsSampledAt != null;
        Rows.Children.Clear();
        if (server != null)
            foreach (var metric in server.Extra)
                Rows.Children.Add(MetricRow(server, metric));
    }

    private DockPanel MetricRow(Server server, Metric m)
    {
        var order = app.Settings.Order(server.Id);
        var pinned = order.Contains(m.Id);
        var row = new DockPanel { Margin = new Thickness(0, 5, 0, 0),
            ToolTip = $"{m.Label}  ·  {Display.Time(m.SampledAt)}" };
        var pin = new Button
        {
            Content = pinned ? "✓" : "+", FontSize = 17, Padding = new Thickness(6, 1, 6, 2),
            ToolTip = "Настроить показ на нижней панели", Foreground = Color(pinned ? "Mint" : "Muted")
        };
        AutomationProperties.SetName(pin, $"Настроить на панели — {m.Label}");
        pin.Click += (_, _) =>
        {
            var menu = MenuAt(pin);
            AddAction(menu, pinned ? "Убрать с панели" : "На нижнюю панель", () =>
            {
                if (!order.Remove(m.Id)) order.Add(m.Id);
                app.Repaint();
            });
            if (pinned && order.IndexOf(m.Id) > 0)
                AddAction(menu, "Переместить в начало", () =>
                {
                    order.Remove(m.Id);
                    order.Insert(0, m.Id);
                    app.Repaint();
                });
            menu.IsOpen = true;
        };
        DockPanel.SetDock(pin, Dock.Right);
        row.Children.Add(pin);
        var value = new TextBlock { Text = Display.Number(m.Value, m.Unit), VerticalAlignment = VerticalAlignment.Center,
            Margin = new Thickness(10, 0, 8, 0), TextTrimming = TextTrimming.CharacterEllipsis, MaxWidth = 140 };
        DockPanel.SetDock(value, Dock.Right);
        row.Children.Add(value);
        if (m.View == "bar" && m.Unit == "%" && m.Value is >= 0 and <= 100)
        {
            var track = new Grid { Background = Color("Rule"), Height = 6, Width = 85 };
            track.Children.Add(new Border { Background = Color("Mint"), HorizontalAlignment = HorizontalAlignment.Left,
                Width = track.Width * (m.Value.Value / 100) });
            DockPanel.SetDock(track, Dock.Right);
            row.Children.Add(track);
        }
        else if (server.Charts.TryGetValue(m.Id, out var history))
        {
            var graph = new Chart { Stroke = (SolidColorBrush)Color("Mint"), Height = 26, Width = 85 };
            graph.Update(history);
            DockPanel.SetDock(graph, Dock.Right);
            row.Children.Add(graph);
        }
        row.Children.Add(new TextBlock { Text = m.Label, VerticalAlignment = VerticalAlignment.Center,
            Foreground = Color("Muted"), TextTrimming = TextTrimming.CharacterEllipsis });
        return row;
    }

    private static ContextMenu MenuAt(Button button) =>
        new() { PlacementTarget = button, Placement = PlacementMode.Bottom };

    private static void AddAction(ContextMenu menu, string title, Action run)
    {
        var entry = new MenuItem { Header = new TextBlock { Text = title } };
        entry.Click += (_, _) => run();
        menu.Items.Add(entry);
    }

    private void PickServer(object sender, RoutedEventArgs e)
    {
        var menu = MenuAt((Button)sender);
        foreach (var s in app.Servers.Values.OrderBy(s => s.Name))
            AddAction(menu, $"{s.Name}    {Display.Status(s.Status)}", () => app.ShowCard(s.Id));
        if (menu.HasItems) menu.IsOpen = true;
    }

    private void Drag(object sender, MouseButtonEventArgs e)
    {
        if (e.ButtonState != MouseButtonState.Pressed) return;
        app.CloseOnline();
        DragMove();
        app.KeepVisible();
    }

    private void KeyPressed(object sender, KeyEventArgs e)
    {
        if (e.Key == Key.Escape) app.HideCard();
    }

    private void TogglePin(object sender, RoutedEventArgs e)
    {
        app.Settings.OnTop = !app.Settings.OnTop;
        UpdatePin();
    }

    private void UpdatePin()
    {
        Topmost = app.Settings.OnTop;
        Pin.Content = Topmost ? "\uE77A" : "\uE718";
        Pin.Foreground = Color(Topmost ? "Mint" : "Muted");
        Pin.ToolTip = Topmost ? "Снять закрепление" : "Поверх окон";
    }

    private void Menu(object sender, RoutedEventArgs e) => app.ShowMenu();
    private void HideCard(object sender, RoutedEventArgs e) => app.HideCard();
    private void OpenOnline(object sender, RoutedEventArgs e) => app.OpenOnline();
    private void ChooseConfig(object sender, RoutedEventArgs e) => app.ChooseConfig();
    private void Retry(object sender, RoutedEventArgs e) => app.Retry();
}
