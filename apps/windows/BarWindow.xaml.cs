using System;
using System.Linq;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;

namespace VpsMonitor;

public partial class BarWindow : Window
{
    private readonly App app;
    internal AppBar Bar { get; }

    internal BarWindow(App app)
    {
        this.app = app;
        InitializeComponent();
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

    private TextBlock Text(string text, string? color = null) => new()
    {
        Text = text, Foreground = color == null ? Brushes.White : Color(color),
        Margin = new Thickness(11, 0, 11, 0), VerticalAlignment = VerticalAlignment.Center,
        TextTrimming = TextTrimming.CharacterEllipsis, MaxWidth = 210
    };

    internal void Update(string? error)
    {
        Items.Children.Clear();
        Demo.Visibility = app.IsDemo ? Visibility.Visible : Visibility.Collapsed;
        if (app.Servers.Count == 0)
        {
            var button = new Button { Content = error ?? "Обновление…" };
            button.Click += (_, _) => app.ShowCard();
            Items.Children.Add(button);
        }
        foreach (var s in app.Servers.Values.OrderBy(s => s.Name))
        {
            var m = s.Current;
            var details = new StackPanel { Orientation = Orientation.Horizontal };
            details.Children.Add(Text("●", m == null ? "Warn" : "Mint"));
            var name = Text(s.Name);
            name.FontWeight = FontWeights.SemiBold;
            name.Margin = new Thickness(0, 0, 14, 0);
            details.Children.Add(name);
            if (m == null)
                details.Children.Add(Text(Display.Status(s.Status) + "   " + Display.Time(s.LastSample), "Warn"));
            else
            {
                details.Children.Add(Text("CPU " + Display.Percent(m.CpuPercent), "Mint"));
                details.Children.Add(Text("RAM " + Display.Percent(m.Memory?.UsedPercent), "Lilac"));
                details.Children.Add(Text(Display.Number(m.Xray?.OnlineAccounts) + " онлайн"));
                foreach (string id in app.Settings.Order(s.Id))
                    if (s.Extra.FirstOrDefault(extra => extra.Id == id) is { } metric)
                        details.Children.Add(Text(metric.Label + " " + Display.Number(metric.Value, metric.Unit), "Muted"));
            }
            var button = new Button { Content = details, Padding = new Thickness(8, 0, 8, 2),
                ToolTip = s.Name + "  ·  " + Display.Status(s.Status) + "  ·  " + Display.Time(s.LastSample) };
            button.Click += (_, _) => app.ShowCard(s.Id);
            Items.Children.Add(new Border
            {
                Child = button, BorderThickness = new Thickness(0, 2, 0, 0),
                BorderBrush = s == app.Selected ? Color("Mint") : Brushes.Transparent
            });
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
