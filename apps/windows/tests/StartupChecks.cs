using System.Text.Json.Nodes;
using VpsMonitor;

internal static class StartupChecks
{
    private static void Require(bool expected)
    {
        if (!expected) throw new InvalidOperationException("Startup invariant failed");
    }

    private static void Reject(Action operation)
    {
        try { operation(); }
        catch (Exception ex) when (ex is ArgumentException or InvalidDataException or System.Text.Json.JsonException) { return; }
        throw new InvalidOperationException("Unsafe configuration accepted");
    }

    public static void Run()
    {
        var root = Directory.CreateTempSubdirectory("vps-monitor-check-");
        try
        {
            using (var absent = DesktopSession.Default("test", root.FullName))
                Require(absent.Client.IsDemo && !absent.UsesSsh);
            var servers = Path.Combine(root.FullName, "servers.json");
            var aliases = Path.Combine(root.FullName, "ssh.json");
            File.WriteAllText(servers, "{}");
            using (var direct = DesktopSession.Default("test", root.FullName))
                Require(!direct.Client.IsDemo && !direct.UsesSsh);
            File.WriteAllText(aliases, "{");
            Reject(() => DesktopSession.Default("test", root.FullName));
            using (var manual = new DesktopSession("test", servers))
                Require(!manual.UsesSsh);
            File.Delete(servers);
            Reject(() => DesktopSession.Default("test", root.FullName));

            string cache;
            using (var first = BundledClient.Open(new MemoryStream([1, 2, 3]), root.FullName))
            using (var second = BundledClient.Open(new MemoryStream([1, 2, 3]), root.FullName))
            {
                Require(first.Name == second.Name);
                cache = first.Name;
            }
            File.WriteAllBytes(cache, [1, 2, 4]);
            Reject(() => BundledClient.Open(new MemoryStream([1, 2, 3]), root.FullName));
        }
        finally { root.Delete(recursive: true); }

        const string origin = "https://192.0.2.1";
        var args = SshTunnel.StartInfo("demo-west", new Uri(origin), 3210);
        Require(!args.UseShellExecute && args.CreateNoWindow && args.ArgumentList.Last() == "demo-west");
        foreach (var flag in new[] { "BatchMode=yes", "StrictHostKeyChecking=yes", "-a", "-N",
                     "127.0.0.1:3210:192.0.2.1:443", "UpdateHostKeys=no", "ExitOnForwardFailure=yes" })
            Require(args.ArgumentList.Contains(flag));
        foreach (var bad in new[] { "-v", "a b", "a\nb", "a;b", "u@host", "a/b", "" })
            Reject(() => SshTunnel.StartInfo(bad, new Uri(origin), 3210));
        foreach (var bad in new[] { "http://192.0.2.1", "https://host.invalid", "https://x@192.0.2.1",
                     origin + "/x", origin + "?", origin + "#", origin + "/../", "https://192.0.2.1:0" })
            Reject(() => SshTunnel.StartInfo("demo", new Uri(bad), 3210));

        JsonObject Parse(string s) => JsonNode.Parse(s)!.AsObject();
        const string profile = """
            {"servers":[
                {"id":"a","url":"https://192.0.2.1","certificate_der":"demo"},
                {"id":"b","url":"https://192.0.2.2","certificate_der":"demo"}
            ]}
            """;
        const string routes = """{"a":"demo-west","b":"demo-east"}""";
        int launched = 0;
        int Open(string alias, Uri url) => 3200 + ++launched;
        Reject(() => DesktopSession.Forward(Parse(profile), Parse("{}"), Open));
        Reject(() => DesktopSession.Forward(Parse(profile), Parse(routes.Replace("demo-east", "-v")), Open));
        Reject(() => DesktopSession.Forward(Parse(profile.Replace("certificate_der", "unknown")), Parse(routes), Open));
        var ambiguous = Parse(profile);
        ambiguous["servers"]![1]!["local_forward_port"] = 1;
        Reject(() => DesktopSession.Forward(ambiguous, Parse(routes), Open));
        Require(launched == 0);
        var large = Parse(profile);
        large["servers"]![0]!["name"] = new string('я', 14000);
        Reject(() => DesktopSession.Forward(large, Parse(routes), (_, _) => 3200));
        var data = DesktopSession.Forward(Parse(profile), Parse(routes), Open);
        var rows = JsonNode.Parse(data)!["servers"]!;
        Require(launched == 2 && (int)rows[0]!["local_forward_port"]! == 3201 &&
            (int)rows[1]!["local_forward_port"]! == 3202 && (string?)rows[0]!["url"] == origin);
        Console.WriteLine("OK  bundled client integrity, private profile selection and SSH arguments");
    }
}
