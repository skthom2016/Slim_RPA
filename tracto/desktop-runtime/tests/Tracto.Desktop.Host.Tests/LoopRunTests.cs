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

/// <summary>while / endwhile / break / continue / finally run by the desktop engine.</summary>
public sealed class LoopRunTests
{
    /// <summary>Records the "value" it types; a value starting "fail" fails the step.</summary>
    private sealed class Typed(List<string> ran) : IActionHandler
    {
        public string ActionName => "type";
        public Task<ActionResult> ExecuteAsync(ActionContext ctx)
        {
            var v = ctx.GetString("value") ?? "";
            ran.Add(v);
            return Task.FromResult(v.StartsWith("fail", StringComparison.Ordinal)
                ? ActionResult.Fail("EXECUTION_FAILED", "could not type " + v)
                : ActionResult.Ok());
        }
    }

    /// <summary>Hands out items one by one from a queue: stores id and done.</summary>
    private sealed class NextItem(Queue<string> items) : IActionHandler
    {
        public string ActionName => "probe";
        public Task<ActionResult> ExecuteAsync(ActionContext ctx) =>
            Task.FromResult(ActionResult.Ok(items.Count == 0
                ? new Dictionary<string, object?> { ["done"] = "true" }
                : new Dictionary<string, object?> { ["done"] = "false", ["id"] = items.Dequeue() }));
    }

    /// <summary>Stores what it is told, without touching the item queue.</summary>
    private sealed class Stamp : IActionHandler
    {
        public string ActionName => "stamp";
        public Task<ActionResult> ExecuteAsync(ActionContext ctx) =>
            Task.FromResult(ActionResult.Ok(new Dictionary<string, object?> { ["value"] = ctx.GetString("value") }));
    }

