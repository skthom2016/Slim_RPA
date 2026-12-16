#nullable enable

using System.Collections.Concurrent;
using System.Net.Http.Json;
using System.Text.Json;
using System.Text.Json.Serialization;
using Tracto.Contract.Models;
using Tracto.Contract.Models.Execution;
using Tracto.Contract.Models.Protocol;
using Tracto.Contract.Orchestrator;
using Tracto.Desktop.Protocol;
using static Tracto.Contract.Models.ReconcileDisposition;

using Microsoft.Extensions.Logging;

namespace Tracto.Desktop.Host;

/// <summary>
/// Adapts IOrchestratorServer to the Orchestrator's HTTP API.
/// Caches leaseId → {runId, attemptId} so subsequent calls can resolve the URL segment.
/// </summary>
internal sealed class HttpOrchestratorBridge : IOrchestratorServer, IRunSecretSource
{
    private readonly HttpClient _http;
    private readonly string _runtimeType;
    private readonly string? _interactiveSessionId;
    private readonly string? _workerId;
    private readonly Tracto.Desktop.Session.ISessionStateProvider? _sessionState;
    private readonly Microsoft.Extensions.Logging.ILogger? _log;
    private string _lastReportedState = "";
    private readonly ConcurrentDictionary<string, (string RunId, string AttemptId)> _leaseCache = new();

    // Params the Orchestrator queued the run with, and outputs the run produced, keyed by leaseId.
    private readonly ConcurrentDictionary<string, Dictionary<string, string>> _params = new();
    private readonly ConcurrentDictionary<string, IReadOnlyDictionary<string, string>> _outputs = new();

    /// <summary>Params for a leased run, exposed to the script as <c>${param.name}</c>.</summary>
    public IReadOnlyDictionary<string, string> GetParams(string leaseId) =>
        _params.TryGetValue(leaseId, out var p) ? p : new Dictionary<string, string>();

    /// <summary>Outputs to send with the run's final result (storeAs values; never secrets).</summary>
    public void SetOutputs(string leaseId, IReadOnlyDictionary<string, string> outputs) =>
        _outputs[leaseId] = outputs;

    private static readonly JsonSerializerOptions JsonOpts = new(JsonSerializerDefaults.Web);

    public HttpOrchestratorBridge(HttpClient http, string runtimeType, string? interactiveSessionId, string? workerId = null,
        Tracto.Desktop.Session.ISessionStateProvider? sessionState = null,
        Microsoft.Extensions.Logging.ILogger? log = null)
    {
        _sessionState = sessionState;
        _log = log;
        _http = http;
        _runtimeType = runtimeType;
        _interactiveSessionId = interactiveSessionId;
        _workerId = workerId;
    }

    // ── Environment variables for a run ────────────────────────────────────

    public async Task<IReadOnlyDictionary<string, EnvValue>> GetEnvAsync(
        string runId, IReadOnlyCollection<string> names, JobKey jobKey, CancellationToken ct)
    {
        using var resp = await _http.PostAsJsonAsync($"/jobs/{runId}/env",
            new { workerId = _workerId, names, publicKey = jobKey.PublicKey }, JsonOpts, ct);
        if (!resp.IsSuccessStatusCode) throw await RefusalAsync(resp, "variables", ct);

        using var reply = await JsonDocument.ParseAsync(await resp.Content.ReadAsStreamAsync(ct), cancellationToken: ct);
        if (!reply.RootElement.TryGetProperty("encrypted", out var sealedReply))
            throw new SealedReplyException("the Orchestrator sent the variables without encryption; update the Orchestrator");

        var plain = jobKey.Open(sealedReply, runId);
        try
        {
            using var doc = JsonDocument.Parse(plain);
            var result = new Dictionary<string, EnvValue>(StringComparer.Ordinal);
            if (doc.RootElement.TryGetProperty("values", out var values))
                foreach (var v in values.EnumerateObject())
                {
                    var value = v.Value.TryGetProperty("value", out var x) && x.ValueKind == JsonValueKind.String ? x.GetString() : null;
                    var secret = v.Value.TryGetProperty("secret", out var sx) && sx.ValueKind == JsonValueKind.True;
                    result[v.Name] = new EnvValue(value ?? "", secret);
                }
            return result;
        }
        finally
        {
            System.Security.Cryptography.CryptographicOperations.ZeroMemory(plain);
        }
    }

