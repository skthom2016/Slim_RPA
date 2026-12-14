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

    public static bool IsMarker(string? action) =>
        action is not null &&
        (Is(action, If) || Is(action, ElseIf) || Is(action, Else) || Is(action, EndIf));

    public static bool Is(string? action, string marker) =>
        action is not null && action.Trim().Equals(marker, StringComparison.OrdinalIgnoreCase);

    /// <summary>
    /// Pairs every <c>if</c> with its <c>elseif</c>s, its optional <c>else</c> and its <c>endif</c>.
    /// <paramref name="steps"/> are (stepNumber, action) in script order.
    /// </summary>
    public static BlockPlan Plan(IReadOnlyList<(int StepNumber, string Action)> steps)
    {
        var plan = new BlockPlan();
        var open = new Stack<(int IfIndex, List<int> Branches, int? ElseIndex)>();
        foreach (var (_, action) in steps) plan.AddAction(action);

        for (int i = 0; i < steps.Count; i++)
        {
            var (number, action) = steps[i];
            if (Is(action, If))
            {
                open.Push((i, [], null));
            }
            else if (Is(action, ElseIf) || Is(action, Else))
            {
                var name = Is(action, ElseIf) ? ElseIf : Else;
                if (open.Count == 0)
                    throw new ControlFlowException($"Step {number}: '{name}' has no 'if' before it.");
                var top = open.Peek();
                if (top.ElseIndex is int e)
                    throw new ControlFlowException(name == Else
                        ? $"Step {number}: a second 'else' for the 'if' at step {steps[top.IfIndex].StepNumber}."
                        : $"Step {number}: 'elseif' comes after the 'else' at step {steps[e].StepNumber}; it must come before it.");
                top.Branches.Add(i);
                if (name == Else)
                {
                    open.Pop();
                    open.Push((top.IfIndex, top.Branches, i));
                }
            }
            else if (Is(action, EndIf))
            {
                if (open.Count == 0)
                    throw new ControlFlowException($"Step {number}: 'endif' has no 'if' before it.");
                var (ifIndex, branches, elseIndex) = open.Pop();
                var chain = new List<int> { ifIndex };
                chain.AddRange(branches);
                for (int k = 0; k < chain.Count; k++)
                {
                    plan.SetNext(chain[k], k + 1 < chain.Count ? chain[k + 1] : i);
                    plan.SetEnd(chain[k], i);
                }
                if (elseIndex is int e) plan.SetElse(ifIndex, e);
            }
        }

        if (open.Count > 0)
            throw new ControlFlowException(
                $"Step {steps[open.Peek().IfIndex].StepNumber}: 'if' has no 'endif'.");
        return plan;
    }
}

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
