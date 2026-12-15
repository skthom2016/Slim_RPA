namespace Tracto.TerminalRuntime.Host;

/// <summary>
/// The worker's settings: the <c>Terminal</c> section of appsettings.json, or environment
/// variables such as <c>Terminal__Shells</c>. <c>ORCHESTRATOR_URL</c> and <c>WORKER_ID</c> are
/// read too, as the desktop worker reads them.
/// </summary>
public sealed class TerminalHostOptions
{
    public string OrchestratorUrl { get; set; } = "http://localhost:5080";
    public string WorkerId { get; set; } = "terminal-runtime-001";
    public int PollIntervalMs { get; set; } = 5_000;

    /// <summary>
    /// How long the Orchestrator may hold a pull open until a job is queued, so a job starts within
    /// a moment instead of at the next poll. 0 asks every <see cref="PollIntervalMs"/> instead.
    /// </summary>
    public int PullWaitMs { get; set; } = 20_000;
    public int HeartbeatIntervalMs { get; set; } = 15_000;

    /// <summary>The longest a whole run may take before it is stopped as timed out.</summary>
    public int RunTimeoutMs { get; set; } = 3_600_000;

    /// <summary>
    /// The shells a step may use, separated by commas: <c>powershell</c> (Windows PowerShell),
    /// <c>pwsh</c> (PowerShell 7), <c>cmd</c> and <c>wsl</c> (bash in WSL). A shell not listed,
    /// or not installed, is refused.
    /// </summary>
    public string Shells { get; set; } = "powershell,pwsh,cmd";

    /// <summary>
    /// Folders a step's <c>workingDir</c> must be inside, separated by semicolons. Empty allows any
    /// folder. A step without <c>workingDir</c> starts in the first of these, or in the worker's
    /// own work folder when none is set.
    /// </summary>
    public string WorkingRoots { get; set; } = "";

    /// <summary>A step's time limit when it sets none, and the most it may set.</summary>
    public int StepTimeoutMs { get; set; } = 300_000;
    public int MaxStepTimeoutMs { get; set; } = 3_600_000;

    /// <summary>How much of a command's output is kept, per stream, in characters.</summary>
    public int MaxOutputChars { get; set; } = 100_000;

    /// <summary>
    /// When true, a step may only run a command from <see cref="CommandsFile"/>, named by
    /// <c>commandRef</c>; a <c>command</c> written in the script is refused.
    /// </summary>
    public bool RegisteredOnly { get; set; }

    /// <summary>A JSON file listing registered commands with the SHA-256 of their script file.</summary>
    public string CommandsFile { get; set; } = "";

    public IReadOnlyList<string> ShellList => Split(Shells, ',').Select(s => s.ToLowerInvariant()).ToList();
    public IReadOnlyList<string> WorkingRootList => Split(WorkingRoots, ';').Select(Path.GetFullPath).ToList();

    private static IEnumerable<string> Split(string text, char sep) =>
        (text ?? "").Split(sep, StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);

    public static TerminalHostOptions FromConfiguration(IConfiguration config)
    {
        var o = new TerminalHostOptions();
        config.GetSection("Terminal").Bind(o);
        if (Environment.GetEnvironmentVariable("ORCHESTRATOR_URL") is { Length: > 0 } url) o.OrchestratorUrl = url;
        if (Environment.GetEnvironmentVariable("WORKER_ID") is { Length: > 0 } id) o.WorkerId = id;
        return o;
    }
}
