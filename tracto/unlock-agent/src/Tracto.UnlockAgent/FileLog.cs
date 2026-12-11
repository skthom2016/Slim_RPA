using Microsoft.Extensions.Logging;

namespace Tracto.UnlockAgent;

/// <summary>
/// Writes the service's log to a file, so what happened can be read afterwards: a service has no
/// console, and the Windows event log only keeps warnings. One line per entry. Passwords are never
/// logged. The file is started over when it passes one megabyte (the old one is kept as .old).
/// </summary>
public sealed class FileLogProvider(string path) : ILoggerProvider
{
    private readonly object _gate = new();

    public ILogger CreateLogger(string categoryName) => new FileLogger(this, categoryName);
    public void Dispose() { }

    internal void Write(string line)
    {
        lock (_gate)
        {
            try
            {
                Directory.CreateDirectory(Path.GetDirectoryName(path)!);
                var info = new FileInfo(path);
                if (info.Exists && info.Length > 1_000_000) File.Move(path, path + ".old", true);
                File.AppendAllText(path, line + Environment.NewLine);
            }
            catch { /* a log that cannot be written must never stop the service */ }
        }
    }

    private sealed class FileLogger(FileLogProvider owner, string category) : ILogger
    {
        public IDisposable? BeginScope<TState>(TState state) where TState : notnull => null;
        public bool IsEnabled(LogLevel level) => level >= LogLevel.Information;

        public void Log<TState>(LogLevel level, EventId id, TState state, Exception? ex, Func<TState, Exception?, string> format)
        {
            if (!IsEnabled(level)) return;
            var name = category[(category.LastIndexOf('.') + 1)..];
            var line = $"{DateTime.Now:HH:mm:ss.fff} {level.ToString()[..4].ToUpperInvariant()} {name}: {format(state, ex)}";
            if (ex is not null) line += " | " + ex.GetType().Name + ": " + ex.Message;
            owner.Write(line);
        }
    }
}
