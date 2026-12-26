using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Net.NetworkInformation;
using System.Threading;
using System.Windows;
using System.Windows.Threading;
using Microsoft.Win32;
using Screen = System.Windows.Forms.Screen;

namespace VpsMonitor;

public partial class App : Application
{
    internal static Version Version { get; } = new(typeof(App).Assembly.GetName().Version!.ToString(3));
    internal Preferences Settings { get; } = Preferences.Load();
    internal Dictionary<string, Server> Servers { get; } = new();
    internal Server? Selected { get; private set; }
    internal Screen Monitor => Screen.AllScreens.FirstOrDefault(m => m.DeviceName == Settings.Monitor)
        ?? Screen.PrimaryScreen ?? Screen.AllScreens[0];
    internal bool Exiting { get; private set; }
    internal bool IsDemo => session?.Client.IsDemo == true;

    private CardWindow card = null!;
    private BarWindow bar = null!;
    private Tray tray = null!;
    private FileStream runtime = null!;
    private DesktopSession? session;
    private CancellationTokenSource? watch;
    private string? error;
    private bool TrayOnly => !card.IsVisible && !bar.IsVisible;
    private readonly DispatcherTimer timer = new() { Interval = TimeSpan.FromSeconds(5) };
    private readonly DispatcherTimer networkTimer = new() { Interval = TimeSpan.FromSeconds(1) };
    private OnlineWindow? online;
    private UpdateWindow? updates;
    private CancellationTokenSource? lookup;
    private DateTimeOffset? requestedSample;
    private string? revision;

    protected override async void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        bool check = e.Args is ["-check"] or ["-check", "-demo"];
        if (!check && e.Args is not ([] or ["-demo"] or ["-config", _]))
        {
            MessageBox.Show("Укажите -demo или -config и путь к файлу клиента.", "VPS Monitoring");
            Shutdown(1);
            return;
        }
        try
        {
            runtime = BundledClient.Open();
            if (check)
            {
                bool demo = e.Args.Length == 2;
                using var probe = demo ? new DesktopSession(runtime.Name, null) : DesktopSession.Default(runtime.Name);
                bool ok = probe.Client.IsDemo == demo && await probe.CheckAsync();
                Shutdown(ok ? 0 : 1);
                return;
            }
        }
        catch (Exception ex) when (Client.IsClientError(ex))
        {
            if (!check) MessageBox.Show("Не удалось подготовить встроенный клиент. Проверьте права на папку приложения.", "VPS Monitoring");
            Shutdown(1);
            return;
        }
        card = new CardWindow(this);
        card.StateChanged += (_, _) =>
        {
            if (card.WindowState == WindowState.Minimized) CloseOnline();
        };
        MainWindow = card;
        bar = new BarWindow(this);
        tray = new Tray(this);
        timer.Tick += (_, _) => CheckFreshness();
        timer.Start();
        networkTimer.Tick += (_, _) => { networkTimer.Stop(); Retry(); };
        SystemEvents.DisplaySettingsChanged += ScreensChanged;
        SystemEvents.SessionSwitch += SessionChanged;
        SystemEvents.PowerModeChanged += PowerChanged;
        NetworkChange.NetworkAddressChanged += AddressChanged;

