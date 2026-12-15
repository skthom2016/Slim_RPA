namespace Tracto.Designer.Core.Scripting;

/// <summary>One thing wrong with a step, and whether it will stop the run or merely waste it.</summary>
public sealed record StepIssue(string RuleId, bool IsError, string Message);

/// <summary>
/// Checks a step against what its action actually takes. Every one of these otherwise surfaces
/// only when the step runs: a missing parameter fails the step, an unknown one is ignored in
/// silence, and a step that names no element cannot resolve anything at all.
/// </summary>
public static class StepRules
{
    public static IReadOnlyList<StepIssue> Check(string runtime, ScriptStep step)
    {
        var issues = new List<StepIssue>();
        var definition = ActionCatalog.Find(runtime, step.Action);

        // An action outside the catalogue may still be valid, so nothing below can be judged.
        if (definition is null)
        {
            if (!string.IsNullOrWhiteSpace(step.Action))
                issues.Add(new("VAL-031", false,
                    $"action '{step.Action}' is not one the {Name(runtime)} runtime is known to have."));
            return issues;
        }

        CheckRequired(definition, step, issues);
        CheckUnknown(definition, step, issues);
        CheckElement(definition, step, issues);
        CheckStoreAs(definition, step, issues);
        CheckNumbers(runtime, step, issues);
        if (definition.Name == ActionCatalog.TerminalAction) CheckTerminal(step, issues);
        if (definition.Name is ActionCatalog.IfAction or ActionCatalog.ElseIfAction) CheckCondition(step, issues);
        if (definition.Name is ActionCatalog.WhileAction or ActionCatalog.BreakAction or ActionCatalog.ContinueAction)
            CheckLoopMarker(definition.Name, step, issues);
        return issues;
    }

    private static void CheckTerminal(ScriptStep step, List<StepIssue> issues)
    {
        string Value(string name) =>
            step.Parameters.TryGetValue(name, out var v) && !string.IsNullOrWhiteSpace(v) ? v.Trim() : "";

        if ((Value("command").Length > 0) == (Value("commandRef").Length > 0))
            issues.Add(new("VAL-041", true, "'shell.run' needs either a 'command' or a 'commandRef', not both."));

        var shell = Value("shell");
        if (shell.Length > 0 && !ActionCatalog.TerminalShells.Contains(shell.ToLowerInvariant()))
            issues.Add(new("VAL-042", true,
                $"'shell' must be one of {string.Join(", ", ActionCatalog.TerminalShells)}."));

        var codes = Value("okExitCodes");
        if (codes.Length > 0 && !codes.Contains("${", StringComparison.Ordinal) &&
            !codes.Split(',').All(c => int.TryParse(c.Trim(), out _)))
            issues.Add(new("VAL-043", true, "'okExitCodes' must be whole numbers separated by commas, for example 0,1."));

        foreach (var name in new[] { "workingDir", "timeoutMs", "okExitCodes", "shell", "commandRef" })
            if (Value(name).Contains("${secret:", StringComparison.OrdinalIgnoreCase))
                issues.Add(new("VAL-044", true, $"a secret can only be used in command, args or env, not in '{name}'."));
    }

    /// <summary>
    /// A while, break or continue checks a condition only when it gives one; a while's own options
    /// are a limit on passes, a time limit and what a failed pass does.
    /// </summary>
    private static void CheckLoopMarker(string action, ScriptStep step, List<StepIssue> issues)
    {
        var condition = step.Parameters
            .Where(kv => !ActionCatalog.LoopOptions.Contains(kv.Key))
            .ToDictionary(kv => kv.Key, kv => kv.Value);
        if (condition.Count > 0)
            foreach (var (rule, message) in ConditionProblems(condition))
                issues.Add(new(rule, true, message));
        if (action != ActionCatalog.WhileAction) return;

        string Value(string name) =>
            step.Parameters.TryGetValue(name, out var v) && v is not null ? v.Trim() : "";
        var max = Value("maxIterations");
        if (max.Length > 0 && (!int.TryParse(max, out var n) || n < 1))
            issues.Add(new("VAL-046", true, "'maxIterations' must be a whole number above 0 (default 100000)."));
        var minutes = Value("timeoutMinutes");
        if (minutes.Length > 0 && (!double.TryParse(minutes, System.Globalization.NumberStyles.Float,
                System.Globalization.CultureInfo.InvariantCulture, out var m) || m <= 0))
            issues.Add(new("VAL-046", true, "'timeoutMinutes' must be a number above 0."));
        var onError = Value("onError");
        if (onError.Length > 0 && onError is not ("continue" or "stop"))
            issues.Add(new("VAL-046", true, "'onError' must be continue (the default) or stop."));
    }

    private static void CheckCondition(ScriptStep step, List<StepIssue> issues)
    {
        foreach (var (rule, message) in ConditionProblems(step.Parameters))
            issues.Add(new(rule, true, message));
    }

