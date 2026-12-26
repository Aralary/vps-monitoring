using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;

namespace VpsMonitor;

// Keep window geometry and local metric IDs only. Never persist configuration
// paths, snapshots, names of servers or responses to -online.
internal sealed class Preferences
{
    private static readonly string FileName = Path.Combine(
        Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "VpsMonitor", "window.json");
    public bool ShowBar { get; set; } = true;
    public bool ShowTaskbarMetrics { get; set; }
    public bool OnTop { get; set; }
    public string? Monitor { get; set; }
    public int? Left { get; set; }
    public int? Top { get; set; }
    public Dictionary<string, List<string>> Pinned { get; set; } = new();

    public List<string> Order(string serverId)
    {
        if (!Pinned.TryGetValue(serverId, out var order) || order == null)
            Pinned[serverId] = order = [];
        return order;
    }

    public static Preferences Load()
    {
        try
        {
            if (JsonSerializer.Deserialize<Preferences>(File.ReadAllText(FileName)) is { Pinned: not null } settings)
                return settings;
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException or JsonException) { }
        return new Preferences();
    }

    public void Save()
    {
        try
        {
            foreach (var (id, pins) in Pinned)
                if (pins is not { Count: > 0 }) Pinned.Remove(id);
            Directory.CreateDirectory(Path.GetDirectoryName(FileName)!);
            File.WriteAllText(FileName, JsonSerializer.Serialize(this));
        }
        catch (Exception e) when (e is IOException or UnauthorizedAccessException) { }
    }
}
