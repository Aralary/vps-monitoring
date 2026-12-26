using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Net;
using System.Net.NetworkInformation;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Nodes;
using System.Threading;
using System.Threading.Tasks;

namespace VpsMonitor;

// Only the user's default profile can opt in to starting local OpenSSH.
// Files chosen through the picker or -config never launch an SSH command.
internal sealed class DesktopSession : IDisposable
{
    private readonly List<SshTunnel> tunnels = [];
    private byte[]? forwarded;
    public bool UsesSsh => forwarded != null;
    public Client Client { get; private set; }

    public DesktopSession(string executable, string? path) => Client = new Client(path, executable);

    public static DesktopSession Default(string executable, string? directory = null)
    {
        directory ??= Path.Combine(BundledClient.Home, "private");
        string path = Path.Combine(directory, "servers.json");
        string mapping = Path.Combine(directory, "ssh.json");
        bool ssh = Present(mapping);
        if (!Present(path))
        {
            if (ssh) throw new InvalidDataException();
            return new DesktopSession(executable, null);
        }
        var session = new DesktopSession(executable, path);
        if (!ssh) return session;
        try
        {
            session.forwarded = Forward(Read(path), Read(mapping), (alias, endpoint) =>
            {
                var tunnel = new SshTunnel(alias, endpoint);
                session.tunnels.Add(tunnel);
                return tunnel.Port;
            });
            session.Client = new Client(path, executable, session.forwarded);
            return session;
        }
        catch
        {
            session.Dispose();
            throw;
        }
    }

    private static bool Present(string path)
    {
        try
        {
            if ((File.GetAttributes(path) & (FileAttributes.Directory | FileAttributes.ReparsePoint)) != 0)
                throw new InvalidDataException();
            return true;
        }
        catch (FileNotFoundException) { return false; }
        catch (DirectoryNotFoundException) { return false; }
    }

    private static JsonObject Read(string path)
    {
        using var stream = File.OpenRead(path);
        if (stream.Length is < 1 or > 65536) throw new InvalidDataException();
        return JsonNode.Parse(stream, documentOptions: new JsonDocumentOptions { AllowDuplicateProperties = false })
            as JsonObject ?? throw new InvalidDataException();
    }

    internal static byte[] Forward(JsonObject profile, JsonObject mapping, Func<string, Uri, int> open)
    {
        if (profile["servers"] is not JsonArray { Count: > 0 and <= 16 } servers ||
            servers.Count != mapping.Count) throw new InvalidDataException();
        var routes = new List<(JsonObject Server, string Alias, Uri Endpoint)>();
        var ids = new HashSet<string>();
        foreach (var item in servers)
        {
            if (item is not JsonObject server ||
                server["id"]?.GetValue<string>() is not { Length: > 0 } id || !ids.Add(id) ||
                mapping[id]?.GetValue<string>() is not { Length: > 0 } alias ||
                string.IsNullOrEmpty(server["certificate_der"]?.GetValue<string>()) ||
                server.Any(p => p.Key.Equals("local_forward_port", StringComparison.OrdinalIgnoreCase)) ||
                !Uri.TryCreate(server["url"]?.GetValue<string>(), UriKind.Absolute, out var endpoint))
                throw new InvalidDataException();
            SshTunnel.ValidateTarget(alias, endpoint);
            routes.Add((server, alias, endpoint));
        }
        foreach (var (server, alias, endpoint) in routes)
            server["local_forward_port"] = open(alias, endpoint);
        var result = JsonSerializer.SerializeToUtf8Bytes(profile);
        if (result.Length > 65536) throw new InvalidDataException();
        return result;
    }

    // Let OpenSSH bind before the first poll. Otherwise a working connection
    // starts in the client's offline backoff. Bound the wait if one host is down.
    private async Task WaitForTunnelsAsync(CancellationToken stop)
    {
        if (!UsesSsh) return;
        try
        {
            var network = IPGlobalProperties.GetIPGlobalProperties();
            for (int attempt = 0; attempt < 30; attempt++)
            {
                var listeners = network.GetActiveTcpListeners();
                if (tunnels.All(t => listeners.Contains(new IPEndPoint(IPAddress.Loopback, t.Port)))) return;
                await Task.Delay(100, stop);
            }
        }
        catch (NetworkInformationException) { } // Poll normally if Windows cannot report readiness.
    }

    public async Task WatchAsync(bool trayOnly, Action<Update> receive, CancellationToken stop)
    {
        await WaitForTunnelsAsync(stop);
        await Client.WatchAsync(trayOnly, receive, stop);
    }

    public async Task<bool> CheckAsync()
    {
        using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(24));
        await WaitForTunnelsAsync(timeout.Token);
        while (true)
        {
            var results = await Client.OnceAsync(timeout.Token);
            if (results.Count > 0 && results.All(r => r is { Status: "ok", Metrics: not null })) return true;
            if (forwarded == null || results.Any(r => r.Status is not ("ok" or "offline"))) return false;
            await Task.Delay(TimeSpan.FromSeconds(2), timeout.Token);
        }
    }

    public void Dispose()
    {
        foreach (var tunnel in tunnels) tunnel.Dispose();
        tunnels.Clear();
        if (forwarded != null) CryptographicOperations.ZeroMemory(forwarded);
    }
}
