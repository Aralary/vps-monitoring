using System;
using System.Diagnostics;
using System.Globalization;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Threading;

namespace VpsMonitor;

public partial class OnlineWindow : Window
{
    private readonly string server;
    private readonly DispatcherTimer expiry = new(DispatcherPriority.Send);
    private DateTimeOffset? lastSample;
    private long firstSeen;

    internal OnlineWindow(Window card, string server, long count)
    {
        Owner = card;
        this.server = server;
        InitializeComponent();
        // Keep the frame still while the list loads or its length changes.
        Height = 178 + 46 * Math.Clamp(count, 2, 5);
        SizeChanged += (_, _) => Desktop.Fit(this, beside: card);
        PreviewKeyDown += (_, e) => { if (e.Key == Key.Escape) Close(); };
        expiry.Tick += (_, _) => Clear(Display.Status("stale"));
        Closed += (_, _) => Clear("");
        Clear("Запрашиваем список…");
    }

    internal void Clear(string message)
    {
        expiry.Stop();
        List.Children.Clear();
        Subtitle.Text = server;
        Message.Text = message;
        Message.Visibility = Visibility.Visible;
        Unlabeled.Visibility = Visibility.Collapsed;
        Summary.Visibility = Visibility.Hidden;
        Total.Text = "";
    }

    internal void BeginRefresh(long count)
    {
        // Empty results should not flash the summary on every refresh.
        if (count == 0 && (List.Children.Count != 0 || Unlabeled.Visibility == Visibility.Visible))
            Clear("Никого нет в сети");
    }

    internal static TimeSpan Remaining(DateTimeOffset sample, DateTimeOffset now, TimeSpan seenFor)
    {
        // A fast VPS clock or a repeated response must not extend local visibility.
        TimeSpan age = now - sample;
        return TimeSpan.FromSeconds(30) - (age > seenFor ? age : seenFor);
    }

    internal void Render(Accounts accounts, string[] names)
    {
        if (lastSample != accounts.AccountsSampledAt)
        {
            lastSample = accounts.AccountsSampledAt;
            firstSeen = Stopwatch.GetTimestamp();
        }
        var remaining = Remaining(accounts.AccountsSampledAt, DateTimeOffset.UtcNow, Stopwatch.GetElapsedTime(firstSeen));
        if (remaining <= TimeSpan.Zero) { Clear(Display.Status("stale")); return; }
        expiry.Stop();
        expiry.Interval = remaining;
        expiry.Start();
        Subtitle.Text = server + "  ·  " + Display.Time(accounts.AccountsSampledAt);
        Message.Text = "Никого нет в сети";
        Message.Visibility = accounts.OnlineAccounts == 0 ? Visibility.Visible : Visibility.Collapsed;

        // A refresh changes text in place and leaves the scroll viewer and focus intact.
        for (int i = 0; i < names.Length; i++)
        {
            if (i == List.Children.Count)
                List.Children.Add(new AccountRow(i, (Brush)FindResource("Mint")));
            ((AccountRow)List.Children[i]).SetName(names[i]);
        }
        if (List.Children.Count > names.Length)
            List.Children.RemoveRange(names.Length, List.Children.Count - names.Length);
        Unlabeled.Text = $"Без подписи  ·  {accounts.UnlabeledCount}";
        Unlabeled.Visibility = accounts.UnlabeledCount > 0 ? Visibility.Visible : Visibility.Collapsed;
        Summary.Visibility = Visibility.Visible;
        Total.Text = accounts.OnlineAccounts.ToString(CultureInfo.CurrentCulture);
    }

    private sealed class AccountRow : DockPanel
    {
        private readonly TextBlock initial = new() { VerticalAlignment = VerticalAlignment.Center,
            HorizontalAlignment = HorizontalAlignment.Center };
        private readonly TextBlock label = new() { Margin = new Thickness(13, 0, 8, 0),
            TextWrapping = TextWrapping.Wrap, VerticalAlignment = VerticalAlignment.Center };

        internal AccountRow(int index, Brush accent)
        {
            Margin = new Thickness(0, 6, 8, 6);
            Children.Add(new Border
            {
                CornerRadius = new CornerRadius(17), Width = 34, Height = 34,
                Background = new SolidColorBrush(index % 2 == 0 ? Color.FromRgb(28, 73, 78) : Color.FromRgb(56, 49, 87)),
                Child = initial
            });
            var light = new TextBlock { Text = "●", Foreground = accent, VerticalAlignment = VerticalAlignment.Center };
            SetDock(light, Dock.Right);
            Children.Add(light);
            Children.Add(label);
        }

        internal void SetName(string name)
        {
            if (label.Text == name) return;
            label.Text = name;
            initial.Text = StringInfo.GetNextTextElement(name);
        }
    }

    private void Dismiss(object sender, RoutedEventArgs e) => Close();
}
