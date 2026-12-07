using System.Diagnostics;
using System.Text;

namespace Tracto.TerminalRuntime.Host;

/// <summary>What to run: a command text in a shell, or a registered script file with arguments.</summary>
public sealed record ShellRequest(
    string Shell,
    string? Command,
    string WorkingDir,
    IReadOnlyDictionary<string, string> Env,
    int TimeoutMs,
    int MaxOutputChars,
    string? ScriptPath = null,
    string? ScriptArgs = null,
    bool DelayedExpansion = false);

public sealed record ShellResult(int ExitCode, string Stdout, string Stderr, bool TimedOut, bool Truncated);

/// <summary>The shells a step can use, where they live and how a command refers to a variable.</summary>
public static class Shells
{
    public const string PowerShell = "powershell", Pwsh = "pwsh", Cmd = "cmd", Wsl = "wsl";
    public static readonly IReadOnlyList<string> All = [PowerShell, Pwsh, Cmd, Wsl];

    /// <summary>The executable of a shell, or null when it is not installed.</summary>
    public static string? Locate(string shell)
    {
        var system = Environment.GetFolderPath(Environment.SpecialFolder.System);
        string? path = shell switch
        {
            PowerShell => Path.Combine(system, "WindowsPowerShell", "v1.0", "powershell.exe"),
            Cmd => Environment.GetEnvironmentVariable("ComSpec") is { Length: > 0 } c ? c : Path.Combine(system, "cmd.exe"),
            Wsl => Path.Combine(system, "wsl.exe"),
            Pwsh => OnPath("pwsh.exe") ?? Existing(Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "PowerShell", "7", "pwsh.exe")),
            _ => null,
        };
        return path is not null && File.Exists(path) ? path : null;
    }

    private static string? Existing(string p) => File.Exists(p) ? p : null;

    private static string? OnPath(string exe)
    {
        foreach (var dir in (Environment.GetEnvironmentVariable("PATH") ?? "").Split(Path.PathSeparator))
        {
            if (dir.Length == 0) continue;
            try
            {
                var p = Path.Combine(dir.Trim(), exe);
                if (File.Exists(p)) return p;
            }
            catch (ArgumentException) { /* a malformed PATH entry */ }
        }
        return null;
    }

    /// <summary>
    /// How a command in this shell reads the environment variable <paramref name="name"/>, which
    /// the worker sets on the command's process: <c>${env:NAME}</c> in PowerShell, <c>!NAME!</c>
    /// in cmd (read after the line is parsed, so characters such as <c>&amp;</c> in the value are
    /// not taken as part of the command), <c>${NAME}</c> in bash.
    /// </summary>
    public static string Reference(string shell, string name) => shell switch
    {
        Cmd => $"!{name}!",
        Wsl => $"${{{name}}}",
        _ => $"${{env:{name}}}",
    };
}

