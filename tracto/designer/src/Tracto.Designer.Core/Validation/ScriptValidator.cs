namespace Tracto.Designer.Core.Validation;

using System.Text.RegularExpressions;
using Tracto.Designer.Core.Scripting;
using static ValidationSeverity;

public sealed class ScriptValidator : IScriptValidator
{
    private static readonly Regex SemVer = new(@"^\d+\.\d+\.\d+$", RegexOptions.Compiled);

    // A profile name becomes a folder name on the worker, so it is kept to safe characters.
    private static readonly Regex ProfileNamePattern =
        new(@"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$", RegexOptions.Compiled);

    private static Regex ProfileName() => ProfileNamePattern;

    public ScriptValidationResult Validate(Script script)
    {
        var errors = new List<ValidationError>();

        // Script-level checks
        if (string.IsNullOrWhiteSpace(script.Id))
            errors.Add(new("VAL-001", Error, "Script Id is required."));
        if (string.IsNullOrWhiteSpace(script.Name))
            errors.Add(new("VAL-002", Error, "Script Name is required."));
        if (string.IsNullOrWhiteSpace(script.Version) || !SemVer.IsMatch(script.Version))
            errors.Add(new("VAL-003", Error, "Script Version must follow semver format (e.g. 1.0.0)."));

        if (script.IsSegmented)
            ValidateSegmented(script, errors);
        else
            ValidateFlat(script, errors);

        ValidateDataFlow(script, errors);

        return new ScriptValidationResult(errors);
    }

    private static void ValidateFlat(Script script, List<ValidationError> errors)
    {
        if (string.IsNullOrWhiteSpace(script.TargetRuntime))
            errors.Add(new("VAL-004", Error, "TargetRuntime is required (desktop, browser, or terminal)."));

        // Empty script warning
        if (script.Steps.Count == 0)
            errors.Add(new("VAL-005", Warning, "Script has no steps. Add steps before publishing."));

        ValidateSteps(script.Steps, "", errors);
        ValidateBlocks(script.TargetRuntime, script.Steps, "", errors);
    }

    /// <summary>
    /// A segment's "when" is checked by the Orchestrator before the segment is queued. It takes the
    /// keys of an if step and reads only <c>${param.name}</c> values (job parameters and earlier
    /// segments' outputs).
    /// </summary>
    private static void ValidateWhen(Dictionary<string, string?> when, string label, List<ValidationError> errors)
    {
        var known = new HashSet<string>(ActionCatalog.ConditionOptional) { "left", "op" };
        foreach (var key in when.Keys)
            if (!known.Contains(key))
                errors.Add(new("VAL-050", Error, $"{label}: when has an unknown field '{key}' (left, op, right, left2 ... right9, match, ignoreCase)."));
        foreach (var (_, message) in StepRules.ConditionProblems(when))
            errors.Add(new("VAL-050", Error, $"{label}: when: {message}"));
        foreach (var value in when.Values)
            foreach (System.Text.RegularExpressions.Match m in System.Text.RegularExpressions.Regex.Matches(value ?? "", @"\$\{([^}]+)\}"))
                if (!m.Groups[1].Value.Trim().StartsWith("param.", StringComparison.Ordinal))
                    errors.Add(new("VAL-050", Error, $"{label}: when reads {m.Value}; a segment condition reads ${{param.<name>}} only."));
    }

    private sealed class OpenBlock
    {
        public int Step;
        public bool Loop;
        public int ElseStep;
        public int FinallyStep;
        public bool HasCondition;
        public bool HasBreak;
    }

