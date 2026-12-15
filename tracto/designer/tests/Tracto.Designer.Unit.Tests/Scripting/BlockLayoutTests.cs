using FluentAssertions;
using Tracto.Designer.Core.Scripting;
using Xunit;

namespace Tracto.Designer.Unit.Tests.Scripting;

public sealed class BlockLayoutTests
{
    private static ScriptStep S(int n, string action, params (string K, string V)[] p) => new()
    {
        StepNumber = n,
        Action = action,
        Parameters = p.ToDictionary(x => x.K, x => (string?)x.V),
    };

    [Fact]
    public void Steps_inside_a_block_are_indented_and_markers_are_not()
    {
        var lines = BlockLayout.Describe(
        [
            S(1, "if", ("left", "${param.role}"), ("op", "equals"), ("right", "Manager")),
            S(2, "delay"),
            S(3, "if", ("left", "${x}"), ("op", "isEmpty")),
            S(4, "delay"),
            S(5, "endif"),
            S(6, "elseif", ("left", "${param.role}"), ("op", "equals"), ("right", "Developer")),
            S(7, "delay"),
            S(8, "else"),
            S(9, "delay"),
            S(10, "endif"),
            S(11, "delay"),
        ]);

        lines.Select(l => l.Depth).Should().Equal(0, 1, 1, 2, 1, 0, 1, 0, 1, 0, 0);
        lines.Should().OnlyContain(l => l.Error == null);
        lines[0].Summary.Should().Be("if ${param.role} equals \"Manager\"");
        lines[2].Summary.Should().Be("if ${x} is empty");
        lines[5].Summary.Should().Be("else if ${param.role} equals \"Developer\"");
        lines[7].Summary.Should().Be("else");
    }

    [Fact]
    public void Several_conditions_are_joined_by_match()
    {
        var p = new Dictionary<string, string?>
        {
            ["match"] = "any", ["left"] = "a", ["op"] = "equals", ["right"] = "b",
            ["left2"] = "c", ["op2"] = "gt", ["right2"] = "5", ["ignoreCase"] = "true",
        };
        BlockLayout.Summarise(BlockRole.If, p).Should().Be("if a equals \"b\" or c > \"5\" (any case)");
    }

    [Fact]
    public void Pairing_mistakes_are_marked_on_the_row()
    {
        var lines = BlockLayout.Describe([S(1, "else"), S(2, "if", ("left", "a"), ("op", "isEmpty")), S(3, "delay")]);
        lines[0].Error.Should().Contain("no 'if'");
        lines[1].Error.Should().Contain("no 'endif'");
        lines[2].Error.Should().BeNull();
    }

    [Fact]
    public void A_segment_says_when_it_runs()
    {
        var seg = new ScriptSegment { Name = "Manager" };
        seg.WhenSummary.Should().Be("Runs every time");
        seg.WhenLeft = "${param.role.value}";
        seg.WhenOp = "equals";
        seg.WhenRight = "Manager";
        seg.WhenSummary.Should().Be("Runs when ${param.role.value} equals \"Manager\"");
        seg.Title.Should().Contain("conditional");
        seg.When.Should().ContainKey("op");

        seg.WhenOp = "";
        seg.WhenLeft = "";
        seg.WhenRight = "";
        seg.When.Should().BeNull();
    }
}

public sealed class LoopLayoutTests
{
    private static ScriptStep S(int n, string action, params (string K, string V)[] p) => new()
    {
        StepNumber = n,
        Action = action,
        Parameters = p.ToDictionary(x => x.K, x => (string?)x.V),
    };

    [Fact]
    public void A_loop_indents_its_steps_and_says_what_each_marker_does()
    {
        var lines = BlockLayout.Describe(
        [
            S(1, "while", ("maxIterations", "500")),
            S(2, "http.post"),
            S(3, "break", ("left", "${next.done}"), ("op", "equals"), ("right", "true")),
            S(4, "finally"),
            S(5, "delay"),
            S(6, "endwhile"),
        ]);

        lines.Select(l => l.Depth).Should().Equal(0, 1, 1, 0, 1, 0);
        lines[0].Summary.Should().Be("repeat (at most 500 passes)");
        lines[2].Summary.Should().Be("leave the loop if ${next.done} equals \"true\"");
        lines[5].Summary.Should().Be("end loop");
        lines.Should().OnlyContain(l => l.Error == null);
    }

    [Fact]
    public void A_break_outside_a_loop_is_marked() =>
        BlockLayout.Describe([S(1, "break")])[0].Error.Should().Contain("not inside a loop");
}