        if (Settings.ShowBar) Dock();
        card.Show();
        Desktop.Fit(card, Settings.Left, Settings.Top);
        SwitchTo(e.Args.Length == 2 ? e.Args[1] : null, useDefault: e.Args.Length == 0);
    }

    internal void SwitchTo(string? configPath, bool useDefault = false)
    {
        CloseOnline();
        watch?.Cancel();
        watch = null;
        session?.Dispose();
        session = null;
        revision = null;
        Servers.Clear();
        Selected = null;
        try
        {
            session = useDefault ? DesktopSession.Default(runtime.Name) : new DesktopSession(runtime.Name, configPath);
        }
        catch (Exception ex) when (Client.IsClientError(ex))
        {
            error = "Проверьте приватный профиль и Windows OpenSSH. Затем нажмите «Обновить сейчас».";
            Repaint();
            return;
        }
        Retry();
    }

    internal void ChooseConfig()
    {
        CloseOnline();
        var picker = new OpenFileDialog
        {
            Title = "Конфигурация vps-client", Filter = "JSON (*.json)|*.json|Все файлы|*.*", AddToRecent = false
        };
        if (picker.ShowDialog() == true)
        {
            card.Show();
            card.WindowState = WindowState.Normal;
            card.Activate();
            KeepVisible();
            SwitchTo(picker.FileName);
        }
    }

    internal async void Retry()
    {
        if (Exiting) return;
        if (session == null) { SwitchTo(null, useDefault: true); return; }
        var current = session;
        CloseOnline();
        watch?.Cancel();
        using var operation = new CancellationTokenSource();
        watch = operation;
        error = null;
        Repaint();
        try
        {
            await current.WatchAsync(TrayOnly, Accept, operation.Token);
        }
        catch (Exception e) when (Client.IsClientError(e)) { }
        if (operation.IsCancellationRequested) return;
        watch = null;
        CloseOnline();
        if (current.UsesSsh)
        {
            current.Dispose();
            session = null;
        }
        foreach (var s in Servers.Values) s.Fail("stopped");
        error = "Клиент завершил работу. Проверьте конфигурацию.";
        Repaint();
    }

    private void Accept(Update update)
    {
        if (revision != update.Revision)
        {
            CloseOnline();
            Servers.Clear();
            Selected = null;
            revision = update.Revision;
        }
        if (!Servers.TryGetValue(update.Id, out var server))
            Servers[update.Id] = server = new Server(update.Id);
        server.Accept(update, DateTimeOffset.UtcNow);
        Selected ??= server;
        if (Selected == server && online != null)
            UpdateOnline();
        Repaint(refreshCard: server == Selected);
    }

    private void CheckFreshness()
    {
        var now = DateTimeOffset.UtcNow;
        foreach (var s in Servers.Values)
        {
            s.Trim(now);
            if (s.Current != null && now - s.LastSuccess > TimeSpan.FromSeconds(TrayOnly ? 45 : 15))
            {
                s.Fail("stale");
                if (Selected == s) InvalidateOnline("stale");
            }
        }
        // Even if no line arrives, advance the five-minute chart viewport.
        if (Selected?.Current == null || Servers.Values.Any(s => s.Status == "stale"))
            Repaint();
    }

    internal void Repaint(bool refreshCard = true)
    {
        string? hint = error;
        if (hint == null && Selected is { Current: null } s)
        {
            hint = s.Status switch
            {
                "offline" when session?.UsesSsh == true => "Проверьте SSH и VPN. Подключение повторится автоматически.",
                "offline" when Servers.Values.All(server => server.Status == "offline") => "Проверьте сеть или VPN.",
                "offline" => "Сервер не ответил вовремя.",
                "auth" or "forbidden" => "Проверьте права доступа и конфигурацию клиента.",
                "tls" => "Не удалось проверить защищённое соединение.",
                _ => "Свежих данных нет. Опрос продолжится автоматически."
            };
            if (s.LastSuccess != null) hint += " Последний ответ в " + Display.Time(s.LastSuccess) + ".";
        }
        var taskbar = TaskbarMetrics.For(Settings.ShowTaskbarMetrics ? Selected : null, IsDemo);
        if (card.Title != taskbar.Title) card.Title = taskbar.Title;
        if (refreshCard && card.IsVisible) card.Update(Selected, hint);
        if (bar.IsVisible) bar.Update(error);
        tray.Update(error, taskbar.CpuBadge);
    }

    internal void ShowCard(string? id = null)
    {
        bool slow = TrayOnly;
        if (id != null && Servers.TryGetValue(id, out var server) && server != Selected)
        {
            CloseOnline();
            Selected = server;
        }
        card.Show();
        card.WindowState = WindowState.Normal;
        card.Activate();
        KeepVisible();
        if (slow) Retry();
        else Repaint();
    }

    internal void HideCard()
    {
        CloseOnline();
        Desktop.Remember(card, Settings);
        card.Hide();
        if (TrayOnly) Retry();
    }

    internal void KeepVisible()
    {
        if (card == null || Exiting) return;
        Desktop.Fit(card);
        if (online != null) Desktop.Fit(online, beside: card);
    }

    internal void ShowMenu() => tray.ShowMenu();

    internal void CheckForUpdates()
    {
        if (Exiting) return;
        CloseOnline();
        if (updates == null)
        {
            updates = new UpdateWindow(this, new UpdateClient(runtime.Name, Version, BundledClient.Home));
            updates.Closed += (_, _) => updates = null;
            updates.Show();
        }
        updates.Activate();
    }

    internal void SetMonitor(string device)
    {
        Settings.Monitor = device;
        if (!Settings.ShowBar) ToggleBar();
        else bar.Bar.Position();
    }

    internal void ToggleBar()
    {
        bool slow = TrayOnly;
        if (Settings.ShowBar)
        {
            bar.Bar.Release();
            bar.Hide();
            Settings.ShowBar = false;
        }
        else Dock();
        KeepVisible();
        if (TrayOnly != slow) Retry();
        else Repaint();
    }

    private void Dock()
    {
        Settings.ShowBar = bar.Bar.Dock();
        if (!Settings.ShowBar)
            MessageBox.Show("Windows не выделила место для панели. Повторите попытку через меню значка в трее.", "VPS Monitoring");
    }

    internal void OpenOnline()
    {
        if (online != null) { online.Activate(); return; }
        if (Selected?.Current?.Xray?.OnlineAccounts is not { } count) return;
        online = new OnlineWindow(card, Selected.Name, count);
        online.Closed += (_, _) =>
        {
            lookup?.Cancel();
            lookup = null;
            requestedSample = null;
            online = null;
        };
        online.Show();
        UpdateOnline();
    }

    internal void CloseOnline() => online?.Close();

    private void InvalidateOnline(string status)
    {
        lookup?.Cancel();
        lookup = null;
        requestedSample = null;
        online?.Clear(Display.Status(status));
    }

    private async void UpdateOnline()
    {
        if (online == null || Selected == null || session == null) return;
        var window = online;
        var current = session;
        var server = Selected;
        if (server.Current?.Xray is not { AccountsSampledAt: { } sample, OnlineAccounts: { } count })
        {
            InvalidateOnline(server.Status == "ok" ? "unavailable" : server.Status);
            return;
        }
        if (sample == requestedSample) return;
        requestedSample = sample;
        lookup?.Cancel();
        using var request = new CancellationTokenSource();
        lookup = request;
        // Keep a fresh list visible during the request. A confirmed zero must
        // immediately remove previous names, even on a slow connection.
        window.BeginRefresh(count);
        OnlineReply? reply = null;
        try { reply = await current.Client.OnlineAsync(server.Id, request.Token); }
        catch (Exception e) when (Client.IsClientError(e)) { }
        if (request.IsCancellationRequested || online != window || Selected != server || session != current) return;
        lookup = null;
        if (reply?.Online is { } accounts && reply.Matches(revision, sample, count, DateTimeOffset.UtcNow))
            window.Render(accounts, AccountNames.Resolve(current, server.Id, revision, accounts.Aliases));
        else
            window.Clear(Display.Status(reply?.Online != null ? "stale" : reply?.Status ?? "offline"));
    }

    private void ScreensChanged(object? sender, EventArgs e) => Dispatcher.InvokeAsync(() =>
    {
        bar.Bar.Position();
        KeepVisible();
    });

    private void SessionChanged(object sender, SessionSwitchEventArgs e) => Dispatcher.InvokeAsync(() =>
    {
        CloseOnline();
        if (e.Reason == SessionSwitchReason.SessionUnlock) Retry();
    }, DispatcherPriority.Send);

    private void PowerChanged(object sender, PowerModeChangedEventArgs e) => Dispatcher.InvokeAsync(() =>
    {
        if (e.Mode == PowerModes.Suspend) CloseOnline();
        if (e.Mode == PowerModes.Resume)
        {
            foreach (var s in Servers.Values) s.Fail("waiting");
            bar.Bar.Position();
            KeepVisible();
            Retry();
        }
    });

    private void AddressChanged(object? sender, EventArgs e) => Dispatcher.InvokeAsync(() =>
    {
        networkTimer.Stop();
        networkTimer.Start();
    });

    internal void Quit()
    {
        if (Exiting) return;
        Exiting = true;
        updates?.Close();
        if (card.IsVisible) Desktop.Remember(card, Settings);
        CloseOnline();
        watch?.Cancel();
        watch = null;
        bar.Bar.Release();
        Settings.Save();
        Shutdown();
    }

    protected override void OnSessionEnding(SessionEndingCancelEventArgs e)
    {
        base.OnSessionEnding(e);
        if (!e.Cancel) Quit();
    }

    protected override void OnExit(ExitEventArgs e)
    {
        SystemEvents.DisplaySettingsChanged -= ScreensChanged;
        SystemEvents.SessionSwitch -= SessionChanged;
        SystemEvents.PowerModeChanged -= PowerChanged;
        NetworkChange.NetworkAddressChanged -= AddressChanged;
        timer.Stop();
        networkTimer.Stop();
        watch?.Cancel();
        lookup?.Cancel();
        session?.Dispose();
        runtime?.Dispose();
        tray?.Dispose();
        base.OnExit(e);
    }
}
