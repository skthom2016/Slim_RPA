using System.Text.RegularExpressions;

namespace Tracto.TerminalRuntime.Host;

/// <summary>One line the worker logged while it was running a job.</summary>
/// <param name="Level">"Info", "Warning" or "Error": the only levels kept.</param>
/// <param name="StepId">The step being run when it was logged, when one was.</param>
/// <param name="Message">The logged text, with secret values masked.</param>
/// <param name="OccurredAt">When it was logged.</param>
public sealed record RunLogEntry(string Level, string? StepId, string Message, DateTimeOffset OccurredAt);

/// <summary>
/// Collects what the worker logs while it runs one job, so the Orchestrator can keep it. Warnings
/// and errors are always collected; Info only from the step engine. The buffer is capped, and
/// entries past the cap are counted and reported instead. A worker runs one job at a time.
/// </summary>
public sealed class RunLogSink(int capacity = 2000)
{
    private readonly object _gate = new();
    private readonly List<RunLogEntry> _entries = [];
    private int _dropped;
    private int _info;
    private int _problems;

    public string? CurrentRunId { get; private set; }

    /// <summary>The logger category of the class that runs a job's steps.</summary>
    public const string StepEngineCategory = "TerminalRunEngine";

    public void BeginRun(string runId)
    {
        lock (_gate)
        {
            _entries.Clear();
            _dropped = 0;
            _info = 0;
            _problems = 0;
            CurrentRunId = runId;
        }
    }

    public bool Add(LogLevel level, string message, string? stepId = null)
    {
        var name = LevelName(level);
        if (name is null || string.IsNullOrWhiteSpace(message)) return false;
        lock (_gate)
        {
            if (CurrentRunId is null) return false;
            // Info and problems (warnings, errors) are capped apart, so a long run's Info lines
            // can never push out the error that explains why it failed.
            var isInfo = name == "Info";
            if ((isInfo ? _info : _problems) >= capacity)
            {
                _dropped++;
                return false;
            }
            if (isInfo) _info++; else _problems++;
            _entries.Add(new RunLogEntry(name, stepId, message.Trim(), DateTimeOffset.UtcNow));
            return true;
        }
    }

    public IReadOnlyList<RunLogEntry> EndRunAndDrain()
    {
        lock (_gate)
        {
            var taken = _entries.ToList();
            if (_dropped > 0)
                taken.Add(new RunLogEntry("Warning", null,
                    $"{_dropped} further log entries were dropped; this run keeps {capacity} Info lines and {capacity} warnings and errors.",
                    DateTimeOffset.UtcNow));
            _entries.Clear();
            _dropped = 0;
            _info = 0;
            _problems = 0;
            CurrentRunId = null;
            return taken;
        }
    }

    public static bool IsKept(LogLevel level, string category)
    {
        if (LevelName(level) is null) return false;
        if (level != LogLevel.Information) return true;
        return category == StepEngineCategory || category.EndsWith("." + StepEngineCategory, StringComparison.Ordinal);
    }

    public static string? LevelName(LogLevel level) => level switch
    {
        LogLevel.Information => "Info",
        LogLevel.Warning => "Warning",
        LogLevel.Error or LogLevel.Critical => "Error",
        _ => null,
    };
}

/// <summary>
/// Copies what the host logs into the <see cref="RunLogSink"/>, with the run's secret values
/// masked, so the lines a person reads in the console are kept against the run.
/// </summary>
public sealed class RunLogForwarder(RunLogSink sink) : ILoggerProvider
{
    public ILogger CreateLogger(string categoryName) => new ForwardingLogger(sink, categoryName);

    public void Dispose() { }

    private sealed class ForwardingLogger(RunLogSink sink, string category) : ILogger
    {
        private readonly string _shortCategory = category[(category.LastIndexOf('.') + 1)..];

        public IDisposable? BeginScope<TState>(TState state) where TState : notnull => null;

        public bool IsEnabled(LogLevel logLevel) => RunLogSink.IsKept(logLevel, _shortCategory);

        public void Log<TState>(LogLevel logLevel, EventId eventId, TState state, Exception? exception,
            Func<TState, Exception?, string> formatter)
        {
            if (!IsEnabled(logLevel)) return;
            var message = formatter(state, exception);
            if (exception is not null) message = $"{message} - {exception.GetType().Name}: {exception.Message}";
            message = SecretMask.Apply(message);

            var step = Regex.Match(message, @"^\[(step\.[0-9]+)\]");
            var text = _shortCategory == RunLogSink.StepEngineCategory ? message : $"[{_shortCategory}] {message}";
            sink.Add(logLevel, text, step.Success ? step.Groups[1].Value : null);
        }
    }
}
