namespace Tracto.Designer.Infrastructure.Serialization;

using System.IO;
using System.Text.Json;
using Tracto.Designer.Core.Scripting;

public sealed class JsonScriptSerializer : IScriptSerializer
{
    private static readonly JsonSerializerOptions _write = new() { WriteIndented = true };

    public string Serialize(Script script) => JsonSerializer.Serialize(ScriptDocument.Build(script), _write);

    /// <summary>
    /// Reads a script file: a single-runtime script (targetRuntime + steps), a segmented script
    /// (segments), or either of them wrapped as {"schemaVersion":"1","script":{...}}.
    /// </summary>
    public Script Deserialize(string content)
    {
        using var document = JsonDocument.Parse(content);
        var doc = document.RootElement;
        if (doc.TryGetProperty("script", out var inner) && inner.ValueKind == JsonValueKind.Object)
            doc = inner;

        if (doc.TryGetProperty("scripts", out _))
            throw new InvalidDataException(
                "This file lists several scripts under \"scripts\". Import one script file at a time, " +
                "or combine the scripts into one file with \"segments\".");

        var s = new Script
        {
            Id      = doc.GetProperty("id").GetString() ?? "",
            Name    = doc.GetProperty("name").GetString() ?? "",
            Version = doc.GetProperty("version").GetString() ?? ""
        };

        if (doc.TryGetProperty("segments", out var segmentsEl) && segmentsEl.ValueKind == JsonValueKind.Array)
        {
            if (segmentsEl.GetArrayLength() == 0)
                throw new InvalidDataException("\"segments\" is empty. A segmented script needs at least one segment.");
            if (doc.TryGetProperty("params", out var paramsEl) && paramsEl.ValueKind == JsonValueKind.Object)
            {
                foreach (var kv in paramsEl.EnumerateObject())
                    s.Params[kv.Name] = kv.Value.ValueKind switch
                    {
                        JsonValueKind.String => kv.Value.GetString() ?? "",
                        JsonValueKind.Null   => "",
                        _                    => kv.Value.GetRawText()
                    };
            }
            foreach (var segEl in segmentsEl.EnumerateArray())
            {
                var seg = new ScriptSegment
                {
                    Name    = segEl.TryGetProperty("name", out var n) ? n.GetString() ?? "" : "",
                    Runtime = (segEl.TryGetProperty("runtime", out var r) ? r.GetString() : null)?.ToLowerInvariant() ?? ""
                };
                if (segEl.TryGetProperty("mode", out var modeEl) && modeEl.ValueKind == JsonValueKind.String)
                    seg.Mode = modeEl.GetString()?.ToLowerInvariant() ?? "";
                if (segEl.TryGetProperty("profile", out var profileEl) && profileEl.ValueKind == JsonValueKind.String)
                    seg.Profile = profileEl.GetString() ?? "";
                if (segEl.TryGetProperty("when", out var whenEl) && whenEl.ValueKind == JsonValueKind.Object)
                    seg.When = whenEl.EnumerateObject().ToDictionary(
                        p => p.Name,
                        p => p.Value.ValueKind == JsonValueKind.String ? p.Value.GetString() : p.Value.GetRawText());
                if (segEl.TryGetProperty("steps", out var segSteps) && segSteps.ValueKind == JsonValueKind.Array)
                    foreach (var stepEl in segSteps.EnumerateArray())
                        seg.Steps.Add(ReadStep(stepEl));
                s.Segments.Add(seg);
            }
            if (doc.TryGetProperty("loops", out var loopsEl) && loopsEl.ValueKind == JsonValueKind.Array)
                foreach (var loopEl in loopsEl.EnumerateArray())
                    if (loopEl.ValueKind == JsonValueKind.Object)
                        s.Loops.Add(ReadLoop(loopEl, s.Segments));
            return s;
        }

        s.TargetRuntime = doc.GetProperty("targetRuntime").GetString() ?? "";
        if (doc.TryGetProperty("steps", out var stepsEl))
        {
            foreach (var stepEl in stepsEl.EnumerateArray())
                s.Steps.Add(ReadStep(stepEl));
        }
        return s;
    }

    // A segment named by its number counted from 1 or by its name; null when neither matches.
    private static ScriptSegment? SegmentRef(JsonElement el, IList<ScriptSegment> segments)
    {
        var text = el.ValueKind == JsonValueKind.String ? el.GetString() ?? "" : el.GetRawText();
        if (int.TryParse(text.Trim(), out var n))
            return n >= 1 && n <= segments.Count ? segments[n - 1] : null;
        var hits = segments.Where(g => string.Equals(g.Name.Trim(), text.Trim(), StringComparison.OrdinalIgnoreCase)).ToList();
        return hits.Count == 1 ? hits[0] : null;
    }

    private static SegmentLoop ReadLoop(JsonElement el, IList<ScriptSegment> segments)
    {
        static string Text(JsonElement v) => v.ValueKind == JsonValueKind.String ? v.GetString() ?? "" : v.GetRawText();
        var loop = new SegmentLoop();
        foreach (var p in el.EnumerateObject())
        {
            switch (p.Name)
            {
                case "name":           loop.Name = Text(p.Value); break;
                case "from":           loop.From = SegmentRef(p.Value, segments); break;
                case "to":             loop.To = SegmentRef(p.Value, segments); break;
                case "checkAfter":     loop.CheckAfter = SegmentRef(p.Value, segments); break;
                case "finallyFrom":    loop.FinallyFrom = SegmentRef(p.Value, segments); break;
                case "onError":        loop.OnError = Text(p.Value); break;
                case "maxIterations":  loop.MaxIterations = Text(p.Value); break;
                case "timeoutMinutes": loop.TimeoutMinutes = Text(p.Value); break;
                case "item":           loop.Item = Text(p.Value); break;
                case "breakWhen" when p.Value.ValueKind == JsonValueKind.Object:
                    loop.BreakWhen = p.Value.EnumerateObject().ToDictionary(
                        w => w.Name, w => (string?)(w.Value.ValueKind == JsonValueKind.String ? w.Value.GetString() : w.Value.GetRawText()));
                    break;
                default:               loop.Extra[p.Name] = p.Value.GetRawText(); break;
            }
        }
        return loop;
    }

    private static ScriptStep ReadStep(JsonElement stepEl)
    {
        var step = new ScriptStep
        {
            StepNumber  = stepEl.GetProperty("stepNumber").GetInt32(),
            Description = stepEl.TryGetProperty("description", out var d) ? d.GetString() ?? "" : "",
            Action      = stepEl.TryGetProperty("action", out var a) ? a.GetString() ?? "" : "",
            Condition   = stepEl.TryGetProperty("condition", out var c) && c.ValueKind != JsonValueKind.Null
                            ? c.GetString() : null
        };
        if (stepEl.TryGetProperty("parameters", out var pEl) && pEl.ValueKind == JsonValueKind.Object)
        {
            foreach (var kv in pEl.EnumerateObject())
                step.Parameters[kv.Name] = kv.Value.ValueKind == JsonValueKind.Null
                    ? null : kv.Value.GetString();
        }
        return step;
    }
}
