namespace Tracto.Designer.Core.Scripting;

using System.ComponentModel;
using System.Runtime.CompilerServices;

/// <summary>
/// A segment loop: the Orchestrator runs the segments <see cref="From"/> to <see cref="To"/> again
/// and again, one pass per item, until <see cref="BreakWhen"/> holds. The segments are held as
/// the segment objects themselves, so renaming or moving a segment keeps the loop pointing at it;
/// the file names them when the script is saved.
/// </summary>
public sealed class SegmentLoop : INotifyPropertyChanged
{
    public static readonly IReadOnlyList<string> OnErrorOptions = ["continue", "stop"];

    private string _name = "items";
    private ScriptSegment? _from, _to, _checkAfter, _finallyFrom;
    private string _onError = "continue";
    private string _maxIterations = string.Empty;
    private string _timeoutMinutes = string.Empty;
    private string _item = string.Empty;
    private Dictionary<string, string?> _breakWhen = new() { ["op"] = "equals", ["right"] = "true" };

    /// <summary>Shown in the run view and the log.</summary>
    public string Name { get => _name; set { _name = value ?? string.Empty; Changed(); } }

    /// <summary>The first segment of the loop.</summary>
    public ScriptSegment? From { get => _from; set { _from = value; Changed(); } }

    /// <summary>The last segment of the loop.</summary>
    public ScriptSegment? To { get => _to; set { _to = value; Changed(); } }

    /// <summary>The segment after which the break condition is checked; null means <see cref="From"/>.</summary>
    public ScriptSegment? CheckAfter { get => _checkAfter; set { _checkAfter = value; Changed(); } }

    /// <summary>The first of the segments that run at the end of every pass, also after a failure; null for none.</summary>
    public ScriptSegment? FinallyFrom { get => _finallyFrom; set { _finallyFrom = value; Changed(); } }

    /// <summary><c>continue</c>: a failed segment ends only its pass. <c>stop</c>: it fails the run.</summary>
    public string OnError { get => _onError; set { _onError = string.IsNullOrWhiteSpace(value) ? "continue" : value; Changed(); } }

    /// <summary>The most passes before the run fails with LOOP_LIMIT; empty for the default (100000).</summary>
    public string MaxIterations { get => _maxIterations; set { _maxIterations = value?.Trim() ?? string.Empty; Changed(); } }

    /// <summary>The longest the loop may run before the run fails with LOOP_TIMEOUT; empty for none.</summary>
    public string TimeoutMinutes { get => _timeoutMinutes; set { _timeoutMinutes = value?.Trim() ?? string.Empty; Changed(); } }

    /// <summary>Text such as <c>invoice ${param.next.Id}</c> the run view shows for each pass; empty for none.</summary>
    public string Item { get => _item; set { _item = value ?? string.Empty; Changed(); } }

    /// <summary>
    /// The break condition: the keys of a segment's <c>when</c> (<c>left</c>, <c>op</c>,
    /// <c>right</c>, <c>left2</c> ... <c>right9</c>, <c>match</c>, <c>ignoreCase</c>).
    /// </summary>
    public Dictionary<string, string?> BreakWhen
    {
        get => _breakWhen;
        set { _breakWhen = value ?? []; Changed(); Changed(nameof(BreakLeft)); Changed(nameof(BreakOp)); Changed(nameof(BreakRight)); }
    }

    public string BreakLeft  { get => Get("left");  set => Set("left", value); }
    public string BreakOp    { get => Get("op");    set => Set("op", value); }
    public string BreakRight { get => Get("right"); set => Set("right", value); }

    /// <summary>Fields a newer Orchestrator knows and this Designer does not, kept as written.</summary>
    public Dictionary<string, string> Extra { get; } = [];

    /// <summary>Plain words for the loop, shown under the editor and in the loop list.</summary>
    public string Summary
    {
        get
        {
            if (_from is null || _to is null) return "Choose the first and last segment of the loop.";
            var words = $"Repeats \"{_from.Name}\" to \"{_to.Name}\" until {Describe()} after \"{(_checkAfter ?? _from).Name}\"";
            if (_finallyFrom is not null) words += $"; \"{_finallyFrom.Name}\" onwards runs after every pass";
            words += _onError == "stop" ? "; a failed segment fails the run." : "; a failed segment ends only its pass.";
            return words;
        }
    }

    private string Describe()
    {
        var op = Get("op");
        if (string.IsNullOrWhiteSpace(Get("left")) || string.IsNullOrWhiteSpace(op)) return "(no break condition yet)";
        return op is "isEmpty" or "notEmpty" ? $"{Get("left")} {op}" : $"{Get("left")} {op} \"{Get("right")}\"";
    }

    private string Get(string key) => _breakWhen.TryGetValue(key, out var v) ? v ?? string.Empty : string.Empty;

    private void Set(string key, string? value)
    {
        if (string.IsNullOrEmpty(value)) _breakWhen.Remove(key);
        else _breakWhen[key] = value;
        Changed(key switch { "left" => nameof(BreakLeft), "op" => nameof(BreakOp), _ => nameof(BreakRight) });
        Changed(nameof(BreakWhen));
        Changed(nameof(Summary));
    }

    /// <summary>The segment numbers the loop covers, from 1; null while From or To is not set or not in the script.</summary>
    public (int From, int To)? Range(IList<ScriptSegment> segments)
    {
        var from = _from is null ? -1 : segments.IndexOf(_from);
        var to = _to is null ? -1 : segments.IndexOf(_to);
        return from < 0 || to < 0 ? null : (from + 1, to + 1);
    }

    /// <summary>The loop of <paramref name="script"/> that holds <paramref name="segment"/>, or null.</summary>
    public static SegmentLoop? Holding(Script script, ScriptSegment? segment)
    {
        if (segment is null) return null;
        var n = script.Segments.IndexOf(segment) + 1;
        return script.Loops.FirstOrDefault(l => l.Range(script.Segments) is { } r && n >= r.From && n <= r.To);
    }

    public event PropertyChangedEventHandler? PropertyChanged;

    private void Changed([CallerMemberName] string? name = null)
    {
        PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
        if (name != nameof(Summary)) PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(nameof(Summary)));
    }
}
