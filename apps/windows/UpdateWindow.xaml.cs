using System;
using System.Security.Cryptography;
using System.Security.Principal;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;

namespace VpsMonitor;

public partial class UpdateWindow : Window
{
    private readonly App app;
    private readonly UpdateClient client;
    private readonly CancellationTokenSource lifetime = new();
    private Version? latest;
    private UpdateClient.Download? downloaded;

    internal UpdateWindow(App app, UpdateClient client)
    {
        this.app = app;
        this.client = client;
        InitializeComponent();
        Current.Text = $"VPS Monitoring  ·  {App.Version}";
        Closed += (_, _) =>
        {
            lifetime.Cancel();
            lifetime.Dispose();
        };
    }

    private void Dismiss(object sender, RoutedEventArgs e) => Close();

    private void ShowState(string heading, string details, string? action = null, bool busy = false)
    {
        Heading.Text = heading;
        Details.Text = details;
        Progress.Visibility = busy ? Visibility.Visible : Visibility.Collapsed;
        Cancel.Content = busy ? "Отмена" : "Закрыть";
        Next.Visibility = action == null ? Visibility.Collapsed : Visibility.Visible;
        Next.Content = action;
    }

    private async void Advance(object sender, RoutedEventArgs e)
    {
        Loaded -= Advance;
        if (lifetime.IsCancellationRequested) return;
        var stop = lifetime.Token;
        try
        {
            if (downloaded is { } installer)
            {
                using var user = WindowsIdentity.GetCurrent();
                if (new WindowsPrincipal(user).IsInRole(WindowsBuiltInRole.Administrator))
                {
                    ShowState("Запустите приложение без прав администратора",
                        "Установщик обновляет программу только для текущего пользователя.");
                    return;
                }
                ShowState("Запускаем установщик…", "Проверяем файл перед запуском.", busy: true);
                await Task.Run(() => client.InstallAsync(installer, stop), stop);
                app.Quit();
            }
            else if (latest is { } version)
            {
                ShowState($"Загружаем версию {version}…", "После проверки файла вы сможете начать установку.", busy: true);
                var result = await Task.Run(() => client.DownloadAsync(version, stop), stop);
                if (stop.IsCancellationRequested) return;
                downloaded = result;
                ShowState($"Версия {version} готова к установке",
                    "После запуска установщика виджет закроется. Откройте обновлённое приложение через меню «Пуск».",
                    "Установить и выйти");
            }
            else
            {
                ShowState("Проверяем обновления…", "Запрашиваем версию для Windows.", busy: true);
                latest = await Task.Run(() => client.CheckAsync(stop), stop);
                if (stop.IsCancellationRequested) return;
                if (latest == null)
                    ShowState("У вас актуальная версия", "Обновление не требуется.");
                else
                    ShowState($"Доступна версия {latest}",
                        "Установщик предназначен для текущего пользователя. Если у вас переносимая версия, её файл останется без изменений.",
                        "Скачать обновление");
            }
        }
        catch (Exception error) when (Client.IsClientError(error) ||
            error is System.Security.SecurityException or CryptographicException)
        {
            if (stop.IsCancellationRequested) return;
            ShowState(downloaded != null ? "Не удалось запустить установщик" :
                latest != null ? "Не удалось загрузить и проверить файл" : "Не удалось проверить обновления",
                "Виджет продолжает работать. Попробуйте проверить обновления ещё раз.", "Повторить");
            latest = null;
            downloaded = null;
        }
    }
}