/// <summary>
/// Runs one command and waits for it. Its variables are given to it as environment variables of
/// its own process, so a password never appears on a command line. Output is kept up to a limit,
/// the command gets an empty input so a prompt cannot hang it, and at the time limit or on cancel
/// the command and everything it started are killed.
/// </summary>
public sealed class ShellRunner
{
    public async Task<ShellResult> RunAsync(ShellRequest req, CancellationToken ct)
    {
        var exe = Shells.Locate(req.Shell)
            ?? throw new ScriptValidationException($"shell '{req.Shell}' is not installed on this worker");

        var psi = new ProcessStartInfo(exe)
        {
            WorkingDirectory = req.WorkingDir,
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardInput = true,
            RedirectStandardOutput = true,
            RedirectStandardError = true,
            StandardOutputEncoding = Encoding.UTF8,
            StandardErrorEncoding = Encoding.UTF8,
        };
        foreach (var (k, v) in req.Env) psi.Environment[k] = v;

        switch (req.Shell)
        {
            case Shells.PowerShell or Shells.Pwsh:
                var body = req.ScriptPath is null
                    ? req.Command!
                    : $"& '{req.ScriptPath.Replace("'", "''")}' {req.ScriptArgs}";
                foreach (var a in new[] { "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", Encode(PowerShellWrapper(body)) })
                    psi.ArgumentList.Add(a);
                break;
            case Shells.Cmd:
                var line = req.ScriptPath is null ? req.Command! : $"\"{req.ScriptPath}\" {req.ScriptArgs}";
                // /s with outer quotes passes the line through as written.
                psi.Arguments = $"/d{(req.DelayedExpansion ? " /v:on" : "")} /s /c \"chcp 65001 >nul & {line}\"";
                break;
            case Shells.Wsl:
                psi.ArgumentList.Add("-e");
                psi.ArgumentList.Add("bash");
                psi.ArgumentList.Add("-c");
                psi.ArgumentList.Add(req.Command!);
                if (req.Env.Count > 0)
                {
                    // WSLENV names the Windows variables that are passed into Linux.
                    var existing = Environment.GetEnvironmentVariable("WSLENV");
                    var names = string.Join(":", req.Env.Keys);
                    psi.Environment["WSLENV"] = string.IsNullOrEmpty(existing) ? names : existing + ":" + names;
                }
                break;
            default:
                throw new ScriptValidationException($"shell '{req.Shell}' is not supported");
        }

        var stdout = new BoundedText(req.MaxOutputChars);
        var stderr = new BoundedText(req.MaxOutputChars);
        using var process = new Process { StartInfo = psi, EnableRaisingEvents = true };
        process.OutputDataReceived += (_, e) => { if (e.Data is not null) stdout.AppendLine(e.Data); };
        process.ErrorDataReceived += (_, e) => { if (e.Data is not null) stderr.AppendLine(e.Data); };

        if (!process.Start())
            throw new InvalidOperationException($"could not start {req.Shell}");
        process.StandardInput.Close();
        process.BeginOutputReadLine();
        process.BeginErrorReadLine();

        using var limit = CancellationTokenSource.CreateLinkedTokenSource(ct);
        limit.CancelAfter(req.TimeoutMs);
        var timedOut = false;
        try
        {
            await process.WaitForExitAsync(limit.Token).ConfigureAwait(false);
        }
        catch (OperationCanceledException)
        {
            timedOut = !ct.IsCancellationRequested;
            Kill(process);
            try { await process.WaitForExitAsync(CancellationToken.None).WaitAsync(TimeSpan.FromSeconds(10)).ConfigureAwait(false); }
            catch (TimeoutException) { /* it is being killed; do not wait for ever */ }
            if (!timedOut) throw;
        }

        // WaitForExitAsync has also waited for the output to be read to its end.
        return new ShellResult(timedOut ? -1 : process.ExitCode, stdout.ToString(), stderr.ToString(),
            timedOut, stdout.Truncated || stderr.Truncated);
    }

    private static void Kill(Process p)
    {
        try { if (!p.HasExited) p.Kill(entireProcessTree: true); }
        catch (InvalidOperationException) { /* already gone */ }
        catch (System.ComponentModel.Win32Exception) { /* already gone */ }
    }

    /// <summary>
    /// The command inside a wrapper that makes a PowerShell error fail the step (exit code 1, the
    /// error on stderr), passes on the exit code of the last program it ran, and writes UTF-8.
    /// </summary>
    internal static string PowerShellWrapper(string command) =>
        "$ProgressPreference = 'SilentlyContinue'\n" +
        "try { [Console]::OutputEncoding = [Text.Encoding]::UTF8; $OutputEncoding = [Text.Encoding]::UTF8 } catch { }\n" +
        "$ErrorActionPreference = 'Stop'\n" +
        "try {\n" + command + "\n}\n" +
        "catch { [Console]::Error.WriteLine($_.ToString()); exit 1 }\n" +
        "if ($LASTEXITCODE) { exit $LASTEXITCODE }\n";

    private static string Encode(string script) => Convert.ToBase64String(Encoding.Unicode.GetBytes(script));

    /// <summary>Text that keeps at most a number of characters and says whether it dropped any.</summary>
    private sealed class BoundedText(int max)
    {
        private readonly StringBuilder _sb = new();
        private readonly object _gate = new();
        public bool Truncated { get; private set; }

        public void AppendLine(string line)
        {
            lock (_gate)
            {
                if (_sb.Length >= max) { Truncated = true; return; }
                var room = max - _sb.Length;
                if (line.Length + 1 > room)
                {
                    _sb.Append(line.AsSpan(0, Math.Max(0, room)));
                    Truncated = true;
                    return;
                }
                _sb.Append(line).Append('\n');
            }
        }

        public override string ToString()
        {
            lock (_gate) return _sb.ToString();
        }
    }
}
