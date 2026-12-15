#nullable enable
using System.Globalization;
using System.Text.RegularExpressions;

// One source for every runtime: the desktop, browser and terminal projects link this file, so
// blocks and conditions behave the same in all three.
namespace Tracto.Flow;

/// <summary>Raised when a script's blocks or a condition cannot be used; the message names the step.</summary>
public sealed class ControlFlowException(string message) : Exception(message);

/// <summary>
/// Where each block marker's partners are. Built once before the first step, so a script whose
/// blocks do not pair up fails before it touches the screen.
/// </summary>
public sealed class BlockPlan
{
    private readonly Dictionary<int, int> _next = new();
    private readonly Dictionary<int, int> _endOf = new();
    private readonly Dictionary<int, int> _elseOf = new();
    private readonly List<string> _actions = [];

    /// <summary>Number of steps the plan was built from.</summary>
    public int Count => _actions.Count;

    /// <summary>The action of the step at <paramref name="index"/>.</summary>
    public string ActionAt(int index) => _actions[index];

    /// <summary>
    /// For an <c>if</c> or <c>elseif</c>: the next branch marker of the same block (an <c>elseif</c>
    /// or the <c>else</c>), or its <c>endif</c> when there is none.
    /// </summary>
    public int NextBranch(int index) => _next[index];

    /// <summary>The <c>endif</c> that closes the block of the marker at <paramref name="index"/>.</summary>
    public int EndOf(int index) => _endOf[index];

    /// <summary>The <c>else</c> that belongs to the <c>if</c> at <paramref name="ifIndex"/>, if it has one.</summary>
    public bool TryGetElse(int ifIndex, out int elseIndex) => _elseOf.TryGetValue(ifIndex, out elseIndex);

    private readonly Dictionary<int, LoopInfo> _loops = new();   // keyed by the while's position
    private readonly Dictionary<int, int> _loopOf = new();       // break / continue / finally -> its while

    /// <summary>The loop that starts at the <c>while</c> at <paramref name="whileIndex"/>.</summary>
    public LoopInfo Loop(int whileIndex) => _loops[whileIndex];

    /// <summary>The loops of the script, by the position of their <c>while</c>.</summary>
    public IReadOnlyDictionary<int, LoopInfo> Loops => _loops;

    /// <summary>The <c>while</c> a <c>break</c>, <c>continue</c>, <c>finally</c> or <c>endwhile</c> belongs to.</summary>
    public int LoopOf(int index) => _loopOf[index];

    internal void AddLoop(LoopInfo loop) => _loops[loop.While] = loop;
    internal void SetLoopOf(int index, int whileIndex) => _loopOf[index] = whileIndex;
    internal void SetNext(int index, int next) => _next[index] = next;
    internal void SetEnd(int index, int endIndex) => _endOf[index] = endIndex;
    internal void SetElse(int ifIndex, int elseIndex) => _elseOf[ifIndex] = elseIndex;
    internal void AddAction(string action) => _actions.Add(action);
}

/// <summary>
/// If / elseif / else / endif inside one segment. The step list stays flat: a block is a set of
/// marker steps, and the engine moves a position counter instead of walking the list once.
/// </summary>
public static class ControlFlow
{
    public const string If     = "if";
    public const string ElseIf = "elseif";
    public const string Else   = "else";
    public const string EndIf  = "endif";
    public const string While    = "while";
    public const string EndWhile = "endwhile";
    public const string Break    = "break";
    public const string Continue = "continue";
    public const string Finally  = "finally";

    /// <summary>Every block marker: the if family and the loop family.</summary>
    public static readonly IReadOnlyList<string> Markers =
        [If, ElseIf, Else, EndIf, While, EndWhile, Break, Continue, Finally];

    public static bool IsMarker(string? action) =>
        action is not null && Markers.Any(m => Is(action, m));

    public static bool Is(string? action, string marker) =>
        action is not null && action.Trim().Equals(marker, StringComparison.OrdinalIgnoreCase);

