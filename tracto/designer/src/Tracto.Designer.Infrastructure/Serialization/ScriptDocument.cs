namespace Tracto.Designer.Infrastructure.Serialization;

using System.Collections.Generic;
using Tracto.Designer.Core.Scripting;

/// <summary>
/// The JSON shape of a script. A single-runtime script has targetRuntime and steps; a segmented
/// script has params and segments instead, and never a top-level targetRuntime.
/// </summary>
public static class ScriptDocument
{
    public static object Build(Script script) => script.IsSegmented ? Segmented(script) : Flat(script);

    // Property order is part of the published bytes: the Orchestrator hashes the payload and
    // refuses a re-publish of the same version with different bytes.
    private static object Flat(Script script) => new
    {
        id            = script.Id,
        name          = script.Name,
        version       = script.Version,
        targetRuntime = script.TargetRuntime,
        steps         = script.Steps.Select(s => new
        {
            stepNumber  = s.StepNumber,
            action      = s.Action,
            description = s.Description,
            condition   = s.Condition,
            parameters  = s.Parameters
        })
    };

    // loops is written only when the script has them, so a script without loops keeps its bytes.
    private static object Segmented(Script script)
    {
        var doc = new Dictionary<string, object?>
        {
            ["id"] = script.Id,
            ["name"] = script.Name,
            ["version"] = script.Version,
            ["params"] = script.Params,
        };
        if (script.Loops.Count > 0)
            doc["loops"] = script.Loops.Select(l => Loop(l, script.Segments)).ToList();
        doc["segments"] = script.Segments.Select(Segment);
        return doc;
    }

    // A loop names its segments by name, or by number when the name is empty or not unique, so the
    // file reads plainly and stays right when segments are moved.
    private static object Loop(SegmentLoop l, IList<ScriptSegment> segments)
    {
        object? Ref(ScriptSegment? g)
        {
            if (g is null) return null;
            var i = segments.IndexOf(g);
            if (i < 0) return null;
            var unique = !string.IsNullOrWhiteSpace(g.Name) &&
                         segments.Count(x => string.Equals(x.Name.Trim(), g.Name.Trim(), StringComparison.OrdinalIgnoreCase)) == 1 &&
                         !int.TryParse(g.Name.Trim(), out _);
            return unique ? g.Name.Trim() : i + 1;
        }
        var doc = new Dictionary<string, object?> { ["name"] = l.Name, ["from"] = Ref(l.From), ["to"] = Ref(l.To) };
        if (l.CheckAfter is not null && !ReferenceEquals(l.CheckAfter, l.From)) doc["checkAfter"] = Ref(l.CheckAfter);
        if (l.FinallyFrom is not null) doc["finallyFrom"] = Ref(l.FinallyFrom);
        if (!string.IsNullOrWhiteSpace(l.Item)) doc["item"] = l.Item;
        if (l.OnError != "continue") doc["onError"] = l.OnError;
        if (!string.IsNullOrWhiteSpace(l.MaxIterations)) doc["maxIterations"] = l.MaxIterations;
        if (!string.IsNullOrWhiteSpace(l.TimeoutMinutes)) doc["timeoutMinutes"] = l.TimeoutMinutes;
        doc["breakWhen"] = l.BreakWhen;
        foreach (var (k, raw) in l.Extra) doc[k] = System.Text.Json.Nodes.JsonNode.Parse(raw);
        return doc;
    }

    // mode is written only when set, so a segment that follows the browser host's own
    // configuration stays as it was.
    private static object Segment(ScriptSegment g)
    {
        var doc = new Dictionary<string, object?>
        {
            ["name"] = g.Name,
            ["runtime"] = g.Runtime
        };
        if (!string.IsNullOrWhiteSpace(g.Mode)) doc["mode"] = g.Mode;
        if (!string.IsNullOrWhiteSpace(g.Profile)) doc["profile"] = g.Profile.Trim();
        if (g.When is { Count: > 0 }) doc["when"] = g.When;
        doc["steps"] = Steps(g.Steps);
        return doc;
    }

    private static IEnumerable<object> Steps(IEnumerable<ScriptStep> steps) =>
        steps.Select(s => (object)new
        {
            stepNumber  = s.StepNumber,
            description = s.Description,
            action      = s.Action,
            condition   = s.Condition,
            parameters  = s.Parameters
        });
}
