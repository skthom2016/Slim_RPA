namespace Tracto.Designer.Unit.Tests.Validation;

using FluentAssertions;
using Tracto.Designer.Core.Scripting;
using Tracto.Designer.Core.Validation;

public class LoopValidationTests
{
    private static readonly ScriptValidator V = new();

    private static Script Desktop(params (string Action, Dictionary<string, string?> Parameters)[] steps)
    {
        var s = new Script { Id = "test", Name = "Test", Version = "1.0.0", TargetRuntime = "desktop" };
        for (int i = 0; i < steps.Length; i++)
        {
            var step = new ScriptStep { StepNumber = i + 1, Description = "d", Action = steps[i].Action };
            foreach (var (k, v) in steps[i].Parameters) step.Parameters[k] = v;
            s.Steps.Add(step);
        }
        return s;
    }

    private static (string, Dictionary<string, string?>) M(string action, params (string K, string V)[] p) =>
        (action, p.ToDictionary(x => x.K, x => (string?)x.V));

    private static (string, Dictionary<string, string?>) Delay() => ("delay", new() { ["ms"] = "100" });

    private static (string, Dictionary<string, string?>) BreakWhenDone() =>
        M("break", ("left", "${next.done}"), ("op", "equals"), ("right", "true"));

    [Fact]
    public void A_loop_with_a_break_and_finally_is_valid() =>
        V.Validate(Desktop(M("while", ("maxIterations", "500"), ("onError", "stop")), Delay(), BreakWhenDone(),
            M("finally"), Delay(), M("endwhile"))).Errors.Where(e => e.RuleId != "VAL-030").Select(e => e.RuleId + " " + e.Message).Should().BeEmpty();

    [Fact]
    public void A_while_with_a_condition_needs_no_break() =>
        V.Validate(Desktop(M("while", ("left", "${x}"), ("op", "notEmpty")), Delay(), M("endwhile")))
            .Errors.Where(e => e.RuleId != "VAL-030").Select(e => e.RuleId + " " + e.Message).Should().BeEmpty();

    [Fact]
    public void A_loop_without_a_way_out_is_an_error() =>
        V.Validate(Desktop(M("while"), Delay(), M("endwhile"))).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("no way out"));

    [Fact]
    public void Break_outside_a_loop_is_an_error() =>
        V.Validate(Desktop(Delay(), M("break"))).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("not inside a loop"));

    [Fact]
    public void Blocks_that_overlap_are_an_error() =>
        V.Validate(Desktop(M("if", ("left", "x"), ("op", "notEmpty")), M("while"), BreakWhenDone(), M("endif"), M("endwhile"))).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("comes before the 'endwhile'"));

    [Fact]
    public void Bad_loop_options_are_errors() =>
        V.Validate(Desktop(M("while", ("maxIterations", "0"), ("onError", "skip")), BreakWhenDone(), M("endwhile"))).Errors
            .Should().Contain(e => e.Message.Contains("maxIterations")).And.Contain(e => e.Message.Contains("onError"));
}
