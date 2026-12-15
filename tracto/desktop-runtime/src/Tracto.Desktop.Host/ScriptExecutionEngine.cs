#nullable enable
using System.Net.Http.Json;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.Extensions.Logging;
using Tracto.Contract.Models;
using Tracto.Contract.Models.Execution;
using Tracto.Desktop.Actions;
using Tracto.Flow;
using Tracto.Http;
using Tracto.Desktop.Protocol;

namespace Tracto.Desktop.Host;

/// <summary>
/// Fetches the signed artifact from the Orchestrator, verifies its hash,
/// deserialises the script, and executes each step via ActionDispatcher.
/// </summary>
internal sealed class ScriptExecutionEngine
{
    private readonly ActionDispatcher _dispatcher;
    private readonly HttpClient _http;
    private readonly ILogger<ScriptExecutionEngine> _log;
    private readonly IRunSecretSource? _secretSource;

    // Case-insensitive to handle both PascalCase keys from LocalFilePublisher
    // and potential camelCase variants.
    private static readonly JsonSerializerOptions _jsonOpts =
        new(JsonSerializerDefaults.Web) { PropertyNameCaseInsensitive = true };

    /// <summary>A variable reference, or the stand-in a variable value holds while the others are expanded.</summary>
    private static readonly Regex BodyToken = new("\\$\\{([^}]+)\\}|\uE000([0-9]+)\uE001", RegexOptions.Compiled);

    // Expands ${varName} placeholders in string parameter values using the shared run variables.
    private static Dictionary<string, object?> ExpandVars(
        Dictionary<string, object?> inputs,
        Dictionary<string, object?> vars)
    {
        var result = new Dictionary<string, object?>(inputs.Comparer);
        foreach (var (k, v) in inputs)
        {
            if (v is string s && s.Contains("${"))
            {
                var expanded = Regex.Replace(s, @"\$\{([^}]+)\}", m =>
                {
                    var name = m.Groups[1].Value;
                    return vars.TryGetValue(name, out var val) ? val?.ToString() ?? "" : m.Value;
                });
                result[k] = expanded;
            }
            else
            {
                result[k] = v;
            }
        }
        return result;
    }

    public ScriptExecutionEngine(
        ActionDispatcher dispatcher,
        HttpClient http,
        ILogger<ScriptExecutionEngine> log,
        IRunSecretSource? secretSource = null)
    {
        _dispatcher   = dispatcher;
        _http         = http;
        _log          = log;
        _secretSource = secretSource;
    }

