using System;
using System.IO;
using System.Security.Cryptography;

namespace VpsMonitor;

internal static class BundledClient
{
    internal static string Home => Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "VpsMonitor");

    public static FileStream Open()
    {
        using var resource = typeof(BundledClient).Assembly.GetManifestResourceStream("VpsMonitor.GoClient")
            ?? throw new InvalidDataException();
        return Open(resource, Path.Combine(Home, "runtime"));
    }

    // Only the Go executable goes into this cache. Hold a read lock on the
    // verified image across launches of the stream and online query processes.
    internal static FileStream Open(Stream resource, string directory)
    {
        byte[] expected = SHA256.HashData(resource);
        string name = "vps-client-" + Convert.ToHexString(expected) + ".exe";
        string destination = Path.Combine(directory, name);
        if ((Directory.CreateDirectory(directory).Attributes & FileAttributes.ReparsePoint) != 0)
            throw new IOException();
        if (!File.Exists(destination))
        {
            string pending = Path.Combine(directory, Path.GetRandomFileName());
            resource.Position = 0;
            using (var output = new FileStream(pending, FileMode.CreateNew, FileAccess.Write, FileShare.None))
                resource.CopyTo(output);
            try { File.Move(pending, destination); }
            catch (IOException) when (File.Exists(destination)) { File.Delete(pending); }
        }
        if ((File.GetAttributes(destination) & FileAttributes.ReparsePoint) != 0)
            throw new IOException();
        var file = File.OpenRead(destination);
        try
        {
            if (file.Length != resource.Length || !SHA256.HashData(file).AsSpan().SequenceEqual(expected))
                throw new InvalidDataException();
            return file;
        }
        catch
        {
            file.Dispose();
            throw;
        }
    }
}
