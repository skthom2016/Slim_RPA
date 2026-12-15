namespace Tracto.TerminalRuntime.Host;

/// <summary>
/// Worker loop: register with the Orchestrator, pull one job at a time, keep the lease alive with
/// heartbeats while the engine runs the script, then submit the result and the run log.
/// </summary>
public sealed class Worker(
    TerminalHostOptions options,
    OrchestratorClient orchestrator,
    TerminalRunEngine engine,
    RunLogSink logSink,
    ILogger<Worker> log) : BackgroundService
{
    private volatile bool _cancelRequestedByOrchestrator;

    protected override async Task ExecuteAsync(CancellationToken ct)
    {
        try
        {
            await orchestrator.RegisterAsync(options.WorkerId, TerminalRunEngine.ActionNames, ct).ConfigureAwait(false);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            log.LogError(ex, "Registration failed: is the Orchestrator running at {Url}?", options.OrchestratorUrl);
            return;
        }

        var installed = Shells.All.Where(s => options.ShellList.Contains(s) && Shells.Locate(s) is not null);
        log.LogInformation("Worker {WorkerId} registered as runtimeType=terminal. Shells: {Shells}. Working roots: {Roots}. Registered only: {RegisteredOnly}.",
            options.WorkerId, string.Join(", ", installed),
            options.WorkingRootList.Count == 0 ? "any" : string.Join("; ", options.WorkingRootList),
            options.RegisteredOnly);

        while (!ct.IsCancellationRequested)
        {
            JobLease? lease;
            var asked = System.Diagnostics.Stopwatch.StartNew();
            try
            {
                lease = await orchestrator.PullAsync(options.WorkerId, null, options.PullWaitMs, ct).ConfigureAwait(false);
            }
            catch (OperationCanceledException) { break; }
            catch (Exception ex)
            {
                log.LogWarning(ex, "Pull failed, retrying in {Ms} ms", options.PollIntervalMs);
                await DelaySafe(options.PollIntervalMs, ct).ConfigureAwait(false);
                continue;
            }

            if (lease is null)
            {
                // A pull the Orchestrator held for the whole wait is asked again at once; one it
                // answered straight away (an older Orchestrator, or no wait set) waits as before.
                var held = options.PullWaitMs > 0 && asked.ElapsedMilliseconds >= options.PullWaitMs - 2_000;
                await DelaySafe(held ? 100 : options.PollIntervalMs, ct).ConfigureAwait(false);
                continue;
            }

            await RunJobAsync(lease, ct).ConfigureAwait(false);
        }
    }

    private async Task RunJobAsync(JobLease lease, CancellationToken ct)
    {
        log.LogInformation("Job acquired: runId {RunId}, artifact {Artifact}/{Version}",
            lease.RunId, lease.ArtifactId, lease.ArtifactVersion);

        logSink.BeginRun(lease.RunId);
        try
        {
            await RunLeasedJobAsync(lease, ct).ConfigureAwait(false);
        }
        finally
        {
            var entries = logSink.EndRunAndDrain();
            await orchestrator.SendLogsAsync(lease.RunId, lease.AttemptId, options.WorkerId, entries,
                CancellationToken.None).ConfigureAwait(false);
            SecretMask.Clear(); // the run's secrets are forgotten
        }
    }

    private async Task RunLeasedJobAsync(JobLease lease, CancellationToken ct)
    {
        try
        {
            await orchestrator.AcceptLeaseAsync(lease, options.WorkerId, ct).ConfigureAwait(false);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            log.LogError(ex, "Lease accept failed for run {RunId}; skipping.", lease.RunId);
            return;
        }

        _cancelRequestedByOrchestrator = false;
        using var jobCts = CancellationTokenSource.CreateLinkedTokenSource(ct);
        jobCts.CancelAfter(options.RunTimeoutMs);
        var timedOut = false;

        var heartbeat = HeartbeatLoopAsync(lease, jobCts);

        RunOutcome outcome;
        try
        {
            outcome = await engine.RunAsync(lease, jobCts.Token).ConfigureAwait(false);
            if (outcome.TerminalState == "Cancelled" && !ct.IsCancellationRequested && jobCts.IsCancellationRequested)
                timedOut = !_cancelRequestedByOrchestrator;
        }
        catch (Exception ex)
        {
            log.LogError(ex, "Unhandled error in run {RunId}", lease.RunId);
            outcome = new RunOutcome("Unknown", "INTERNAL", "UnhandledHostException", [], new Dictionary<string, string>());
        }
        finally
        {
            await jobCts.CancelAsync().ConfigureAwait(false);
            try { await heartbeat.ConfigureAwait(false); }
            catch (Exception ex) { log.LogDebug(ex, "Heartbeat loop ended with an error."); }
        }

        if (timedOut)
            outcome = outcome with { TerminalState = "TimedOut", ErrorCategory = "TIMEOUT", Message = "Run timeout reached." };

        // A secret value must not come back in an error message or an output.
        outcome = SecretMask.Mask(outcome);

        try
        {
            await orchestrator.SubmitResultAsync(
                lease,
                outcome.TerminalState,
                outcome.ErrorCategory,
                outcome.UnknownReason,
                TerminalRunEngine.BuildResultPayload(outcome),
                outcome.Outputs,
                CancellationToken.None,
                outcome.TerminalState == "Succeeded" ? null : outcome.Message).ConfigureAwait(false);

            log.LogInformation("Run {RunId} complete: {State}{Detail}",
                lease.RunId, outcome.TerminalState, outcome.Message is null ? string.Empty : $": {outcome.Message}");
        }
        catch (Exception ex)
        {
            log.LogError(ex, "Failed to submit result for run {RunId}", lease.RunId);
        }
    }

    private async Task HeartbeatLoopAsync(JobLease lease, CancellationTokenSource jobCts)
    {
        long seq = 0;
        var failures = 0;

        while (!jobCts.IsCancellationRequested)
        {
            try
            {
                await Task.Delay(options.HeartbeatIntervalMs, jobCts.Token).ConfigureAwait(false);
            }
            catch (OperationCanceledException) { return; }

            try
            {
                var stop = await orchestrator.HeartbeatAsync(lease, options.WorkerId, ++seq, jobCts.Token).ConfigureAwait(false);
                failures = 0;
                if (stop)
                {
                    log.LogWarning("Run {RunId}: Orchestrator requested cancellation.", lease.RunId);
                    _cancelRequestedByOrchestrator = true;
                    await jobCts.CancelAsync().ConfigureAwait(false);
                    return;
                }
            }
            catch (OperationCanceledException) { return; }
            catch (Exception ex)
            {
                failures++;
                log.LogWarning(ex, "Heartbeat {Seq} failed ({Failures}/3).", seq, failures);
                if (failures >= 3)
                {
                    log.LogError("Run {RunId}: lease lost, stopping the run.", lease.RunId);
                    _cancelRequestedByOrchestrator = true;
                    await jobCts.CancelAsync().ConfigureAwait(false);
                    return;
                }
            }
        }
    }

    private static async Task DelaySafe(int ms, CancellationToken ct)
    {
        try { await Task.Delay(ms, ct).ConfigureAwait(false); }
        catch (OperationCanceledException) { /* shutting down */ }
    }
}
