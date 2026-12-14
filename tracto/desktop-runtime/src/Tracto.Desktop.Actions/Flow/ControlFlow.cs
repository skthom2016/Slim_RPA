#nullable enable
using System.Globalization;
using System.Text.RegularExpressions;

namespace Tracto.Desktop.Actions.Flow;

/// <summary>Raised when a script's blocks or a condition cannot be used; the message names the step.</summary>
public sealed class ControlFlowException(string message) : Exception(message);

/// <summary>
/// Where each block marker's partner is. Built once before the first step, so a script whose
/// blocks do not pair up fails before it touches the screen.
/// </summary>
public sealed class BlockPlan
{
    private readonly Dictionary<int, int> _elseOf = new();
    private readonly Dictionary<int, int> _endOf  = new();

    /// <summary>The <c>else</c> that belongs to the <c>if</c> at <paramref name="ifIndex"/>, if it has one.</summary>
    public bool TryGetElse(int ifIndex, out int elseIndex) => _elseOf.TryGetValue(ifIndex, out elseIndex);

    /// <summary>The <c>endif</c> that closes the <c>if</c> or <c>else</c> at <paramref name="index"/>.</summary>
    public int EndOf(int index) => _endOf[index];

    internal void SetElse(int ifIndex, int elseIndex) => _elseOf[ifIndex] = elseIndex;
    internal void SetEnd(int index, int endIndex) => _endOf[index] = endIndex;
}

/// <summary>
/// If / else / endif inside one segment. The step list stays flat: a block is a pair of marker
/// steps, and the engine moves a position counter instead of walking the list once.
/// </summary>
public static class ControlFlow
{
    public const string If    = "if";
    public const string Else  = "else";
    public const string EndIf = "endif";

    public static bool IsMarker(string? action) =>
        action is not null &&
        (action.Equals(If, StringComparison.OrdinalIgnoreCase) ||
         action.Equals(Else, StringComparison.OrdinalIgnoreCase) ||
         action.Equals(EndIf, StringComparison.OrdinalIgnoreCase));

    /// <summary>
    /// Pairs every <c>if</c> with its optional <c>else</c> and its <c>endif</c>.
    /// <paramref name="steps"/> are (stepNumber, action) in script order.
    /// </summary>
    public static BlockPlan Plan(IReadOnlyList<(int StepNumber, string Action)> steps)
    {
        var plan = new BlockPlan();
        var open = new Stack<(int IfIndex, int? ElseIndex)>();

        for (int i = 0; i < steps.Count; i++)
        {
            var (number, action) = steps[i];
            if (action.Equals(If, StringComparison.OrdinalIgnoreCase))
            {
                open.Push((i, null));
            }
            else if (action.Equals(Else, StringComparison.OrdinalIgnoreCase))
            {
                if (open.Count == 0)
                    throw new ControlFlowException($"Step {number}: 'else' has no 'if' before it.");
                var top = open.Pop();
                if (top.ElseIndex is not null)
                    throw new ControlFlowException(
                        $"Step {number}: a second 'else' for the 'if' at step {steps[top.IfIndex].StepNumber}.");
                open.Push((top.IfIndex, i));
            }
            else if (action.Equals(EndIf, StringComparison.OrdinalIgnoreCase))
            {
                if (open.Count == 0)
                    throw new ControlFlowException($"Step {number}: 'endif' has no 'if' before it.");
                var (ifIndex, elseIndex) = open.Pop();
                plan.SetEnd(ifIndex, i);
                if (elseIndex is int e)
                {
                    plan.SetElse(ifIndex, e);
                    plan.SetEnd(e, i);
                }
            }
        }

        if (open.Count > 0)
            throw new ControlFlowException(
                $"Step {steps[open.Peek().IfIndex].StepNumber}: 'if' has no 'endif'.");
        return plan;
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

    private static decimal Number(string value, string part) =>
        decimal.TryParse(value.Trim(), NumberStyles.Number, CultureInfo.InvariantCulture, out var n)
            ? n
            : throw new ControlFlowException($"'{part}' is '{value}', which is not a number.");
}
