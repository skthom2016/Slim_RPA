#nullable enable

using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Console;
using Tracto.Contract.Models;
using Tracto.Contract.Models.Execution;
using Tracto.Contract.Models.Protocol;
using Tracto.Contract.Orchestrator;
using Tracto.Desktop.Actions;
using Tracto.Desktop.Actions.Handlers;
using Tracto.Desktop.AppLifecycle;
using Tracto.Desktop.Host;
using Tracto.Desktop.Protocol;

ProcessDpi.EnableAwareness();

// ── Configuration from environment ───────────────────────────────────────────
string orchestratorUrl = Environment.GetEnvironmentVariable("ORCHESTRATOR_URL") ?? "http://localhost:5080";
string workerId        = Environment.GetEnvironmentVariable("WORKER_ID")        ?? "desktop-runtime-001";
string workerVersion   = Environment.GetEnvironmentVariable("WORKER_VERSION")   ?? "1.0.0";
string sessionId       = Environment.GetEnvironmentVariable("INTERACTIVE_SESSION_ID")
                         ?? Environment.GetEnvironmentVariable("SESSIONNAME")
                         ?? "Console";

Console.WriteLine($"[Desktop Host] Starting — Orchestrator: {orchestratorUrl}  Worker: {workerId}");

// ── Build host ────────────────────────────────────────────────────────────────
// Warnings and errors go to the console for whoever is watching, and to the sink, which
// sends them to the Orchestrator so the run can be explained after the window is closed.
var runLogSink = new RunLogSink();

var host = Host.CreateDefaultBuilder(args)
    .ConfigureLogging(b =>
    {
        // The default providers print to the console and the Windows event log as they are; the
        // console here masks the run's secret values, and the event log is not used.
        b.ClearProviders();
        b.SetMinimumLevel(LogLevel.Information);
        b.AddConsole(o => o.FormatterName = MaskingConsoleFormatter.FormatterName);
        b.AddConsoleFormatter<MaskingConsoleFormatter, ConsoleFormatterOptions>();
        b.AddProvider(new RunLogForwarder(runLogSink));
    })
    .ConfigureServices(services =>
    {
        // ── HTTP clients ──────────────────────────────────────────────────────
        services.AddHttpClient("orchestrator", client =>
        {
            client.BaseAddress = new Uri(orchestratorUrl.TrimEnd('/') + "/");
            client.Timeout     = TimeSpan.FromSeconds(30);
        });
        // General-purpose client — used by the script engine and http.get handler.
        services.AddHttpClient("general", client =>
        {
            client.Timeout = TimeSpan.FromSeconds(60);
        });

        // ── Session state: locked, unlocked, disconnected ─────────────────────
        services.AddSingleton<Tracto.Desktop.Session.ISessionStateProvider, Tracto.Desktop.Session.WindowsSessionStateProvider>();

        // ── Orchestrator bridge ───────────────────────────────────────────────
        services.AddSingleton<HttpOrchestratorBridge>(sp =>
        {
            var http = sp.GetRequiredService<IHttpClientFactory>().CreateClient("orchestrator");
            return new HttpOrchestratorBridge(http, "desktop", sessionId, workerId,
                sp.GetRequiredService<Tracto.Desktop.Session.ISessionStateProvider>(),
                sp.GetRequiredService<ILogger<HttpOrchestratorBridge>>());
        });

        // ── Desktop infrastructure ────────────────────────────────────────────
        services.AddSingleton<IAppLifecycleManager, WindowsAppLifecycleManager>();

        // ── Action handlers ───────────────────────────────────────────────────
        // Handlers generated from recordings (generic desktop events):
        services.AddSingleton<IActionHandler, ClickHandler>();
        services.AddSingleton<IActionHandler, TypeHandler>();
        services.AddSingleton<IActionHandler, KeyHandler>();
        services.AddSingleton<IActionHandler, NavigateHandler>();
        services.AddSingleton<IActionHandler, FocusHandler>();
        services.AddSingleton<IActionHandler, ScrollHandler>();
        services.AddSingleton<IActionHandler, CatchAllHandler>();
        services.AddSingleton<IActionHandler, DelayHandler>();
        // Existing specific handlers:
        services.AddSingleton<IActionHandler, AppLaunchHandler>();
        services.AddSingleton<IActionHandler, NotepadTypeHandler>();
        services.AddSingleton<IActionHandler, FileSaveAsHandler>();
        services.AddSingleton<IActionHandler, HttpGetHandler>();
        services.AddSingleton<IActionHandler, HttpPostHandler>();
        services.AddSingleton<IActionHandler, FileReadHandler>();
        services.AddSingleton<IActionHandler, ClipboardGetHandler>();
        services.AddSingleton<IActionHandler, WindowWaitHandler>();
        services.AddSingleton<IActionHandler, WindowExistsHandler>();
        services.AddSingleton<IActionHandler, FileExistsHandler>();

        // ActionDispatcher collects all IActionHandler registrations.
        services.AddSingleton<ActionDispatcher>();

        // ── Script execution engine ───────────────────────────────────────────
        services.AddSingleton<ScriptExecutionEngine>(sp =>
        {
            var dispatcher = sp.GetRequiredService<ActionDispatcher>();
            var http       = sp.GetRequiredService<IHttpClientFactory>().CreateClient("general");
            var log        = sp.GetRequiredService<ILogger<ScriptExecutionEngine>>();
            return new ScriptExecutionEngine(dispatcher, http, log, sp.GetRequiredService<HttpOrchestratorBridge>());
        });

        // ── Host config + worker ──────────────────────────────────────────────
        services.AddSingleton(runLogSink);
        services.AddSingleton(new HostConfig(workerId, workerVersion, sessionId));
        services.AddHostedService<DesktopRuntimeWorker>();
    })
    .Build();

