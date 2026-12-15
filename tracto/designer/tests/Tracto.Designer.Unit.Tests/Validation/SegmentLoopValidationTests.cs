namespace Tracto.Designer.Unit.Tests.Validation;

using FluentAssertions;
using Tracto.Designer.Core.Scripting;
using Tracto.Designer.Core.Validation;

public class SegmentLoopValidationTests
{
    private static readonly ScriptValidator V = new();

    private static Script Segments(int count)
    {
        var s = new Script { Id = "lp", Name = "Loop", Version = "1.0.0" };
        for (int i = 0; i < count; i++)
        {
            var g = new ScriptSegment { Name = $"Seg {i + 1}", Runtime = "terminal" };
            g.Steps.Add(new ScriptStep { StepNumber = 1, Action = "shell.run", Description = "d",
                Parameters = { ["shell"] = "powershell", ["command"] = "echo ${param.loop.index}" } });
            s.Segments.Add(g);
        }
        return s;
    }

    private static SegmentLoop Loop(Script s, int from, int to, string name = "items") => new()
    {
        Name = name, From = s.Segments[from - 1], To = s.Segments[to - 1],
        BreakLeft = "${param.next.done}", BreakOp = "equals", BreakRight = "true",
    };

    private static IEnumerable<string> LoopErrors(Script s) =>
        V.Validate(s).Errors.Where(e => e.RuleId == "VAL-051").Select(e => e.Message);

    [Fact]
    public void A_complete_loop_is_valid()
    {
        var s = Segments(4);
        var l = Loop(s, 2, 4);
        l.FinallyFrom = s.Segments[3];
        l.Item = "invoice ${param.next.Id}";
        s.Loops.Add(l);
        LoopErrors(s).Should().BeEmpty();
    }

    [Fact]
    public void A_loop_without_a_break_condition_is_refused()
    {
        var s = Segments(2);
        var l = Loop(s, 1, 2);
        l.BreakLeft = "";
        s.Loops.Add(l);
        LoopErrors(s).Should().ContainSingle(m => m.Contains("needs a break condition"));
    }

    [Fact]
    public void Overlapping_loops_and_a_reversed_range_are_refused()
    {
        var s = Segments(5);
        s.Loops.Add(Loop(s, 1, 3, "a"));
        s.Loops.Add(Loop(s, 3, 5, "b"));
        LoopErrors(s).Should().Contain(m => m.Contains("overlap"));

        var r = Segments(3);
        r.Loops.Add(Loop(r, 3, 1));
        LoopErrors(r).Should().Contain(m => m.Contains("comes after its last"));
    }

    [Fact]
    public void Check_and_finally_segments_must_be_inside_the_loop()
    {
        var s = Segments(4);
        var l = Loop(s, 2, 3);
        l.CheckAfter = s.Segments[0];
        l.FinallyFrom = s.Segments[1];
        s.Loops.Add(l);
        LoopErrors(s).Should().HaveCount(2);
    }

    [Fact]
    public void Limits_on_error_and_item_are_checked()
    {
        var s = Segments(2);
        var l = Loop(s, 1, 2);
        l.MaxIterations = "lots";
        l.TimeoutMinutes = "0";
        l.OnError = "retry";
        l.Item = "row ${next.Id}";
        s.Loops.Add(l);
        LoopErrors(s).Should().HaveCount(4);
    }

    [Fact]
    public void Param_loop_values_resolve_inside_the_loop_only()
    {
        var s = Segments(3);
        s.Loops.Add(Loop(s, 2, 3));
        DataFlow.UnresolvedIn(s, s.Segments[0], s.Segments[0].Steps[0]).Should().Contain("param.loop.index");
        DataFlow.UnresolvedIn(s, s.Segments[1], s.Segments[1].Steps[0]).Should().BeEmpty();
        s.Segments[1].LoopLabel.Should().BeEmpty("only the editor sets the label");
    }
}
