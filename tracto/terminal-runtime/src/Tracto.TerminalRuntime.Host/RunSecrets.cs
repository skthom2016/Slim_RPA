using System.Text;
using System.Text.RegularExpressions;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Logging.Console;

namespace Tracto.TerminalRuntime.Host;

/// <summary>One environment variable as the Orchestrator hands it to a run.</summary>
public sealed record EnvValue(string Value, bool Secret);

/// <summary>The Orchestrator refused to give a run a variable.</summary>
public sealed class CredentialRefusedException(string message) : Exception(message);

/// <summary>
/// The environment variables one run reads: <c>${env:NAME}</c>. They are fetched from the
/// Orchestrator before the first step runs, held in memory for this run only, and never written to
/// disk. A value flagged secret is masked and may not become an output.
/// </summary>
public sealed class RunSecrets
{
    // A name may hold ${...} parts (a job parameter), so the pattern lets a name contain them.
    private static readonly Regex EnvRef = new(
        @"\$\{env:((?:[^${}]|\$\{[^}]*\})+)\}", RegexOptions.Compiled);
    private static readonly Regex Part = new(@"\$\{([^}]*)\}", RegexOptions.Compiled);

    // Stands in for a value while the rest of a parameter is expanded, so a value that happens to
    // contain ${...} is never expanded itself.
    private const char Open = '\uE000', Close = '\uE001';

    public IReadOnlyDictionary<string, EnvValue> Values { get; private set; } = new Dictionary<string, EnvValue>();

    public bool IsEmpty => Values.Count == 0;

    public void Load(IReadOnlyDictionary<string, EnvValue> values) => Values = values;

    /// <summary>Every value that must not reach a log, an output or a result (the secret ones).</summary>
    public IEnumerable<string> MaskValues() => SecretOnly();

    /// <summary>The secret values only: what a stored output must never hold.</summary>
    private IEnumerable<string> SecretOnly()
    {
        foreach (var v in Values.Values)
            if (v.Secret && !string.IsNullOrEmpty(v.Value)) yield return v.Value;
    }

    // ── names ────────────────────────────────────────────────────────────────

    /// <summary>A reference's name with its ${param.x} parts filled in from vars.</summary>
    private static string ExpandName(string name, IReadOnlyDictionary<string, string> vars) =>
        Part.Replace(name, m => vars.TryGetValue(m.Groups[1].Value, out var v) ? v : m.Value);

    /// <summary>
    /// The variable names the script reads, after job parameters are filled in. A name that still
    /// holds a ${...} part (an output of an earlier step) is refused: the Orchestrator can only
    /// check names that are known when the run starts.
    /// </summary>
    public static SortedSet<string> CollectNames(
        IEnumerable<(string StepId, IReadOnlyDictionary<string, string?> Parameters)> steps,
        IReadOnlyDictionary<string, string> vars)
    {
        var names = new SortedSet<string>(StringComparer.Ordinal);
        foreach (var (stepId, parameters) in steps)
        {
            foreach (var value in parameters.Values)
            {
                if (value is null || !value.Contains("${", StringComparison.Ordinal)) continue;
                foreach (Match m in EnvRef.Matches(value))
                    names.Add(Checked(stepId, ExpandName(m.Groups[1].Value, vars)));
            }
        }
        return names;
    }

    private static string Checked(string stepId, string name)
    {
        if (name.Contains("${", StringComparison.Ordinal))
            throw new ScriptValidationException(
                $"{stepId}: a variable name can only be written out or built from job parameters, got '{name}'.");
        return name;
    }

    /// <summary>
    /// Replaces every <c>${env:NAME}</c> in <paramref name="text"/> with what
    /// <paramref name="replace"/> returns for the full name (job parameters filled in).
    /// </summary>
    public static string ReplaceRefs(string text, IReadOnlyDictionary<string, string> vars, Func<string, string> replace) =>
        !text.Contains("${", StringComparison.Ordinal)
            ? text
            : EnvRef.Replace(text, m => replace(ExpandName(m.Groups[1].Value, vars)));

    // ── substituting ─────────────────────────────────────────────────────────

