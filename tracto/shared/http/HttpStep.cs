#nullable enable
using System.Net.Http;
using System.Text;
using System.Text.Encodings.Web;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace Tracto.Http;

/// <summary>A JSON request body that is not valid JSON once its values are put in.</summary>
public sealed class JsonBodyException(string message) : Exception(message);

/// <summary>
/// Puts values into a JSON request body so they cannot break it: a value that lands inside a
/// JSON string is escaped (quotes, backslashes, line breaks); a value outside a string goes in
/// as written, so <c>"row": ${next.row}</c> stays a number.
/// </summary>
public static class JsonBody
{
    private static readonly JsonSerializerOptions Relaxed = new() { Encoder = JavaScriptEncoder.UnsafeRelaxedJsonEscaping };

    /// <summary>True when the content type is JSON. No content type means JSON, as http.post defaults to it.</summary>
    public static bool IsJson(string? contentType) =>
        string.IsNullOrWhiteSpace(contentType) || contentType.Contains("json", StringComparison.OrdinalIgnoreCase);

    /// <summary>
    /// Replaces every match of <paramref name="token"/> in <paramref name="template"/> with
    /// <paramref name="value"/>'s answer, escaped when the match sits inside a JSON string.
    /// A null answer leaves the match as written.
    /// </summary>
    public static string Expand(string template, Regex token, Func<Match, string?> value)
    {
        var sb = new StringBuilder(template.Length);
        var inString = false;
        var escaped = false;
        var at = 0;
        foreach (Match m in token.Matches(template))
        {
            for (var i = at; i < m.Index; i++)
            {
                var c = template[i];
                sb.Append(c);
                if (escaped) { escaped = false; continue; }
                if (c == '\\' && inString) { escaped = true; continue; }
                if (c == '"') inString = !inString;
            }
            var v = value(m);
            if (v is null) sb.Append(m.Value);
            else sb.Append(inString ? Escape(v) : v);
            at = m.Index + m.Length;
            escaped = false;
        }
        sb.Append(template, at, template.Length - at);
        return sb.ToString();
    }

    /// <summary>The text as it goes between the quotes of a JSON string.</summary>
    public static string Escape(string text)
    {
        var quoted = JsonSerializer.Serialize(text, Relaxed);
        return quoted.Substring(1, quoted.Length - 2);
    }

    /// <summary>Throws <see cref="JsonBodyException"/> when a non-empty body is not valid JSON.</summary>
    public static void Check(string? body)
    {
        if (string.IsNullOrWhiteSpace(body)) return;
        try { using var _ = JsonDocument.Parse(body); }
        catch (JsonException ex)
        {
            throw new JsonBodyException($"the body is not valid JSON once its values are put in ({ex.Message})");
        }
    }
}

/// <summary>What an http.get or http.post step produced.</summary>
public sealed record HttpStepResult(
    bool Succeeded,
    int StatusCode,
    string Body,
    IReadOnlyDictionary<string, string> Outputs,
    string? ErrorCategory,
    string? Error);

/// <summary>
/// <c>http.get</c> and <c>http.post</c> for the browser and terminal runtimes, with the parameters
/// and outputs the desktop runtime's actions have.
/// Inputs: <c>url</c> (required), <c>body</c> (post), <c>contentType</c> (post, default
/// application/json), <c>timeoutMs</c> (default 30000).
/// Outputs: <c>statusCode</c>, <c>body</c>, <c>json</c> (the reply when it is JSON), and every
/// top-level string, number or boolean field of a JSON object reply under its own name.
/// A reply that is not 2xx fails the step.
/// </summary>
public static class HttpStep
{
    public const string Get  = "http.get";
    public const string Post = "http.post";
    public const int DefaultTimeoutMs = 30_000;
    public const int MaxTimeoutMs = 600_000;

    public static readonly IReadOnlyList<string> Actions = [Get, Post];

    public static readonly IReadOnlySet<string> Parameters =
        new HashSet<string>(StringComparer.OrdinalIgnoreCase) { "url", "body", "contentType", "timeoutMs", "storeAs" };

    public static bool IsHttp(string? action) =>
        string.Equals(action?.Trim(), Get, StringComparison.OrdinalIgnoreCase) ||
        string.Equals(action?.Trim(), Post, StringComparison.OrdinalIgnoreCase);

    public static bool IsPost(string? action) =>
        string.Equals(action?.Trim(), Post, StringComparison.OrdinalIgnoreCase);

