using System;
using System.ComponentModel;
using System.Diagnostics;
using System.IO;
using System.Net;
using System.Net.Sockets;
using System.Runtime.InteropServices;
using System.Threading;
using System.Threading.Tasks;
using Microsoft.Win32.SafeHandles;

namespace VpsMonitor;

// Keep one loopback address for the lifetime of a profile, including reconnects.
internal sealed class SshTunnel : IDisposable
{
    private readonly CancellationTokenSource stop = new();
    private readonly SafeFileHandle job;
    private readonly Task worker;
    private int disposed;

    public int Port { get; }

    public SshTunnel(string alias, Uri endpoint)
    {
        using (var probe = new TcpListener(IPAddress.Loopback, 0) { ExclusiveAddressUse = true })
        {
            probe.Start();
            Port = ((IPEndPoint)probe.LocalEndpoint).Port;
        }
        var start = StartInfo(alias, endpoint, Port);
        if (!File.Exists(start.FileName)) throw new FileNotFoundException("Windows OpenSSH is unavailable.");
        job = CreateJob();
        worker = Task.Run(() => RunAsync(start, stop.Token));
    }

    internal static void ValidateTarget(string alias, Uri endpoint)
    {
        if (string.IsNullOrEmpty(alias) || alias.Length > 128 || !char.IsAsciiLetterOrDigit(alias[0]))
            throw new ArgumentException("Invalid SSH alias.");
        foreach (char c in alias)
            if (!char.IsAsciiLetterOrDigit(c) && c is not ('.' or '_' or '-'))
                throw new ArgumentException("Invalid SSH alias.");

        if (endpoint is not { IsAbsoluteUri: true, Scheme: "https", HostNameType: UriHostNameType.IPv4, Port: > 0 })
            throw new ArgumentException("Invalid monitoring endpoint.");
        // Uri normalizes alternate IP spellings, empty credentials and dot segments.
        // Accept only the literal origin, optionally followed by a single slash.
        string origin = "https://" + endpoint.Host;
        string raw = endpoint.OriginalString;
        if (raw.EndsWith('/')) raw = raw[..^1];
        if (!(endpoint.IsDefaultPort && raw.Equals(origin, StringComparison.OrdinalIgnoreCase)) &&
            !raw.Equals($"{origin}:{endpoint.Port}", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("Invalid monitoring endpoint.");
    }

    internal static ProcessStartInfo StartInfo(string alias, Uri endpoint, int port)
    {
        ValidateTarget(alias, endpoint);
        if (port is < 1 or > 65535) throw new ArgumentOutOfRangeException(nameof(port));
        var start = new ProcessStartInfo(Path.Combine(Environment.SystemDirectory, "OpenSSH", "ssh.exe"))
        {
            UseShellExecute = false, CreateNoWindow = true,
            RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true
        };
        start.Environment.Remove("SSH_ASKPASS");
        start.Environment["SSH_ASKPASS_REQUIRE"] = "never";
        foreach (string arg in new[]
        {
            "-N", "-T", "-n", "-a", "-x", "-q",
            "-o", "BatchMode=yes", "-o", "PreferredAuthentications=publickey",
            "-o", "AddKeysToAgent=no",
            "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "VerifyHostKeyDNS=no",
            "-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "ControlPersist=no",
            "-o", "PermitLocalCommand=no", "-o", "ExitOnForwardFailure=yes", "-o", "GatewayPorts=no",
            "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=2",
            "-L", $"{IPAddress.Loopback}:{port}:{endpoint.Host}:{endpoint.Port}", alias
        }) start.ArgumentList.Add(arg);
        return start;
    }

    private async Task RunAsync(ProcessStartInfo start, CancellationToken token)
    {
        while (!token.IsCancellationRequested)
        {
            try
            {
                using var ssh = Process.Start(start) ?? throw new InvalidOperationException();
                try
                {
                    if (!AssignProcessToJobObject(job, ssh.SafeHandle)) throw new Win32Exception();
                    ssh.StandardInput.Close();
                    await Task.WhenAll(ssh.WaitForExitAsync(token),
                        ssh.StandardOutput.BaseStream.CopyToAsync(Stream.Null, token),
                        ssh.StandardError.BaseStream.CopyToAsync(Stream.Null, token));
                }
                finally
                {
                    // Also covers a race with disposal before assignment to the job.
                    if (!ssh.HasExited) ssh.Kill();
                }
            }
            catch (Exception e) when (e is Win32Exception or InvalidOperationException or IOException)
            {
                // The metrics client reports offline. Never forward SSH diagnostics.
            }
            await Task.Delay(TimeSpan.FromSeconds(20), token);
        }
    }

    public void Dispose()
    {
        if (Interlocked.Exchange(ref disposed, 1) != 0) return;
        stop.Cancel();
        job.Dispose();
        _ = worker.ContinueWith(_ => stop.Dispose(), TaskScheduler.Default);
    }

    // The unnamed job belongs to this tunnel alone. Windows closes its last
    // handle even if the desktop application exits without calling Dispose.
    private static SafeFileHandle CreateJob()
    {
        var handle = CreateJobObjectW(0, 0);
        if (handle.IsInvalid) throw new Win32Exception();
        const int extendedLimitInformation = 9;
        const uint killOnJobClose = 0x2000;
        var limits = new JobLimits { LimitFlags = killOnJobClose };
        if (SetInformationJobObject(handle, extendedLimitInformation, ref limits, Marshal.SizeOf<JobLimits>()))
            return handle;
        var error = new Win32Exception();
        handle.Dispose();
        throw error;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct JobLimits
    {
        public long ProcessTime, JobTime;
        public uint LimitFlags;
        public nuint MinWorkingSet, MaxWorkingSet;
        public uint ActiveProcesses;
        public nuint Affinity;
        public uint PriorityClass, SchedulingClass;
        public ulong ReadOps, WriteOps, OtherOps, ReadBytes, WriteBytes, OtherBytes;
        public nuint ProcessMemory, JobMemory, PeakProcessMemory, PeakJobMemory;
    }

    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern SafeFileHandle CreateJobObjectW(nint attributes, nint name);
    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool SetInformationJobObject(SafeFileHandle job, int info, ref JobLimits limits, int length);
    [DllImport("kernel32.dll", SetLastError = true)]
    private static extern bool AssignProcessToJobObject(SafeFileHandle job, SafeProcessHandle process);
}
