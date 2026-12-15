#nullable enable
using System.Net;
using System.Text;
using System.Text.Json;
using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Tracto.Contract.Models;
using Tracto.Contract.Models.Execution;
using Tracto.Desktop.Actions;
using Tracto.Desktop.Host;
using Tracto.Desktop.Protocol;
using Xunit;

namespace Tracto.Desktop.Host.Tests;

/// <summary>If / else / endif run by the engine: which steps run, and how a bad block or condition fails.</summary>
public sealed class IfElseRunTests
{
    /// <summary>Records the "value" of every step it runs; "probe" stores what it was told.</summary>
    private sealed class Typed(List<string> ran) : IActionHandler
    {
        public string ActionName => "type";
        public Task<ActionResult> ExecuteAsync(ActionContext ctx)
        {
            ran.Add(ctx.GetString("value") ?? "");
            return Task.FromResult(ActionResult.Ok());
        }
    }

    private sealed class Probe : IActionHandler
    {
        public string ActionName => "probe";
        public Task<ActionResult> ExecuteAsync(ActionContext ctx) =>
            Task.FromResult(ActionResult.Ok(new Dictionary<string, object?> { ["found"] = ctx.GetString("answer") }));
    }

    private sealed class ArtifactHandler(string envelope) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken ct)
        {
            var body = JsonSerializer.Serialize(new
            {
                payload = Convert.ToBase64String(Encoding.UTF8.GetBytes(envelope)),
                contentHash = "unused",
            });
            return Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK)
            {
                Content = new StringContent(body, Encoding.UTF8, "application/json"),
            });
        }
    }

    private static string Step(string action, string parameters = "") =>
        "\"Action\":\"" + action + "\"" + (parameters.Length > 0 ? ",\"Parameters\":{" + parameters + "}" : "");

    private static string Type(string value) => Step("type", "\"value\":\"" + value + "\"");

    private static string If(string left, string op, string right) =>
        Step("if", $"\"left\":\"{left}\",\"op\":\"{op}\",\"right\":\"{right}\"");

    private static async Task<(RunState State, List<StepResult> Steps, List<string> Ran)> Run(
        Dictionary<string, string>? runParams, params string[] steps)
    {
        var envelope = "{\"script\":{\"Id\":\"t\",\"Name\":\"t\",\"Version\":\"1.0.0\",\"steps\":[" +
            string.Join(",", steps.Select((s, i) => "{\"StepNumber\":" + (i + 1) + "," + s + "}")) + "]}}";
        var ran = new List<string>();
        var engine = new ScriptExecutionEngine(
            new ActionDispatcher([new Typed(ran), new Probe()], NullLogger<ActionDispatcher>.Instance),
            new HttpClient(new ArtifactHandler(envelope)) { BaseAddress = new Uri("http://orchestrator.test/") },
            NullLogger<ScriptExecutionEngine>.Instance);
        var job = new JobContext
        {
            LeaseId = "l", AttemptId = "a", RunId = "r", ArtifactUrl = "artifacts/t/versions/1.0.0",
            ArtifactDigest = "", LeaseDurationMs = 60_000,
        };
        var (state, results) = await engine.RunAsync(job, runParams ?? new(), new Dictionary<string, string>(), CancellationToken.None);
        return (state, results, ran);
    }

    [Fact]
    public async Task A_true_condition_runs_the_if_steps_and_skips_the_else_steps()
    {
        var r = await Run(null,
            Step("probe", "\"answer\":\"true\",\"storeAs\":\"dlg\""),
            If("${dlg.found}", "equals", "true"),
            Type("replace"),
            Step("else"),
            Type("save"),
            Step("endif"),
            Type("after"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("replace", "after");
    }

    [Fact]
    public async Task A_false_condition_runs_the_else_steps()
    {
        var r = await Run(null,
            Step("probe", "\"answer\":\"false\",\"storeAs\":\"dlg\""),
            If("${dlg.found}", "equals", "true"),
            Type("replace"),
            Step("else"),
            Type("save"),
            Step("endif"),
            Type("after"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("save", "after");
    }

    [Fact]
    public async Task Without_an_else_a_false_condition_skips_to_endif()
    {
        var r = await Run(new() { ["role"] = "Staff" },
            If("${param.role}", "equals", "Manager"),
            Type("manager steps"),
            Step("endif"),
            Type("common"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("common");
    }

    [Fact]
    public async Task Blocks_nest()
    {
        var r = await Run(new() { ["role"] = "Manager", ["region"] = "EU" },
            If("${param.role}", "equals", "Manager"),
            If("${param.region}", "equals", "US"),
            Type("manager US"),
            Step("else"),
            Type("manager elsewhere"),
            Step("endif"),
            Step("else"),
            Type("staff"),
            Step("endif"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("manager elsewhere");
    }

    [Fact]
    public async Task Steps_in_a_branch_not_taken_are_not_reported()
    {
        var r = await Run(null,
            If("a", "equals", "b"),
            Type("skipped"),
            Step("endif"),
            Type("ran"));

        r.Steps.Select(s => s.StepId).Should().Equal("step.1", "step.4");
    }

    [Fact]
    public async Task Unpaired_blocks_fail_before_the_first_step()
    {
        var r = await Run(null,
            Type("must not run"),
            If("a", "equals", "a"),
            Type("x"));

        r.State.Should().Be(RunState.Failed);
        r.Ran.Should().BeEmpty();
        r.Steps.Single().ErrorDetail.Should().Contain("Step 2").And.Contain("no 'endif'");
    }

    [Fact]
    public async Task A_condition_on_a_value_that_is_not_set_fails_the_run()
    {
        var r = await Run(null,
            If("${dlg.fond}", "equals", "true"),
            Type("x"),
            Step("endif"));

        r.State.Should().Be(RunState.Failed);
        r.Ran.Should().BeEmpty();
        r.Steps.Single().ErrorCategory.Should().Be(ErrorCategory.Validation);
        r.Steps.Single().ErrorDetail.Should().Contain("dlg.fond");
    }

    [Fact]
    public async Task A_condition_may_not_read_a_variable()
    {
        var r = await Run(null,
            If("${env:GP100_PASSWORD}", "notEmpty", ""),
            Step("endif"));

        r.State.Should().Be(RunState.Failed);
    }

    [Fact]
    public async Task An_unknown_operator_fails_the_run()
    {
        var r = await Run(null,
            If("a", "is", "a"),
            Step("endif"));

        r.State.Should().Be(RunState.Failed);
        r.Steps.Single().ErrorDetail.Should().Contain("'op' is 'is'");
    }

    private static string ElseIf(string left, string op, string right) =>
        Step("elseif", $"\"left\":\"{left}\",\"op\":\"{op}\",\"right\":\"{right}\"");

    private static string[] RoleChain() =>
    [
        If("${param.role}", "equals", "Manager"),
        Type("manager"),
        ElseIf("${param.role}", "equals", "Developer"),
        Type("developer"),
        ElseIf("${param.role}", "equals", "Tester"),
        Type("tester"),
        Step("else"),
        Type("other"),
        Step("endif"),
        Type("common"),
    ];

    [Theory]
    [InlineData("Manager", "manager")]
    [InlineData("Developer", "developer")]
    [InlineData("Tester", "tester")]
    [InlineData("Intern", "other")]
    public async Task An_elseif_chain_runs_exactly_one_branch(string role, string branch)
    {
        var r = await Run(new() { ["role"] = role }, RoleChain());
        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal(branch, "common");
    }

    [Fact]
    public async Task An_elseif_chain_without_else_runs_nothing_when_no_branch_holds()
    {
        var r = await Run(new() { ["role"] = "Intern" },
            If("${param.role}", "equals", "Manager"), Type("manager"),
            ElseIf("${param.role}", "equals", "Developer"), Type("developer"),
            Step("endif"), Type("common"));
        r.Ran.Should().Equal("common");
    }

    [Fact]
    public async Task An_elseif_inside_a_taken_branch_belongs_to_the_inner_block()
    {
        var r = await Run(new() { ["role"] = "Manager", ["region"] = "EU" },
            If("${param.role}", "equals", "Manager"),
            If("${param.region}", "equals", "US"), Type("us"),
            ElseIf("${param.region}", "equals", "EU"), Type("eu"),
            Step("endif"),
            ElseIf("${param.role}", "equals", "Developer"), Type("developer"),
            Step("endif"));
        r.Ran.Should().Equal("eu");
    }

    [Theory]
    [InlineData("all", "Manager", "US", true)]
    [InlineData("all", "Manager", "EU", false)]
    [InlineData("any", "Staff", "US", true)]
    [InlineData("any", "Staff", "EU", false)]
    public async Task Several_conditions_combine_with_match(string match, string role, string region, bool holds)
    {
        var r = await Run(new() { ["role"] = role, ["region"] = region },
            Step("if", "\"match\":\"" + match + "\",\"left\":\"${param.role}\",\"op\":\"equals\",\"right\":\"Manager\"," +
                       "\"left2\":\"${param.region}\",\"op2\":\"equals\",\"right2\":\"US\""),
            Type("yes"), Step("else"), Type("no"), Step("endif"));
        r.Ran.Should().Equal(holds ? "yes" : "no");
    }

    [Fact]
    public async Task A_bad_second_condition_fails_and_is_named()
    {
        var r = await Run(new() { ["role"] = "Manager" },
            Step("if", "\"left\":\"${param.role}\",\"op\":\"equals\",\"right\":\"Manager\",\"left2\":\"x\",\"op2\":\"is\",\"right2\":\"y\""),
            Type("yes"), Step("endif"));
        r.State.Should().Be(RunState.Failed);
        r.Steps.Last().ErrorDetail.Should().Contain("op2");
    }

    [Fact]
    public async Task An_elseif_after_else_fails_before_the_first_step()
    {
        var r = await Run(new() { ["role"] = "Manager" },
            Type("first"),
            If("${param.role}", "equals", "Manager"), Step("else"),
            ElseIf("${param.role}", "equals", "Developer"), Step("endif"));
        r.State.Should().Be(RunState.Failed);
        r.Ran.Should().BeEmpty();
    }
}