    /// <param name="job">The leased job.</param>
    /// <param name="parameters">Values the run was queued with; exposed as <c>${param.name}</c>.</param>
    /// <param name="outputs">Filled with the values the script stored (<c>storeAs</c>), for the Orchestrator.</param>
    /// <param name="ct">Cancellation from the Orchestrator or host shutdown.</param>
    public async Task<(RunState State, List<StepResult> Steps)> RunAsync(
        JobContext job,
        IReadOnlyDictionary<string, string> parameters,
        Dictionary<string, string> outputs,
        CancellationToken ct)
    {
        var steps = new List<StepResult>();

        // A new key pair for this job only: the Orchestrator seals the variables for it. It is
        // dropped when the job ends, so the next job (a child job too) makes its own.
        using var jobKey = JobKey.Create();

        // ── 1. Fetch artifact ─────────────────────────────────────────────────
        HttpResponseMessage artResp;
        try
        {
            artResp = await _http.GetAsync(job.ArtifactUrl, ct);
            artResp.EnsureSuccessStatusCode();
        }
        catch (Exception ex)
        {
            _log.LogError(ex, "Failed to fetch artifact from {Url}", job.ArtifactUrl);
            return (RunState.Unknown, steps);
        }

        ArtifactGetResponse? artDto;
        try
        {
            artDto = await artResp.Content.ReadFromJsonAsync<ArtifactGetResponse>(_jsonOpts, ct);
        }
        catch (Exception ex)
        {
            _log.LogError(ex, "Failed to deserialise artifact response");
            return (RunState.Unknown, steps);
        }

        if (artDto is null || string.IsNullOrEmpty(artDto.Payload))
        {
            _log.LogError("Artifact response has no payload");
            return (RunState.Unknown, steps);
        }

        // ── 2. Base64-decode and verify SHA-256 ───────────────────────────────
        byte[] raw;
        try { raw = Convert.FromBase64String(artDto.Payload); }
        catch (Exception ex)
        {
            _log.LogError(ex, "Artifact payload is not valid base64");
            return (RunState.Failed, steps);
        }

        if (!string.IsNullOrEmpty(job.ArtifactDigest))
        {
            var computed = Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant();
            // The digest stored in JobContext comes from the Orchestrator ETag (hex).
            var expected = job.ArtifactDigest.Trim('"').ToLowerInvariant();
            if (!computed.Equals(expected, StringComparison.OrdinalIgnoreCase))
            {
                _log.LogError("Artifact hash mismatch — expected={Expected} computed={Computed}",
                    expected, computed);
                return (RunState.Failed, steps);
            }
            _log.LogInformation("Artifact hash verified ✓");
        }

        // ── 3. Deserialise script ─────────────────────────────────────────────
        ScriptEnvelope? envelope;
        try { envelope = JsonSerializer.Deserialize<ScriptEnvelope>(raw, _jsonOpts); }
        catch (Exception ex)
        {
            _log.LogError(ex, "Failed to deserialise script envelope");
            return (RunState.Failed, steps);
        }

        if (envelope?.Script?.Steps is not { Count: > 0 })
        {
            _log.LogError("Script has no steps — envelope may be malformed");
            return (RunState.Failed, steps);
        }

        _log.LogInformation("Script ready: \"{Name}\" v{Ver} — {Count} step(s)",
            envelope.Script.Name, envelope.Script.Version, envelope.Script.Steps.Count);

        // ── 4. Execute steps in order ─────────────────────────────────────────
        // runVars is shared across all steps; built-ins are seeded at run start.
        var runVars = new Dictionary<string, object?>(StringComparer.OrdinalIgnoreCase)
        {
            ["now.iso"]   = DateTimeOffset.UtcNow.ToString("o"),
            ["now.local"] = DateTimeOffset.Now.ToString("yyyy-MM-dd HH:mm:ss"),
            ["now.date"]  = DateTimeOffset.Now.ToString("yyyy-MM-dd"),
            ["now.time"]  = DateTimeOffset.Now.ToString("HH:mm:ss"),
            ["now.stamp"] = DateTimeOffset.Now.ToString("yyyyMMdd-HHmmss"),
        };
        foreach (var (name, value) in parameters)
            runVars["param." + name] = value;
        if (parameters.Count > 0)
            _log.LogInformation("{Count} param(s): {Names}", parameters.Count, string.Join(", ", parameters.Keys));

        // ── 3b. Variables the script reads ────────────────────
        // Fetched before the first step, so a refused or missing one fails the run at once and names
        // the variable. They live in memory for this run only.
        var paramVars = parameters.ToDictionary(p => "param." + p.Key, p => p.Value, StringComparer.OrdinalIgnoreCase);
        var secrets = new RunSecrets();
        var started = DateTimeOffset.UtcNow;
        try
        {
            var envNames = RunSecrets.CollectNames(
                envelope.Script.Steps.Select(s => ($"step.{s.StepNumber}",
                    (IReadOnlyDictionary<string, string?>)(s.Parameters ?? new Dictionary<string, string?>()))),
                paramVars);
            if (envNames.Count > 0)
            {
                if (_secretSource is null)
                    throw new CredentialScriptException("this worker cannot read variables from the Orchestrator");
                _log.LogInformation("Reading {Count} variable(s) [{Names}] from the Orchestrator.",
                    envNames.Count, string.Join(", ", envNames));
                secrets.Load(await _secretSource.GetEnvAsync(job.RunId, envNames, jobKey, ct));
                SecretMask.Set(secrets.MaskValues());
            }
        }
        catch (Exception ex) when (ex is CredentialScriptException or CredentialRefusedException)
        {
            _log.LogError("Run stopped before its first step: {Message}", ex.Message);
            steps.Add(new StepResult("credentials", StepState.Failed, started, DateTimeOffset.UtcNow, 0,
                ErrorCategory: ex is CredentialRefusedException ? ErrorCategory.PolicyDenied : ErrorCategory.Validation,
                ErrorDetail: ex.Message));
            return (RunState.Failed, steps);
        }
        catch (SealedReplyException ex)
        {
            _log.LogError("Run stopped before its first step: variables refused: {Message}", ex.Message);
            steps.Add(new StepResult("credentials", StepState.Failed, started, DateTimeOffset.UtcNow, 0,
                ErrorCategory: ErrorCategory.Unknown,
                ErrorDetail: "Variables refused: " + ex.Message));
            return (RunState.Failed, steps);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            _log.LogError(ex, "Could not read variables from the Orchestrator");
            steps.Add(new StepResult("credentials", StepState.Failed, started, DateTimeOffset.UtcNow, 0,
                ErrorCategory: ErrorCategory.Unknown,
                ErrorDetail: "Could not read variables from the Orchestrator."));
            return (RunState.Failed, steps);
        }

        try
        {
            return await RunStepsAsync(envelope, runVars, steps, secrets, paramVars, ct);
        }
        finally
        {
            // Everything a step stored under storeAs becomes a run output. Built-ins and
            // params are the run's inputs, not its outputs.
            foreach (var (k, v) in runVars)
            {
                if (k.StartsWith("now.", StringComparison.OrdinalIgnoreCase) ||
                    k.StartsWith("param.", StringComparison.OrdinalIgnoreCase) ||
                    !k.Contains('.'))
                    continue;
                if (v is string s) outputs[k] = SecretMask.Apply(s);
                else if (v is not null && v is not System.Text.Json.JsonElement) outputs[k] = SecretMask.Apply(v.ToString());
            }
        }
    }

