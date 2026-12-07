using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace Tracto.TerminalRuntime.Host;

/// <summary>One command an administrator registered on this worker.</summary>
public sealed class RegisteredCommand
{
    /// <summary>The name a step uses in <c>commandRef</c>.</summary>
    [JsonPropertyName("ref")]    public string Ref { get; set; } = "";
    /// <summary>The script or program to run.</summary>
    [JsonPropertyName("path")]   public string Path { get; set; } = "";
    /// <summary>The SHA-256 of that file, in hex; a file changed since is refused.</summary>
    [JsonPropertyName("sha256")] public string Sha256 { get; set; } = "";
    /// <summary>The shells it may run in; empty allows powershell only.</summary>
    [JsonPropertyName("shells")] public List<string> Shells { get; set; } = [];
}

/// <summary>
/// The registered commands of this worker, read from <c>Terminal:CommandsFile</c>:
/// <c>{"commands":[{"ref":"archive-bank-files","path":"C:\\Tracto\\archive.ps1","sha256":"...","shells":["powershell"]}]}</c>.
/// The file is read each time a run needs it, so an edit applies to the next run. It lives on the
/// worker and is protected by the worker machine's own file permissions.
/// </summary>
public static class RegisteredCommands
{
    private static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web) { PropertyNameCaseInsensitive = true };

    private sealed class Doc
    {
        [JsonPropertyName("commands")] public List<RegisteredCommand> Commands { get; set; } = [];
    }

    public static IReadOnlyDictionary<string, RegisteredCommand> Load(string file)
    {
        if (string.IsNullOrWhiteSpace(file))
            throw new ScriptValidationException("this worker has no registered commands (Terminal:CommandsFile is not set)");
        if (!File.Exists(file))
            throw new ScriptValidationException("the registered commands file of this worker was not found");
        Doc? doc;
        try { doc = JsonSerializer.Deserialize<Doc>(File.ReadAllBytes(file), Json); }
        catch (JsonException ex) { throw new ScriptValidationException("the registered commands file is not valid JSON: " + ex.Message); }
        return (doc?.Commands ?? []).Where(c => c.Ref.Length > 0)
            .ToDictionary(c => c.Ref, StringComparer.OrdinalIgnoreCase);
    }

    /// <summary>Refuses a command whose file is missing or differs from its registered hash.</summary>
    public static void Verify(RegisteredCommand c)
    {
        if (!File.Exists(c.Path))
            throw new ScriptValidationException($"registered command '{c.Ref}': its file is missing");
        string actual;
        using (var s = File.OpenRead(c.Path)) actual = Convert.ToHexString(SHA256.HashData(s));
        if (!actual.Equals(c.Sha256.Trim(), StringComparison.OrdinalIgnoreCase))
            throw new ScriptValidationException(
                $"registered command '{c.Ref}': its file has changed since it was registered (SHA-256 differs)");
    }
}
