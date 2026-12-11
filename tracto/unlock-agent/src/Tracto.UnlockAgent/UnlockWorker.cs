using System.Text.Json;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Options;

namespace Tracto.UnlockAgent;

/// <summary>
/// The loop of the unlock service. It reports the session state to the Orchestrator, and while the
/// screen is locked it asks for an unlock request. A request is opened with a key made for it,
/// handed to the sign-in extension, and the result is reported once the session has unlocked or the
/// wait ran out. The password is only ever held in memory and is wiped after use.
/// </summary>
public sealed class UnlockWorker(
    IOptions<AgentOptions> options,
    ISessionProbe probe,
    IOrchestratorClient orchestrator,
    ICredentialSink sink,
    ILogger<UnlockWorker> log) : BackgroundService
{
    private readonly AgentOptions _o = options.Value;

    protected override async Task ExecuteAsync(CancellationToken ct)
    {
        log.LogInformation("Unlock service started for worker {Worker}, Orchestrator {Url}", _o.WorkerId, _o.OrchestratorUrl);
        RequestKey? key = null;
        var lastIdleReport = DateTime.MinValue;
        var lastState = "";
        try
        {
            while (!ct.IsCancellationRequested)
            {
                var delay = TimeSpan.FromSeconds(_o.PollSeconds);
                try
                {
                    var state = probe.GetState();
                    if (state != lastState) log.LogInformation("Session state is now {State} (was {Was})", state, lastState.Length == 0 ? "unknown" : lastState);
                    if (state != "locked")
                    {
                        key?.Dispose();
                        key = null;
                        // A change of state (the screen was just unlocked) is reported at once; otherwise a
                        // steady state is repeated now and then so the Orchestrator knows the service is alive.
                        if (state != lastState || DateTime.UtcNow - lastIdleReport >= TimeSpan.FromSeconds(_o.IdleReportSeconds))
                        {
                            await orchestrator.PollAsync(state, "", ct).ConfigureAwait(false);
                            lastIdleReport = DateTime.UtcNow;
                        }
                    }
                    else
                    {
                        key ??= RequestKey.Create();
                        var request = await orchestrator.PollAsync(state, key.PublicKey, ct).ConfigureAwait(false);
                        if (request is not null)
                        {
                            await HandleAsync(request, key, ct).ConfigureAwait(false);
                            key.Dispose();
                            key = null; // a new key for the next request
                            lastIdleReport = DateTime.MinValue;
                        }
                    }
                    lastState = state; // only after the report went through, so a failed one is retried
                }
                catch (Exception ex) when (ex is not OperationCanceledException)
                {
                    // The Orchestrator may be down or the machine busy: try again at the next turn.
                    log.LogWarning("Unlock service: {Message}", ex.Message);
                    delay = TimeSpan.FromSeconds(Math.Max(_o.PollSeconds, 10));
                }
                await Task.Delay(delay, ct).ConfigureAwait(false);
            }
        }
        catch (OperationCanceledException) { }
        finally { key?.Dispose(); }
    }

    internal async Task HandleAsync(UnlockRequest request, RequestKey key, CancellationToken ct)
    {
        Credentials? creds = null;
        string? error = null;
        try
        {
            creds = ReadCredentials(key.Open(request.Encrypted, request.Id));
            log.LogInformation("Unlock request {Id}: signing in as {User}", request.Id, creds.Username);
            log.LogInformation("Unlock request {Id}: waiting up to {Seconds} s for the sign-in extension to connect to the pipe", request.Id, _o.DeliverSeconds);

            if (!await sink.DeliverAsync(request.Id, creds, TimeSpan.FromSeconds(_o.DeliverSeconds), ct).ConfigureAwait(false))
                error = "the sign-in extension did not take the credentials in time";
            else
            {
                log.LogInformation("Unlock request {Id}: credentials handed to the extension, waiting up to {Seconds} s for the screen to unlock", request.Id, _o.UnlockSeconds);
                if (!await WaitForUnlockAsync(ct).ConfigureAwait(false))
                    error = "the sign-in was handed over but the screen stayed locked";
            }
        }
        catch (SealedReplyException ex) { error = ex.Message; }
        catch (JsonException) { error = "the unlock request could not be read"; }
        finally { creds = null; }

        log.LogInformation("Unlock request {Id}: {Result}", request.Id, error ?? "unlocked");
        await orchestrator.ReportAsync(request.Id, error is null, error ?? "", ct).ConfigureAwait(false);
    }

    private static Credentials ReadCredentials(byte[] plain)
    {
        try
        {
            using var doc = JsonDocument.Parse(plain);
            var user = doc.RootElement.GetProperty("username").GetString();
            var password = doc.RootElement.GetProperty("password").GetString();
            if (string.IsNullOrEmpty(user) || string.IsNullOrEmpty(password)) throw new JsonException("empty");
            return new Credentials(user, password);
        }
        finally { Array.Clear(plain); }
    }

    private async Task<bool> WaitForUnlockAsync(CancellationToken ct)
    {
        var until = DateTime.UtcNow + TimeSpan.FromSeconds(_o.UnlockSeconds);
        while (DateTime.UtcNow < until)
        {
            if (probe.GetState() == "interactive") return true;
            await Task.Delay(500, ct).ConfigureAwait(false);
        }
        return false;
    }
}
