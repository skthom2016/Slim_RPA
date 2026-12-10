using System.Net.Http.Headers;
using System.Net.Http.Json;
using System.Text.Json;

namespace Tracto.UnlockAgent;

/// <summary>An unlock request the Orchestrator handed out: its id and the sealed account and password.</summary>
public sealed record UnlockRequest(string Id, string RunId, JsonElement Encrypted);

/// <summary>The calls the unlock service makes to the Orchestrator. It only calls out.</summary>
public interface IOrchestratorClient
{
    /// <summary>Reports the session state and asks for an unlock request; null when there is none.</summary>
    Task<UnlockRequest?> PollAsync(string sessionState, string publicKey, CancellationToken ct);

    /// <summary>Reports how an unlock request ended. The error text never holds a password.</summary>
    Task ReportAsync(string requestId, bool succeeded, string error, CancellationToken ct);
}

public sealed class HttpOrchestratorClient : IOrchestratorClient
{
    private readonly HttpClient _http;
    private readonly string _workerId;

    public HttpOrchestratorClient(HttpClient http, AgentOptions o)
    {
        _http = http;
        _workerId = o.WorkerId;
        _http.BaseAddress = new Uri(o.OrchestratorUrl.TrimEnd('/') + "/");
        _http.Timeout = TimeSpan.FromSeconds(30);
        if (!string.IsNullOrEmpty(o.OrchestratorToken))
            _http.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", o.OrchestratorToken);
    }

    public async Task<UnlockRequest?> PollAsync(string sessionState, string publicKey, CancellationToken ct)
    {
        using var resp = await _http.PostAsJsonAsync($"workers/{Uri.EscapeDataString(_workerId)}/unlock/poll",
            new { sessionState, publicKey }, ct);
        resp.EnsureSuccessStatusCode();
        using var doc = await JsonDocument.ParseAsync(await resp.Content.ReadAsStreamAsync(ct), cancellationToken: ct);
        if (!doc.RootElement.TryGetProperty("request", out var req) || req.ValueKind != JsonValueKind.Object) return null;
        return new UnlockRequest(
            req.GetProperty("id").GetString()!,
            req.TryGetProperty("runId", out var r) ? r.GetString() ?? "" : "",
            req.GetProperty("encrypted").Clone());
    }

    public async Task ReportAsync(string requestId, bool succeeded, string error, CancellationToken ct)
    {
        using var resp = await _http.PostAsJsonAsync(
            $"workers/{Uri.EscapeDataString(_workerId)}/unlock/{Uri.EscapeDataString(requestId)}/result",
            new { succeeded, error }, ct);
        resp.EnsureSuccessStatusCode();
    }
}
