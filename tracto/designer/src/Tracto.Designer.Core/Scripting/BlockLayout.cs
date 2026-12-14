namespace Tracto.Designer.Core.Scripting;

/// <summary>What a row is in an if / elseif / else / endif block.</summary>
public enum BlockRole { Step, If, ElseIf, Else, EndIf }

/// <summary>
/// How one step sits in the blocks around it: how deep it is, which marker it is, a readable
/// summary of a marker's condition, and what is wrong with the marker's pairing, if anything.
/// </summary>
public sealed record BlockLine(int Depth, BlockRole Role, string Summary, string? Error);

/// <summary>
/// Lays the flat step list out as blocks, so the editor can indent what an if contains and say
/// in words what each branch checks.
/// </summary>
public static class BlockLayout
{
    public static IReadOnlyList<BlockLine> Describe(IReadOnlyList<ScriptStep> steps)
    {
        var lines = new BlockLine[steps.Count];
        var open = new Stack<(int Index, bool HasElse)>();

        for (var i = 0; i < steps.Count; i++)
        {
            var step = steps[i];
            var role = RoleOf(step.Action);
            var depth = open.Count;
            string? error = null;

            switch (role)
            {
                case BlockRole.If:
                    open.Push((i, false));
                    break;
                case BlockRole.ElseIf or BlockRole.Else when open.Count == 0:
                    error = $"'{Name(role)}' has no 'if' before it.";
                    break;
                case BlockRole.ElseIf:
                    depth = open.Count - 1;
                    if (open.Peek().HasElse) error = "'elseif' comes after the 'else'; it must come before it.";
                    break;
                case BlockRole.Else:
                    depth = open.Count - 1;
                    var top = open.Pop();
                    if (top.HasElse) error = $"a second 'else' for the 'if' at step {steps[top.Index].StepNumber}.";
                    open.Push((top.Index, true));
                    break;
                case BlockRole.EndIf when open.Count == 0:
                    error = "'endif' has no 'if' before it.";
                    break;
                case BlockRole.EndIf:
                    open.Pop();
                    depth = open.Count;
                    break;
            }

            lines[i] = new BlockLine(depth, role, Summarise(role, step.Parameters), error);
        }

        foreach (var (index, _) in open)
            lines[index] = lines[index] with { Error = "'if' has no 'endif'." };

        return lines;
    }

    public static BlockRole RoleOf(string? action) => action?.Trim().ToLowerInvariant() switch
    {
        ActionCatalog.IfAction => BlockRole.If,
        ActionCatalog.ElseIfAction => BlockRole.ElseIf,
        ActionCatalog.ElseAction => BlockRole.Else,
        ActionCatalog.EndIfAction => BlockRole.EndIf,
        _ => BlockRole.Step,
    };

    /// <summary>
    /// The condition in words, for example <c>if ${param.role} equals "Manager"</c>. Several
    /// conditions are joined by "and" or "or" as match says.
    /// </summary>
    public static string Summarise(BlockRole role, IReadOnlyDictionary<string, string?> p)
    {
        switch (role)
        {
            case BlockRole.Else: return "else";
            case BlockRole.EndIf: return "end if";
            case BlockRole.Step: return string.Empty;
        }

        string Value(string name) => p.TryGetValue(name, out var v) ? v ?? "" : "";
        var parts = new List<string>();
        for (var n = 1; n <= ActionCatalog.MaxConditions; n++)
        {
            var (l, o, r) = ActionCatalog.ConditionNames(n);
            if (n > 1 && !p.ContainsKey(l) && !p.ContainsKey(o)) continue;
            var op = Value(o).Trim();
            parts.Add(op is "isEmpty" or "notEmpty"
                ? $"{Value(l)} {Words(op)}"
                : $"{Value(l)} {Words(op)} \"{Value(r)}\"");
        }

        var joiner = Value("match").Trim() == "any" ? " or " : " and ";
        var text = string.Join(joiner, parts);
        if (bool.TryParse(Value("ignoreCase"), out var ic) && ic) text += " (any case)";
        return (role == BlockRole.If ? "if " : "else if ") + text;
    }

    private static string Words(string op) => op switch
    {
        "equals" => "equals",
        "notEquals" => "does not equal",
        "contains" => "contains",
        "startsWith" => "starts with",
        "endsWith" => "ends with",
        "isEmpty" => "is empty",
        "notEmpty" => "is not empty",
        "gt" => ">",
        "gte" => ">=",
        "lt" => "<",
        "lte" => "<=",
        "" => "?",
        _ => op,
    };

    private static string Name(BlockRole role) => role == BlockRole.ElseIf ? "elseif" : "else";
}
