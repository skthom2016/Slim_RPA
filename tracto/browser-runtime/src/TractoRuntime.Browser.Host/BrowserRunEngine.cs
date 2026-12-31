using System.Diagnostics;
using Tracto.Flow;
using Tracto.Http;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.Extensions.Logging;
using Microsoft.Playwright;
using TractoRuntime.Browser.Actions;
using TractoRuntime.Browser.Assertion;
using TractoRuntime.Browser.Context;
using TractoRuntime.Browser.Contracts;
using TractoRuntime.Browser.Extraction;
using TractoRuntime.Browser.Failure;
using TractoRuntime.Browser.FileTransfer;
using TractoRuntime.Browser.Locators;
using TractoRuntime.Browser.Session;

namespace TractoRuntime.Browser.Host;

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
/// Runs one leased job: fetches the artifact, validates and translates the flat script,
/// opens an isolated browser context, executes the steps in order and closes the browser.
/// </summary>
public sealed partial class BrowserRunEngine(
    BrowserHostOptions options,
    IPlaywright playwright,
    OrchestratorClient orchestrator,
    ILoggerFactory loggerFactory)
{
    private readonly ILogger _log = loggerFactory.CreateLogger<BrowserRunEngine>();

    [GeneratedRegex(@"\$\{([^}]+)\}")]
    private static partial Regex VariablePattern();

    /// <summary>A variable reference, or the stand-in a variable value holds while the others are expanded.</summary>
    [GeneratedRegex("\\$\\{([^}]+)\\}|\uE000([0-9]+)\uE001")]
    private static partial Regex BodyToken();

    // One client for every http.get / http.post step of every run.
    private static readonly HttpClient Http = new() { Timeout = Timeout.InfiniteTimeSpan };

    public async Task<RunOutcome> RunAsync(JobLease lease, CancellationToken ct)
    {
        var steps = new List<StepOutcome>();
        var outputs = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);

        // A new key pair for this job only: the Orchestrator seals the variables for it. It is
        // dropped when the job ends, so the next job (a child job too) makes its own.
        using var jobKey = JobKey.Create();

        // ── 1. Artifact ──────────────────────────────────────────────────────
        byte[] raw;
        try
        {
            raw = await orchestrator.GetArtifactAsync(lease, ct).ConfigureAwait(false);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            _log.LogError(ex, "Run {RunId}: could not fetch artifact {Id}/{Version}.",
                lease.RunId, lease.ArtifactId, lease.ArtifactVersion);
            return new RunOutcome("Unknown", "TRANSPORT", "ArtifactFetchFailed", steps, outputs);
        }

        if (!string.IsNullOrEmpty(lease.ArtifactHash))
        {
            var computed = Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant();
            if (!computed.Equals(lease.ArtifactHash.Trim('"'), StringComparison.OrdinalIgnoreCase))
            {
                _log.LogError("Run {RunId}: artifact hash mismatch.", lease.RunId);
                return new RunOutcome("Failed", "VALIDATION", "Artifact hash mismatch.", steps, outputs);
            }
        }

        // ── 2. Parse and validate before any browser side effect ─────────────
        FlatScript script;
        List<(FlatStep Flat, string StepId)> plan;
        BlockPlan blocks;
        try
        {
            script = FlatScript.Parse(raw);

            if (!string.Equals(script.TargetRuntime, "browser", StringComparison.OrdinalIgnoreCase))
                throw new ScriptValidationException(
                    $"Script targetRuntime is '{script.TargetRuntime}'; this worker only runs 'browser' scripts.");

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
                if (ControlFlow.IsMarker(flat.Action)) { plan.Add((flat, stepId)); continue; }
                StepTranslator.Translate(stepId, flat.Action, flat.Parameters, options.AllowCss, DownloadFolder);
                ResolveSecrets(stepId, flat.Parameters, validateOnly: true);
                plan.Add((flat, stepId));
            }
        }
        catch (ScriptValidationException ex)
        {
            _log.LogError("Run {RunId}: script rejected — {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "VALIDATION", ex.Message, steps, outputs);
        }
        catch (JsonException ex)
        {
            _log.LogError(ex, "Run {RunId}: artifact is not valid JSON.", lease.RunId);
            return new RunOutcome("Failed", "VALIDATION", "Artifact is not valid JSON.", steps, outputs);
        }

        // ── 2b. Variables the script reads ────────────────────
        // Fetched before the browser opens, so a refused or missing one fails the run at once and
        // names the variable. They live in memory for this run only.
        var secrets = new RunSecrets();
        try
        {
            var paramVars = lease.Params.ToDictionary(p => "param." + p.Key, p => p.Value, StringComparer.OrdinalIgnoreCase);
            var envNames = RunSecrets.CollectNames(
                plan.Select(p => (p.StepId, (IReadOnlyDictionary<string, string?>)p.Flat.Parameters)), paramVars);
            if (envNames.Count > 0)
            {
                _log.LogInformation("Run {RunId}: reading {Count} variable(s) [{Names}] from the Orchestrator.",
                    lease.RunId, envNames.Count, string.Join(", ", envNames));
                secrets.Load(await orchestrator.GetEnvAsync(lease, options.WorkerId, envNames, jobKey, ct).ConfigureAwait(false));
                SecretMask.Set(secrets.MaskValues());
            }
        }
        catch (ScriptValidationException ex)
        {
            _log.LogError("Run {RunId}: script rejected — {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "VALIDATION", ex.Message, steps, outputs);
        }
        catch (CredentialRefusedException ex)
        {
            _log.LogError("Run {RunId}: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "POLICY_DENIED", ex.Message, steps, outputs);
        }
        catch (SealedReplyException ex)
        {
            _log.LogError("Run {RunId}: variables refused: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "ENVIRONMENT", "Variables refused: " + ex.Message, steps, outputs);
        }
        catch (Exception ex) when (ex is not OperationCanceledException)
        {
            _log.LogError(ex, "Run {RunId}: could not read variables.", lease.RunId);
            return new RunOutcome("Failed", "ENVIRONMENT", "Could not read variables from the Orchestrator.", steps, outputs);
        }

        // The script may set its own mode; otherwise the host's own setting applies. How long
        // the browser stays open after the last step is always the host's PauseAfterRunMs —
        // that is a background viewing convenience, not something a script declares.
        var mode = script.Mode ?? options.BrowserMode;

        // A profile makes the run reuse a folder of cookies, so sites stay signed in. Without
        // one the run gets a throwaway browser with nothing signed in.
        var profile = script.Profile ?? (string.IsNullOrWhiteSpace(options.Profile) ? null : options.Profile.Trim());

        _log.LogInformation("Run {RunId}: script \"{Name}\" v{Version} — {Count} step(s), mode={Mode} ({ModeSource}), channel={Channel}, profile={Profile}",
            lease.RunId, script.Name, script.Version, script.Steps.Count, mode,
            script.Mode is null ? "host setting" : "set by the script",
            string.IsNullOrEmpty(options.Channel) ? "bundled-chromium" : options.Channel,
            profile ?? "none (fresh browser)");

        // ── 3. Browser ───────────────────────────────────────────────────────
        var contextOptions = new BrowserContextManagerOptions
        {
            ViewportWidth  = options.ViewportWidth,
            ViewportHeight = options.ViewportHeight
        };

        IBrowserContextManager contexts;
        try
        {
            contexts = profile is null
                ? new BrowserContextManager(
                    new PlaywrightBrowserFactory(playwright, options.Channel),
                    contextOptions,
                    new SessionStore(
                        Path.Combine(AppContext.BaseDirectory, "sessions"),
                        loggerFactory.CreateLogger<SessionStore>()),
                    loggerFactory.CreateLogger<BrowserContextManager>())
                : new PersistentProfileContextManager(
                    playwright,
                    profile,
                    BrowserProfile.ResolveDirectory(options.ProfileRoot, profile),
                    contextOptions,
                    options.Channel,
                    loggerFactory.CreateLogger<PersistentProfileContextManager>());
        }
        catch (ScriptValidationException ex)
        {
            _log.LogError("Run {RunId}: {Message}", lease.RunId, ex.Message);
            return new RunOutcome("Failed", "VALIDATION", ex.Message, steps, outputs);
        }

        await using var contextScope = contexts;

        var resolver   = new WaitingSelectorStrategy(
            new LocatorResolver(), options.LocatorWaitMs, loggerFactory.CreateLogger<WaitingSelectorStrategy>());
        var classifier = new FailureClassifier(loggerFactory.CreateLogger<FailureClassifier>());
        // Downloads and uploads are allowed only inside the host's file roots.
        var fileRoots = options.FileRootList;
        var filePolicy = new FileTransferPolicy(
            new FileTransferPolicyOptions { ApprovedDownloadRoots = fileRoots, ApprovedUploadRoots = fileRoots },
            loggerFactory.CreateLogger<FileTransferPolicy>());
        var executor   = new ActionExecutor(
            resolver,
            classifier,
            loggerFactory.CreateLogger<ActionExecutor>(),
            fileDownloadHandler:  new FileDownloadHandler(filePolicy, resolver, loggerFactory.CreateLogger<FileDownloadHandler>()),
            fileUploadHandler:    new FileUploadHandler(filePolicy, resolver, loggerFactory.CreateLogger<FileUploadHandler>()),
            domAssertionService:  new DomAssertionService(resolver, loggerFactory.CreateLogger<DomAssertionService>()),
            domExtractionService: new DomExtractionService(resolver, loggerFactory.CreateLogger<DomExtractionService>()));

        var vars = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        foreach (var (name, value) in lease.Params)
            vars["param." + name] = value;
        if (lease.Params.Count > 0)
            _log.LogInformation("Run {RunId}: {Count} param(s): {Names}", lease.RunId, lease.Params.Count,
                string.Join(", ", lease.Params.Keys));

        var listStrategy = new SelectorStrategy(loggerFactory.CreateLogger<SelectorStrategy>());

        IPage page;
        try
        {
            var context = await contexts.AcquireContextAsync(lease.RunId, mode, ct).ConfigureAwait(false);
            // A profile's browser opens with a blank page already; a fresh context has none.
            page = context.Pages.Count > 0
                ? context.Pages[0]
                : await context.NewPageAsync().ConfigureAwait(false);
        }
        catch (OperationCanceledException) when (ct.IsCancellationRequested)
        {
            return new RunOutcome("Cancelled", "CANCELLED", "Cancelled before the browser opened.", steps, outputs);
        }
        catch (Exception ex)
        {
            _log.LogError(ex, "Run {RunId}: browser could not be launched.", lease.RunId);
            return new RunOutcome("Failed", "ENVIRONMENT", $"Browser launch failed: {ex.Message}", steps, outputs);
        }

        // ── 4. Steps ─────────────────────────────────────────────────────────
        string terminal = "Succeeded";
        string? category = null;
        string? message = null;

        try
        {
            var flow = new FlowRunner(blocks, FlowVars.Over(vars, v => v));
            for (var position = 0; position < plan.Count; position++)
            {
                var (flat, stepId) = plan[position];
                ct.ThrowIfCancellationRequested();
                SeedBuiltIns(vars);
                // Inside a loop only the first passes are logged step by step; a failure always is.
                var detailed = flow.Detailed(position);

                if (ControlFlow.IsMarker(flat.Action))
                {
                    var markerWatch = Stopwatch.StartNew();
                    var move = RunMarker(flat, stepId, position, flow, vars, detailed, out var markerError);
                    if (detailed || markerError is not null)
                        steps.Add(new StepOutcome(stepId, flat.Action.Trim().ToLowerInvariant(), markerError is null, markerWatch.ElapsedMilliseconds, markerError));
                    if (markerError is not null)
                    {
                        _log.LogError("[{StepId}] FAILED VALIDATION: {Message}", stepId, markerError);
                        if (flow.Caught(position, markerError, out var why) is int caughtAt)
                        {
                            _log.LogWarning("[{StepId}] {Why}", stepId, why);
                            position = caughtAt;
                            continue;
                        }
                        terminal = "Failed";
                        category = "VALIDATION";
                        message  = $"{stepId} ({flat.Action}) failed: {markerError}";
                        break;
                    }
                    position = move;
                    continue;
                }

                // Variable references become stand-ins first, so that expanding the
                // other variables (and ${secret:...}) never touches the real values.
                var secretValues = new List<string>();
                Dictionary<string, string?> expanded;
                string? bodyError = null;
                TranslatedStep translated;
                try
                {
                    var forExpansion = secrets.IsEmpty ? flat.Parameters : secrets.Protect(flat.Parameters, vars, secretValues);
                    expanded = ExpandVariables(forExpansion, vars);
                    if (HttpStep.IsPost(flat.Action) && JsonBody.IsJson(expanded.GetValueOrDefault("contentType")) &&
                        forExpansion.GetValueOrDefault("body") is { } bodyTemplate)
                        bodyError = JsonSafeBody(bodyTemplate, vars, secretValues, expanded);
                    ResolveSecrets(stepId, expanded, validateOnly: false);
                    RunSecrets.Reveal(expanded, secretValues);
                    translated = StepTranslator.Translate(stepId, flat.Action, expanded, options.AllowCss, DownloadFolder);
                }
                catch (ScriptValidationException ex)
                {
                    // A step can be invalid only once its variables are filled in (an empty value,
                    // say). It fails like any other step, so onError and finally still apply.
                    var error = SecretMask.Apply(ex.Message);
                    steps.Add(new StepOutcome(stepId, flat.Action, false, 0, "VALIDATION: " + error));
                    _log.LogError("[{StepId}] FAILED VALIDATION: {Message}", stepId, error);
                    await CaptureFailureEvidenceAsync(page, lease.RunId, stepId).ConfigureAwait(false);
                    if (flow.Caught(position, error, out var why) is int caughtAt)
                    {
                        _log.LogWarning("[{StepId}] {Why}", stepId, why);
                        position = caughtAt;
                        continue;
                    }
                    terminal = "Failed";
                    category = "VALIDATION";
                    message  = $"{stepId} ({flat.Action}) failed: {error}";
                    break;
                }
                var sw = Stopwatch.StartNew();

                if (detailed)
                    _log.LogInformation("[{StepId}] {Action}  {Description}",
                        stepId, translated.Action, flat.Description ?? string.Empty);

                ActionResult result;
                if (bodyError is not null)
                {
                    result = new ActionResult
                    {
                        Succeeded = false, ErrorCategory = ErrorCategory.VALIDATION, DetailCode = "INVALID_JSON_BODY",
                        ErrorMessage = SecretMask.Apply(bodyError)
                    };
                }
                else if (HttpStep.IsHttp(translated.Action))
                {
                    result = await HttpAsync(stepId, translated.Action, expanded, ct).ConfigureAwait(false);
                }
                else if (translated.DelayMs is { } ms)
                {
                    await Task.Delay(ms, ct).ConfigureAwait(false);
                    result = new ActionResult { Succeeded = true };
                }
                else if (translated.Action == StepTranslator.ExistsAction)
                {
                    result = await ExistsAsync(page, translated, listStrategy, ct).ConfigureAwait(false);
                }
                else if (translated.Action == StepTranslator.GetTextsAction)
                {
                    result = await GetTextsAsync(page, translated, listStrategy, ct).ConfigureAwait(false);
                }
                else
                {
                    result = await executor.ExecuteAsync(page, translated.Browser!, ct).ConfigureAwait(false);
                }

                sw.Stop();

                // A password or one-time code must not become an output of the run.
                if (result.Succeeded && translated.StoreAs is not null && !secrets.IsEmpty &&
                    FileOutputs(translated.Action, result.Evidence).Values.Any(v => secrets.HoldsSecret(v?.ToString())))
                {
                    result = new ActionResult
                    {
                        Succeeded = false, ErrorCategory = ErrorCategory.VALIDATION, DetailCode = "CREDENTIAL_IN_OUTPUT",
                        ErrorMessage = "the step's output would hold a secret value, so it is not stored"
                    };
                }

                if (!result.Succeeded && ct.IsCancellationRequested)
                    throw new OperationCanceledException(ct);

                if (detailed || !result.Succeeded)
                    steps.Add(new StepOutcome(stepId, translated.Action, result.Succeeded, sw.ElapsedMilliseconds,
                        result.Succeeded ? null : $"{result.ErrorCategory}/{result.DetailCode}: {result.ErrorMessage}"));

                if (!result.Succeeded)
                {
                    _log.LogError("[{StepId}] FAILED {Category} {Detail}: {Message}",
                        stepId, result.ErrorCategory, result.DetailCode, result.ErrorMessage);
                    await CaptureFailureEvidenceAsync(page, lease.RunId, stepId).ConfigureAwait(false);
                    if (flow.Caught(position, SecretMask.Apply(result.ErrorMessage ?? result.DetailCode ?? "failed"), out var why) is int caughtAt)
                    {
                        _log.LogWarning("[{StepId}] {Why}", stepId, why);
                        position = caughtAt;
                        continue;
                    }
                    terminal = "Failed";
                    category = result.ErrorCategory?.ToString() ?? "INTERNAL";
                    message  = $"{stepId} ({translated.Action}) failed: {result.ErrorMessage} [{result.DetailCode}]";
                    break;
                }

                StoreEvidence(translated.StoreAs, FileOutputs(translated.Action, result.Evidence), vars, outputs);
                if (detailed) _log.LogInformation("[{StepId}] OK ({Ms} ms)", stepId, sw.ElapsedMilliseconds);
            }
        }
        catch (OperationCanceledException)
        {
            terminal = "Cancelled";
            category = "CANCELLED";
            message  = "Run cancelled.";
            _log.LogWarning("Run {RunId}: cancelled.", lease.RunId);
        }
        catch (Exception ex)
        {
            terminal = "Unknown";
            category = "INTERNAL";
            message  = $"UnhandledHostException: {ex.Message}";
            _log.LogError(ex, "Run {RunId}: unhandled error.", lease.RunId);
        }

        // ── 5. Close ─────────────────────────────────────────────────────────
        if (mode == BrowserMode.Headed && options.PauseAfterRunMs > 0 && terminal != "Cancelled")
        {
            _log.LogInformation("Run {RunId}: leaving the browser open for {Ms} ms before it closes.",
                lease.RunId, options.PauseAfterRunMs);
            try { await Task.Delay(options.PauseAfterRunMs, CancellationToken.None).ConfigureAwait(false); }
            catch (Exception) { /* nothing to recover */ }
        }

        try
        {
            await contexts.ReleaseContextAsync(lease.RunId, CancellationToken.None).ConfigureAwait(false);
        }
        catch (Exception ex)
        {
            _log.LogWarning(ex, "Run {RunId}: context release reported an error.", lease.RunId);
        }

        return new RunOutcome(terminal, category, message, steps, outputs);
    }

    // ── helpers ──────────────────────────────────────────────────────────────

    /// <summary>
    /// Puts the values into a JSON body so a quote or backslash in a value cannot break it, and
    /// writes the result into <paramref name="expanded"/>. Returns the problem when the body is
    /// not valid JSON afterwards, else null.
    /// </summary>
    public static string? JsonSafeBody(
        string template, IReadOnlyDictionary<string, string> vars, IReadOnlyList<string> secretValues,
        Dictionary<string, string?> expanded)
    {
        var body = JsonBody.Expand(template, BodyToken(), m =>
        {
            if (m.Groups[2].Success) return secretValues[int.Parse(m.Groups[2].Value)];
            var name = m.Groups[1].Value;
            if (name.StartsWith("secret:", StringComparison.OrdinalIgnoreCase))
                return System.Environment.GetEnvironmentVariable("TRACTO_SECRET_" + name["secret:".Length..].ToUpperInvariant());
            return vars.TryGetValue(name, out var v) ? v : null;
        });
        expanded["body"] = body;
        try { JsonBody.Check(body); return null; }
        catch (JsonBodyException ex) { return ex.Message; }
    }

    /// <summary><c>http.get</c> / <c>http.post</c>: calls the API and hands back its reply as the step's evidence.</summary>
    private async Task<ActionResult> HttpAsync(
        string stepId, string action, IReadOnlyDictionary<string, string?> p, CancellationToken ct)
    {
        var r = await HttpStep.RunAsync(Http, action, p, ct).ConfigureAwait(false);
        _log.LogInformation("[{StepId}] {Action} {Url} -> {Status}", stepId, action,
            SecretMask.Apply(p.GetValueOrDefault("url")), r.StatusCode == 0 ? "no reply" : r.StatusCode.ToString());
        var evidence = r.Outputs.ToDictionary(kv => kv.Key, kv => (object?)kv.Value);
        if (r.Succeeded) return new ActionResult { Succeeded = true, Evidence = evidence };
        if (ct.IsCancellationRequested) throw new OperationCanceledException(ct);
        return new ActionResult
        {
            Succeeded = false,
            ErrorCategory = r.ErrorCategory switch
            {
                "TIMEOUT" => ErrorCategory.TIMEOUT,
                "CONFIGURATION" => ErrorCategory.VALIDATION,
                _ => ErrorCategory.ENVIRONMENT,
            },
            DetailCode = r.StatusCode > 0 ? "HTTP_" + r.StatusCode : "HTTP_ERROR",
            ErrorMessage = SecretMask.Apply(r.Error),
            Evidence = evidence,
        };
    }

    /// <summary>
    /// Runs an if / elseif / else / endif marker and returns the position the loop continues
    /// from (it then moves one on). A condition that cannot be checked sets <paramref name="error"/>.
    /// </summary>
    private int RunMarker(FlatStep step, string stepId, int position, FlowRunner flow,
        Dictionary<string, string> vars, bool detailed, out string? error)
    {
        error = null;
        var p = step.Parameters;
        string Raw(string n) => p.TryGetValue(n, out var v) ? v ?? string.Empty : string.Empty;
        try
        {
            var move = flow.Move(position, Raw, () =>
            {
                var view = vars.ToDictionary(kv => kv.Key, kv => (object?)kv.Value, StringComparer.OrdinalIgnoreCase);
                return Condition.EvaluateAll(Raw, view);
            });
            // A loop's pass line (endwhile) is always logged, so later passes show one line each.
            if (detailed || ControlFlow.Is(step.Action, ControlFlow.EndWhile))
                _log.LogInformation("[{StepId}] {Log}", stepId, SecretMask.Apply(move.Log));
            return move.Next;
        }
        catch (ControlFlowException ex)
        {
            error = SecretMask.Apply(ex.Message);
            return position;
        }
    }

    /// <summary>Whether a step holds a condition, so a loop's while can be its way out.</summary>
    private static bool HasCondition(IReadOnlyDictionary<string, string?>? p) =>
        p is not null && ((p.TryGetValue("left", out var l) && !string.IsNullOrWhiteSpace(l)) ||
                          (p.TryGetValue("op", out var o) && !string.IsNullOrWhiteSpace(o)));

    /// <summary>
    /// <c>exists</c>: whether the target is on the page and visible, looking for up to
    /// <c>waitMs</c>. Outputs <c>found</c> (true/false) and <c>count</c>; never fails because the
    /// target is missing, so an <c>if</c> can act on the answer.
    /// </summary>
    public static async Task<ActionResult> ExistsAsync(
        IPage page, TranslatedStep step, SelectorStrategy strategy, CancellationToken ct)
    {
        var deadline = DateTime.UtcNow + (step.Timeout ?? TimeSpan.Zero);
        var visible = 0;
        while (true)
        {
            // A missing element is a count of 0, not an error; anything Playwright does throw (a
            // selector it cannot parse, a closed page) fails the step instead of reading as "not found".
            var locator = await strategy.ResolveAsync(page, step.ListSelector!, ct).ConfigureAwait(false);
            var count = await locator.CountAsync().ConfigureAwait(false);
            visible = 0;
            for (var i = 0; i < Math.Min(count, 50); i++)
                if (await locator.Nth(i).IsVisibleAsync().ConfigureAwait(false)) visible++;
            if (visible > 0 || DateTime.UtcNow >= deadline) break;
            await Task.Delay(200, ct).ConfigureAwait(false);
        }
        return new ActionResult
        {
            Succeeded = true,
            Evidence = new Dictionary<string, object?>
            {
                ["value"] = visible > 0 ? "true" : "false",
                ["found"] = visible > 0 ? "true" : "false",
                ["count"] = visible.ToString(System.Globalization.CultureInfo.InvariantCulture)
            }
        };
    }


    /// <summary>Where <c>download</c> saves when a step names no folder: the first file root.</summary>
    private string? DownloadFolder => options.FileRootList.FirstOrDefault();

    /// <summary>
    /// Gives the file steps short output names: <c>download</c> yields <c>path</c>,
    /// <c>fileName</c> and <c>size</c>, and <c>upload</c> yields <c>path</c>. The path is
    /// also the step's main value, so <c>${report}</c> is the downloaded file.
    /// </summary>
    private static IReadOnlyDictionary<string, object?> FileOutputs(
        string action, IReadOnlyDictionary<string, object?> evidence)
    {
        if (action == StepTranslator.DownloadAction)
        {
            var path = evidence.GetValueOrDefault("downloadedFilePath");
            return new Dictionary<string, object?>
            {
                ["value"]    = path,
                ["path"]     = path,
                ["fileName"] = evidence.GetValueOrDefault("filename"),
                ["size"]     = evidence.GetValueOrDefault("fileSizeBytes")
            };
        }

        if (action == StepTranslator.UploadAction)
        {
            var path = evidence.GetValueOrDefault("uploadedFile");
            return new Dictionary<string, object?> { ["value"] = path, ["path"] = path };
        }

        return evidence;
    }

    /// <summary>
    /// <c>getTexts</c>: the visible text of every element the target matches, joined with the
    /// step's separator, limited to the first <c>limit</c> when given. Outputs <c>value</c>
    /// and <c>count</c>.
    /// </summary>
    private static async Task<ActionResult> GetTextsAsync(
        IPage page, TranslatedStep step, SelectorStrategy strategy, CancellationToken ct)
    {
        var timeoutMs = (float)(step.Timeout?.TotalMilliseconds ?? 30_000);
        try
        {
            var locator = await strategy.ResolveAsync(page, step.ListSelector!, ct).ConfigureAwait(false);
            await locator.First.WaitForAsync(new LocatorWaitForOptions
            {
                State = WaitForSelectorState.Attached, Timeout = timeoutMs
            }).ConfigureAwait(false);

            var texts = (await locator.AllInnerTextsAsync().ConfigureAwait(false))
                .Select(t => t.Trim())
                .Where(t => t.Length > 0)
                .ToList();
            if (step.ListLimit > 0 && texts.Count > step.ListLimit)
                texts = texts.Take(step.ListLimit).ToList();

            return new ActionResult
            {
                Succeeded = true,
                Evidence = new Dictionary<string, object?>
                {
                    ["value"] = string.Join(step.ListSeparator, texts),
                    ["count"] = texts.Count.ToString()
                }
            };
        }
        catch (TimeoutException ex)
        {
            return new ActionResult
            {
                Succeeded = false, ErrorCategory = ErrorCategory.TARGET_NOT_FOUND,
                DetailCode = "browser.locatorNotFound", ErrorMessage = ex.Message
            };
        }
        catch (PlaywrightException ex)
        {
            return new ActionResult
            {
                Succeeded = false, ErrorCategory = ErrorCategory.INTERNAL,
                DetailCode = "browser.getTextsFailed", ErrorMessage = ex.Message
            };
        }
    }

    /// <summary>
    /// On a failed step, records the page URL and title and saves a screenshot under the
    /// evidence folder so the failure can be understood without re-running the script.
    /// </summary>
    private async Task CaptureFailureEvidenceAsync(IPage page, string runId, string stepId)
    {
        try
        {
            var title = await page.TitleAsync().ConfigureAwait(false);
            _log.LogError("[{StepId}] page at failure: url={Url} title=\"{Title}\"", stepId, page.Url, title);

            var dir = Path.Combine(AppContext.BaseDirectory, "evidence");
            Directory.CreateDirectory(dir);
            var file = Path.Combine(dir, $"{runId}-{stepId}.png");
            await page.ScreenshotAsync(new PageScreenshotOptions { Path = file, FullPage = false }).ConfigureAwait(false);
            _log.LogError("[{StepId}] screenshot saved: {File}", stepId, file);
        }
        catch (Exception ex)
        {
            _log.LogWarning(ex, "[{StepId}] could not capture failure evidence.", stepId);
        }
    }

    private static void SeedBuiltIns(Dictionary<string, string> vars)
    {
        var now = DateTimeOffset.Now;
        vars["now.iso"]   = now.ToUniversalTime().ToString("o");
        vars["now.local"] = now.ToString("yyyy-MM-dd HH:mm:ss");
        vars["now.date"]  = now.ToString("yyyy-MM-dd");
        vars["now.time"]  = now.ToString("HH:mm:ss");
        vars["now.stamp"] = now.ToString("yyyyMMdd-HHmmss");
    }

    private static Dictionary<string, string?> ExpandVariables(
        Dictionary<string, string?> parameters, Dictionary<string, string> vars)
    {
        var result = new Dictionary<string, string?>(StringComparer.OrdinalIgnoreCase);
        foreach (var (k, v) in parameters)
        {
            if (v is null || !v.Contains("${", StringComparison.Ordinal))
            {
                result[k] = v;
                continue;
            }

            result[k] = VariablePattern().Replace(v, m =>
            {
                var name = m.Groups[1].Value;
                if (name.StartsWith("secret:", StringComparison.OrdinalIgnoreCase)) return m.Value;
                return vars.TryGetValue(name, out var val) ? val : m.Value;
            });
        }
        return result;
    }

    /// <summary>
    /// <c>${secret:NAME}</c> is read from the environment variable <c>TRACTO_SECRET_NAME</c>
    /// on the worker machine. The value is never logged or returned in results.
    /// </summary>
    private static void ResolveSecrets(string stepId, Dictionary<string, string?> parameters, bool validateOnly)
    {
        foreach (var key in parameters.Keys.ToList())
        {
            var v = parameters[key];
            if (v is null || !v.Contains("${secret:", StringComparison.OrdinalIgnoreCase)) continue;

            var replaced = Regex.Replace(v, @"\$\{secret:([A-Za-z0-9_]+)\}", m =>
            {
                var name = m.Groups[1].Value;
                var secret = System.Environment.GetEnvironmentVariable("TRACTO_SECRET_" + name.ToUpperInvariant());
                if (secret is null)
                    throw new ScriptValidationException(
                        $"{stepId}: secret '{name}' is not set. Define environment variable TRACTO_SECRET_{name.ToUpperInvariant()} on the worker.");
                return validateOnly ? m.Value : secret;
            }, RegexOptions.IgnoreCase);

            if (!validateOnly) parameters[key] = replaced;
        }
    }

    private static void StoreEvidence(
        string? storeAs,
        IReadOnlyDictionary<string, object?> evidence,
        Dictionary<string, string> vars,
        Dictionary<string, string> outputs)
    {
        if (evidence.Count == 0) return;

        foreach (var (k, v) in evidence)
        {
            var text = v switch
            {
                null => string.Empty,
                string s => s,
                IEnumerable<string> list => string.Join(",", list),
                _ => v.ToString() ?? string.Empty
            };

            var name = storeAs is null ? k : $"{storeAs}.{k}";
            vars[name] = text;
            if (storeAs is null) continue;

            outputs[name] = text;
            // The main value is also reachable by the plain storeAs name: ${first} and,
            // in the next flow step, ${param.first}.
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