    /// <summary>
    /// Step 1 of 2: replaces each variable reference with a stand-in, so that the
    /// ordinary variable expansion that follows cannot touch the real values.
    /// </summary>
    public Dictionary<string, string?> Protect(
        IReadOnlyDictionary<string, string?> parameters, IReadOnlyDictionary<string, string> vars, List<string> values)
    {
        var result = new Dictionary<string, string?>(parameters, StringComparer.OrdinalIgnoreCase);
        foreach (var key in result.Keys.ToList())
        {
            var v = result[key];
            if (v is null || !v.Contains("${", StringComparison.Ordinal)) continue;

            v = EnvRef.Replace(v, m =>
            {
                var name = ExpandName(m.Groups[1].Value, vars);
                if (!Values.TryGetValue(name, out var e))
                    throw new ScriptValidationException($"variable '{name}' was not given to this run");
                values.Add(e.Value);
                return $"{Open}{values.Count - 1}{Close}";
            });
            result[key] = v;
        }
        return result;
    }

    /// <summary>Step 2 of 2: puts the real values where the stand-ins are.</summary>
    public static void Reveal(Dictionary<string, string?> parameters, List<string> values)
    {
        if (values.Count == 0) return;
        foreach (var key in parameters.Keys.ToList())
        {
            var v = parameters[key];
            if (v is null || v.IndexOf(Open) < 0) continue;
            parameters[key] = Regex.Replace(v, $"{Open}([0-9]+){Close}", m => values[int.Parse(m.Groups[1].Value)]);
        }
    }

    // ── outputs ──────────────────────────────────────────────────────────────

    /// <summary>
    /// True when text holds a secret variable's value: such a value must not become
    /// a stored output of the run.
    /// </summary>
    public bool HoldsSecret(string? text)
    {
        if (string.IsNullOrEmpty(text)) return false;
        foreach (var s in SecretOnly())
            if (s.Length >= SecretMask.MinLength && text.Contains(s, StringComparison.Ordinal)) return true;
        return false;
    }
}

/// <summary>
/// The secret values of the current run, replaced by <c>●●●●</c> wherever the worker writes
/// text that leaves the run: its console, the run log, the outputs and the result. A run is the
/// only thing the worker does at a time, so one set of values is enough.
/// </summary>
public static class SecretMask
{
    public const string Dots = "●●●●";

    /// <summary>
    /// Values shorter than this are not replaced: masking a two letter value would blank out
    /// ordinary words. Secrets are expected to be longer.
    /// </summary>
    public const int MinLength = 4;

    private static volatile string[] _values = [];

    public static void Set(IEnumerable<string> values) =>
        _values = values.Where(v => v.Length >= MinLength).Distinct(StringComparer.Ordinal)
                        .OrderByDescending(v => v.Length).ToArray();

    public static void Clear() => _values = [];

    public static string Apply(string? text)
    {
        if (string.IsNullOrEmpty(text)) return text ?? string.Empty;
        foreach (var v in _values)
            if (text.Contains(v, StringComparison.Ordinal)) text = text.Replace(v, Dots, StringComparison.Ordinal);
        return text;
    }

    /// <summary>The outcome with its message, step errors and outputs masked.</summary>
    public static RunOutcome Mask(RunOutcome o) => o with
    {
        Message = o.Message is null ? null : Apply(o.Message),
        Steps = o.Steps.Select(s => s with { Error = s.Error is null ? null : Apply(s.Error) }).ToList(),
        Outputs = o.Outputs.ToDictionary(kv => kv.Key, kv => Apply(kv.Value), StringComparer.OrdinalIgnoreCase),
    };
}

/// <summary>
/// The console format the worker already used (one line per entry), with the run's secret
/// values masked.
/// </summary>
public sealed class MaskingConsoleFormatter() : ConsoleFormatter(FormatterName)
{
    public const string FormatterName = "tracto-masked";

    public override void Write<TState>(
        in LogEntry<TState> logEntry, IExternalScopeProvider? scopeProvider, TextWriter textWriter)
    {
        var message = logEntry.Formatter(logEntry.State, logEntry.Exception);
        if (logEntry.Exception is not null) message += " " + logEntry.Exception;
        message = SecretMask.Apply(message).ReplaceLineEndings(" ");

        var level = logEntry.LogLevel switch
        {
            LogLevel.Trace => "trce", LogLevel.Debug => "dbug", LogLevel.Information => "info",
            LogLevel.Warning => "warn", LogLevel.Error => "fail", LogLevel.Critical => "crit", _ => "none",
        };
        var sb = new StringBuilder();
        sb.Append(DateTime.Now.ToString("HH:mm:ss ")).Append(level).Append(": ")
          .Append(logEntry.Category).Append('[').Append(logEntry.EventId.Id).Append("] ").Append(message);
        textWriter.WriteLine(sb.ToString());
    }
}
