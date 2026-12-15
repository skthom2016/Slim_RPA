namespace Tracto.Designer.Core.Scripting;

/// <summary>What a row is in an if / elseif / else / endif block or a while ... endwhile loop.</summary>
public enum BlockRole { Step, If, ElseIf, Else, EndIf, While, Break, Continue, Finally, EndWhile }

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
        var open = new Stack<(int Index, bool HasElse, bool Loop)>();

        for (var i = 0; i < steps.Count; i++)
        {
            var step = steps[i];
            var role = RoleOf(step.Action);
            var depth = open.Count;
            string? error = null;

            switch (role)
            {
                case BlockRole.If:
                    open.Push((i, false, false));
                    break;
                case BlockRole.While:
                    open.Push((i, false, true));
                    break;
                case BlockRole.ElseIf or BlockRole.Else when open.Count == 0 || open.Peek().Loop:
                    error = $"'{Name(role)}' has no 'if' before it.";
                    break;
                case BlockRole.Finally when open.Count == 0 || !open.Peek().Loop:
                    error = "'finally' must be directly inside its loop.";
                    break;
                case BlockRole.Finally:
                    depth = open.Count - 1;
                    break;
                case BlockRole.Break or BlockRole.Continue when !open.Any(o => o.Loop):
                    error = $"'{(role == BlockRole.Break ? "break" : "continue")}' is not inside a loop.";
                    break;
                case BlockRole.EndWhile when open.Count == 0 || !open.Peek().Loop:
                    error = "'endwhile' has no 'while' before it.";
                    break;
                case BlockRole.EndWhile:
                    open.Pop();
                    depth = open.Count;
                    break;
                case BlockRole.ElseIf:
                    depth = open.Count - 1;
                    if (open.Peek().HasElse) error = "'elseif' comes after the 'else'; it must come before it.";
                    break;
                case BlockRole.Else:
                    depth = open.Count - 1;
                    var top = open.Pop();
                    if (top.HasElse) error = $"a second 'else' for the 'if' at step {steps[top.Index].StepNumber}.";
                    open.Push((top.Index, true, false));
                    break;
                case BlockRole.EndIf when open.Count == 0 || open.Peek().Loop:
                    error = "'endif' has no 'if' before it.";
                    break;
                case BlockRole.EndIf:
                    open.Pop();
                    depth = open.Count;
                    break;
            }

            lines[i] = new BlockLine(depth, role, Summarise(role, step.Parameters), error);
        }

        foreach (var (index, _, loop) in open)
            lines[index] = lines[index] with { Error = loop ? "'while' has no 'endwhile'." : "'if' has no 'endif'." };

        return lines;
    }

    public static BlockRole RoleOf(string? action) => action?.Trim().ToLowerInvariant() switch
    {
        ActionCatalog.IfAction => BlockRole.If,
        ActionCatalog.ElseIfAction => BlockRole.ElseIf,
        ActionCatalog.ElseAction => BlockRole.Else,
        ActionCatalog.EndIfAction => BlockRole.EndIf,
        ActionCatalog.WhileAction => BlockRole.While,
        ActionCatalog.BreakAction => BlockRole.Break,
        ActionCatalog.ContinueAction => BlockRole.Continue,
        ActionCatalog.FinallyAction => BlockRole.Finally,
        ActionCatalog.EndWhileAction => BlockRole.EndWhile,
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
            case BlockRole.EndWhile: return "end loop";
            case BlockRole.Finally: return "finally (runs after every pass)";
            case BlockRole.Step: return string.Empty;
        }

        string Value(string name) => p.TryGetValue(name, out var v) ? v ?? "" : "";
        var hasCondition = Value("left").Trim().Length > 0 || Value("op").Trim().Length > 0;
        if (role is BlockRole.While or BlockRole.Break or BlockRole.Continue && !hasCondition)
            return role switch
            {
                BlockRole.While => "repeat" + LoopOptions(p),
                BlockRole.Break => "leave the loop",
                _ => "next pass",
            };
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
        return role switch
        {
            BlockRole.If => "if " + text,
            BlockRole.ElseIf => "else if " + text,
            BlockRole.While => "while " + text + LoopOptions(p),
            BlockRole.Break => "leave the loop if " + text,
            _ => "next pass if " + text,
        };
    }

    /// <summary>A while's limit and what a failed pass does, in words.</summary>
    private static string LoopOptions(IReadOnlyDictionary<string, string?> p)
    {
        var parts = new List<string>();
        if (p.TryGetValue("maxIterations", out var max) && !string.IsNullOrWhiteSpace(max)) parts.Add($"at most {max.Trim()} passes");
        if (p.TryGetValue("timeoutMinutes", out var min) && !string.IsNullOrWhiteSpace(min)) parts.Add($"at most {min.Trim()} min");
        if (p.TryGetValue("onError", out var on) && on?.Trim() == "stop") parts.Add("a failure stops the run");
        return parts.Count == 0 ? "" : " (" + string.Join(", ", parts) + ")";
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