    private static async Task<CredentialRefusedException> RefusalAsync(HttpResponseMessage resp, string what, CancellationToken ct)
    {
        string? message = null;
        try
        {
            using var doc = JsonDocument.Parse(await resp.Content.ReadAsStringAsync(ct));
            if (doc.RootElement.TryGetProperty("message", out var m)) message = m.GetString();
            else if (doc.RootElement.TryGetProperty("error", out var e) && e.ValueKind == JsonValueKind.Object &&
                     e.TryGetProperty("message", out var em)) message = em.GetString();
        }
        catch (JsonException) { /* not JSON */ }
        return new CredentialRefusedException(message ?? $"The Orchestrator refused the {what} ({(int)resp.StatusCode})");
    }

    // ── Worker registration ───────────────────────────────────────────────────

    public async Task<RegistrationResult> RegisterWorkerAsync(WorkerRegistration reg, CancellationToken ct = default)
    {
        var body = new
        {
            workerId                = reg.WorkerId,
            runtimeType             = reg.RuntimeType.ToString().ToLowerInvariant(),
            actionNames             = reg.AdvertisedCapabilities.ActionNamespaces,
            capabilityDigest        = reg.CapabilityDigest,
            absenceThresholdSeconds = 60
        };

        var resp = await _http.PostAsJsonAsync("/workers/register", body, JsonOpts, ct);

        if (!resp.IsSuccessStatusCode)
        {
            var detail = await resp.Content.ReadAsStringAsync(ct);
            return RegistrationResult.Refused("HTTP_ERROR", $"{(int)resp.StatusCode}: {detail}");
        }

        var dto = await resp.Content.ReadFromJsonAsync<RegisterWorkerDto>(JsonOpts, ct);
        return dto is not null
            ? RegistrationResult.Accepted(dto.WorkerId)
            : RegistrationResult.Refused("EMPTY_RESPONSE", "Orchestrator returned no body");
    }

    /// <summary>
    /// The state of this machine's session, sent with every pull so the Orchestrator knows whether
    /// desktop work can be handed over: interactive, locked, disconnected or non-interactive.
    /// Empty when it cannot be read, which the Orchestrator treats as unknown.
    /// </summary>
    private string CurrentSessionState()
    {
        if (_sessionState is null) return string.Empty;
        string state;
        try { state = _sessionState.GetCurrentState().ToString().ToLowerInvariant(); }
        catch (Exception ex) { _log?.LogWarning("Session state could not be read: {Message}", ex.Message); return string.Empty; }
        if (state != _lastReportedState)
        {
            _log?.LogInformation("Session state reported to the Orchestrator: {State} (was {Was})", state, _lastReportedState.Length == 0 ? "none" : _lastReportedState);
            _lastReportedState = state;
        }
        return state;
    }

    // ── Job pull ──────────────────────────────────────────────────────────────

    public async Task<PullJobResponse> PullJobAsync(PullJobRequest req, CancellationToken ct = default)
    {
        var body = new
        {
            workerId             = req.WorkerId,
            runtimeType          = _runtimeType,
            capabilityNames      = Array.Empty<string>(),
            interactiveSessionId = _interactiveSessionId,
            sessionState         = CurrentSessionState(),
            waitMs               = PullWaitMs
        };

        var asked = System.Diagnostics.Stopwatch.StartNew();
        var resp = await _http.PostAsJsonAsync("/jobs/pull", body, JsonOpts, ct);
        resp.EnsureSuccessStatusCode();

        var dto = await resp.Content.ReadFromJsonAsync<PullResultDto>(JsonOpts, ct)
                  ?? throw new InvalidOperationException("Empty pull response");

        if (dto.Result == "JobOffered")
        {
            var lease = new LeaseGranted(
                LeaseId:          dto.LeaseId!,
                RunId:            dto.RunId!.ToString()!,
                AttemptId:        dto.AttemptId!.ToString()!,
                ArtifactUrl:      $"{_http.BaseAddress}artifacts/{dto.ArtifactId}/versions/{dto.ArtifactVersion}",
                ArtifactDigest:   dto.ArtifactHash ?? string.Empty,
                LeaseDurationMs:  60_000,
                JobSchemaVersion: "1");

            _leaseCache[lease.LeaseId] = (lease.RunId, lease.AttemptId);
            _params[lease.LeaseId] = dto.Params ?? new Dictionary<string, string>();
            return new JobOffered(lease);
        }

        // A pull the Orchestrator held for the whole wait is asked again at once; one it answered
        // straight away (a locked screen, an older Orchestrator, no wait set) waits as before.
        var held = PullWaitMs > 0 && asked.ElapsedMilliseconds >= PullWaitMs - 2_000;
        return new NoPendingJob(new NoJobAvailable(held ? 100 : 5_000));
    }