    private sealed class ArtifactHandler(string envelope) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken ct) =>
            Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK)
            {
                Content = new StringContent(JsonSerializer.Serialize(new
                {
                    payload = Convert.ToBase64String(Encoding.UTF8.GetBytes(envelope)),
                    contentHash = "unused",
                }), Encoding.UTF8, "application/json"),
            });
    }

    private static string Step(string action, object? parameters = null) =>
        "\"Action\":\"" + action + "\"" + (parameters is null ? "" : ",\"Parameters\":" + JsonSerializer.Serialize(parameters));

    private static string Type(string value) => Step("type", new { value });
    private static string Next() => Step("probe", new { storeAs = "next" });

    private static async Task<(RunState State, List<StepResult> Steps, List<string> Ran)> Run(
        IEnumerable<string> items, params string[] steps)
    {
        var envelope = "{\"script\":{\"Id\":\"t\",\"Name\":\"t\",\"Version\":\"1.0.0\",\"steps\":[" +
            string.Join(",", steps.Select((s, i) => "{\"StepNumber\":" + (i + 1) + "," + s + "}")) + "]}}";
        var ran = new List<string>();
        var engine = new ScriptExecutionEngine(
            new ActionDispatcher([new Typed(ran), new NextItem(new Queue<string>(items)), new Stamp()], NullLogger<ActionDispatcher>.Instance),
            new HttpClient(new ArtifactHandler(envelope)) { BaseAddress = new Uri("http://orchestrator.test/") },
            NullLogger<ScriptExecutionEngine>.Instance);
        var job = new JobContext
        {
            LeaseId = "l", AttemptId = "a", RunId = "r", ArtifactUrl = "artifacts/t/versions/1.0.0",
            ArtifactDigest = "", LeaseDurationMs = 60_000,
        };
        var (state, results) = await engine.RunAsync(job, new Dictionary<string, string>(), new Dictionary<string, string>(), CancellationToken.None);
        return (state, results, ran);
    }

    [Fact]
    public async Task A_loop_works_through_every_item_and_breaks_when_done()
    {
        var r = await Run(["A", "B", "C"],
            Step("while"),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Type("${loop.index}:${next.id}"),
            Step("endwhile"),
            Type("after"));

        r.State.Should().Be(RunState.Succeeded, r.Steps.LastOrDefault()?.ErrorDetail);
        r.Ran.Should().Equal("1:A", "2:B", "3:C", "after");
    }

    [Fact]
    public async Task A_failed_item_goes_to_finally_and_the_loop_carries_on()
    {
        var r = await Run(["A", "fail-B", "C"],
            Step("while"),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Type("${next.id}"),
            Step("finally"),
            Step("if", new { left = "${loop.failed}", op = "equals", right = "true" }),
            Type("failed ${next.id}"),
            Step("else"),
            Type("done ${next.id}"),
            Step("endif"),
            Step("endwhile"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("A", "done A", "fail-B", "failed fail-B", "C", "done C");
        r.Steps.Should().Contain(s => s.StepState == StepState.Failed);
    }

    [Fact]
    public async Task OnError_stop_fails_the_run()
    {
        var r = await Run(["A", "fail-B", "C"],
            Step("while", new { onError = "stop" }),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Type("${next.id}"),
            Step("endwhile"));

        r.State.Should().Be(RunState.Failed);
        r.Ran.Should().Equal("A", "fail-B");
    }

    [Fact]
    public async Task A_while_condition_and_continue()
    {
        var r = await Run([],
            Step("while", new { left = "${loop.index}", op = "lt", right = "5", maxIterations = "10" }),
            Step("continue", new { left = "${loop.index}", op = "equals", right = "2" }),
            Type("pass ${loop.index}"),
            Step("endwhile"));
        // loop.index is not set before the first pass, so the condition fails the run there.
        r.State.Should().Be(RunState.Failed);
        r.Steps.Last().ErrorDetail.Should().Contain("loop.index");
    }

    [Fact]
    public async Task Continue_skips_the_rest_of_the_pass()
    {
        var r = await Run(["A", "B", "C"],
            Step("while"),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Step("continue", new { left = "${next.id}", op = "equals", right = "B" }),
            Type("${next.id}"),
            Step("endwhile"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("A", "C");
    }

    [Fact]
    public async Task Hitting_maxIterations_fails_the_run_with_LOOP_LIMIT()
    {
        var r = await Run([],
            Step("while", new { maxIterations = "3" }),
            Type("pass ${loop.index}"),
            Step("break", new { left = "x", op = "equals", right = "y" }),
            Step("endwhile"));

        r.State.Should().Be(RunState.Failed);
        r.Ran.Should().Equal("pass 1", "pass 2", "pass 3");
        r.Steps.Last().ErrorDetail.Should().StartWith("LOOP_LIMIT");
    }

    [Fact]
    public async Task A_loop_without_a_way_out_is_refused_before_the_first_step()
    {
        var r = await Run([], Type("first"), Step("while"), Type("x"), Step("endwhile"));
        r.State.Should().Be(RunState.Failed);
        r.Ran.Should().BeEmpty();
        r.Steps.Single().ErrorDetail.Should().Contain("no way out");
    }

    [Fact]
    public async Task A_value_from_the_last_pass_is_cleared_at_the_start_of_the_next()
    {
        var r = await Run(["A", "B"],
            Step("while"),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Step("if", new { left = "${next.id}", op = "equals", right = "A" }),
            Step("stamp", new { value = "kept", storeAs = "only" }),
            Step("endif"),
            Type("${only.value}"),
            Step("endwhile"));

        // In pass 2 "only" was not stored, so the reference stays as written instead of reusing pass 1.
        r.Ran.Should().Equal("kept", "${only.value}");
    }

    [Fact]
    public async Task Only_the_first_passes_are_logged_step_by_step()
    {
        var items = Enumerable.Range(1, 30).Select(i => "i" + i).ToList();
        var r = await Run(items,
            Step("while"),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Type("${next.id}"),
            Step("endwhile"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().HaveCount(30);
        r.Steps.Count(s => s.StepId == "step.4").Should().Be(20);
    }

    [Fact]
    public async Task Nested_loops_break_the_inner_one_only()
    {
        var r = await Run(["A", "B"],
            Step("while"),
            Next(),
            Step("break", new { left = "${next.done}", op = "equals", right = "true" }),
            Step("while"),
            Type("${next.id}${loop.index}"),
            Step("break", new { left = "${loop.index}", op = "equals", right = "2" }),
            Step("endwhile"),
            Type("outer ${loop.index}"),
            Step("endwhile"));

        r.State.Should().Be(RunState.Succeeded);
        r.Ran.Should().Equal("A1", "A2", "outer 1", "B1", "B2", "outer 2");
    }
}