    private async Task<(RunState State, List<StepResult> Steps)> RunStepsAsync(
        ScriptEnvelope envelope,
        Dictionary<string, object?> runVars,
        List<StepResult> steps,
        RunSecrets secrets,
        IReadOnlyDictionary<string, string> paramVars,
        CancellationToken ct)
    {
        var script = envelope.Script.Steps;

        // Blocks are paired before the first step, so a script whose if/else/endif do not
        // match fails before it touches the screen.
        BlockPlan plan;
        try
        {
            plan = ControlFlow.Plan(script.Select(s => (s.StepNumber, s.Action ?? string.Empty)).ToList(),
                i => HasCondition(script[i].Parameters));
        }
        catch (ControlFlowException ex)
        {
            var now = DateTimeOffset.UtcNow;
            steps.Add(new StepResult("blocks", StepState.Failed, now, now, 0,
                ErrorCategory: ErrorCategory.Validation, ErrorDetail: ex.Message));
            _log.LogError("Run stopped before its first step: {Message}", ex.Message);
            return (RunState.Failed, steps);
        }
        var flow = new FlowRunner(plan, FlowVars.Over(runVars, v => (object?)v));

        for (var position = 0; position < script.Count; position++)
        {
            ct.ThrowIfCancellationRequested();
            var step      = script[position];
            var stepId    = $"step.{step.StepNumber}";
            var startedAt = DateTimeOffset.UtcNow;
            // Inside a loop only the first passes are logged step by step; a failure always is.
            var detailed  = flow.Detailed(position);

            if (detailed)
                _log.LogInformation("[{StepId}] action={Action}  {Desc}",
                    stepId, step.Action, step.Description ?? string.Empty);

            if (ControlFlow.IsMarker(step.Action))
            {
                var (next, failure) = RunMarker(step, position, flow, runVars, steps, stepId, startedAt, detailed);
                if (failure is not null)
                {
                    var caught = flow.Caught(position, failure, out var why);
                    if (caught is null) return (RunState.Failed, steps);
                    _log.LogWarning("[{StepId}] {Why}", stepId, why);
                    position = caught.Value;
                    continue;
                }
                position = next;
                continue;
            }

            // Convert string-valued Parameters, then expand ${varName} placeholders.
            var rawInputs = (step.Parameters ?? new Dictionary<string, string?>())
                .ToDictionary(kv => kv.Key, kv => (object?)kv.Value,
                    StringComparer.OrdinalIgnoreCase);
            // Variable references become stand-ins first, so that expanding the other
            // variables never touches the real values; the real values go in afterwards.
            var secretValues = new List<string>();
            Dictionary<string, object?> inputs;
            try
            {
                var forExpansion = secrets.IsEmpty ? rawInputs : secrets.Protect(rawInputs, paramVars, secretValues);
                inputs = ExpandVars(forExpansion, runVars);
                RunSecrets.Reveal(inputs, secretValues);

                // In a JSON body a value that lands inside a JSON string is escaped, so a quote or
                // backslash in it cannot break the body; a body that is not valid JSON fails the step.
                if (HttpStep.IsPost(step.Action) && JsonBody.IsJson(inputs.GetValueOrDefault("contentType") as string) &&
                    forExpansion.GetValueOrDefault("body") is string bodyTemplate)
                {
                    var body = JsonBody.Expand(bodyTemplate, BodyToken, m => m.Groups[2].Success
                        ? secretValues[int.Parse(m.Groups[2].Value)]
                        : runVars.TryGetValue(m.Groups[1].Value, out var val) ? val?.ToString() ?? string.Empty : null);
                    inputs["body"] = body;
                    JsonBody.Check(body);
                }
            }
            catch (Exception ex) when (ex is CredentialScriptException or JsonBodyException)
            {
                var now = DateTimeOffset.UtcNow;
                steps.Add(new StepResult(stepId, StepState.Failed, startedAt, now, 0,
                    ErrorCategory: ErrorCategory.Validation, ErrorDetail: SecretMask.Apply(ex.Message)));
                _log.LogError("[{StepId}] FAILED — {Detail}", stepId, ex.Message);
                var caught = flow.Caught(position, SecretMask.Apply(ex.Message), out var why);
                if (caught is null) return (RunState.Failed, steps);
                _log.LogWarning("[{StepId}] {Why}", stepId, why);
                position = caught.Value;
                continue;
            }

            var ctx = new ActionContext
            {
                StepId            = stepId,
                Inputs            = inputs,
                Vars              = runVars,   // shared — handlers may write outputs here
                HttpClient        = _http,
                Logger            = _log,
                CancellationToken = ct,
            };

            ActionResult result;
            try
            {
                result = await _dispatcher.DispatchByActionAsync(step.Action, ctx);
            }
            catch (OperationCanceledException)
            {
                throw; // propagate so the caller records Cancelled
            }
            catch (Exception ex)
            {
                _log.LogError(ex, "[{StepId}] Unhandled exception in handler", stepId);
                result = ActionResult.Fail("EXECUTION_FAILED", ex.Message);
            }

            // A secret value must not become an output of the run.
            if (result.Success && result.Outputs is { Count: > 0 } && !secrets.IsEmpty &&
                inputs.TryGetValue("storeAs", out var storeAs) && storeAs is string { Length: > 0 } &&
                result.Outputs.Values.Any(v => secrets.HoldsSecret(v?.ToString())))
            {
                result = ActionResult.Fail("CONFIGURATION",
                    "CREDENTIAL_IN_OUTPUT: the step's output would hold a secret value, so it is not stored");
            }

            var completedAt = DateTimeOffset.UtcNow;
            var durationMs  = (long)(completedAt - startedAt).TotalMilliseconds;

            // Store handler outputs in runVars so later steps can reference them with ${varName}.
            // If the step declared storeAs="foo", outputs are keyed as "foo.body", "foo.statusCode", etc.
            if (result.Outputs is { Count: > 0 })
            {
                var ns = inputs.TryGetValue("storeAs", out var sa) && sa is string s && s.Length > 0
                    ? s + "."
                    : string.Empty;
                foreach (var (k, v) in result.Outputs)
                    runVars[ns + k] = v;
            }

            ErrorCategory? errCat = result.ErrorCategory switch
            {
                "TIMEOUT"          => ErrorCategory.Timeout,
                "CONFIGURATION"    => ErrorCategory.Validation,
                "NOT_FOUND"        => ErrorCategory.Execution,
                "EXECUTION_FAILED" => ErrorCategory.Execution,
                "POLICY_DENIED"    => ErrorCategory.PolicyDenied,
                null or ""         => null,
                _                  => ErrorCategory.Unknown,
            };

            if (detailed || !result.Success)
            steps.Add(new StepResult(
                StepId:        stepId,
                StepState:     result.Success ? StepState.Succeeded : StepState.Failed,
                StartedAt:     startedAt,
                CompletedAt:   completedAt,
                DurationMs:    durationMs,
                ErrorCategory: result.Success ? null : errCat,
                ErrorDetail:   result.ErrorDetail is null ? null : SecretMask.Apply(result.ErrorDetail)));

            if (!result.Success)
            {
                _log.LogError("[{StepId}] FAILED — {Cat}: {Detail}",
                    stepId, result.ErrorCategory, result.ErrorDetail);
                var caught = flow.Caught(position, SecretMask.Apply(result.ErrorDetail ?? result.ErrorCategory ?? "failed"), out var why);
                if (caught is null) return (RunState.Failed, steps);
                _log.LogWarning("[{StepId}] {Why}", stepId, why);
                position = caught.Value;
                continue;
            }
            if (!detailed) continue;

            // For a step that called a service, say what came back (status, state, counts, message), so
            // a run that succeeded can still be understood from its log.
            var reply = StepLogSummary.Describe(step.Action, result.Outputs);
            if (reply is null)
                _log.LogInformation("[{StepId}] OK ({Ms}ms)", stepId, durationMs);
            else
                _log.LogInformation("[{StepId}] OK ({Ms}ms) — {Reply}", stepId, durationMs, reply);
        }

        return (RunState.Succeeded, steps);
    }

