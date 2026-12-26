using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using System.Threading;
using System.Threading.Tasks;

namespace VpsMonitor;

internal sealed record Memory(double? UsedPercent, ulong? UsedBytes, ulong? TotalBytes);
internal sealed record Network(string? Interface, string? State, double? RxBytesPerSec, double? TxBytesPerSec);
internal sealed record Xray(long? EstablishedTcp, long? OnlineAccounts, DateTimeOffset? AccountsSampledAt);
internal sealed record Metric(string Id, string Label, string Unit, double? Value, string? View, DateTimeOffset? SampledAt);
internal sealed record Snapshot(DateTimeOffset SampledAt, double? CpuPercent, Memory? Memory, Network? Network,
    Xray? Xray, [property: JsonConverter(typeof(ExtraMetricsConverter))] Metric[]? ExtraMetrics);
internal sealed record Update(string Id, string Name, string Status, Snapshot? Metrics, string? Revision = null);

// An incompatible extension cannot invalidate neighboring rows or the base snapshot.
internal sealed class ExtraMetricsConverter : JsonConverter<Metric[]>
{
    public override Metric[] Read(ref Utf8JsonReader reader, Type typeToConvert, JsonSerializerOptions options)
    {
        using var array = JsonDocument.ParseValue(ref reader);
        if (array.RootElement.ValueKind != JsonValueKind.Array) return [];
        var metrics = new List<Metric>();
        var ids = new HashSet<string>();
        foreach (var item in array.RootElement.EnumerateArray())
        {
            Metric? metric;
            try { metric = item.Deserialize<Metric>(options); }
            catch (JsonException) { continue; }
            if (metric == null || string.IsNullOrWhiteSpace(metric.Id) ||
                string.IsNullOrWhiteSpace(metric.Label) || metric.Unit == null ||
                (metric.Value is double v && (!double.IsFinite(v) || metric.SampledAt == null ||
                    (metric.Unit == "%" && v is < 0 or > 100))) ||
                !ids.Add(metric.Id)) continue;
            metrics.Add(metric);
        }
        return metrics.ToArray();
    }

    public override void Write(Utf8JsonWriter writer, Metric[] value, JsonSerializerOptions options) =>
        throw new NotSupportedException();
}

// These fields deliberately have no counterpart in the regular metrics stream.
internal sealed record Accounts(DateTimeOffset AccountsSampledAt, long OnlineAccounts,
    string[] Aliases, long UnlabeledCount);
internal sealed record OnlineReply(string Id, string Status, Accounts? Online, string? Revision = null)
{
    public bool Matches(string? revision, DateTimeOffset sample, long count, DateTimeOffset now) =>
        !string.IsNullOrEmpty(revision) && revision == Revision &&
        Online is { } o && o.AccountsSampledAt >= sample &&
        (o.AccountsSampledAt != sample || o.OnlineAccounts == count) &&
        (now - o.AccountsSampledAt).Duration() <= TimeSpan.FromSeconds(30);
}

internal static class Protocol
{
    private static readonly JsonSerializerOptions Options = new() { PropertyNamingPolicy = JsonNamingPolicy.SnakeCaseLower };

    public static Update ReadUpdate(string line)
    {
        var update = JsonSerializer.Deserialize<Update>(line, Options);
        if (update is null || string.IsNullOrWhiteSpace(update.Id) || string.IsNullOrWhiteSpace(update.Name))
            throw new JsonException();
        if (update.Status != "ok")
            return update with { Metrics = null };
        if (update.Metrics is not { } m || m.SampledAt == default)
            return update with { Status = "invalid", Metrics = null };
        return update;
    }

    public static OnlineReply ReadOnline(string line, string id)
    {
        var reply = JsonSerializer.Deserialize<OnlineReply>(line, Options);
        if (reply is null || reply.Id != id)
            throw new JsonException();
        if (reply.Status != "ok")
            return reply with { Online = null };
        if (reply.Online is not { Aliases: not null } a || a.AccountsSampledAt == default ||
            a.UnlabeledCount < 0 || a.OnlineAccounts < 0 || a.OnlineAccounts - a.UnlabeledCount != a.Aliases.Length ||
            Array.Exists(a.Aliases, string.IsNullOrWhiteSpace))
            throw new JsonException();
        return reply;
    }
}

internal sealed class Client(string? configPath, string executable, byte[]? input = null)
{
    public bool IsDemo => configPath == null;

    public async Task<List<Update>> OnceAsync(CancellationToken stop)
    {
        List<Update> updates = [];
        await RunAsync("-once", null, line => updates.Add(Protocol.ReadUpdate(line)), stop);
        return updates;
    }

    public Task WatchAsync(bool trayOnly, Action<Update> onUpdate, CancellationToken stop) =>
        RunAsync("-interval", trayOnly ? "30s" : "5s", line => onUpdate(Protocol.ReadUpdate(line)), stop);

    public async Task<OnlineReply> OnlineAsync(string id, CancellationToken stop)
    {
        using var timeout = CancellationTokenSource.CreateLinkedTokenSource(stop);
        timeout.CancelAfter(TimeSpan.FromSeconds(8));
        OnlineReply? reply = null;
        await RunAsync("-online", id, line =>
        {
            if (reply != null) throw new JsonException();
            reply = Protocol.ReadOnline(line, id);
        }, timeout.Token);
        return reply ?? new OnlineReply(id, "unavailable", null);
    }

    private Task RunAsync(string flag, string? value, Action<string> receive, CancellationToken stop)
    {
        List<string> args = configPath == null ? ["-demo"] : ["-config", input == null ? configPath : "-"];
        args.Add(flag);
        if (value != null) args.Add(value);
        return RunProcessAsync(executable, args, input, receive, stop);
    }

    // Update commands run separately, without any profile, demo or SSH options.
    internal static async Task RunProcessAsync(string executable, List<string> args, byte[]? input,
        Action<string> receive, CancellationToken stop)
    {
        stop.ThrowIfCancellationRequested();
        var start = new ProcessStartInfo(executable)
        {
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardInput = input != null,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            StandardOutputEncoding = Encoding.UTF8
        };
        foreach (var arg in args) start.ArgumentList.Add(arg);

        using var process = Process.Start(start) ?? throw new InvalidOperationException();
        using var registration = stop.Register(() => Stop(process));
        try
        {
            var discard = process.StandardError.BaseStream.CopyToAsync(Stream.Null, stop);
            if (input != null)
            {
                await process.StandardInput.BaseStream.WriteAsync(input, stop);
                process.StandardInput.Close();
            }
            while (await process.StandardOutput.ReadLineAsync(stop) is { } line)
            {
                stop.ThrowIfCancellationRequested();
                receive(line);
            }
            await process.WaitForExitAsync(stop);
            await discard;
            if (process.ExitCode != 0) throw new InvalidOperationException();
        }
        finally
        {
            Stop(process);
        }
    }

    private static void Stop(Process process)
    {
        try
        {
            if (!process.HasExited)
                process.Kill();
        }
        catch (InvalidOperationException) { }
        catch (Win32Exception) { }
    }

    public static bool IsClientError(Exception e) =>
        e is Win32Exception or InvalidOperationException or IOException or InvalidDataException or
            UnauthorizedAccessException or ArgumentException or JsonException or OperationCanceledException;
}
