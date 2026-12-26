using System.Text;
using System.Text.Json;
using VpsMonitor;

const string Regular = """
    {"id":"alpha","name":"Fin-VPS","status":"ok","metrics":{
        "sampled_at":"2026-01-02T03:04:05Z","cpu_percent":0,
        "memory":{"used_percent":50,"used_bytes":2147483648,"total_bytes":4294967296},
        "network":{"interface":"demo","state":"up","rx_bytes_per_sec":2300000,"tx_bytes_per_sec":null},
        "xray":{"online_accounts":2,"accounts_sampled_at":"2026-01-02T03:04:05Z","established_tcp":0},
        "extra_metrics":[
            {"id":"chart","label":"Диаграмма","value":12,"unit":"с","view":"sparkline","sampled_at":"2026-01-02T03:04:05Z"},
            {"id":"bar","label":"Диск","value":0,"unit":"%","view":"bar","sampled_at":"2026-01-02T03:04:05Z"},
            {"id":"unknown","label":"Другой","value":null,"unit":"","view":"future"},
            {"id":"broken","value":"invalid"},null
        ],"future":true}}
    """;
const string Private = """
    {"id":"alpha","status":"ok","online":{"online_accounts":2,"accounts_sampled_at":"2026-01-02T03:04:05Z","aliases":["Клён"],"unlabeled_count":1}}
    """;

// The same headless executable can stand in for the Go process offline.
if (UpdateChecks.TryReply(args)) return;
if (args is ["-demo", var flag, var value])
{
    Console.OutputEncoding = new UTF8Encoding(false);
    if (flag == "-interval" && value is "5s" or "30s")
    {
        var line = Regular.ReplaceLineEndings("");
        Console.WriteLine(line);
        Console.WriteLine(line.Replace("alpha", "beta").Replace("Fin-VPS", "Neth-VPS"));
        await Task.Delay(TimeSpan.FromSeconds(30));
    }
    else if (flag == "-online" && value == "alpha") Console.WriteLine(Private);
    return;
}

StartupChecks.Run();

static void Check(bool success, string reason)
{
    if (!success) throw new InvalidOperationException(reason);
}

static void BadReply(Action check)
{
    try { check(); }
    catch (JsonException) { return; }
    throw new InvalidOperationException("Malformed or mismatched message accepted");
}

var first = Protocol.ReadUpdate(Regular);
var snapshot = first.Metrics!;
Check(first.Id == "alpha" && first.Name == "Fin-VPS" && snapshot.Xray?.EstablishedTcp == 0, "Base fields");
Check(Display.Percent(snapshot.CpuPercent) == "0 %" && Display.Time(null) == "—", "Zero and missing values");
Check(Display.Size(snapshot.Memory) == "2 / 4 ГиБ", "GiB");
Check(Display.Rate(snapshot.Network?.RxBytesPerSec) == "18,4 Мбит/с" &&
      Display.Rate(snapshot.Network?.TxBytesPerSec) == "—", "Mbit/s");
Check(Display.Rate(1) != Display.Rate(0) && Display.Percent(.1) != Display.Percent(0), "Small readings");
Check(snapshot.ExtraMetrics is [{ Value: 12 }, { Value: 0 }, { Value: null }], "Extension isolation");
Check(Protocol.ReadUpdate(Regular.Replace("\"ok\"", "\"tls\"")).Metrics == null, "Discard data on error");
Check(Protocol.ReadOnline(Private, "alpha").Online is { UnlabeledCount: 1, Aliases.Length: 1 }, "Private reply");
var accounts = Protocol.ReadOnline(Private, "alpha") with { Revision = "first" };
var accountTime = accounts.Online!.AccountsSampledAt;
Check(accounts.Matches("first", accountTime, 2, accountTime), "Matching reply");
Check(!accounts.Matches("second", accountTime, 2, accountTime), "Switched configuration");
Check(!accounts.Matches("first", accountTime, 1, accountTime), "Inconsistent count");
Check(!accounts.Matches("first", accountTime, 2, accountTime.AddSeconds(31)), "Expired list");
Check(Protocol.ReadUpdate(Regular.Replace("\"established_tcp\":0", "\"established_tcp\":2147483648")).Metrics!.Xray!.EstablishedTcp == 2147483648L, "64-bit counters");
Check(Protocol.ReadOnline(Private.Replace("\"ok\"", "\"forbidden\""), "alpha").Online == null, "No private data on failure");
BadReply(() => Protocol.ReadOnline(Private, "beta"));
BadReply(() => Protocol.ReadOnline(Private.Replace("count\":1", "count\":3"), "alpha"));
BadReply(() => Protocol.ReadUpdate("{}"));

var alpha = new Server("alpha");
var beta = new Server("beta");
var at = snapshot.SampledAt;
alpha.Accept(first, at);
alpha.Accept(first, at.AddSeconds(5));
beta.Accept(first with { Id = "beta", Name = "Neth-VPS" }, at);
Check(TaskbarMetrics.For(alpha, true) == new TaskbarMetrics("Fin-VPS · CPU 0% · RAM 50% · Демо", "0"),
    "Taskbar shows zero, server name, memory and demo state");
Check(TaskbarMetrics.For(beta, false).Title == "Neth-VPS · CPU 0% · RAM 50%", "Taskbar follows selection");
Check(alpha.Cpu.Samples.Count == 1 && alpha.Charts["chart"].Samples.Count == 1, "Duplicate timestamp");
alpha.Fail("offline");
Check(TaskbarMetrics.For(alpha, false) is { CpuBadge: null } failed && !failed.Title.Contains('%'),
    "Offline taskbar clears old measurements");
