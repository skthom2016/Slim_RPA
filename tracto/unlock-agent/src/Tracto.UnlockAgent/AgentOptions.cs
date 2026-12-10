namespace Tracto.UnlockAgent;

/// <summary>
/// Settings of the unlock service. They come from <c>appsettings.json</c> next to the program, and
/// an environment variable of the same name (<c>ORCHESTRATOR_URL</c>, <c>WORKER_ID</c>,
/// <c>ORCHESTRATOR_TOKEN</c>) overrides the file. The file must be readable by SYSTEM and
/// administrators only, because it may hold the Orchestrator token.
/// </summary>
public sealed class AgentOptions
{
    /// <summary>Base address of the Orchestrator.</summary>
    public string OrchestratorUrl { get; set; } = "http://localhost:5080";

    /// <summary>Id of the desktop worker this service unlocks the machine for.</summary>
    public string WorkerId { get; set; } = "desktop-runtime-001";

    /// <summary>Bearer token for the Orchestrator, when it asks for one. Empty in development.</summary>
    public string OrchestratorToken { get; set; } = "";

    /// <summary>Seconds between asks to the Orchestrator while the screen is locked.</summary>
    public int PollSeconds { get; set; } = 4;

    /// <summary>Seconds between reports of an unlocked session.</summary>
    public int IdleReportSeconds { get; set; } = 20;

    /// <summary>Seconds to wait for the sign-in extension to take the credentials.</summary>
    public int DeliverSeconds { get; set; } = 20;

    /// <summary>Seconds to wait for the session to unlock after the credentials were handed over.</summary>
    public int UnlockSeconds { get; set; } = 30;

    /// <summary>Name of the local pipe to the sign-in extension.</summary>
    public string PipeName { get; set; } = "TractoUnlockAgent";

    /// <summary>
    /// Console mode (a person starts the program to try it): the pipe also admits the current user,
    /// so it can be tried without the sign-in extension. Never set when running as a service.
    /// </summary>
    public bool ConsoleMode { get; set; }

    public static AgentOptions FromEnvironment(AgentOptions o)
    {
        static string? Env(string n) { var v = Environment.GetEnvironmentVariable(n); return string.IsNullOrWhiteSpace(v) ? null : v.Trim(); }
        if (Env("ORCHESTRATOR_URL") is { } u) o.OrchestratorUrl = u;
        if (Env("WORKER_ID") is { } w) o.WorkerId = w;
        if (Env("ORCHESTRATOR_TOKEN") is { } t) o.OrchestratorToken = t;
        return o;
    }
}
