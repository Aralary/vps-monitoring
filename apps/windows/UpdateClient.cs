using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Security.Cryptography;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;

namespace VpsMonitor;

// Only the embedded Go client talks to the release service and verifies signatures.
internal sealed class UpdateClient(string executable, Version installed, string home)
{
    private sealed record Reply(string Status, string? Version, string? Latest, string? Path, string? Sha256);
    internal sealed record Download(Version Version, string Sha256);

    private static readonly JsonSerializerOptions Options = new()
    {
        PropertyNamingPolicy = JsonNamingPolicy.CamelCase,
        AllowDuplicateProperties = false
    };

    private async Task<Reply> RequestAsync(List<string> args, TimeSpan limit, CancellationToken stop)
    {
        using var timeout = CancellationTokenSource.CreateLinkedTokenSource(stop);
        timeout.CancelAfter(limit);
        Reply? reply = null;
        await Client.RunProcessAsync(executable, args, null, line =>
        {
            if (reply != null || line.Length > 8192) throw new InvalidDataException();
            reply = JsonSerializer.Deserialize<Reply>(line, Options) ?? throw new InvalidDataException();
        }, timeout.Token);
        timeout.Token.ThrowIfCancellationRequested();
        return reply ?? throw new InvalidDataException();
    }

    internal async Task<Version?> CheckAsync(CancellationToken stop)
    {
        var reply = await RequestAsync(["-check-update"], TimeSpan.FromSeconds(45), stop);
        if (reply.Version != installed.ToString() || !Version.TryParse(reply.Latest, out var latest) ||
            latest.Build < 0 || latest.Revision >= 0 || latest.ToString() != reply.Latest)
            throw new InvalidDataException();
        return reply.Status switch
        {
            "current" when latest <= installed => null,
            "available" when latest > installed => latest,
            _ => throw new InvalidDataException()
        };
    }

    private string Installer(Version version) =>
        Path.Combine(home, "updates", version.ToString(), "VpsMonitor-Setup.exe");

    internal async Task<Download> DownloadAsync(Version version, CancellationToken stop)
    {
        if (version <= installed) throw new InvalidDataException();
        var reply = await RequestAsync(["-download-update", version.ToString()], TimeSpan.FromMinutes(10), stop);
        string expected = Installer(version);
        if (reply.Status != "downloaded" || !Path.IsPathFullyQualified(expected) ||
            !string.Equals(expected, reply.Path, StringComparison.OrdinalIgnoreCase) ||
            reply.Sha256 is not { Length: 64 } hash || !Array.TrueForAll(hash.ToCharArray(), char.IsAsciiHexDigitLower))
            throw new InvalidDataException();
        return new Download(version, hash);
    }

    // Recheck the file under a read lock immediately before starting the installer.
    // A cached file could have changed since Go verified the download.
    internal async Task<FileStream> OpenVerifiedAsync(Download download, CancellationToken stop)
    {
        string path = Installer(download.Version);
        foreach (var item in new[] { home, Path.Combine(home, "updates"), Path.GetDirectoryName(path)!, path })
            if ((File.GetAttributes(item) & FileAttributes.ReparsePoint) != 0)
                throw new InvalidDataException();
        var file = File.OpenRead(path);
        try
        {
            var digest = await SHA256.HashDataAsync(file, stop);
            if (file.Length == 0 || Convert.ToHexStringLower(digest) != download.Sha256)
                throw new InvalidDataException();
            return file;
        }
        catch
        {
            file.Dispose();
            throw;
        }
    }

    internal async Task InstallAsync(Download download, CancellationToken stop)
    {
        using var file = await OpenVerifiedAsync(download, stop);
        stop.ThrowIfCancellationRequested();
        using var setup = Process.Start(new ProcessStartInfo(file.Name)
        {
            UseShellExecute = false,
            WorkingDirectory = Environment.SystemDirectory
        }) ?? throw new InvalidOperationException();
    }
}
