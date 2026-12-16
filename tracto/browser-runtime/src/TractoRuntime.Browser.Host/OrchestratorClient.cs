using System.Net.Http.Json;
using System.Text.Json;
using System.Text.Json.Serialization;
using Microsoft.Extensions.Logging;
using TractoRuntime.Browser.Diagnostics;

namespace TractoRuntime.Browser.Host;

/// <summary>One leased job as offered by the Orchestrator.</summary>
public sealed record JobLease(
    string RunId,
    string AttemptId,
    string LeaseId,
    string ArtifactId,
    string ArtifactVersion,
    string ArtifactHash,
    IReadOnlyDictionary<string, string> Params);

/// <summary>Thin client for the Orchestrator's worker HTTP API.</summary>
public sealed class OrchestratorClient(HttpClient http, ILogger<OrchestratorClient> logger)
{
    private static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web);

    public async Task RegisterAsync(string workerId, IReadOnlyList<string> actionNames, CancellationToken ct)
    {
        var body = new
        {
            workerId,
            runtimeType             = "browser",
            actionNames,
            absenceThresholdSeconds = 60
        };

        using var resp = await http.PostAsJsonAsync("workers/register", body, Json, ct).ConfigureAwait(false);
        if (!resp.IsSuccessStatusCode)
        {
            var detail = await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false);
            throw new InvalidOperationException($"Registration refused: {(int)resp.StatusCode} {detail}");
        }
    }

    public async Task<JobLease?> PullAsync(string workerId, string? interactiveSessionId, int waitMs, CancellationToken ct)
    {
        var body = new
        {
            workerId,
            runtimeType     = "browser",
            capabilityNames = Array.Empty<string>(),
            interactiveSessionId,
            waitMs
        };

        using var resp = await http.PostAsJsonAsync("jobs/pull", body, Json, ct).ConfigureAwait(false);
        resp.EnsureSuccessStatusCode();

        var dto = await resp.Content.ReadFromJsonAsync<PullDto>(Json, ct).ConfigureAwait(false);
        if (dto is null || !string.Equals(dto.Result, "JobOffered", StringComparison.Ordinal))
            return null;

        if (dto.RunId is null || dto.AttemptId is null || dto.LeaseId is null ||
            dto.ArtifactId is null || dto.ArtifactVersion is null)
        {
            logger.LogWarning("Pull returned JobOffered with missing fields; ignoring.");
            return null;
        }

        return new JobLease(dto.RunId, dto.AttemptId, dto.LeaseId,
            dto.ArtifactId, dto.ArtifactVersion, dto.ArtifactHash ?? string.Empty,
            dto.Params ?? new Dictionary<string, string>());
    }

    public async Task AcceptLeaseAsync(JobLease lease, string workerId, CancellationToken ct)
    {
        var body = new { attemptId = lease.AttemptId, workerId };
        using var resp = await http.PostAsJsonAsync($"jobs/{lease.RunId}/lease/accept", body, Json, ct)
            .ConfigureAwait(false);
        resp.EnsureSuccessStatusCode();
    }

    /// <summary>Sends one heartbeat. Returns <see langword="true"/> when the Orchestrator asks the run to stop.</summary>
    public async Task<bool> HeartbeatAsync(JobLease lease, string workerId, long seqNo, CancellationToken ct)
    {
        var body = new { attemptId = lease.AttemptId, workerId, seqNo };
        using var resp = await http.PostAsJsonAsync($"jobs/{lease.RunId}/heartbeat", body, Json, ct)
            .ConfigureAwait(false);
        resp.EnsureSuccessStatusCode();

        try
        {
            using var doc = await JsonDocument.ParseAsync(
                await resp.Content.ReadAsStreamAsync(ct).ConfigureAwait(false), cancellationToken: ct)
                .ConfigureAwait(false);
            return doc.RootElement.TryGetProperty("cancellationRequested", out var c) &&
                   c.ValueKind == JsonValueKind.True;
        }
        catch (JsonException)
        {
            return false;
        }
    }

    /// <summary>
    /// The variables a running job reads, in one call. The Orchestrator answers only for a run that
    /// is running on this worker, for names its script uses, from groups the script may read;
    /// otherwise the whole request is refused with a message that names the first variable at fault.
    /// The request carries the job's public key and the answer comes back sealed for it; a reply
    /// with values in plain text is refused.
    /// </summary>
    public async Task<IReadOnlyDictionary<string, EnvValue>> GetEnvAsync(
        JobLease lease, string workerId, IReadOnlyCollection<string> names, JobKey jobKey, CancellationToken ct)
    {
        using var resp = await http.PostAsJsonAsync($"jobs/{lease.RunId}/env",
                new { workerId, names, publicKey = jobKey.PublicKey }, Json, ct)
            .ConfigureAwait(false);
        if (!resp.IsSuccessStatusCode) throw await RefusalAsync(resp, "variables", ct).ConfigureAwait(false);

        using var reply = await JsonDocument.ParseAsync(
            await resp.Content.ReadAsStreamAsync(ct).ConfigureAwait(false), cancellationToken: ct).ConfigureAwait(false);
        if (!reply.RootElement.TryGetProperty("encrypted", out var sealedReply))
            throw new SealedReplyException("the Orchestrator sent the variables without encryption; update the Orchestrator");

        var plain = jobKey.Open(sealedReply, lease.RunId);
        try
        {
            var dto = JsonSerializer.Deserialize<EnvDto>(plain, Json);
            return (dto?.Values ?? []).ToDictionary(
                kv => kv.Key, kv => new EnvValue(kv.Value.Value ?? "", kv.Value.Secret), StringComparer.Ordinal);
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
            using var doc = JsonDocument.Parse(await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false));
            if (doc.RootElement.TryGetProperty("message", out var m)) message = m.GetString();
            else if (doc.RootElement.TryGetProperty("error", out var e) && e.ValueKind == JsonValueKind.Object &&
                     e.TryGetProperty("message", out var em)) message = em.GetString();
        }
        catch (JsonException) { /* not JSON */ }
        return new CredentialRefusedException(message ?? $"The Orchestrator refused the {what} ({(int)resp.StatusCode})");
    }

    public async Task<byte[]> GetArtifactAsync(JobLease lease, CancellationToken ct)
    {
        using var resp = await http.GetAsync(
            $"artifacts/{lease.ArtifactId}/versions/{lease.ArtifactVersion}", ct).ConfigureAwait(false);
        resp.EnsureSuccessStatusCode();

        var dto = await resp.Content.ReadFromJsonAsync<ArtifactDto>(Json, ct).ConfigureAwait(false);
        if (dto?.Payload is null || dto.Payload.Length == 0)
            throw new InvalidOperationException("Artifact response has no payload.");

        return Convert.FromBase64String(dto.Payload);
    }

    public async Task SubmitResultAsync(
        JobLease lease,
        string terminalState,
        string? errorCategory,
        string? unknownReason,
        string? payload,
        IReadOnlyDictionary<string, string> outputs,
        CancellationToken ct,
        string? errorMessage = null)
    {
        var body = new
        {
            attemptId     = lease.AttemptId,
            terminalState,
            errorCategory,
            unknownReason,
            errorMessage,
            evidenceRefs  = Array.Empty<string>(),
            payload,
            outputs
        };

        // Kept trying while the Orchestrator cannot be reached (a restart), so a finished run is
        // not re-queued and done twice.
        using var resp = await Tracto.Net.ResultDelivery.SendAsync(
            c => http.PostAsJsonAsync($"jobs/{lease.RunId}/result", body, Json, c),
            (n, why) => logger.LogWarning("Result for run {RunId} not delivered ({Why}); try {Try} again soon", lease.RunId, why, n + 1),
            ct).ConfigureAwait(false);
        if (!resp.IsSuccessStatusCode)
        {
            var detail = await resp.Content.ReadAsStringAsync(ct).ConfigureAwait(false);
            throw new InvalidOperationException($"Result rejected: {(int)resp.StatusCode} {detail}");
        }
    }

    /// <summary>
    /// Sends what the worker logged while running a job. Failing to store logs must never fail
    /// the run itself — the result has already been submitted by this point — so a rejection is
    /// logged and swallowed rather than thrown.
    /// </summary>
    public async Task SendLogsAsync(
        string runId, string? attemptId, string workerId,
        IReadOnlyList<RunLogEntry> entries, CancellationToken ct)
    {
        // The Orchestrator takes at most MaxLogEntriesPerRequest entries per request and refuses
        // a larger one whole, so a long run is sent in parts.
        foreach (var part in entries.Chunk(MaxLogEntriesPerRequest))
        {
            var body = new
            {
                workerId,
                runtime   = "browser",
                attemptId,
                entries   = part.Select(e => new
                {
                    level      = e.Level,
                    stepId     = e.StepId,
                    message    = e.Message,
                    occurredAt = e.OccurredAt.UtcDateTime.ToString("O"),
                }),
            };

            try
            {
                using var resp = await http.PostAsJsonAsync($"jobs/{runId}/logs", body, Json, ct)
                    .ConfigureAwait(false);
                if (!resp.IsSuccessStatusCode)
                    logger.LogWarning("Run {RunId}: the Orchestrator refused its log ({Status}).", runId, (int)resp.StatusCode);
            }
            catch (Exception ex)
            {
                logger.LogDebug(ex, "Run {RunId}: log upload failed.", runId);
                return;
            }
        }
    }

    /// <summary>How many log entries the Orchestrator accepts in one request.</summary>
    public const int MaxLogEntriesPerRequest = 500;

    private sealed class PullDto
    {
        [JsonPropertyName("result")]          public string? Result          { get; set; }
        [JsonPropertyName("runId")]           public string? RunId           { get; set; }
        [JsonPropertyName("attemptId")]       public string? AttemptId       { get; set; }
        [JsonPropertyName("leaseId")]         public string? LeaseId         { get; set; }
        [JsonPropertyName("artifactId")]      public string? ArtifactId      { get; set; }
        [JsonPropertyName("artifactVersion")] public string? ArtifactVersion { get; set; }
        [JsonPropertyName("artifactHash")]    public string? ArtifactHash    { get; set; }
        [JsonPropertyName("params")]          public Dictionary<string, string>? Params { get; set; }
    }

    private sealed class EnvDto
    {
        [JsonPropertyName("values")] public Dictionary<string, EnvItemDto>? Values { get; set; }
    }

    private sealed class EnvItemDto
    {
        [JsonPropertyName("value")]  public string? Value  { get; set; }
        [JsonPropertyName("secret")] public bool    Secret { get; set; }
    }

    private sealed class ArtifactDto
    {
        [JsonPropertyName("payload")] public string? Payload { get; set; }
    }
}
