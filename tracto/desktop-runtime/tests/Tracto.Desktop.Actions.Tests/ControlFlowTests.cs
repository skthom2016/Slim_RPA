using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Tracto.Desktop.Actions;
using Tracto.Flow;
using Tracto.Desktop.Actions.Handlers;
using Xunit;

namespace Tracto.Desktop.Actions.Tests;

public class BlockPlanTests
{
    private static BlockPlan Plan(params string[] actions) =>
        ControlFlow.Plan(actions.Select((a, i) => (i + 1, a)).ToList());

    [Fact]
    public void Pairs_if_else_and_endif()
    {
        var plan = Plan("if", "type", "else", "type", "endif");
        plan.TryGetElse(0, out var e).Should().BeTrue();
        e.Should().Be(2);
        plan.EndOf(0).Should().Be(4);
        plan.EndOf(2).Should().Be(4);
    }

    [Fact]
    public void Pairs_nested_blocks_with_their_own_markers()
    {
        var plan = Plan("if", "if", "endif", "else", "endif");
        plan.EndOf(1).Should().Be(2);
        plan.TryGetElse(0, out var e).Should().BeTrue();
        e.Should().Be(3);
        plan.EndOf(0).Should().Be(4);
    }

    [Theory]
    [InlineData("Step 1: 'else' has no 'if'", "else", "endif")]
    [InlineData("Step 1: 'endif' has no 'if'", "endif")]
    [InlineData("Step 1: 'if' has no 'endif'", "if", "type")]
    [InlineData("Step 4: a second 'else'", "if", "else", "type", "else", "endif")]
    public void Refuses_blocks_that_do_not_pair(string message, params string[] actions)
        => FluentActions.Invoking(() => Plan(actions))
            .Should().Throw<ControlFlowException>().WithMessage(message + "*");

    [Fact]
    public void Markers_are_recognised_in_any_case()
        => ControlFlow.IsMarker("EndIf").Should().BeTrue();
}

public class ConditionTests
{
    [Theory]
    [InlineData("true", "equals", "true", false, true)]
    [InlineData("True", "equals", "true", false, false)]
    [InlineData("True", "equals", "true", true, true)]
    [InlineData("Manager", "notEquals", "Staff", false, true)]
    [InlineData("Invoice 42 saved", "contains", "saved", false, true)]
    [InlineData("C:\\data\\a.txt", "startsWith", "C:\\data", false, true)]
    [InlineData("report.xlsx", "endsWith", ".XLSX", true, true)]
    [InlineData("  ", "isEmpty", "", false, true)]
    [InlineData("x", "notEmpty", "", false, true)]
    [InlineData("10", "gt", "9", false, true)]
    [InlineData("9.5", "gte", "9.5", false, true)]
    [InlineData("-1", "lt", "0", false, true)]
    [InlineData("3", "lte", "2", false, false)]
    public void Evaluates_each_operator(string left, string op, string right, bool ignoreCase, bool expected)
        => Condition.Evaluate(left, op, right, ignoreCase).Should().Be(expected);

    [Fact]
    public void Numbers_must_be_numbers()
        => FluentActions.Invoking(() => Condition.Evaluate("ten", "gt", "9", false))
            .Should().Throw<ControlFlowException>().WithMessage("*not a number*");

    [Fact]
    public void Resolves_references_and_writes_booleans_in_lower_case()
    {
        var vars = new Dictionary<string, object?> { ["dlg.found"] = true, ["param.role"] = "Manager" };
        Condition.Resolve("${dlg.found}/${param.role}", vars, "left").Should().Be("true/Manager");
    }

    [Fact]
    public void A_reference_that_is_not_set_fails()
        => FluentActions.Invoking(() => Condition.Resolve("${nope}", new Dictionary<string, object?>(), "left"))
            .Should().Throw<ControlFlowException>().WithMessage("*${nope}*not set*");
}

public class ProbeHandlerTests
{
    private static ActionContext Context(Dictionary<string, object?> inputs) => new()
    {
        StepId = "step.1",
        Inputs = inputs,
        Vars = new Dictionary<string, object?>(),
        HttpClient = new HttpClient(),
        Logger = NullLogger.Instance,
        CancellationToken = CancellationToken.None,
    };

    [Fact]
    public async Task File_exists_answers_true_with_the_size()
    {
        var path = Path.GetTempFileName();
        await File.WriteAllTextAsync(path, "abc");
        try
        {
            var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
                .ExecuteAsync(Context(new() { ["path"] = path }));
            r.Success.Should().BeTrue();
            r.Outputs!["found"].Should().Be("true");
            r.Outputs["sizeBytes"].Should().Be("3");
            r.Outputs["kind"].Should().Be("file");
        }
        finally { File.Delete(path); }
    }

    [Fact]
    public async Task File_exists_answers_false_without_failing()
    {
        var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
            .ExecuteAsync(Context(new() { ["path"] = Path.Combine(Path.GetTempPath(), Guid.NewGuid() + ".txt") }));
        r.Success.Should().BeTrue();
        r.Outputs!["found"].Should().Be("false");
    }

