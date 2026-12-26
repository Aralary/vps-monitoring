using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using VpsMonitor;

internal static class UpdateChecks
{
    private const string Fixture = "VPS_MONITOR_TEST_UPDATE_REPLY";

    public static bool TryReply(string[] args)
    {
        if (Environment.GetEnvironmentVariable(Fixture) is not { } line) return false;
        // Never allow profile or demo arguments to reach an update process.
        if (args is ["-check-update"] && line.Contains("\"latest\"") ||
            args is ["-download-update", "1.0.2"] && line.Contains("\"path\""))
        {
            Console.OutputEncoding = new UTF8Encoding(false);
            Console.WriteLine(line);
        }
        else Environment.ExitCode = 1;
        return true;
    }

    private static async Task Reject(Func<Task> operation)
    {
        try { await operation(); }
        catch (Exception ex) when (ex is InvalidDataException or JsonException) { return; }
        throw new InvalidOperationException("Unsafe update accepted");
    }

    public static async Task RunAsync(string self)
    {
        var root = Directory.CreateTempSubdirectory("vps-update-");
        try
        {
            var client = new UpdateClient(self, new Version(1, 0, 1), root.FullName);
            var stop = CancellationToken.None;
            void Reply(string line) => Environment.SetEnvironmentVariable(Fixture, line);
            const string available = """{"status":"available","version":"1.0.1","latest":"1.0.2"}""";
            Reply("""{"status":"current","version":"1.0.1","latest":"1.0.1"}""");
            if (await client.CheckAsync(stop) != null) throw new InvalidOperationException("False upgrade");
            Reply(available);
            var latest = await client.CheckAsync(stop);
            if (latest != new Version(1, 0, 2)) throw new InvalidOperationException("Expected update");
            foreach (var invalid in new[] { available.Replace("available", "error"), available.Replace("1.0.2", "1.0.0"),
                available.Replace("1.0.1", "1.0.0"), available.Replace("1.0.2", "../1.0.2"),
                available.Replace("1.0.2", "1.0.02"), available + "\n" + available,
                available.Replace("{", "{\"status\":\"error\",") })
            {
                Reply(invalid);
                await Reject(() => client.CheckAsync(stop));
            }

            var dir = root.CreateSubdirectory(Path.Combine("updates", "1.0.2"));
            string path = Path.Combine(dir.FullName, "VpsMonitor-Setup.exe");
            byte[] data = [1, 2, 3];
            File.WriteAllBytes(path, data);
            string digest = Convert.ToHexStringLower(SHA256.HashData(data));
            string Download(string status, string path) => JsonSerializer.Serialize(new { status, path, sha256 = digest });
            Reply(Download("error", path));
            await Reject(() => client.DownloadAsync(latest, stop));
            Reply(Download("downloaded", Path.Combine(root.FullName, "VpsMonitor-Setup.exe")));
            await Reject(() => client.DownloadAsync(latest, stop));
            Reply(Download("downloaded", path).Replace(digest, ""));
            await Reject(() => client.DownloadAsync(latest, stop));
            Reply(Download("downloaded", path));
            var verified = await client.DownloadAsync(latest, stop);
            using (var setup = await client.OpenVerifiedAsync(verified, stop))
                if (setup.Name != path) throw new InvalidOperationException("Unexpected installer path");
            File.WriteAllBytes(path, [3, 2, 1]);
            await Reject(() => client.OpenVerifiedAsync(verified, stop));
            Console.WriteLine("OK  offline update commands, version, path and installer integrity");
        }
        finally
        {
            Environment.SetEnvironmentVariable(Fixture, null);
            root.Delete(recursive: true);
        }
    }
}