    /// <summary>
    /// if / elseif / else / endif and while / finally / endwhile must pair up and nest without
    /// overlapping, and a loop needs a way out (a condition on its while or a break inside it),
    /// or the runtime refuses the run before its first step. Every runtime has them.
    /// </summary>
    private static void ValidateBlocks(string? runtime, IList<ScriptStep> steps, string prefix, List<ValidationError> errors)
    {
        var open = new List<OpenBlock>();
        foreach (var step in steps)
        {
            var action = (step.Action ?? "").Trim().ToLowerInvariant();
            if (!ActionCatalog.IsMarker(action)) continue;
            void Add(string message) => errors.Add(new("VAL-045", Error, $"{prefix}Step {step.StepNumber}: {message}", step.StepNumber));
            var top = open.Count > 0 ? open[^1] : null;
            var loop = open.LastOrDefault(b => b.Loop);
            switch (action)
            {
                case ActionCatalog.IfAction:
                    open.Add(new OpenBlock { Step = step.StepNumber });
                    break;
                case ActionCatalog.ElseIfAction or ActionCatalog.ElseAction or ActionCatalog.EndIfAction when top is null:
                    Add($"'{action}' has no 'if' before it.");
                    break;
                case ActionCatalog.EndIfAction when top!.Loop:
                    Add($"'endif' comes before the 'endwhile' of the loop at step {top.Step}.");
                    break;
                case ActionCatalog.ElseIfAction or ActionCatalog.ElseAction when top!.Loop:
                    Add($"'{action}' is inside the loop of step {top.Step} but its 'if' is outside it.");
                    break;
                case ActionCatalog.ElseIfAction when top!.ElseStep > 0:
                    Add($"'elseif' comes after the 'else' at step {top.ElseStep}; it must come before it.");
                    break;
                case ActionCatalog.ElseAction:
                    if (top!.ElseStep > 0) Add($"a second 'else' for the 'if' at step {top.Step}.");
                    else top.ElseStep = step.StepNumber;
                    break;
                case ActionCatalog.EndIfAction:
                    open.RemoveAt(open.Count - 1);
                    break;
                case ActionCatalog.WhileAction:
                    open.Add(new OpenBlock { Step = step.StepNumber, Loop = true, HasCondition = HasCondition(step) });
                    break;
                case ActionCatalog.BreakAction or ActionCatalog.ContinueAction when loop is null:
                    Add($"'{action}' is not inside a loop.");
                    break;
                case ActionCatalog.BreakAction:
                    loop!.HasBreak = true;
                    break;
                case ActionCatalog.FinallyAction when top is null:
                    Add("'finally' is not inside a loop.");
                    break;
                case ActionCatalog.FinallyAction when !top!.Loop:
                    Add($"'finally' is inside the 'if' at step {top.Step}; it must be directly inside its loop.");
                    break;
                case ActionCatalog.FinallyAction:
                    if (top!.FinallyStep > 0) Add($"a second 'finally' for the loop at step {top.Step}.");
                    else top.FinallyStep = step.StepNumber;
                    break;
                case ActionCatalog.EndWhileAction when top is null:
                    Add("'endwhile' has no 'while' before it.");
                    break;
                case ActionCatalog.EndWhileAction when !top!.Loop:
                    Add($"'endwhile' comes before the 'endif' of the 'if' at step {top.Step}.");
                    break;
                case ActionCatalog.EndWhileAction:
                    if (!top!.HasCondition && !top.HasBreak)
                        errors.Add(new("VAL-045", Error,
                            $"{prefix}Step {top.Step}: the loop has no way out; give its 'while' a condition or put a 'break' inside it.", top.Step));
                    open.RemoveAt(open.Count - 1);
                    break;
            }
        }
        foreach (var b in open)
            errors.Add(new("VAL-045", Error,
                $"{prefix}Step {b.Step}: '{(b.Loop ? "while" : "if")}' has no '{(b.Loop ? "endwhile" : "endif")}'.", b.Step));
    }

    private static bool HasCondition(ScriptStep step) =>
        (step.Parameters.TryGetValue("left", out var l) && !string.IsNullOrWhiteSpace(l)) ||
        (step.Parameters.TryGetValue("op", out var o) && !string.IsNullOrWhiteSpace(o));