    /// <summary>
    /// Pairs every <c>if</c> with its <c>elseif</c>s, its optional <c>else</c> and its <c>endif</c>, and
    /// every <c>while</c> with its <c>endwhile</c>, its optional <c>finally</c> and its <c>break</c>s and
    /// <c>continue</c>s. Blocks nest inside each other but may not overlap. A loop needs a way out: a
    /// condition on its <c>while</c> or a <c>break</c>. <paramref name="steps"/> are (stepNumber,
    /// action) in script order; <paramref name="hasCondition"/> says whether the step at a position
    /// holds a condition (<c>left</c> or <c>op</c>).
    /// </summary>
    public static BlockPlan Plan(IReadOnlyList<(int StepNumber, string Action)> steps, Func<int, bool>? hasCondition = null)
    {
        var plan = new BlockPlan();
        var open = new Stack<Frame>();
        foreach (var (_, action) in steps) plan.AddAction(action);
        int Num(int i) => steps[i].StepNumber;

        for (int i = 0; i < steps.Count; i++)
        {
            var (number, action) = steps[i];
            if (Is(action, If))
            {
                open.Push(new Frame(i, false));
            }
            else if (Is(action, ElseIf) || Is(action, Else))
            {
                var name = Is(action, ElseIf) ? ElseIf : Else;
                if (open.Count == 0 || open.Peek().IsLoop)
                    throw new ControlFlowException(open.Count == 0
                        ? $"Step {number}: '{name}' has no 'if' before it."
                        : $"Step {number}: '{name}' is inside the loop of step {Num(open.Peek().Start)} but its 'if' is outside it.");
                var top = open.Peek();
                if (top.ElseIndex is int e)
                    throw new ControlFlowException(name == Else
                        ? $"Step {number}: a second 'else' for the 'if' at step {Num(top.Start)}."
                        : $"Step {number}: 'elseif' comes after the 'else' at step {Num(e)}; it must come before it.");
                top.Branches.Add(i);
                if (name == Else) top.ElseIndex = i;
            }
            else if (Is(action, EndIf))
            {
                if (open.Count == 0 || open.Peek().IsLoop)
                    throw new ControlFlowException(open.Count == 0
                        ? $"Step {number}: 'endif' has no 'if' before it."
                        : $"Step {number}: 'endif' comes before the 'endwhile' of the loop at step {Num(open.Peek().Start)}.");
                var top = open.Pop();
                var chain = new List<int> { top.Start };
                chain.AddRange(top.Branches);
                for (int k = 0; k < chain.Count; k++)
                {
                    plan.SetNext(chain[k], k + 1 < chain.Count ? chain[k + 1] : i);
                    plan.SetEnd(chain[k], i);
                }
                if (top.ElseIndex is int e) plan.SetElse(top.Start, e);
            }
            else if (Is(action, While))
            {
                open.Push(new Frame(i, true));
            }
            else if (Is(action, Break) || Is(action, Continue))
            {
                var loop = open.FirstOrDefault(f => f.IsLoop)
                    ?? throw new ControlFlowException($"Step {number}: '{action.Trim().ToLowerInvariant()}' is not inside a loop.");
                plan.SetLoopOf(i, loop.Start);
                if (Is(action, Break)) loop.HasBreak = true;
            }
            else if (Is(action, Finally))
            {
                if (open.Count == 0 || !open.Peek().IsLoop)
                    throw new ControlFlowException(open.Count == 0
                        ? $"Step {number}: 'finally' is not inside a loop."
                        : $"Step {number}: 'finally' is inside the 'if' at step {Num(open.Peek().Start)}; it must be directly inside its loop.");
                var top = open.Peek();
                if (top.FinallyIndex is int f)
                    throw new ControlFlowException($"Step {number}: a second 'finally' for the loop at step {Num(top.Start)} (the first is step {Num(f)}).");
                top.FinallyIndex = i;
                plan.SetLoopOf(i, top.Start);
            }
            else if (Is(action, EndWhile))
            {
                if (open.Count == 0 || !open.Peek().IsLoop)
                    throw new ControlFlowException(open.Count == 0
                        ? $"Step {number}: 'endwhile' has no 'while' before it."
                        : $"Step {number}: 'endwhile' comes before the 'endif' of the 'if' at step {Num(open.Peek().Start)}.");
                var top = open.Pop();
                if (!top.HasBreak && !(hasCondition?.Invoke(top.Start) ?? false))
                    throw new ControlFlowException(
                        $"Step {Num(top.Start)}: the loop has no way out; give its 'while' a condition or put a 'break' inside it.");
                plan.AddLoop(new LoopInfo(top.Start, i, top.FinallyIndex));
                plan.SetLoopOf(i, top.Start);
            }
        }

        if (open.Count > 0)
        {
            var top = open.Peek();
            throw new ControlFlowException(top.IsLoop
                ? $"Step {Num(top.Start)}: 'while' has no 'endwhile'."
                : $"Step {Num(top.Start)}: 'if' has no 'endif'.");
        }
        return plan;
    }

