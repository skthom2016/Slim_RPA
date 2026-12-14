namespace Tracto.Designer.Unit.Tests.Validation;

using FluentAssertions;
using Tracto.Designer.Core.Scripting;
using Tracto.Designer.Core.Validation;

public class IfElseValidationTests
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

    private static (string, Dictionary<string, string?>) If(string op = "equals", string? right = "true") =>
        ("if", right is null
            ? new() { ["left"] = "x", ["op"] = op }
            : new() { ["left"] = "x", ["op"] = op, ["right"] = right });

    private static (string, Dictionary<string, string?>) Marker(string action) => (action, new());

    private static (string, Dictionary<string, string?>) Delay() => ("delay", new() { ["ms"] = "100" });

    [Fact]
    public void A_paired_block_is_valid()
        => V.Validate(Desktop(If(), Delay(), Marker("else"), Delay(), Marker("endif"))).IsValid.Should().BeTrue();

    [Fact]
    public void An_if_without_endif_is_an_error()
        => V.Validate(Desktop(If(), Delay())).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("no 'endif'"));

    [Fact]
    public void An_else_without_if_is_an_error()
        => V.Validate(Desktop(Marker("else"), Delay())).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("'else' has no 'if'"));

    [Fact]
    public void Two_elses_are_an_error()
        => V.Validate(Desktop(If(), Marker("else"), Marker("else"), Marker("endif"))).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("second 'else'"));

    [Fact]
    public void An_unknown_operator_is_an_error()
        => V.Validate(Desktop(If(op: "is"), Marker("endif"))).Errors.Should().Contain(e => e.RuleId == "VAL-046");

    [Fact]
    public void A_comparison_without_right_is_an_error()
        => V.Validate(Desktop(If(right: null), Marker("endif"))).Errors.Should().Contain(e => e.RuleId == "VAL-047");

    [Fact]
    public void IsEmpty_needs_no_right()
        => V.Validate(Desktop(If(op: "isEmpty", right: null), Marker("endif"))).IsValid.Should().BeTrue();

    [Theory]
    [InlineData("browser")]
    [InlineData("terminal")]
    public void Blocks_are_valid_in_every_runtime(string runtime)
    {
        var s = Desktop(If(), Marker("else"), Marker("endif"));
        s.TargetRuntime = runtime;
        V.Validate(s).Errors.Should().NotContain(e => e.RuleId == "VAL-045");
    }

    [Fact]
    public void An_elseif_chain_is_valid()
        => V.Validate(Desktop(If(), Delay(), ("elseif", If().Item2), Delay(), Marker("else"), Delay(), Marker("endif")))
            .IsValid.Should().BeTrue();

    [Fact]
    public void An_elseif_after_else_is_an_error()
        => V.Validate(Desktop(If(), Marker("else"), ("elseif", If().Item2), Marker("endif"))).Errors
            .Should().Contain(e => e.RuleId == "VAL-045" && e.Message.Contains("after the 'else'"));

    [Fact]
    public void Several_conditions_are_checked_one_by_one()
    {
        var p = If().Item2;
        p["match"] = "any";
        p["left2"] = "y";
        p["op2"] = "is";
        p["right2"] = "z";
        V.Validate(Desktop(("if", p), Marker("endif"))).Errors
            .Should().Contain(e => e.RuleId == "VAL-046" && e.Message.Contains("op2"));
    }

    [Fact]
    public void Match_must_be_all_or_any()
    {
        var p = If().Item2;
        p["match"] = "either";
        V.Validate(Desktop(("if", p), Marker("endif"))).Errors.Should().Contain(e => e.RuleId == "VAL-049");
    }
}
