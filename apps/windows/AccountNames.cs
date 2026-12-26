using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace VpsMonitor;

// Used only by the open account window, after checking the private response.
// Do not attach local names to the server snapshot, tray or stored preferences.
internal static class AccountNames
{
    internal static string[] Resolve(DesktopSession session, string id, string? revision, string[] aliases)
    {
        if (aliases.Length == 0) return aliases;
        try
        {
            if (session.AccountScope(id, revision) is not { } scope || !File.Exists(scope.File) ||
                (File.GetAttributes(scope.File) & FileAttributes.ReparsePoint) != 0) return aliases;
            using var file = File.OpenRead(scope.File);
            if (file.Length is < 1 or > 1048576) return aliases;
            var blob = new byte[file.Length];
            file.ReadExactly(blob);
            var entropy = Encoding.UTF8.GetBytes($"VpsMonitor.xray:{id}:{scope.Fingerprint}");
            var data = ProtectedData.Unprotect(blob, entropy, DataProtectionScope.CurrentUser);
            try
            {
                using var json = JsonDocument.Parse(data, new JsonDocumentOptions { AllowDuplicateProperties = false });
                var names = new string[aliases.Length];
                var seen = new HashSet<string>(StringComparer.Ordinal);
                for (int i = 0; i < aliases.Length; i++)
                {
                    var alias = aliases[i];
                    var label = json.RootElement.TryGetProperty(alias, out var item) ? item.GetString() : null;
                    names[i] = Valid(label) ? label! : alias;
                    if (!seen.Add(names[i])) return aliases;
                }
                return names;
            }
            finally { CryptographicOperations.ZeroMemory(data); }
        }
        catch (Exception ex) when (Client.IsClientError(ex) || ex is CryptographicException or FormatException)
        {
            // Different Windows account, corrupt file or changed certificate.
            return aliases;
        }
    }

    private static bool Valid(string? label) =>
        label is { Length: > 0 and <= 256 } && label.Trim() == label &&
        !label.EnumerateRunes().Any(c => Rune.GetUnicodeCategory(c) is UnicodeCategory.Control
            or UnicodeCategory.Format or UnicodeCategory.LineSeparator or UnicodeCategory.ParagraphSeparator);
}