    private sealed class Frame(int start, bool isLoop)
    {
        public int Start { get; } = start;
        public bool IsLoop { get; } = isLoop;
        public List<int> Branches { get; } = [];
        public int? ElseIndex { get; set; }
        public int? FinallyIndex { get; set; }
        public bool HasBreak { get; set; }
    }
}

/// <summary>Where a loop's markers are: its <c>while</c>, its <c>endwhile</c> and its optional <c>finally</c>.</summary>
public sealed record LoopInfo(int While, int EndWhile, int? Finally);

/// <summary>Where the run goes after a marker step, and what to log about it.</summary>
/// <param name="Next">The position the step loop continues from; the loop then moves one on.</param>
/// <param name="Checked">Whether a condition was checked (an if, or an elseif that was jumped to).</param>
/// <param name="Log">One line for the run log, without the step id.</param>
public readonly record struct MarkerMove(int Next, bool Checked, string Log);

/// <summary>
/// Runs block markers the same way in every runtime. The runtime keeps one <see cref="BlockRunner"/>
/// per run and asks it where to go each time it meets a marker.
/// </summary>
public sealed class BlockRunner(BlockPlan plan)
{
    private readonly HashSet<int> _checkNext = []; // elseif steps reached because the branch above did not hold

    /// <summary>Forgets elseif checks between two positions, when a loop jumps out of a block.</summary>
    internal void Forget(int from, int to) => _checkNext.RemoveWhere(i => i >= from && i <= to);

    /// <summary>
    /// Moves past the marker at <paramref name="position"/>. <paramref name="evaluate"/> is called only
    /// for a condition that must be checked; a <see cref="ControlFlowException"/> from it is the
    /// step's failure.
    /// </summary>
    public MarkerMove Move(int position, Func<(bool Holds, string Account)> evaluate)
    {
        var action = plan.ActionAt(position).Trim().ToLowerInvariant();
        if (action == ControlFlow.EndIf)
            return new(position, false, "endif");

        if (action == ControlFlow.Else || (action == ControlFlow.ElseIf && !_checkNext.Remove(position)))
            return new(plan.EndOf(position), false, $"{action}: a branch above ran, so this one is skipped");

        var (holds, account) = evaluate();
        var next = plan.NextBranch(position);
        var nextAction = plan.ActionAt(next).Trim().ToLowerInvariant();
        var branch = holds ? "running its steps"
            : nextAction == ControlFlow.ElseIf ? "checking the elseif"
            : nextAction == ControlFlow.Else ? "running the else steps" : "skipping to endif";
        var log = $"{action} {account}: {branch}";

        if (holds) return new(position, true, log);
        if (nextAction == ControlFlow.ElseIf)
        {
            _checkNext.Add(next);
            return new(next - 1, true, log);
        }
        return new(next, true, log);
    }
}

