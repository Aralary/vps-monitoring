using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;

namespace VpsMonitor;

internal readonly record struct Sample(DateTimeOffset Received, double Value, bool IsStart);

internal sealed class History
{
    public static readonly TimeSpan Span = TimeSpan.FromMinutes(5);
    private readonly Queue<Sample> samples = new();
    private DateTimeOffset? lastSample;
    private bool gap = true;
    public IReadOnlyCollection<Sample> Samples => samples;

    public void Add(DateTimeOffset now, DateTimeOffset? sampledAt, double? value)
    {
        Trim(now);
        if (sampledAt == null || value == null)
            gap = true;
        else if (sampledAt != lastSample)
        {
            samples.Enqueue(new Sample(now, value.Value, gap));
            lastSample = sampledAt;
            gap = false;
        }
    }

    public void Trim(DateTimeOffset now)
    {
        while (samples.TryPeek(out var oldest) && now - oldest.Received > Span)
            samples.Dequeue();
    }

    public void Break() => gap = true;
}

internal sealed class Server(string id)
{
    public string Id { get; } = id;
    public string Name { get; private set; } = id;
    public string Status { get; private set; } = "waiting";
    public Snapshot? Current { get; private set; }
    public DateTimeOffset? LastSample { get; private set; }
    public DateTimeOffset? LastSuccess { get; private set; }
    public History Cpu { get; } = new();
    public History Ram { get; } = new();
    public Dictionary<string, History> Charts { get; } = new();
    public IEnumerable<Metric> Extra => Current?.ExtraMetrics ?? [];

    public void Accept(Update update, DateTimeOffset now)
    {
        Name = update.Name;
        if (update.Status != "ok" || update.Metrics == null)
        {
            Fail(update.Status);
            return;
        }
        Status = "ok";
        Current = update.Metrics;
        LastSample = Current.SampledAt;
        LastSuccess = now;
        Cpu.Add(now, LastSample, Current.CpuPercent);
        Ram.Add(now, LastSample, Current.Memory?.UsedPercent);
        var active = new HashSet<string>();
        foreach (var metric in Extra.Where(m => m.View == "sparkline"))
        {
            active.Add(metric.Id);
            if (!Charts.TryGetValue(metric.Id, out var chart))
                Charts[metric.Id] = chart = new History();
            chart.Add(now, metric.SampledAt, metric.Value);
        }
        foreach (var key in Charts.Keys.Where(key => !active.Contains(key)).ToArray())
            Charts.Remove(key);
    }

    public void Fail(string status)
    {
        Current = null;
        Status = status;
        Cpu.Break();
        Ram.Break();
        foreach (var chart in Charts.Values)
            chart.Break();
    }

    public void Trim(DateTimeOffset now)
    {
        Cpu.Trim(now);
        Ram.Trim(now);
        foreach (var chart in Charts.Values)
            chart.Trim(now);
    }
}

internal static class Display
{
    private static readonly CultureInfo Russian = CultureInfo.GetCultureInfo("ru-RU");
    public static string Status(string status) => status switch
    {
        "ok" => "На связи",
        "offline" => "Нет связи",
        "auth" => "Ошибка авторизации",
        "forbidden" => "Нет доступа",
        "tls" => "Ошибка TLS",
        "stale" => "Замер устарел",
        "invalid" => "Некорректный ответ",
        "unavailable" => "Нет данных",
        "waiting" => "Обновление…",
        "stopped" => "Клиент остановлен",
        _ => "Ошибка клиента"
    };

    public static string InterfaceState(string? state) => state switch
    {
        "up" => "включён",
        "down" => "отключён",
        "notpresent" => "отсутствует",
        "lowerlayerdown" => "базовый интерфейс отключён",
        "testing" => "тестирование",
        "dormant" => "ожидание",
        _ => "состояние неизвестно"
    };

    public static string Number(double? value, string unit = "", string format = "0.#") =>
        value == null ? "—" : (value.Value.ToString(format, Russian) + " " + unit).TrimEnd();
    public static string Percent(double? value) => value is > 0 and < 1 ? "< 1 %" : Number(value, "%", "0");
    public static string Rate(double? bytes) => bytes is > 0 and < 12500
        ? "< 0,1 Мбит/с" : Number(bytes / 125000, "Мбит/с");
    public static string Size(Memory? m) => m?.UsedBytes is { } used && m.TotalBytes is { } total
        ? $"{Number(used / 1073741824d)} / {Number(total / 1073741824d)} ГиБ" : "";
    public static string Time(DateTimeOffset? at) =>
        at?.ToLocalTime().ToString(at.Value.LocalDateTime.Date == DateTime.Today ? "HH:mm:ss" : "dd.MM HH:mm:ss", Russian) ?? "—";
}