    [Fact]
    public async Task A_folder_is_found_and_reported_as_a_folder()
    {
        var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
            .ExecuteAsync(Context(new() { ["path"] = Path.GetTempPath() }));
        r.Success.Should().BeTrue();
        r.Outputs!["found"].Should().Be("true");
        r.Outputs["kind"].Should().Be("folder");
        r.Outputs["sizeBytes"].Should().Be("");
    }

    [Theory]
    [InlineData("file", "false")]
    [InlineData("folder", "true")]
    [InlineData("FOLDER", "true")]
    public async Task Type_limits_what_counts_for_a_folder(string type, string found)
    {
        var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
            .ExecuteAsync(Context(new() { ["path"] = Path.GetTempPath(), ["type"] = type }));
        r.Outputs!["found"].Should().Be(found);
    }

    [Fact]
    public async Task Type_folder_does_not_count_a_file()
    {
        var path = Path.GetTempFileName();
        try
        {
            var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
                .ExecuteAsync(Context(new() { ["path"] = path, ["type"] = "folder" }));
            r.Outputs!["found"].Should().Be("false");
            r.Outputs["kind"].Should().Be("");
        }
        finally { File.Delete(path); }
    }

    [Fact]
    public async Task An_unknown_type_fails_the_step()
    {
        var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
            .ExecuteAsync(Context(new() { ["path"] = Path.GetTempPath(), ["type"] = "dir" }));
        r.Success.Should().BeFalse();
        r.ErrorCategory.Should().Be("CONFIGURATION");
    }

    [Fact]
    public async Task A_folder_created_while_waiting_is_found()
    {
        var dir = Path.Combine(Path.GetTempPath(), "tracto-probe-" + Guid.NewGuid());
        var creator = Task.Run(async () => { await Task.Delay(300); Directory.CreateDirectory(dir); });
        try
        {
            var r = await new FileExistsHandler(NullLogger<FileExistsHandler>.Instance)
                .ExecuteAsync(Context(new() { ["path"] = dir, ["waitMs"] = "5000" }));
            await creator;
            r.Outputs!["found"].Should().Be("true");
            r.Outputs["kind"].Should().Be("folder");
        }
        finally { if (Directory.Exists(dir)) Directory.Delete(dir); }
    }

    [Fact]
    public async Task Window_exists_answers_false_after_waiting_without_failing()
    {
        var r = await new WindowExistsHandler(NullLogger<WindowExistsHandler>.Instance)
            .ExecuteAsync(Context(new() { ["window"] = "No such window " + Guid.NewGuid(), ["waitMs"] = "400" }));
        r.Success.Should().BeTrue();
        r.Outputs!["found"].Should().Be("false");
        r.Outputs["title"].Should().Be("");
    }

    [Fact]
    public async Task A_bad_waitMs_fails_the_step()
    {
        var r = await new WindowExistsHandler(NullLogger<WindowExistsHandler>.Instance)
            .ExecuteAsync(Context(new() { ["window"] = "x", ["waitMs"] = "soon" }));
        r.ErrorCategory.Should().Be("CONFIGURATION");
    }
}

public class LoopPlanTests
{
    private static BlockPlan Plan(params string[] actions) =>
        ControlFlow.Plan(actions.Select((a, i) => (i + 1, a)).ToList(), _ => false);

    [Fact]
    public void A_loop_pairs_with_its_finally_and_endwhile()
    {
        var plan = Plan("while", "type", "break", "finally", "type", "endwhile");
        plan.Loop(0).Should().Be(new LoopInfo(0, 5, 3));
        plan.LoopOf(2).Should().Be(0);
    }

    [Fact]
    public void A_while_with_a_condition_needs_no_break()
    {
        var plan = ControlFlow.Plan([(1, "while"), (2, "type"), (3, "endwhile")], i => i == 0);
        plan.Loop(0).EndWhile.Should().Be(2);
    }

    [Theory]
    [InlineData("no way out", "while", "type", "endwhile")]
    [InlineData("not inside a loop", "break")]
    [InlineData("not inside a loop", "if", "continue", "endif")]
    [InlineData("has no 'endwhile'", "while", "break")]
    [InlineData("has no 'while'", "endwhile")]
    [InlineData("directly inside its loop", "while", "break", "if", "finally", "endif", "endwhile")]
    [InlineData("a second 'finally'", "while", "break", "finally", "finally", "endwhile")]
    [InlineData("comes before the 'endwhile'", "if", "while", "break", "endif", "endwhile")]
    [InlineData("comes before the 'endif'", "while", "break", "if", "endwhile", "endif")]
    [InlineData("its 'if' is outside it", "if", "while", "break", "else", "endwhile", "endif")]
    public void Badly_placed_loop_markers_are_refused(string message, params string[] actions) =>
        FluentActions.Invoking(() => Plan(actions))
            .Should().Throw<ControlFlowException>().WithMessage($"*{message}*");
}