Check(alpha.Current == null && alpha.LastSample == at && beta.Current != null, "Failure isolation");
alpha.Accept(first with { Metrics = snapshot with { SampledAt = at.AddSeconds(15), ExtraMetrics = null } }, at.AddSeconds(15));
Check(alpha.Ram.Samples.Last().IsStart && alpha.Charts.Count == 0, "Chart gap and removed metric");
alpha.Cpu.Trim(at.AddSeconds(310));
Check(alpha.Cpu.Samples.Count == 1, "Five-minute window");
var settings = new Preferences();
Check(!settings.ShowTaskbarMetrics && TaskbarMetrics.For(null, false) == new TaskbarMetrics("VPS Monitoring", null),
    "Taskbar metrics are optional");
foreach (var (cpu, badge) in new (double?, string?)[] { (null, null), (.1, "<1"), (31.7, "32"), (100, "100") })
{
    var demoServer = new Server(first.Id);
    demoServer.Accept(first with { Metrics = snapshot with { CpuPercent = cpu } }, at);
    Check(TaskbarMetrics.For(demoServer, true).CpuBadge == badge, "CPU badge range");
}
foreach (var (scale, height) in new[] { (1.0, 40), (1.25, 50), (1.5, 60), (2.0, 80) })
{
    Check(BarLayout.Height(scale) == height, "Monitor DPI");
    // Explorer can clip the entire proposed strip if the taskbar is taller.
    var allowed = System.Drawing.Rectangle.FromLTRB(-1920, 1080 - height, 0, 1032);
    var docked = BarLayout.Anchor(allowed, 1080, height, false);
    Check(docked.Bottom == 1032 && docked.Height == height && docked.Left == -1920 && docked.Width == 1920,
        "Flush with the taskbar on a secondary display");
    Check(BarLayout.Anchor(docked, 1080, height, false) == docked, "Repeat layout does not accumulate a gap");
    Check(BarLayout.Anchor(allowed, 1080, height, true).Bottom == 1032, "Respect another appbar");
    Check(BarLayout.Anchor(allowed, 1032, height, true).Bottom == 1030, "Auto-hide activation edge");
}
Console.WriteLine("OK  taskbar metrics, badge, DPI and dock placement");
settings.Order("alpha").Add("bar");
Check(settings.Order("beta").Count == 0 && settings.Order("alpha").SequenceEqual(["bar"]), "Per-server pins");

async Task ProcessCheck(string executable, bool slow)
{
    var demo = new Client(null, executable);
    using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(12));
    var servers = new Dictionary<string, Update>();
    try
    {
        await demo.WatchAsync(slow, update =>
        {
            Check(update is { Status: "ok", Metrics: not null }, "Invalid demo update");
            servers[update.Id] = update;
            if (servers.Count == 2) timeout.Cancel();
        }, timeout.Token);
    }
    catch (OperationCanceledException) when (timeout.IsCancellationRequested) { }
    Check(servers.Count == 2 && timeout.IsCancellationRequested, "Two demo servers and cancellation");
    Check(servers["alpha"].Name == "Fin-VPS" && servers["beta"].Name == "Neth-VPS", "Demo labels and stable IDs");
    var selected = servers.Values.OrderBy(m => m.Id).First(m => m.Metrics?.Xray?.OnlineAccounts != null);
    var reply = await demo.OnlineAsync(selected.Id, CancellationToken.None);
    Check(reply is { Status: "ok", Online: not null }, "Separate online process");
}

var self = Path.Combine(AppContext.BaseDirectory, OperatingSystem.IsWindows() ? "Checks.exe" : "Checks");
await UpdateChecks.RunAsync(self);
await ProcessCheck(self, slow: false);
await ProcessCheck(self, slow: true);
Console.WriteLine("OK  JSONL, display, history, isolation, client cancellation, private channel");
if (args is ["--client", var path])
{
    await ProcessCheck(Path.GetFullPath(path), slow: false);
    Console.WriteLine("OK  vps-client -demo");
    // Both operations must receive the exact same bytes, including non-ASCII text and EOF.
    using var unused = new System.Net.Sockets.Socket(System.Net.Sockets.AddressFamily.InterNetwork,
        System.Net.Sockets.SocketType.Stream, System.Net.Sockets.ProtocolType.Tcp);
    unused.Bind(new System.Net.IPEndPoint(System.Net.IPAddress.Loopback, 0));
    byte[] data = Encoding.UTF8.GetBytes($$$"""
        {"servers":[{"id":"test","name":"Тест","url":"https://{{{unused.LocalEndPoint}}}","token":"{{{new string('a', 43)}}}"}]}
        """);
    var session = new Client("unused", Path.GetFullPath(path), data);
    var revision = Convert.ToHexStringLower(System.Security.Cryptography.SHA256.HashData(data)[..16]);
    using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(15));
    var rows = await session.OnceAsync(timeout.Token);
    var online = await session.OnlineAsync("test", timeout.Token);
    Check(rows.Count == 1 && rows[0].Name == "Тест" && rows[0].Revision == revision &&
        online.Revision == revision, "In-memory profile changed");
    Console.WriteLine("OK  vps-client -config - with shared revision");
}