/// <summary>The values a run keeps, seen as text, so the loop code works with every runtime's store.</summary>
public sealed class FlowVars(
    Func<IEnumerable<string>> keys, Func<string, string?> get, Action<string, string> set, Action<string> remove)
{
    public IEnumerable<string> Keys => keys();
    public string? Get(string name) => get(name);
    public void Set(string name, string value) => set(name, value);
    public void Remove(string name) => remove(name);

    /// <summary>A store over a runtime's dictionary; <paramref name="make"/> turns text into its value type.</summary>
    public static FlowVars Over<T>(IDictionary<string, T> d, Func<string, T> make) => new(
        () => d.Keys,
        n => d.TryGetValue(n, out var v) ? Condition.Text(v) : null,
        (n, v) => d[n] = make(v),
        n => d.Remove(n));
}

/// <summary>
/// Runs every block marker the same way in every runtime: the if family through
/// <see cref="BlockRunner"/>, and loops. The runtime keeps one per run, asks it where to go at each
/// marker, and hands it every failed step so a loop can carry on with its next pass.
/// </summary>
public sealed class FlowRunner
{
    /// <summary>The most passes a loop makes when its <c>maxIterations</c> is not given.</summary>
    public const int DefaultMaxIterations = 100_000;

    /// <summary>Passes of a loop that are logged step by step; later ones are logged one line per pass.</summary>
    public const int DetailedPasses = 20;

    public const string LoopIndex  = "loop.index";
    public const string LoopFailed = "loop.failed";
    public const string LoopError  = "loop.error";
    private static readonly string[] LoopNames = [LoopIndex, LoopFailed, LoopError];

    private readonly BlockPlan _plan;
    private readonly BlockRunner _blocks;
    private readonly FlowVars _vars;
    private readonly Func<DateTimeOffset> _now;
    private readonly Dictionary<int, LoopState> _active = new();

    public FlowRunner(BlockPlan plan, FlowVars vars, Func<DateTimeOffset>? now = null)
    {
        _plan = plan;
        _blocks = new BlockRunner(plan);
        _vars = vars;
        _now = now ?? (() => DateTimeOffset.UtcNow);
    }

    private sealed class LoopState
    {
        public int Pass;
        public int FailedPasses;
        public bool Failed;
        public bool Breaking;
        public bool StopOnError;
        public int Max;
        public TimeSpan? Timeout;
        public DateTimeOffset Started;
        public HashSet<string> Before = [];
        public Dictionary<string, string?> Outer = new();
    }

    /// <summary>
    /// Whether the step at <paramref name="position"/> is logged step by step. Inside a loop only the
    /// first <see cref="DetailedPasses"/> passes are; a failed step is always logged by the runtime.
    /// </summary>
    public bool Detailed(int position)
    {
        var loop = Innermost(position);
        return loop is null || _active[loop.While].Pass <= DetailedPasses;
    }

    private LoopInfo? Innermost(int position)
    {
        LoopInfo? best = null;
        foreach (var w in _active.Keys)
        {
            var info = _plan.Loop(w);
            if (position > info.While && position <= info.EndWhile && (best is null || info.While > best.While))
                best = info;
        }
        return best;
    }