    private static void ValidateSegmented(Script script, List<ValidationError> errors)
    {
        if (script.Steps.Count > 0)
            errors.Add(new("VAL-024", Error,
                "A segmented script keeps all steps inside its segments; remove the top-level steps."));

        foreach (var key in script.Params.Keys)
        {
            if (string.IsNullOrWhiteSpace(key))
                errors.Add(new("VAL-025", Error, "A parameter name is empty."));
        }

        for (int i = 0; i < script.Segments.Count; i++)
        {
            var seg = script.Segments[i];
            var label = $"Segment {i + 1} ({(string.IsNullOrWhiteSpace(seg.Name) ? "unnamed" : seg.Name)})";

            if (!ScriptSegment.Runtimes.Contains(seg.Runtime, StringComparer.OrdinalIgnoreCase))
                errors.Add(new("VAL-020", Error, $"{label}: runtime must be desktop, browser or terminal."));
            if (seg.Steps.Count == 0)
                errors.Add(new("VAL-021", Error, $"{label} has no steps."));

            if (!string.IsNullOrWhiteSpace(seg.Mode))
            {
                if (!seg.IsBrowser)
                    errors.Add(new("VAL-022", Error, $"{label}: mode applies to a browser segment only."));
                else if (!seg.Mode.Equals("headed", StringComparison.OrdinalIgnoreCase) &&
                         !seg.Mode.Equals("headless", StringComparison.OrdinalIgnoreCase))
                    errors.Add(new("VAL-022", Error, $"{label}: mode must be headed or headless."));
            }

            if (!string.IsNullOrWhiteSpace(seg.Profile))
            {
                if (!seg.IsBrowser)
                    errors.Add(new("VAL-026", Error, $"{label}: profile applies to a browser segment only."));
                else if (!ProfileName().IsMatch(seg.Profile.Trim()))
                    errors.Add(new("VAL-026", Error,
                        $"{label}: profile must be 1 to 64 characters of letters, digits, dash, underscore or dot."));
            }

            if (seg.When is not null) ValidateWhen(seg.When, label, errors);

            ValidateSteps(seg.Steps, label + ": ", errors);
            ValidateBlocks(seg.Runtime, seg.Steps, label + ": ", errors);
        }

        ValidateLoops(script, errors);
    }

    /// <summary>
    /// Segment loops: the Orchestrator refuses to publish a script whose loops break these rules.
    /// </summary>
    private static void ValidateLoops(Script script, List<ValidationError> errors)
    {
        var ranges = new List<(int From, int To, string Label)>();
        for (int i = 0; i < script.Loops.Count; i++)
        {
            var l = script.Loops[i];
            var label = $"Loop {i + 1} ({(string.IsNullOrWhiteSpace(l.Name) ? "unnamed" : l.Name)})";
            if (string.IsNullOrWhiteSpace(l.Name))
                errors.Add(new("VAL-051", Error, $"{label}: give the loop a name."));
            if (l.Range(script.Segments) is not { } r)
            {
                errors.Add(new("VAL-051", Error, $"{label}: choose its first and last segment."));
                continue;
            }
            if (r.From > r.To)
            {
                errors.Add(new("VAL-051", Error, $"{label}: its first segment comes after its last."));
                continue;
            }
            ranges.Add((r.From, r.To, label));
            int Index(ScriptSegment g) => script.Segments.IndexOf(g) + 1;
            if (l.CheckAfter is { } c && (Index(c) < r.From || Index(c) > r.To))
                errors.Add(new("VAL-051", Error, $"{label}: the break condition is checked after a segment of the loop; \"{c.Name}\" is outside it."));
            if (l.FinallyFrom is { } f && (Index(f) <= r.From || Index(f) > r.To))
                errors.Add(new("VAL-051", Error, $"{label}: the segments that run after every pass start inside the loop, after its first segment."));
            if (string.IsNullOrWhiteSpace(l.BreakLeft) || string.IsNullOrWhiteSpace(l.BreakOp))
                errors.Add(new("VAL-051", Error, $"{label}: a loop needs a break condition (a value and a check)."));
            else
                ValidateWhen(l.BreakWhen, label + " break condition", errors);
            if (!string.IsNullOrWhiteSpace(l.MaxIterations) && (!int.TryParse(l.MaxIterations, out var max) || max < 1 || max > 10_000_000))
                errors.Add(new("VAL-051", Error, $"{label}: the most passes must be a whole number from 1 to 10000000."));
            if (!string.IsNullOrWhiteSpace(l.TimeoutMinutes) &&
                (!double.TryParse(l.TimeoutMinutes, System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out var min) || min <= 0))
                errors.Add(new("VAL-051", Error, $"{label}: the time limit must be a number of minutes above 0."));
            if (!SegmentLoop.OnErrorOptions.Contains(l.OnError))
                errors.Add(new("VAL-051", Error, $"{label}: on a failed segment, continue or stop."));
            foreach (System.Text.RegularExpressions.Match m in System.Text.RegularExpressions.Regex.Matches(l.Item, @"\$\{([^}]+)\}"))
                if (!m.Groups[1].Value.Trim().StartsWith("param.", StringComparison.Ordinal))
                    errors.Add(new("VAL-051", Error, $"{label}: the item text reads {m.Value}; it reads ${{param.<name>}} only."));
        }
        ranges.Sort((a, b) => a.From.CompareTo(b.From));
        for (int i = 1; i < ranges.Count; i++)
            if (ranges[i].From <= ranges[i - 1].To)
                errors.Add(new("VAL-051", Error, $"{ranges[i - 1].Label} and {ranges[i].Label} overlap; loops may not overlap or nest."));
    }