    /// <summary>Whether a step holds a condition, so a loop's while can be its way out.</summary>
    private static bool HasCondition(IReadOnlyDictionary<string, string?>? p) =>
        p is not null && ((p.TryGetValue("left", out var l) && !string.IsNullOrWhiteSpace(l)) ||
                          (p.TryGetValue("op", out var o) && !string.IsNullOrWhiteSpace(o)));

    /// <summary>
    /// Runs a block marker (if family or loop). Returns the position the loop continues from (it adds
    /// one), or the failure when the condition could not be checked or a loop reached its limit.
    /// </summary>
    private (int Next, string? Failure) RunMarker(EnvelopeStep step, int position, FlowRunner flow,
        Dictionary<string, object?> runVars, List<StepResult> steps, string stepId, DateTimeOffset startedAt, bool detailed)
    {
        var p = step.Parameters ?? new Dictionary<string, string?>();
        string Raw(string name) => p.TryGetValue(name, out var v) ? v ?? string.Empty : string.Empty;
        MarkerMove move;
        try
        {
            move = flow.Move(position, Raw, () => Condition.EvaluateAll(Raw, runVars));
        }
        catch (ControlFlowException ex)
        {
            var failedAt = DateTimeOffset.UtcNow;
            var message = SecretMask.Apply(ex.Message);
            steps.Add(new StepResult(stepId, StepState.Failed, startedAt, failedAt,
                (long)(failedAt - startedAt).TotalMilliseconds,
                ErrorCategory: ErrorCategory.Validation, ErrorDetail: message));
            _log.LogError("[{StepId}] FAILED — CONFIGURATION: {Detail}", stepId, message);
            return (position, message);
        }
        if (move.Checked && detailed)
        {
            var doneAt = DateTimeOffset.UtcNow;
            steps.Add(new StepResult(stepId, StepState.Succeeded, startedAt, doneAt,
                (long)(doneAt - startedAt).TotalMilliseconds));
        }
        // A loop's own lines (pass done or failed, leaving the loop) are always logged.
        if (detailed || ControlFlow.Is(step.Action, ControlFlow.EndWhile))
            _log.LogInformation("[{StepId}] {Log}", stepId, SecretMask.Apply(move.Log));
        return (move.Next, null);
    }
}