    /// <summary>
    /// Moves past the marker at <paramref name="position"/>. <paramref name="raw"/> reads the marker's
    /// parameters; <paramref name="evaluate"/> checks its condition and is called only when one must be
    /// checked. A <see cref="ControlFlowException"/> is the step's failure; a loop that reaches its
    /// limit throws one starting <c>LOOP_LIMIT</c> or <c>LOOP_TIMEOUT</c>.
    /// </summary>
    public MarkerMove Move(int position, Func<string, string> raw, Func<(bool Holds, string Account)> evaluate)
    {
        var action = _plan.ActionAt(position).Trim().ToLowerInvariant();
        bool HasCondition() => raw("left").Trim().Length > 0 || raw("op").Trim().Length > 0;

        switch (action)
        {
            case ControlFlow.While:
            {
                if (!_active.TryGetValue(position, out var state))
                {
                    state = Start(raw);
                    _active[position] = state;
                }
                var info = _plan.Loop(position);
                var checkedIt = HasCondition();
                var account = "";
                if (checkedIt)
                {
                    var (holds, text) = evaluate();
                    account = " " + text;
                    if (!holds)
                        return new(info.EndWhile, true, $"while{account}: leaving the loop; {Exit(position, state)}");
                }
                if (state.Pass >= state.Max)
                {
                    _active.Remove(position);
                    throw new ControlFlowException(
                        $"LOOP_LIMIT: the loop made {state.Pass} passes, its limit (maxIterations), and its break condition never held.");
                }
                if (state.Timeout is { } limit && _now() - state.Started > limit)
                {
                    _active.Remove(position);
                    throw new ControlFlowException(
                        $"LOOP_TIMEOUT: the loop ran longer than {limit.TotalMinutes:0.##} minutes (timeoutMinutes) after {state.Pass} passes.");
                }
                state.Pass++;
                state.Failed = false;
                state.Breaking = false;
                foreach (var name in _vars.Keys.ToList())
                    if (!state.Before.Contains(name) && !LoopNames.Contains(name)) _vars.Remove(name);
                _vars.Set(LoopIndex, state.Pass.ToString(System.Globalization.CultureInfo.InvariantCulture));
                _vars.Set(LoopFailed, "false");
                _vars.Set(LoopError, "");
                return new(position, checkedIt, $"while{account}: pass {state.Pass}");
            }

            case ControlFlow.EndWhile:
            {
                var w = _plan.LoopOf(position);
                var state = _active[w];
                if (state.Failed) state.FailedPasses++;
                var pass = $"pass {state.Pass} {(state.Failed ? "failed" : "done")}";
                if (state.Breaking)
                    return new(position, false, $"endwhile: {pass}; leaving the loop (break); {Exit(w, state)}");
                return new(w - 1, false, $"endwhile: {pass}");
            }

            case ControlFlow.Break:
            case ControlFlow.Continue:
            {
                var w = _plan.LoopOf(position);
                var checkedIt = HasCondition();
                var account = "";
                if (checkedIt)
                {
                    var (holds, text) = evaluate();
                    account = " " + text;
                    if (!holds) return new(position, true, $"{action}{account}: carrying on");
                }
                var state = _active[w];
                // break leaves at once: finally is for a pass that had an item, and a break usually
                // means there is none. continue ends the pass and runs finally.
                if (action == ControlFlow.Break) state.Breaking = true;
                var next = action == ControlFlow.Break ? JumpToEnd(position, w) : JumpToEndOfPass(position, w);
                var where = next == _plan.Loop(w).Finally ? "running finally" : "ending the pass";
                return new(next, checkedIt, $"{action}{account}: {(action == ControlFlow.Break ? "leaving the loop" : "next pass")}, {where}");
            }

            case ControlFlow.Finally:
                return new(position, false, "finally");

            default:
                return _blocks.Move(position, evaluate);
        }
    }

    /// <summary>
    /// A step at <paramref name="position"/> failed with <paramref name="error"/>. Returns the position
    /// to continue from (the runtime then moves one on) when a loop takes the failure and goes on with
    /// its next pass, or null when the run must fail.
    /// </summary>
    public int? Caught(int position, string error, out string log)
    {
        log = "";
        var loop = Innermost(position);
        if (loop is null) return null;
        var state = _active[loop.While];
        if (state.StopOnError) return null;

        // A failure in the finally part ends the pass; it does not run finally again.
        var inFinally = loop.Finally is int f && position > f;
        state.Failed = true;
        _vars.Set(LoopFailed, "true");
        _vars.Set(LoopError, error);
        foreach (var inner in _active.Keys.Where(k => k > loop.While && k < loop.EndWhile).ToList())
            _active.Remove(inner);

        var next = inFinally ? loop.EndWhile - 1 : JumpToEndOfPass(position, loop.While);
        log = $"pass {state.Pass} failed; the loop goes on ({(next == loop.Finally ? "running finally" : "next pass")})";
        return next;
    }