    /// <summary>Problems that can be seen before the run starts; null when there are none.</summary>
    public static string? Problem(string action, IReadOnlyDictionary<string, string?> p)
    {
        foreach (var key in p.Keys)
            if (!Parameters.Contains(key) || (!IsPost(action) && (key.Equals("body", StringComparison.OrdinalIgnoreCase) ||
                                                                  key.Equals("contentType", StringComparison.OrdinalIgnoreCase))))
                return $"unknown parameter '{key}' for {action.Trim().ToLowerInvariant()}";
        if (string.IsNullOrWhiteSpace(p.GetValueOrDefault("url")))
            return "'url' is required";
        if (p.GetValueOrDefault("timeoutMs") is { } t && !string.IsNullOrWhiteSpace(t) && !t.Contains("${", StringComparison.Ordinal) &&
            (!int.TryParse(t, out var ms) || ms <= 0 || ms > MaxTimeoutMs))
            return $"timeoutMs must be a whole number from 1 to {MaxTimeoutMs}";
        return null;
    }

    public static async Task<HttpStepResult> RunAsync(
        HttpClient http, string action, IReadOnlyDictionary<string, string?> p, CancellationToken ct)
    {
        var url = p.GetValueOrDefault("url")?.Trim();
        if (string.IsNullOrWhiteSpace(url))
            return Fail("CONFIGURATION", "'url' is required");
        if (!Uri.TryCreate(url, UriKind.Absolute, out var uri) || (uri.Scheme != Uri.UriSchemeHttp && uri.Scheme != Uri.UriSchemeHttps))
            return Fail("CONFIGURATION", $"'url' must be a full http or https address, got '{url}'");

        var timeoutMs = DefaultTimeoutMs;
        if (p.GetValueOrDefault("timeoutMs") is { } t && !string.IsNullOrWhiteSpace(t) &&
            (!int.TryParse(t, out timeoutMs) || timeoutMs <= 0 || timeoutMs > MaxTimeoutMs))
            return Fail("CONFIGURATION", $"timeoutMs must be a whole number from 1 to {MaxTimeoutMs}");

        using var cts = CancellationTokenSource.CreateLinkedTokenSource(ct);
        cts.CancelAfter(timeoutMs);
        try
        {
            HttpResponseMessage response;
            if (IsPost(action))
            {
                var contentType = p.GetValueOrDefault("contentType");
                if (string.IsNullOrWhiteSpace(contentType)) contentType = "application/json";
                using var content = new StringContent(p.GetValueOrDefault("body") ?? string.Empty, Encoding.UTF8);
                content.Headers.ContentType = System.Net.Http.Headers.MediaTypeHeaderValue.Parse(contentType);
                response = await http.PostAsync(uri, content, cts.Token).ConfigureAwait(false);
            }
            else
            {
                response = await http.GetAsync(uri, cts.Token).ConfigureAwait(false);
            }

            using (response)
            {
                var body = await response.Content.ReadAsStringAsync(cts.Token).ConfigureAwait(false);
                var status = (int)response.StatusCode;
                var outputs = Outputs(status, body);
                return response.IsSuccessStatusCode
                    ? new HttpStepResult(true, status, body, outputs, null, null)
                    : new HttpStepResult(false, status, body, outputs, "EXECUTION_FAILED", $"HTTP {status}: {Shorten(body)}");
            }
        }
        catch (OperationCanceledException) when (!ct.IsCancellationRequested)
        {
            return Fail("TIMEOUT", $"{action.Trim().ToLowerInvariant()} timed out after {timeoutMs} ms: {url}");
        }
        catch (HttpRequestException ex)
        {
            return Fail("EXECUTION_FAILED", ex.Message);
        }
        catch (FormatException ex)
        {
            return Fail("CONFIGURATION", $"contentType is not valid: {ex.Message}");
        }
    }

    /// <summary>statusCode, body, json and the top-level fields of a JSON object reply.</summary>
    public static Dictionary<string, string> Outputs(int status, string body)
    {
        var outputs = new Dictionary<string, string>(StringComparer.Ordinal)
        {
            ["statusCode"] = status.ToString(),
            ["body"] = body,
        };
        if (string.IsNullOrWhiteSpace(body)) return outputs;
        try
        {
            using var doc = JsonDocument.Parse(body);
            var root = doc.RootElement;
            outputs["json"] = root.GetRawText();
            if (root.ValueKind != JsonValueKind.Object) return outputs;
            foreach (var prop in root.EnumerateObject())
            {
                if (outputs.ContainsKey(prop.Name)) continue;
                switch (prop.Value.ValueKind)
                {
                    case JsonValueKind.String: outputs[prop.Name] = prop.Value.GetString() ?? string.Empty; break;
                    case JsonValueKind.Number:
                    case JsonValueKind.True:
                    case JsonValueKind.False:  outputs[prop.Name] = prop.Value.GetRawText(); break;
                }
            }
        }
        catch (JsonException)
        {
            // Not JSON: statusCode and body only.
        }
        return outputs;
    }

    private static HttpStepResult Fail(string category, string error) =>
        new(false, 0, string.Empty, new Dictionary<string, string>(), category, error);

    private static string Shorten(string text) => text.Length <= 500 ? text : text[..500] + "...";
}
