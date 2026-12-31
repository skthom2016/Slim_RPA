using System.Diagnostics;
using Tracto.Flow;
using Tracto.Http;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace Tracto.TerminalRuntime.Host;

public sealed record StepOutcome(string StepId, string Action, bool Succeeded, long DurationMs, string? Error);

public sealed record RunOutcome(
    string TerminalState,
    string? ErrorCategory,
    string? Message,
    IReadOnlyList<StepOutcome> Steps,
    IReadOnlyDictionary<string, string> Outputs)
{
    public string? UnknownReason => TerminalState == "Unknown" ? Message ?? "UnhandledHostException" : null;
}

/// <summary>
/// Runs one leased job: fetches the artifact, checks every step before anything runs, reads the
/// variables the script uses, then runs the commands one after another.
/// </summary>
public sealed partial class TerminalRunEngine(
    TerminalHostOptions options,
    OrchestratorClient orchestrator,
    ShellRunner runner,
    ILogger<TerminalRunEngine> log)
{
    public const string ShellRunAction = "shell.run";

    /// <summary>The actions this worker runs, as it registers them with the Orchestrator.</summary>
    public static readonly IReadOnlyList<string> ActionNames = [ShellRunAction, HttpStep.Get, HttpStep.Post];

    // One client for every http.get / http.post step of every run.
    private static readonly HttpClient Http = new() { Timeout = Timeout.InfiniteTimeSpan };

    /// <summary>A variable reference, or the stand-in a value holds while the others are expanded.</summary>
    private static readonly Regex BodyToken = new(@"\$\{([^}]+)\}|" + Open + "([0-9]+)" + Close);

    private static readonly HashSet<string> KnownParameters = new(StringComparer.OrdinalIgnoreCase)
    {
        "shell", "command", "commandRef", "args", "env", "workingDir", "timeoutMs", "okExitCodes", "storeAs",
    };

    /// <summary>The parameters that are shell text: a variable in them becomes a reference to an environment variable.</summary>
    private static readonly HashSet<string> ShellText = new(StringComparer.OrdinalIgnoreCase) { "command", "args", "env" };

    // Stand-ins used while the other ${...} references are expanded.
    private const char Open = '', Close = '';

    [GeneratedRegex(@"\$\{([^}]+)\}")]
    private static partial Regex VariablePattern();

    [GeneratedRegex(@"\$\{secret:([A-Za-z0-9_]+)\}", RegexOptions.IgnoreCase)]
    private static partial Regex WorkerSecretPattern();

    // PowerShell ends a single-quoted here-string at a line starting with ' or a typographic single quote, then @.
    [GeneratedRegex(@"(^|[\r\n])['\u2018\u2019\u201A\u201B]@")]
    private static partial Regex HereStringEndPattern();

    [GeneratedRegex("^[A-Za-z_][A-Za-z0-9_]*$")]
    private static partial Regex StoreAsPattern();

    [GeneratedRegex(@"([0-9]+)")]
    private static partial Regex StandIn();

    public async Task<RunOutcome> RunAsync(JobLease lease, CancellationToken ct)
    {
        var steps = new List<StepOutcome>();
        var outputs = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);

        // A key pair for this job only: the Orchestrator seals the variables for it.
        using var jobKey = JobKey.Create();

        // ── 1. Artifact ──────────────────────────────────────────────────────
        byte[] raw;
        try
        {
            raw = await orchestrator.GetArtifactAsync(lease, ct).ConfigureAwait(false);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            log.LogError(ex, "Run {RunId}: could not fetch artifact {Id}/{Version}.",
                lease.RunId, lease.ArtifactId, lease.ArtifactVersion);
            return new RunOutcome("Unknown", "TRANSPORT", "ArtifactFetchFailed", steps, outputs);
        }

        if (!string.IsNullOrEmpty(lease.ArtifactHash))
        {
            var computed = Convert.ToHexString(SHA256.HashData(raw));
            if (!computed.Equals(lease.ArtifactHash.Trim('"'), StringComparison.OrdinalIgnoreCase))
            {
                log.LogError("Run {RunId}: artifact hash mismatch.", lease.RunId);
                return new RunOutcome("Failed", "VALIDATION", "Artifact hash mismatch.", steps, outputs);
            }
        }

        // ── 2. Parse and check every step before anything runs ───────────────
        FlatScript script;
        List<(FlatStep Flat, string StepId, Dictionary<string, string?> Parameters)> plan;
        BlockPlan blocks;
        try
        {
            script = FlatScript.Parse(raw);
            if (!string.Equals(script.TargetRuntime, "terminal", StringComparison.OrdinalIgnoreCase))
                throw new ScriptValidationException(
                    $"Script targetRuntime is '{script.TargetRuntime}'; this worker only runs 'terminal' scripts.");
            if (script.Steps.Count == 0)
                throw new ScriptValidationException("Script has no steps.");

            plan = [];
            try
            {
                blocks = ControlFlow.Plan(script.Steps.Select(s => (s.StepNumber, s.Action ?? string.Empty)).ToList(),
                    i => HasCondition(script.Steps[i].Parameters));
            }
            catch (ControlFlowException ex)
            {
                throw new ScriptValidationException(ex.Message);
            }
            foreach (var flat in script.Steps)
            {
                var stepId = $"step.{flat.StepNumber}";
                var parameters = new Dictionary<string, string?>(flat.Parameters, StringComparer.OrdinalIgnoreCase);
                if (!ControlFlow.IsMarker(flat.Action)) CheckStep(stepId, flat.Action, parameters);
                plan.Add((flat, stepId, parameters));
            }
        }
        catch (ScriptValidationException ex)
        {
            log.LogError("Run {RunId}: script rejected: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "VALIDATION", ex.Message, steps, outputs);
        }
        catch (JsonException ex)
        {
            log.LogError(ex, "Run {RunId}: artifact is not valid JSON.", lease.RunId);
            return new RunOutcome("Failed", "VALIDATION", "Artifact is not valid JSON.", steps, outputs);
        }

        var vars = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        foreach (var (name, value) in lease.Params)
            vars["param." + name] = value;

        // ── 3. Variables the script reads ────────────────────────────────────
        var secrets = new RunSecrets();
        try
        {
            var envNames = RunSecrets.CollectNames(
                plan.Select(p => (p.StepId, (IReadOnlyDictionary<string, string?>)p.Parameters)), vars);
            if (envNames.Count > 0)
            {
                log.LogInformation("Run {RunId}: reading {Count} variable(s) [{Names}] from the Orchestrator.",
                    lease.RunId, envNames.Count, string.Join(", ", envNames));
                secrets.Load(await orchestrator.GetEnvAsync(lease, options.WorkerId, envNames, jobKey, ct).ConfigureAwait(false));
            }
            SecretMask.Set(secrets.MaskValues().Concat(WorkerSecretValues(plan.Select(p => p.Parameters))));
        }
        catch (ScriptValidationException ex)
        {
            log.LogError("Run {RunId}: script rejected: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "VALIDATION", ex.Message, steps, outputs);
        }
        catch (CredentialRefusedException ex)
        {
            log.LogError("Run {RunId}: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "POLICY_DENIED", ex.Message, steps, outputs);
        }
        catch (SealedReplyException ex)
        {
            log.LogError("Run {RunId}: variables refused: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "ENVIRONMENT", "Variables refused: " + ex.Message, steps, outputs);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            log.LogError(ex, "Run {RunId}: could not read variables.", lease.RunId);
            return new RunOutcome("Failed", "ENVIRONMENT", "Could not read variables from the Orchestrator.", steps, outputs);
        }

        log.LogInformation("Run {RunId}: script \"{Name}\" v{Version}: {Count} step(s).",
            lease.RunId, script.Name, script.Version, script.Steps.Count);

        // ── 4. Steps ─────────────────────────────────────────────────────────
        string terminal = "Succeeded";
        string? category = null;
        string? message = null;

        try
        {
            var flow = new FlowRunner(blocks, FlowVars.Over(vars, v => v));
            for (var position = 0; position < plan.Count; position++)
            {
                var (flat, stepId, parameters) = plan[position];
                ct.ThrowIfCancellationRequested();
                SeedBuiltIns(vars);
                // Inside a loop only the first passes are logged step by step; a failure always is.
                var detailed = flow.Detailed(position);

                if (ControlFlow.IsMarker(flat.Action))
                {
                    var markerWatch = Stopwatch.StartNew();
                    string Raw(string n) => parameters.TryGetValue(n, out var v) ? v ?? string.Empty : string.Empty;
                    try
                    {
                        var move = flow.Move(position, Raw, () =>
                        {
                            var view = vars.ToDictionary(kv => kv.Key, kv => (object?)kv.Value, StringComparer.OrdinalIgnoreCase);
                            return Condition.EvaluateAll(Raw, view);
                        });
                        if (detailed)
                            steps.Add(new StepOutcome(stepId, flat.Action.Trim().ToLowerInvariant(), true, markerWatch.ElapsedMilliseconds, null));
                        if (detailed || ControlFlow.Is(flat.Action, ControlFlow.EndWhile))
                            log.LogInformation("[{StepId}] {Log}", stepId, SecretMask.Apply(move.Log));
                        position = move.Next;
                        continue;
                    }
                    catch (ControlFlowException ex)
                    {
                        var detail = SecretMask.Apply(ex.Message);
                        steps.Add(new StepOutcome(stepId, flat.Action.Trim().ToLowerInvariant(), false, markerWatch.ElapsedMilliseconds, "VALIDATION: " + detail));
                        log.LogError("[{StepId}] FAILED VALIDATION: {Message}", stepId, detail);
                        if (flow.Caught(position, detail, out var why) is int caughtAt)
                        {
                            log.LogWarning("[{StepId}] {Why}", stepId, why);
                            position = caughtAt;
                            continue;
                        }
                        terminal = "Failed";
                        category = "VALIDATION";
                        message = $"{stepId} ({flat.Action}) failed: {detail}";
                        break;
                    }
                }
                var sw = Stopwatch.StartNew();
                if (detailed)
                    log.LogInformation("[{StepId}] {Action}  {Description}", stepId, flat.Action, flat.Description ?? string.Empty);

                string? error = null, errorCategory = null;
                Dictionary<string, string>? evidence = null;
                string? storeAs = null;
                try
                {
                  if (HttpStep.IsHttp(flat.Action))
                  {
                    var hp = PrepareHttp(stepId, flat.Action, parameters, vars, secrets, out var bodyError);
                    storeAs = Blank(hp.GetValueOrDefault("storeAs"));
                    if (bodyError is not null)
                    {
                        errorCategory = "VALIDATION";
                        error = "INVALID_JSON_BODY: " + bodyError;
                    }
                    else
                    {
                        var r = await HttpStep.RunAsync(Http, flat.Action, hp, ct).ConfigureAwait(false);
                        if (detailed) log.LogInformation("[{StepId}] {Action} {Url} -> {Status}", stepId, flat.Action.Trim().ToLowerInvariant(),
                            SecretMask.Apply(hp.GetValueOrDefault("url")), r.StatusCode == 0 ? "no reply" : r.StatusCode.ToString());
                        if (!r.Succeeded)
                        {
                            ct.ThrowIfCancellationRequested();
                            errorCategory = r.ErrorCategory switch { "TIMEOUT" => "TIMEOUT", "CONFIGURATION" => "VALIDATION", _ => "ENVIRONMENT" };
                            error = r.Error;
                        }
                        else
                        {
                            evidence = new Dictionary<string, string>(r.Outputs);
                            if (storeAs is not null && evidence.Values.Any(secrets.HoldsSecret))
                            {
                                errorCategory = "VALIDATION";
                                error = "CREDENTIAL_IN_OUTPUT: the step's output would hold a secret value, so it is not stored";
                            }
                        }
                    }
                  }
                  else
                  {
                    var shell = (parameters.GetValueOrDefault("shell") ?? Shells.PowerShell).Trim().ToLowerInvariant();
                    var env = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
                    var p = Prepare(stepId, shell, parameters, vars, secrets, env, out var usesRefs);
                    storeAs = Blank(p.GetValueOrDefault("storeAs"));

                    var request = BuildRequest(stepId, shell, p, env, usesRefs);
                    if (detailed) log.LogInformation("[{StepId}] {Shell} in {Dir}: {Command}", stepId, shell, request.WorkingDir,
                        request.ScriptPath is null ? request.Command : $"{request.ScriptPath} {request.ScriptArgs}".TrimEnd());

                    var result = await runner.RunAsync(request, ct).ConfigureAwait(false);
                    if (detailed) LogOutput(stepId, result);

                    if (result.TimedOut)
                    {
                        errorCategory = "TIMEOUT";
                        error = $"the command did not finish within {request.TimeoutMs} ms and was stopped";
                    }
                    else if (!OkExitCodes(p.GetValueOrDefault("okExitCodes")).Contains(result.ExitCode))
                    {
                        errorCategory = "ENVIRONMENT";
                        var first = FirstLine(result.Stderr);
                        error = $"exit code {result.ExitCode}" + (first.Length > 0 ? $": {first}" : "");
                    }
                    else
                    {
                        evidence = Outputs(result);
                        if (storeAs is not null && evidence.Values.Any(secrets.HoldsSecret))
                        {
                            errorCategory = "VALIDATION";
                            error = "CREDENTIAL_IN_OUTPUT: the step's output would hold a secret value, so it is not stored";
                        }
                    }
                  }
                }
                catch (ScriptValidationException ex)
                {
                    errorCategory = "VALIDATION";
                    error = ex.Message;
                }

                sw.Stop();
                if (detailed || error is not null)
                    steps.Add(new StepOutcome(stepId, flat.Action, error is null, sw.ElapsedMilliseconds,
                        error is null ? null : $"{errorCategory}: {error}"));

                if (error is not null)
                {
                    log.LogError("[{StepId}] FAILED {Category}: {Message}", stepId, errorCategory, error);
                    if (flow.Caught(position, SecretMask.Apply(error), out var why) is int caughtAt)
                    {
                        log.LogWarning("[{StepId}] {Why}", stepId, why);
                        position = caughtAt;
                        continue;
                    }
                    terminal = "Failed";
                    category = errorCategory;
                    message = $"{stepId} ({flat.Action}) failed: {error}";
                    break;
                }

                StoreEvidence(storeAs, evidence!, vars, outputs);
                if (detailed) log.LogInformation("[{StepId}] OK ({Ms} ms)", stepId, sw.ElapsedMilliseconds);
            }
        }
        catch (OperationCanceledException)
        {
            terminal = "Cancelled";
            category = "CANCELLED";
            message = "Run cancelled.";
            log.LogWarning("Run {RunId}: cancelled.", lease.RunId);
        }
        catch (Exception ex)
        {
            terminal = "Unknown";
            category = "INTERNAL";
            message = $"UnhandledHostException: {ex.Message}";
            log.LogError(ex, "Run {RunId}: unhandled error.", lease.RunId);
        }

        return new RunOutcome(terminal, category, message, steps, outputs);
    }

    // ── checking ─────────────────────────────────────────────────────────────

    /// <summary>Whether a step holds a condition, so a loop's while can be its way out.</summary>
    private static bool HasCondition(IReadOnlyDictionary<string, string?>? p) =>
        p is not null && ((p.TryGetValue("left", out var l) && !string.IsNullOrWhiteSpace(l)) ||
                          (p.TryGetValue("op", out var o) && !string.IsNullOrWhiteSpace(o)));

    /// <summary>Everything that can be checked before the run starts, so a mistake runs nothing.</summary>
    private void CheckStep(string stepId, string action, Dictionary<string, string?> p)
    {
        if (HttpStep.IsHttp(action))
        {
            if (HttpStep.Problem(action, p) is { } problem)
                throw new ScriptValidationException($"{stepId}: {problem}.");
            if (Blank(p.GetValueOrDefault("storeAs")) is { } httpStoreAs && !StoreAsPattern().IsMatch(httpStoreAs))
                throw new ScriptValidationException($"{stepId}: storeAs '{httpStoreAs}' must be letters, digits and _.");
            foreach (var (key, value) in p)
                if (value is not null && WorkerSecretPattern().IsMatch(value))
                    throw new ScriptValidationException($"{stepId}: a worker secret (${{secret:...}}) cannot be used in an http step; use a group variable (${{env:...}}).");
            return;
        }

        if (!string.Equals(action, ShellRunAction, StringComparison.OrdinalIgnoreCase))
            throw new ScriptValidationException(
                $"{stepId}: unknown action '{action}'; a terminal step uses '{ShellRunAction}', '{HttpStep.Get}' or '{HttpStep.Post}'.");

        foreach (var key in p.Keys)
            if (!KnownParameters.Contains(key))
                throw new ScriptValidationException($"{stepId}: unknown parameter '{key}'.");

        var shell = (p.GetValueOrDefault("shell") ?? Shells.PowerShell).Trim().ToLowerInvariant();
        CheckShell(stepId, shell);

        var command = Blank(p.GetValueOrDefault("command"));
        var commandRef = Blank(p.GetValueOrDefault("commandRef"));
        if ((command is null) == (commandRef is null))
            throw new ScriptValidationException($"{stepId}: give either 'command' or 'commandRef'.");
        if (command is not null && options.RegisteredOnly)
            throw new ScriptValidationException(
                $"{stepId}: this worker runs registered commands only; use 'commandRef' instead of 'command'.");
        if (commandRef is not null)
            Registered(stepId, shell, commandRef);

        if (Blank(p.GetValueOrDefault("timeoutMs")) is { } t && !t.Contains("${", StringComparison.Ordinal))
            TimeoutMs(stepId, t);
        if (Blank(p.GetValueOrDefault("okExitCodes")) is { } codes && !codes.Contains("${", StringComparison.Ordinal))
            OkExitCodes(codes, stepId);
        if (Blank(p.GetValueOrDefault("storeAs")) is { } storeAs && !StoreAsPattern().IsMatch(storeAs))
            throw new ScriptValidationException($"{stepId}: storeAs '{storeAs}' must be letters, digits and _.");
        if (Blank(p.GetValueOrDefault("workingDir")) is { } dir && !dir.Contains("${", StringComparison.Ordinal))
            WorkingDir(stepId, dir);

        foreach (var (key, value) in p)
        {
            if (value is null) continue;
            foreach (Match m in WorkerSecretPattern().Matches(value))
            {
                if (!ShellText.Contains(key))
                    throw new ScriptValidationException($"{stepId}: a secret can only be used in command, args or env, not in '{key}'.");
                if (Environment.GetEnvironmentVariable(WorkerSecretVariable(m.Groups[1].Value)) is null)
                    throw new ScriptValidationException(
                        $"{stepId}: secret '{m.Groups[1].Value}' is not set. Define environment variable {WorkerSecretVariable(m.Groups[1].Value)} on the worker.");
            }
        }
    }

    private void CheckShell(string stepId, string shell)
    {
        if (!Shells.All.Contains(shell))
            throw new ScriptValidationException($"{stepId}: unknown shell '{shell}'; use {string.Join(", ", Shells.All)}.");
        if (!options.ShellList.Contains(shell))
            throw new ScriptValidationException($"{stepId}: shell '{shell}' is not allowed on this worker.");
        if (Shells.Locate(shell) is null)
            throw new ScriptValidationException($"{stepId}: shell '{shell}' is not installed on this worker.");
    }

    private RegisteredCommand Registered(string stepId, string shell, string commandRef)
    {
        if (shell == Shells.Wsl)
            throw new ScriptValidationException($"{stepId}: registered commands do not run in wsl.");
        var all = RegisteredCommands.Load(options.CommandsFile);
        if (!all.TryGetValue(commandRef, out var c))
            throw new ScriptValidationException($"{stepId}: '{commandRef}' is not a registered command on this worker.");
        var allowed = c.Shells.Count == 0 ? [Shells.PowerShell] : c.Shells.Select(s => s.ToLowerInvariant()).ToList();
        if (!allowed.Contains(shell))
            throw new ScriptValidationException($"{stepId}: registered command '{commandRef}' may not run in '{shell}'.");
        RegisteredCommands.Verify(c);
        return c;
    }

    private int TimeoutMs(string stepId, string? text)
    {
        if (Blank(text) is not { } t) return options.StepTimeoutMs;
        if (!int.TryParse(t, out var ms) || ms <= 0)
            throw new ScriptValidationException($"{stepId}: timeoutMs must be a whole number of milliseconds above 0.");
        if (ms > options.MaxStepTimeoutMs)
            throw new ScriptValidationException($"{stepId}: timeoutMs {ms} is above this worker's limit of {options.MaxStepTimeoutMs}.");
        return ms;
    }

    private static HashSet<int> OkExitCodes(string? text, string stepId = "step")
    {
        if (Blank(text) is not { } t) return [0];
        var codes = new HashSet<int>();
        foreach (var part in t.Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries))
        {
            if (!int.TryParse(part, out var code))
                throw new ScriptValidationException($"{stepId}: okExitCodes must be whole numbers separated by commas, got '{t}'.");
            codes.Add(code);
        }
        return codes;
    }

    /// <summary>The folder a step runs in, which must exist and be inside the worker's working roots.</summary>
    private string WorkingDir(string stepId, string? text)
    {
        var roots = options.WorkingRootList;
        string dir;
        if (Blank(text) is { } t)
        {
            try { dir = Path.GetFullPath(Environment.ExpandEnvironmentVariables(t)); }
            catch (Exception ex) when (ex is ArgumentException or NotSupportedException or PathTooLongException)
            { throw new ScriptValidationException($"{stepId}: workingDir '{t}' is not a valid folder path."); }
            if (roots.Count > 0 && !roots.Any(r => IsInside(dir, r)))
                throw new ScriptValidationException($"{stepId}: workingDir '{dir}' is outside the folders this worker allows.");
        }
        else
        {
            dir = roots.Count > 0 ? roots[0] : Path.Combine(AppContext.BaseDirectory, "work");
            Directory.CreateDirectory(dir);
        }
        if (!Directory.Exists(dir))
            throw new ScriptValidationException($"{stepId}: workingDir '{dir}' does not exist.");
        return dir;
    }

    private static bool IsInside(string dir, string root)
    {
        var r = root.TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar);
        return dir.Equals(r, StringComparison.OrdinalIgnoreCase) ||
               dir.StartsWith(r + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase);
    }

    // ── preparing a step ─────────────────────────────────────────────────────

    /// <summary>
    /// The step's parameters with every <c>${...}</c> filled in. In command, args and env a
    /// variable <c>${env:NAME}</c> becomes the shell's own reference to the environment variable
    /// NAME, which the command's process is given, so its value never appears in the command text.
    /// Elsewhere a plain variable is written in as text and a secret one is refused.
    /// </summary>
    private static Dictionary<string, string?> Prepare(
        string stepId, string shell, Dictionary<string, string?> parameters, Dictionary<string, string> vars,
        RunSecrets secrets, Dictionary<string, string> env, out bool usesRefs)
    {
        var standIns = new List<string>();
        var refs = false;
        string Hold(string text)
        {
            standIns.Add(text);
            return $"{Open}{standIns.Count - 1}{Close}";
        }

        var result = new Dictionary<string, string?>(StringComparer.OrdinalIgnoreCase);
        foreach (var (key, value) in parameters)
        {
            if (value is null || !value.Contains("${", StringComparison.Ordinal))
            {
                result[key] = value;
                continue;
            }

            var shellText = ShellText.Contains(key);
            var v = RunSecrets.ReplaceRefs(value, vars, name =>
            {
                if (!secrets.Values.TryGetValue(name, out var e))
                    throw new ScriptValidationException($"{stepId}: variable '{name}' was not given to this run.");
                if (shellText)
                {
                    env[name] = e.Value;
                    refs = true;
                    return Hold(Shells.Reference(shell, name));
                }
                if (e.Secret)
                    throw new ScriptValidationException(
                        $"{stepId}: secret variable '{name}' can only be used in command, args or env, not in '{key}'.");
                return Hold(e.Value);
            });

            if (shellText)
                v = WorkerSecretPattern().Replace(v, m =>
                {
                    refs = true;
                    return Hold(Shells.Reference(shell, WorkerSecretVariable(m.Groups[1].Value)));
                });

            var powerShellCode = shell is not ("cmd" or "wsl") && !key.Equals("env", StringComparison.OrdinalIgnoreCase) && shellText;
            v = VariablePattern().Replace(v, m =>
            {
                if (!vars.TryGetValue(m.Groups[1].Value, out var val)) return m.Value;
                if (powerShellCode && HereStringEndPattern().IsMatch(val))
                    throw new ScriptValidationException(
                        $"{stepId}: the value of '${{{m.Groups[1].Value}}}' has a line that starts with a quote and '@', which would end a PowerShell here-string and run the rest as commands. The command was not run.");
                return val;
            });
            result[key] = StandIn().Replace(v, m => standIns[int.Parse(m.Groups[1].Value)]);
        }

        usesRefs = refs;
        return result;
    }

    /// <summary>
    /// The parameters of an http step with every variable put in. A group variable, plain or
    /// secret, may be used (it goes into the request, never a command line). In a JSON body a
    /// value inside a JSON string is escaped; <paramref name="bodyError"/> says when the body is
    /// not valid JSON afterwards.
    /// </summary>
    private static Dictionary<string, string?> PrepareHttp(
        string stepId, string action, Dictionary<string, string?> parameters, Dictionary<string, string> vars,
        RunSecrets secrets, out string? bodyError)
    {
        var standIns = new List<string>();
        var held = new Dictionary<string, string?>(StringComparer.OrdinalIgnoreCase);
        foreach (var (key, value) in parameters)
        {
            if (value is null || !value.Contains("${", StringComparison.Ordinal)) { held[key] = value; continue; }
            held[key] = RunSecrets.ReplaceRefs(value, vars, name =>
            {
                if (!secrets.Values.TryGetValue(name, out var e))
                    throw new ScriptValidationException($"{stepId}: variable '{name}' was not given to this run.");
                standIns.Add(e.Value);
                return $"{Open}{standIns.Count - 1}{Close}";
            });
        }

        var result = new Dictionary<string, string?>(StringComparer.OrdinalIgnoreCase);
        foreach (var (key, v) in held)
        {
            if (v is null) { result[key] = null; continue; }
            var x = VariablePattern().Replace(v, m => vars.TryGetValue(m.Groups[1].Value, out var val) ? val : m.Value);
            result[key] = StandIn().Replace(x, m => standIns[int.Parse(m.Groups[1].Value)]);
        }

        bodyError = null;
        if (HttpStep.IsPost(action) && JsonBody.IsJson(result.GetValueOrDefault("contentType")) &&
            held.GetValueOrDefault("body") is { } template)
        {
            var body = JsonBody.Expand(template, BodyToken, m => m.Groups[2].Success
                ? standIns[int.Parse(m.Groups[2].Value)]
                : vars.TryGetValue(m.Groups[1].Value, out var val) ? val : null);
            result["body"] = body;
            try { JsonBody.Check(body); }
            catch (JsonBodyException ex) { bodyError = ex.Message; }
        }
        return result;
    }

    private ShellRequest BuildRequest(
        string stepId, string shell, Dictionary<string, string?> p, Dictionary<string, string> env, bool usesRefs)
    {
        CheckShell(stepId, shell);
        var timeout = TimeoutMs(stepId, p.GetValueOrDefault("timeoutMs"));
        OkExitCodes(p.GetValueOrDefault("okExitCodes"), stepId);
        var dir = WorkingDir(stepId, p.GetValueOrDefault("workingDir"));
        var args = Blank(p.GetValueOrDefault("args"));

        if (Blank(p.GetValueOrDefault("commandRef")) is { } commandRef)
        {
            var c = Registered(stepId, shell, commandRef); // checked again: the file may have changed since the run started
            return new ShellRequest(shell, null, dir, env, timeout, options.MaxOutputChars, c.Path, args, usesRefs);
        }

        var command = p.GetValueOrDefault("command")!;
        if (args is not null) command += " " + args;
        return new ShellRequest(shell, command, dir, env, timeout, options.MaxOutputChars, DelayedExpansion: usesRefs);
    }

    private static string WorkerSecretVariable(string name) => "TRACTO_SECRET_" + name.ToUpperInvariant();

    /// <summary>The values of the worker's own <c>${secret:NAME}</c> variables the script uses, to be masked.</summary>
    private static IEnumerable<string> WorkerSecretValues(IEnumerable<Dictionary<string, string?>> steps)
    {
        foreach (var p in steps)
        foreach (var value in p.Values)
        {
            if (value is null) continue;
            foreach (Match m in WorkerSecretPattern().Matches(value))
                if (Environment.GetEnvironmentVariable(WorkerSecretVariable(m.Groups[1].Value)) is { Length: > 0 } s)
                    yield return s;
        }
    }

    // ── results ──────────────────────────────────────────────────────────────

    private void LogOutput(string stepId, ShellResult r)
    {
        const int show = 2000;
        if (r.Stdout.Length > 0)
            log.LogInformation("[{StepId}] stdout: {Text}", stepId, Shorten(r.Stdout, show));
        if (r.Stderr.Length > 0)
            log.LogWarning("[{StepId}] stderr: {Text}", stepId, Shorten(r.Stderr, show));
        if (r.Truncated)
            log.LogWarning("[{StepId}] output was longer than {Max} characters and was cut.", stepId, options.MaxOutputChars);
        if (!r.TimedOut)
            log.LogInformation("[{StepId}] exit code {Code}", stepId, r.ExitCode);
    }

    private static string Shorten(string text, int max)
    {
        text = text.TrimEnd();
        return text.Length <= max ? text : text[..max] + " …";
    }

    private static Dictionary<string, string> Outputs(ShellResult r)
    {
        var lines = r.Stdout.Split('\n').Select(l => l.TrimEnd('\r')).ToList();
        while (lines.Count > 0 && lines[^1].Length == 0) lines.RemoveAt(lines.Count - 1);
        return new Dictionary<string, string>
        {
            ["value"]     = r.Stdout.Trim(),
            ["exitCode"]  = r.ExitCode.ToString(),
            ["stdout"]    = r.Stdout,
            ["stderr"]    = r.Stderr,
            ["firstLine"] = FirstLine(r.Stdout),
            ["lineCount"] = lines.Count.ToString(),
        };
    }

    private static string FirstLine(string text) =>
        text.Split('\n').Select(l => l.Trim()).FirstOrDefault(l => l.Length > 0) ?? "";

    private static string? Blank(string? s) => string.IsNullOrWhiteSpace(s) ? null : s.Trim();

    private static void SeedBuiltIns(Dictionary<string, string> vars)
    {
        var now = DateTimeOffset.Now;
        vars["now.iso"]   = now.ToUniversalTime().ToString("o");
        vars["now.local"] = now.ToString("yyyy-MM-dd HH:mm:ss");
        vars["now.date"]  = now.ToString("yyyy-MM-dd");
        vars["now.time"]  = now.ToString("HH:mm:ss");
        vars["now.stamp"] = now.ToString("yyyyMMdd-HHmmss");
    }

    private static void StoreEvidence(
        string? storeAs, Dictionary<string, string> evidence,
        Dictionary<string, string> vars, Dictionary<string, string> outputs)
    {
        foreach (var (k, text) in evidence)
        {
            var name = storeAs is null ? k : $"{storeAs}.{k}";
            vars[name] = text;
            if (storeAs is null) continue;

            outputs[name] = text;
            // The main value is also reachable by the plain storeAs name: ${files} and,
            // in the next segment, ${param.files}.
            if (k == "value")
            {
                vars[storeAs] = text;
                outputs[storeAs] = text;
            }
        }
    }

    public static string BuildResultPayload(RunOutcome outcome)
    {
        var payload = new
        {
            steps   = outcome.Steps.Select(s => new { s.StepId, s.Action, ok = s.Succeeded, ms = s.DurationMs, s.Error }),
            outputs = outcome.Outputs
        };
        return JsonSerializer.Serialize(payload, new JsonSerializerOptions(JsonSerializerDefaults.Web));
    }
}