    /// <summary>
    /// What is wrong with a set of conditions: an if or elseif step's parameters, or a segment's
    /// when. Each problem comes with its rule id.
    /// </summary>
    public static IEnumerable<(string Rule, string Message)> ConditionProblems(IReadOnlyDictionary<string, string?> p)
    {
        string Value(string name) => p.TryGetValue(name, out var v) ? v ?? "" : "";
        var match = Value("match").Trim();
        if (match.Length > 0 && match is not ("all" or "any"))
            yield return ("VAL-049", "'match' must be all or any.");
        var ignoreCase = Value("ignoreCase").Trim();
        if (ignoreCase.Length > 0 && !bool.TryParse(ignoreCase, out _))
            yield return ("VAL-049", "'ignoreCase' must be true or false.");

        for (var n = 1; n <= ActionCatalog.MaxConditions; n++)
        {
            var (l, o, r) = ActionCatalog.ConditionNames(n);
            if (n > 1 && !p.ContainsKey(l) && !p.ContainsKey(o) && !p.ContainsKey(r)) continue;
            var op = Value(o).Trim();
            if (!ActionCatalog.ConditionOperators.Contains(op))
                yield return ("VAL-046", $"'{o}' must be one of {string.Join(", ", ActionCatalog.ConditionOperators)}.");
            if (Value(l).Trim().Length == 0)
                yield return ("VAL-047", $"'{l}' is required.");
            if (op is not ("isEmpty" or "notEmpty") && Value(r).Length == 0)
                yield return ("VAL-047", $"'{r}' is needed to compare with when '{o}' is '{op}'.");
            foreach (var name in new[] { l, r })
                if (Value(name).Contains("${env:", StringComparison.OrdinalIgnoreCase) ||
                    Value(name).Contains("${secret:", StringComparison.OrdinalIgnoreCase))
                    yield return ("VAL-048", $"a condition may not read a variable or secret ('{name}').");
        }
    }

    private static void CheckRequired(ActionDefinition definition, ScriptStep step, List<StepIssue> issues)
    {
        foreach (var name in definition.Required)
        {
            if (!step.Parameters.TryGetValue(name, out var value))
                issues.Add(new("VAL-032", true, $"'{definition.Name}' needs a '{name}' parameter."));
            else if (string.IsNullOrWhiteSpace(value))
                issues.Add(new("VAL-033", true, $"'{name}' is empty, and '{definition.Name}' needs a value for it."));
        }
    }

    private static void CheckUnknown(ActionDefinition definition, ScriptStep step, List<StepIssue> issues)
    {
        foreach (var name in step.Parameters.Keys)
        {
            if (name == ActionCatalog.StoreAs) continue;
            if (definition.AllParameters.Contains(name, StringComparer.Ordinal)) continue;
            issues.Add(new("VAL-034", false,
                $"'{definition.Name}' does not use a '{name}' parameter, so it is ignored."));
        }
    }

    private static void CheckElement(ActionDefinition definition, ScriptStep step, List<StepIssue> issues)
    {
        if (!definition.NeedsElement) return;

        var named = ActionCatalog.ElementSelectors
            .Where(s => step.Parameters.TryGetValue(s, out var v) && !string.IsNullOrWhiteSpace(v))
            .ToList();

        if (named.Count == 0)
        {
            issues.Add(new("VAL-035", true,
                $"'{definition.Name}' works on an element but names none. Add one of: "
                + string.Join(", ", ActionCatalog.ElementSelectors) + "."));
        }
        else if (named.Count > 1)
        {
            issues.Add(new("VAL-036", false,
                $"the element is named {named.Count} ways ({string.Join(", ", named)}); "
                + $"only '{named[0]}' is used."));
        }

        // A name on its own qualifies nothing.
        if (step.Parameters.TryGetValue("name", out var roleName) && !string.IsNullOrWhiteSpace(roleName)
            && !(step.Parameters.TryGetValue("role", out var role) && !string.IsNullOrWhiteSpace(role)))
        {
            issues.Add(new("VAL-037", false,
                "'name' describes a 'role' and does nothing on its own. Add a 'role', or name the element another way."));
        }
    }

    private static void CheckStoreAs(ActionDefinition definition, ScriptStep step, List<StepIssue> issues)
    {
        if (DataFlow.StoreAsOf(step) is null) return;
        if (definition.ProducesData) return;
        issues.Add(new("VAL-038", false,
            $"'{definition.Name}' produces no data, so naming its result publishes nothing."));
    }

    private static void CheckNumbers(string runtime, ScriptStep step, List<StepIssue> issues)
    {
        foreach (var name in ActionCatalog.NumericParameters)
        {
            if (!step.Parameters.TryGetValue(name, out var raw) || string.IsNullOrWhiteSpace(raw)) continue;
            if (raw.Contains("${", StringComparison.Ordinal)) continue;   // filled in at run time

            if (!int.TryParse(raw.Trim(), out var ms) || ms < 0)
            {
                issues.Add(new("VAL-039", true, $"'{name}' must be a whole number of milliseconds, not '{raw}'."));
                continue;
            }

            if (name == "ms" && IsDesktop(runtime) && ms > ActionCatalog.MaxDesktopDelayMs)
                issues.Add(new("VAL-040", true,
                    $"a desktop delay cannot be longer than {ActionCatalog.MaxDesktopDelayMs} ms."));
        }
    }

    private static bool IsDesktop(string runtime) =>
        string.IsNullOrWhiteSpace(runtime) || runtime.Equals("desktop", StringComparison.OrdinalIgnoreCase);

    private static string Name(string runtime) => IsDesktop(runtime) ? "desktop" : runtime.ToLowerInvariant();
}