await host.RunAsync();

// ── Configuration record ──────────────────────────────────────────────────────
internal sealed record HostConfig(string WorkerId, string WorkerVersion, string SessionId);

// ── Hosted service — registration + pull–execute loop ────────────────────────
internal sealed class DesktopRuntimeWorker : BackgroundService
{
    private readonly HttpOrchestratorBridge  _orch;
    private readonly ScriptExecutionEngine   _engine;
    private readonly HostConfig              _cfg;
    private readonly RunLogSink              _logSink;
    private readonly ILogger<DesktopRuntimeWorker> _log;
    private readonly Tracto.Desktop.Session.ISessionStateProvider _session;

    public DesktopRuntimeWorker(
        HttpOrchestratorBridge orch,
        ScriptExecutionEngine engine,
        HostConfig cfg,
        RunLogSink logSink,
        Tracto.Desktop.Session.ISessionStateProvider session,
        ILogger<DesktopRuntimeWorker> log)
    {
        _session = session;
        _orch    = orch;
        _engine  = engine;
        _cfg     = cfg;
        _logSink = logSink;
        _log     = log;
    }

    private const int MaxLockedWaitSeconds = 120;

    /// <summary>
    /// True when the session can take keys. When it is locked, waits up to two minutes for it to be
    /// unlocked (the lease is kept alive by the heartbeat), logging what it sees.
    /// </summary>
    private async Task<bool> WaitForUsableSessionAsync(string runId, CancellationToken ct)
    {
        var state = _session.GetCurrentState();
        _log.LogInformation("Run {RunId}: session state before the first step is {State}", runId, state);
        if (state != Tracto.Desktop.Session.SessionState.Locked) return true;

        _log.LogWarning("Run {RunId}: the screen is locked, waiting up to {Seconds} s for it to be unlocked", runId, MaxLockedWaitSeconds);
        for (var i = 0; i < MaxLockedWaitSeconds; i++)
        {
            await Task.Delay(1_000, ct);
            if (_session.GetCurrentState() != Tracto.Desktop.Session.SessionState.Locked)
            {
                _log.LogInformation("Run {RunId}: the screen was unlocked after {Seconds} s, starting", runId, i + 1);
                await Task.Delay(1_500, ct);   // let the desktop settle after the unlock
                return true;
            }
        }
        return false;
    }