    private int JumpToEnd(int position, int whileIndex)
    {
        var info = _plan.Loop(whileIndex);
        _blocks.Forget(position, info.EndWhile);
        return info.EndWhile - 1;
    }

    private int JumpToEndOfPass(int position, int whileIndex)
    {
        var info = _plan.Loop(whileIndex);
        var next = info.Finally is int f && position < f ? f : info.EndWhile - 1;
        _blocks.Forget(position, info.EndWhile);
        return next;
    }

    private LoopState Start(Func<string, string> raw)
    {
        var state = new LoopState { Started = _now(), Max = DefaultMaxIterations };
        var max = raw("maxIterations").Trim();
        if (max.Length > 0)
            state.Max = int.TryParse(max, System.Globalization.NumberStyles.None, System.Globalization.CultureInfo.InvariantCulture, out var m) && m > 0
                ? m : throw new ControlFlowException($"'maxIterations' is '{max}'; it must be a whole number above 0.");
        var minutes = raw("timeoutMinutes").Trim();
        if (minutes.Length > 0)
            state.Timeout = decimal.TryParse(minutes, System.Globalization.NumberStyles.Number, System.Globalization.CultureInfo.InvariantCulture, out var t) && t > 0
                ? TimeSpan.FromMinutes((double)t) : throw new ControlFlowException($"'timeoutMinutes' is '{minutes}'; it must be a number above 0.");
        var onError = raw("onError").Trim().ToLowerInvariant();
        state.StopOnError = onError switch
        {
            "" or "continue" => false,
            "stop" => true,
            _ => throw new ControlFlowException($"'onError' is '{onError}'; it must be continue or stop."),
        };
        state.Before = _vars.Keys.Where(k => !LoopNames.Contains(k)).ToHashSet();
        foreach (var name in LoopNames) state.Outer[name] = _vars.Get(name);
        return state;
    }

    private string Exit(int whileIndex, LoopState state)
    {
        _active.Remove(whileIndex);
        foreach (var (name, value) in state.Outer)
            if (value is null) _vars.Remove(name); else _vars.Set(name, value);
        return $"{state.Pass} pass{(state.Pass == 1 ? "" : "es")}, {state.FailedPasses} failed";
    }
}

/// <summary>The test an <c>if</c> step makes: <c>left</c>, <c>op</c>, <c>right</c>.</summary>
public static class Condition
{
    public static readonly IReadOnlyList<string> Operators =
    [
        "equals", "notEquals", "contains", "startsWith", "endsWith",
        "isEmpty", "notEmpty", "gt", "gte", "lt", "lte",
    ];

    private static readonly Regex Reference = new(@"\$\{([^}]+)\}", RegexOptions.Compiled);

    /// <summary>
    /// Replaces every <c>${name}</c> in <paramref name="raw"/>. Unlike other parameters, a name
    /// that is not set fails instead of being left as written: comparing the literal text would
    /// quietly pick the wrong branch. Variables from the Orchestrator and worker secrets are
    /// refused, so a secret never decides a branch that the run log then reveals.
    /// </summary>
    public static string Resolve(string? raw, IReadOnlyDictionary<string, object?> vars, string part)
    {
        if (string.IsNullOrEmpty(raw)) return string.Empty;
        return Reference.Replace(raw, m =>
        {
            var name = m.Groups[1].Value.Trim();
            if (name.StartsWith("env:", StringComparison.OrdinalIgnoreCase) ||
                name.StartsWith("secret:", StringComparison.OrdinalIgnoreCase))
                throw new ControlFlowException($"'{part}' reads ${{{name}}}; a condition may not read a variable or secret.");
            if (!vars.TryGetValue(name, out var value))
                throw new ControlFlowException($"'{part}' reads ${{{name}}}, which is not set at this point of the run.");
            return Text(value);
        });
    }