    /// <summary>
    /// How long the Orchestrator may hold a pull open until a job is queued (PULL_WAIT_MS, default
    /// 20000); 0 asks every 5 seconds instead.
    /// </summary>
    private static readonly int PullWaitMs =
        int.TryParse(Environment.GetEnvironmentVariable("PULL_WAIT_MS"), out var ms) && ms >= 0 ? ms : 20_000;

    // ── Lease accept ──────────────────────────────────────────────────────────

    public async Task AcceptLeaseAsync(LeaseAccepted accepted, CancellationToken ct = default)
    {
        if (!_leaseCache.TryGetValue(accepted.LeaseId, out var cached))
            throw new InvalidOperationException($"Unknown leaseId {accepted.LeaseId}");

        var body = new
        {
            attemptId = Guid.Parse(cached.AttemptId),
            workerId  = accepted.WorkerId
        };

        var resp = await _http.PostAsJsonAsync($"/jobs/{cached.RunId}/lease/accept", body, JsonOpts, ct);
        resp.EnsureSuccessStatusCode();
    }

    // ── Heartbeat ─────────────────────────────────────────────────────────────

    public async Task<HeartbeatAck> ProcessHeartbeatAsync(Heartbeat heartbeat, CancellationToken ct = default)
    {
        if (!_leaseCache.TryGetValue(heartbeat.LeaseId, out var cached))
            throw new InvalidOperationException($"Unknown leaseId {heartbeat.LeaseId}");

        var body = new
        {
            attemptId = Guid.Parse(cached.AttemptId),
            workerId  = heartbeat.WorkerId,
            seqNo     = (long)heartbeat.SequenceNumber
        };

        var resp = await _http.PostAsJsonAsync($"/jobs/{cached.RunId}/heartbeat", body, JsonOpts, ct);
        resp.EnsureSuccessStatusCode();

        var cancellationRequested = false;
        try
        {
            using var doc = await System.Text.Json.JsonDocument.ParseAsync(
                await resp.Content.ReadAsStreamAsync(ct), cancellationToken: ct);
            cancellationRequested = doc.RootElement.TryGetProperty("cancellationRequested", out var c)
                && c.ValueKind == System.Text.Json.JsonValueKind.True;
        }
        catch (System.Text.Json.JsonException) { }

        return new HeartbeatAck(heartbeat.LeaseId, heartbeat.SequenceNumber, cancellationRequested);
    }

    // ── Final result ──────────────────────────────────────────────────────────

    public async Task ProcessFinalResultAsync(FinalResult result, CancellationToken ct = default)
    {
        var run       = result.Result;
        var runIdStr  = run.RunId;
        var attemptId = Guid.Parse(run.AttemptId);

        var terminalState = run.RunState switch
        {
            RunState.Succeeded  => "Succeeded",
            RunState.Failed     => "Failed",
            RunState.Cancelled  => "Cancelled",
            RunState.TimedOut   => "TimedOut",
            RunState.Unknown    => "Unknown",
            RunState.HandedOff  => "HandedOff",
            _                   => "Unknown"
        };

        _outputs.TryRemove(result.LeaseId, out var outputs);

        var body = new
        {
            attemptId,
            terminalState,
            errorCategory  = run.ErrorCategory?.ToString(),
            unknownReason  = run.UnknownReason,
            errorMessage   = run.RunState == RunState.Succeeded ? null
                : run.StepResults?.LastOrDefault(s => s.StepState == StepState.Failed && !string.IsNullOrWhiteSpace(s.ErrorDetail))?.ErrorDetail
                  ?? run.ErrorDetail,
            evidenceRefs   = (string[]?)null,
            outputs        = outputs ?? new Dictionary<string, string>()
        };

        // Kept trying while the Orchestrator cannot be reached (a restart), so a finished run is
        // not re-queued and done twice.
        using var resp = await Tracto.Net.ResultDelivery.SendAsync(
            c => _http.PostAsJsonAsync($"/jobs/{runIdStr}/result", body, JsonOpts, c),
            (n, why) => _log?.LogWarning("Result for run {RunId} not delivered ({Why}); try {Try} again soon", runIdStr, why, n + 1),
            ct);
        resp.EnsureSuccessStatusCode();
        _leaseCache.TryRemove(result.LeaseId, out _);
        _params.TryRemove(result.LeaseId, out _);
    }