    protected override async Task ExecuteAsync(CancellationToken ct)
    {
        // ── Register ──────────────────────────────────────────────────────────
        var registrar = new DesktopWorkerRegistrar(_cfg.WorkerId, _cfg.WorkerVersion, _cfg.SessionId);
        RegistrationResult reg;
        try
        {
            reg = await registrar.RegisterAsync(_orch, ct);
        }
        catch (Exception ex)
        {
            _log.LogError(ex, "Registration request failed — is the Orchestrator running at {Url}?",
                Environment.GetEnvironmentVariable("ORCHESTRATOR_URL") ?? "http://localhost:5080");
            return;
        }

        if (!reg.IsAccepted)
        {
            _log.LogError("Registration refused: {Code} — {Message}", reg.ErrorCode, reg.Message);
            return;
        }

        _log.LogInformation("Worker registered — workerId: {WorkerId}", reg.WorkerId);

        // ── Pull–execute loop ─────────────────────────────────────────────────
        var pullLoop  = new JobPullLoop(_cfg.WorkerId, pollIntervalMs: 5_000);
        var submitter = new FinalResultSubmitter(_cfg.WorkerId);

        while (!ct.IsCancellationRequested)
        {
            JobContext job;
            try
            {
                job = await pullLoop.PullJobAsync(_orch, ct);
            }
            catch (OperationCanceledException) { break; }
            catch (Exception ex)
            {
                _log.LogWarning(ex, "Pull failed — retrying in 5 s");
                await Task.Delay(5_000, ct);
                continue;
            }

            _log.LogInformation("Job acquired — runId: {RunId}", job.RunId);

            // From here until the result is in, every Warning and Error the host logs is
            // collected against this run, and sent in the finally so no exit loses it.
            _logSink.BeginRun(job.RunId, job.AttemptId);
            try
            {
                using var jobCts      = CancellationTokenSource.CreateLinkedTokenSource(ct);
                var heartbeatTask = HeartbeatLoop.RunAsync(
                    _orch, _cfg.WorkerId, job.LeaseId, intervalMs: 15_000, jobCts.Token,
                    onStopRequested: () =>
                    {
                        _log.LogWarning("Run {RunId}: orchestrator cancelled the run or the lease was lost — stopping", job.RunId);
                        jobCts.Cancel();
                    });

                var startedAt = DateTimeOffset.UtcNow;
                RunState runState;
                List<StepResult> steps;

                var outputs = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
                try
                {
                    // Keys cannot reach a locked screen. Check again right before the first step, wait a
                    // while for the screen to be unlocked, and stop with a clear message if it is not.
                    if (!await WaitForUsableSessionAsync(job.RunId, jobCts.Token))
                    {
                        _log.LogError("Run {RunId}: the screen stayed locked, so the steps were not started", job.RunId);
                        (runState, steps) = (RunState.Failed, []);
                    }
                    else
                    {
                        (runState, steps) = await _engine.RunAsync(job, _orch.GetParams(job.LeaseId), outputs, jobCts.Token);
                    }
                }
                catch (OperationCanceledException)
                {
                    runState = RunState.Cancelled;
                    steps    = [];
                }
                catch (Exception ex)
                {
                    _log.LogError(ex, "Unhandled error in run {RunId}", job.RunId);
                    runState = RunState.Unknown;
                    steps    = [];
                }
                finally
                {
                    await jobCts.CancelAsync();
                    try { await heartbeatTask; }
                    catch (Exception ex) { _log.LogWarning(ex, "Heartbeat loop ended with an error"); }
                }

                try
                {
                    // Nothing a secret was used for may come back as an output.
                    foreach (var k in outputs.Keys.ToList()) outputs[k] = SecretMask.Apply(outputs[k]);
                    _orch.SetOutputs(job.LeaseId, outputs);
                    await submitter.SubmitAsync(
                        _orch, job, runState, steps,
                        unknownReason: runState == RunState.Unknown ? "UnhandledHostException" : null,
                        startedAt: startedAt,
                        ct: ct);

                    _log.LogInformation("Run {RunId} complete — state: {State}", job.RunId, runState);
                }
                catch (Exception ex)
                {
                    _log.LogError(ex, "Failed to submit result for run {RunId}", job.RunId);
                }
            }
            finally
            {
                var entries = _logSink.EndRunAndDrain();
                SecretMask.Clear(); // the run's secrets are forgotten
                await _orch.SendRunLogsAsync(job.RunId, job.AttemptId, _cfg.WorkerId, entries,
                    CancellationToken.None);
            }
        }
    }
}
