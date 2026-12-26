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
        if (server == null)
        {
            if (Rows.Children.Count > 0) Rows.Children.Clear();
            return;
        }
        PanelRows.Refresh(Rows, server.Extra, metric => metric.Id,
            id => new MetricRow(this, id), (row, metric) => row.Update(server, metric));
    }

    private sealed class MetricRow : DockPanel
    {
        private readonly CardWindow card;
        private readonly string id;
        private readonly Button pin = new()
        {
            Width = 30, FontSize = 17, Padding = new Thickness(6, 1, 6, 2), ToolTip = "Настроить показ на нижней панели"
        };
        private readonly TextBlock label = new() { VerticalAlignment = VerticalAlignment.Center,
            TextTrimming = TextTrimming.CharacterEllipsis };
        private readonly TextBlock value = new() { VerticalAlignment = VerticalAlignment.Center,
            Margin = new Thickness(10, 0, 8, 0), TextAlignment = TextAlignment.Right,
            TextTrimming = TextTrimming.CharacterEllipsis, MaxWidth = 140 };
        private string serverId = "";
        private Grid? track;
        private Chart? graph;

        public MetricRow(CardWindow card, string id)
        {
            this.card = card;
            this.id = id;
            Margin = new Thickness(0, 5, 0, 0);
            pin.Click += OpenMenu;
            SetDock(pin, Dock.Right);
            SetDock(value, Dock.Right);
            label.Foreground = card.Color("Muted");
            Children.Add(pin);
            Children.Add(value);
            Children.Add(label);
        }

        public void Update(Server server, Metric metric)
        {
            serverId = server.Id;
            bool pinned = card.app.Settings.Order(serverId).Contains(id);
            pin.Content = pinned ? "✓" : "+";
            pin.Foreground = card.Color(pinned ? "Mint" : "Muted");
            ToolTip = $"{metric.Label}  ·  {Display.Time(metric.SampledAt)}";
            if (label.Text != metric.Label)
            {
                label.Text = metric.Label;
                AutomationProperties.SetName(pin, $"Настроить на панели — {metric.Label}");
            }
            value.Text = Display.Number(metric.Value, metric.Unit);
            bool percent = metric.View == "bar" && metric.Unit == "%";
            bool sparkline = server.Charts.TryGetValue(id, out var history);
            value.MinWidth = percent ? 62 : sparkline ? 100 : 0;
            if (percent && track == null)
            {
                track = new Grid { Background = card.Color("Rule"), Height = 6, Width = 85 };
                track.Children.Add(new Border { Background = card.Color("Mint"), HorizontalAlignment = HorizontalAlignment.Left });
                SetDock(track, Dock.Right);
                Children.Insert(2, track);
            }
            if (track != null)
            {
                track.Visibility = !percent ? Visibility.Collapsed :
                    metric.Value is >= 0 and <= 100 ? Visibility.Visible : Visibility.Hidden;
                if (track.Visibility == Visibility.Visible)
                    ((Border)track.Children[0]).Width = track.Width * metric.Value.GetValueOrDefault() / 100;
            }
            if (sparkline && graph == null)
            {
                graph = new Chart { Stroke = (SolidColorBrush)card.Color("Mint"), Height = 26, Width = 85 };
                SetDock(graph, Dock.Right);
                Children.Insert(2, graph);
            }
            if (graph != null)
            {
                graph.Visibility = sparkline ? Visibility.Visible : Visibility.Collapsed;
                graph.Update(history);
            }
        }

        private void OpenMenu(object sender, RoutedEventArgs e)
        {
            var order = card.app.Settings.Order(serverId);
            bool pinned = order.Contains(id);
            var menu = MenuAt(pin);
            AddAction(menu, pinned ? "Убрать с панели" : "На нижнюю панель", () =>
            {
                if (!order.Remove(id)) order.Add(id);
                card.app.Repaint();
            });
            if (pinned && order.IndexOf(id) > 0)
                AddAction(menu, "Переместить в начало", () =>
                {
                    order.Remove(id);
                    order.Insert(0, id);
                    card.app.Repaint();
                });
            menu.IsOpen = true;
        }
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
