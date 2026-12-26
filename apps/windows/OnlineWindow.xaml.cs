using System;
using System.Globalization;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;

namespace VpsMonitor;

public partial class OnlineWindow : Window
{
    internal OnlineWindow(Window card)
    {
        Owner = card;
        InitializeComponent();
        SizeChanged += (_, _) => Desktop.Fit(this, beside: card);
        PreviewKeyDown += (_, e) => { if (e.Key == Key.Escape) Close(); };
        Closed += (_, _) => List.Children.Clear();
    }

    internal void Clear(string server, string message)
    {
        List.Children.Clear();
        Subtitle.Text = server;
        Summary.Visibility = Visibility.Collapsed;
        Total.Text = "";
        List.Children.Add(new TextBlock { Text = message, TextWrapping = TextWrapping.Wrap, FontSize = 14 });
    }

    internal void Render(string server, Accounts accounts)
    {
        Clear(server, "Никого нет в сети");
        Subtitle.Text = server + "  ·  " + Display.Time(accounts.AccountsSampledAt);
        if (accounts.OnlineAccounts > 0) List.Children.Clear();
        int index = 0;
        foreach (string alias in accounts.Aliases)
        {
            var row = new DockPanel { Margin = new Thickness(0, 6, 8, 6) };
            row.Children.Add(new Border
            {
                CornerRadius = new CornerRadius(17), Width = 34, Height = 34,
                Background = new SolidColorBrush(index++ % 2 == 0 ? Color.FromRgb(28, 73, 78) : Color.FromRgb(56, 49, 87)),
                Child = new TextBlock { Text = StringInfo.GetNextTextElement(alias),
                    VerticalAlignment = VerticalAlignment.Center, HorizontalAlignment = HorizontalAlignment.Center }
            });
            var light = new TextBlock { Text = "●", Foreground = (Brush)FindResource("Mint"), VerticalAlignment = VerticalAlignment.Center };
            DockPanel.SetDock(light, Dock.Right);
            row.Children.Add(light);
            row.Children.Add(new TextBlock { Text = alias, Margin = new Thickness(13, 0, 8, 0),
                TextWrapping = TextWrapping.Wrap, VerticalAlignment = VerticalAlignment.Center });
            List.Children.Add(row);
        }
        if (accounts.UnlabeledCount > 0)
            List.Children.Add(new TextBlock { Text = $"Без подписи  ·  {accounts.UnlabeledCount}", Margin = new Thickness(0, 8, 0, 5) });
        Summary.Visibility = Visibility.Visible;
        Total.Text = accounts.OnlineAccounts.ToString(CultureInfo.CurrentCulture);
    }

    private void Dismiss(object sender, RoutedEventArgs e) => Close();
}