    /// <summary>How a stored value reads in a condition: booleans as <c>true</c>/<c>false</c>.</summary>
    public static string Text(object? value) => value switch
    {
        null      => string.Empty,
        bool b    => b ? "true" : "false",
        IFormattable f => f.ToString(null, CultureInfo.InvariantCulture),
        _         => value.ToString() ?? string.Empty,
    };

    /// <summary>True or false for already-resolved values; a bad operator or number throws.</summary>
    public static bool Evaluate(string left, string? op, string right, bool ignoreCase)
    {
        var cmp = ignoreCase ? StringComparison.OrdinalIgnoreCase : StringComparison.Ordinal;
        switch (op?.Trim())
        {
            case "equals":     return string.Equals(left, right, cmp);
            case "notEquals":  return !string.Equals(left, right, cmp);
            case "contains":   return left.Contains(right, cmp);
            case "startsWith": return left.StartsWith(right, cmp);
            case "endsWith":   return left.EndsWith(right, cmp);
            case "isEmpty":    return string.IsNullOrWhiteSpace(left);
            case "notEmpty":   return !string.IsNullOrWhiteSpace(left);
            case "gt":  return Number(left, "left") >  Number(right, "right");
            case "gte": return Number(left, "left") >= Number(right, "right");
            case "lt":  return Number(left, "left") <  Number(right, "right");
            case "lte": return Number(left, "left") <= Number(right, "right");
            case null or "":
                throw new ControlFlowException("'op' is required.");
            default:
                throw new ControlFlowException(
                    $"'op' is '{op}'; it must be one of {string.Join(", ", Operators)}.");
        }
    }

    /// <summary>Most conditions one step may hold: <c>left</c> … <c>left9</c>.</summary>
    public const int MaxConditions = 9;

    /// <summary>The parameter names of condition <paramref name="n"/> (1 = left/op/right, 2 = left2/op2/right2 ...).</summary>
    public static (string Left, string Op, string Right) Names(int n) =>
        n == 1 ? ("left", "op", "right") : ($"left{n}", $"op{n}", $"right{n}");

    /// <summary>
    /// Checks every condition a step holds and combines them with <c>match</c>: <c>all</c> (the
    /// default) or <c>any</c>. Returns the result and a readable account for the run log. A
    /// reference that is not set, a bad operator or a bad number throws, naming the condition.
    /// </summary>
    public static (bool Holds, string Account) EvaluateAll(
        Func<string, string> raw, IReadOnlyDictionary<string, object?> vars)
    {
        var match = raw("match").Trim();
        if (match.Length == 0) match = "all";
        if (match is not ("all" or "any"))
            throw new ControlFlowException($"'match' is '{match}'; it must be all or any.");
        var ignoreCase = raw("ignoreCase").Trim().Equals("true", StringComparison.OrdinalIgnoreCase);

        var parts = new List<string>();
        bool? result = null;
        for (int n = 1; n <= MaxConditions; n++)
        {
            var (l, o, r) = Names(n);
            if (n > 1 && raw(l).Length == 0 && raw(o).Length == 0) continue;
            var left  = Resolve(raw(l), vars, l);
            var right = Resolve(raw(r), vars, r);
            bool holds;
            try { holds = Evaluate(left, raw(o), right, ignoreCase); }
            catch (ControlFlowException ex) when (n > 1)
            { throw new ControlFlowException($"condition {n}: {ex.Message.Replace("'op'", $"'{o}'").Replace("'left'", $"'{l}'").Replace("'right'", $"'{r}'")}"); }
            parts.Add($"'{left}' {raw(o).Trim()} '{right}' is {(holds ? "true" : "false")}");
            result = result is null ? holds : match == "all" ? result.Value && holds : result.Value || holds;
        }
        var account = parts.Count == 1 ? parts[0] : $"{match}: {string.Join("; ", parts)}";
        return (result ?? false, account);
    }

    private static decimal Number(string value, string part) =>
        decimal.TryParse(value.Trim(), NumberStyles.Number, CultureInfo.InvariantCulture, out var n)
            ? n
            : throw new ControlFlowException($"'{part}' is '{value}', which is not a number.");
}