    // ── Run logs ──────────────────────────────────────────────────────────────

    /// <summary>
    /// Sends what the worker logged while running a job. Failing to store logs must never fail
    /// the run itself — the result has already been submitted by this point — so a rejection is
    /// swallowed rather than thrown.
    /// </summary>
    public async Task SendRunLogsAsync(
        string runId, string? attemptId, string workerId,
        IReadOnlyList<RunLogEntry> entries, CancellationToken ct = default)
    {
        // The Orchestrator takes at most MaxLogEntriesPerRequest entries per request and refuses
        // a larger one whole, so a long run is sent in parts.
        foreach (var part in entries.Chunk(MaxLogEntriesPerRequest))
        {
            var body = new
            {
                workerId,
                runtime   = "desktop",
                attemptId,
                entries   = part.Select(e => new
                {
                    level      = e.Level,
                    stepId     = e.StepId,
                    message    = e.Message,
                    occurredAt = e.OccurredAt.UtcDateTime.ToString("O"),
                }).ToArray(),
            };

            try
            {
                using var resp = await _http.PostAsJsonAsync($"/jobs/{runId}/logs", body, JsonOpts, ct);
                if (!resp.IsSuccessStatusCode)
                    _log?.LogWarning("Run {RunId}: the Orchestrator refused its log ({Status})", runId, (int)resp.StatusCode);
            }
            catch (Exception)
            {
                // The Orchestrator may be down; the run's own result matters more than its logs.
                return;
            }
        }
    }

    /// <summary>How many log entries the Orchestrator accepts in one request.</summary>
    public const int MaxLogEntriesPerRequest = 500;

    // ── Reconcile ─────────────────────────────────────────────────────────────

    public async Task<ReconcileResponse> ReconcileAsync(ReconcileRequest req, CancellationToken ct = default)
    {
        if (!_leaseCache.TryGetValue(req.LeaseId, out var cached))
            throw new InvalidOperationException($"Unknown leaseId {req.LeaseId}");

        var body = new
        {
            leaseId          = req.LeaseId,
            workerId         = req.WorkerId,
            lastKnownStepId  = req.LastKnownStepId,
            lastKnownRunState = req.LastKnownRunState
        };

        var resp = await _http.PostAsJsonAsync($"/jobs/{cached.RunId}/reconcile", body, JsonOpts, ct);
        resp.EnsureSuccessStatusCode();
        return new ReconcileResponse(req.LeaseId, Unknown, null);
    }

    // ── Local DTOs for deserialisation ───────────────────────────────────────

    private sealed class RegisterWorkerDto
    {
        [JsonPropertyName("workerId")] public string WorkerId { get; set; } = string.Empty;
    }

    private sealed class PullResultDto
    {
        [JsonPropertyName("result")]         public string? Result         { get; set; }
        [JsonPropertyName("runId")]          public Guid?   RunId          { get; set; }
        [JsonPropertyName("attemptId")]      public Guid?   AttemptId      { get; set; }
        [JsonPropertyName("leaseId")]        public Guid?   LeaseIdGuid    { get; set; }
        [JsonPropertyName("artifactId")]     public string? ArtifactId     { get; set; }
        [JsonPropertyName("artifactVersion")] public string? ArtifactVersion { get; set; }
        [JsonPropertyName("artifactHash")]   public string? ArtifactHash   { get; set; }
        [JsonPropertyName("params")]         public Dictionary<string, string>? Params { get; set; }

        // Computed helper — not a JSON field.
        [JsonIgnore] public string? LeaseId => LeaseIdGuid?.ToString();
    }
}