    /// <summary>
    /// A reference nothing produces is left in the text by the runtimes rather than failing, so
    /// an unnoticed typo reaches the live run as the literal text of the reference.
    /// </summary>
    private static void ValidateDataFlow(Script script, List<ValidationError> errors)
    {
        if (script.IsSegmented)
        {
            for (int i = 0; i < script.Segments.Count; i++)
                CheckReferences(script, script.Segments[i], script.Segments[i].Steps,
                    $"Segment {i + 1} ({script.Segments[i].Name}): ", errors);
        }
        else
        {
            CheckReferences(script, null, script.Steps, "", errors);
        }
    }

    private static void CheckReferences(Script script, ScriptSegment? segment,
        IList<ScriptStep> steps, string prefix, List<ValidationError> errors)
    {
        var runtime = segment?.Runtime ?? script.TargetRuntime;
        foreach (var step in steps)
        {
            foreach (var missing in DataFlow.UnresolvedIn(script, segment, step))
                errors.Add(new("VAL-030", Error,
                    $"{prefix}Step {step.StepNumber} reads ${{{missing}}}, which nothing before it produces.",
                    step.StepNumber));

            // What the action itself takes: a missing parameter fails the step at run time, and
            // an unknown one is ignored in silence, so both are worth catching before publishing.
            foreach (var issue in StepRules.Check(runtime, step))
                errors.Add(new(issue.RuleId, issue.IsError ? Error : Warning,
                    $"{prefix}Step {step.StepNumber}: {issue.Message}", step.StepNumber));
        }
    }

    private static void ValidateSteps(IList<ScriptStep> steps, string prefix, List<ValidationError> errors)
    {
        for (int i = 0; i < steps.Count; i++)
        {
            var step = steps[i];
            int n = step.StepNumber;

            if (n != i + 1)
                errors.Add(new("VAL-010", Error, $"{prefix}Step at index {i} has StepNumber={n}; expected {i + 1}.", n));
            if (string.IsNullOrWhiteSpace(step.Description))
                errors.Add(new("VAL-011", Error, $"{prefix}Step {n} description is required.", n));
            if (string.IsNullOrWhiteSpace(step.Action))
                errors.Add(new("VAL-012", Error, $"{prefix}Step {n} action is required.", n));
        }
    }
}
