#nullable enable
using System.Net;
using System.Text;
using System.Text.Json;
using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Tracto.Contract.Models;
using Tracto.Contract.Models.Execution;
using Tracto.Desktop.Actions;
using Tracto.Desktop.Actions.Handlers;
using Tracto.Desktop.Host;
using Tracto.Desktop.Protocol;
using Xunit;

namespace Tracto.Desktop.Host.Tests;

/// <summary>http.post run by the engine: values in a JSON body are escaped, and the reply's fields drive an if.</summary>
public sealed class HttpBodyRunTests
{
    private sealed class Typed(List<string> ran) : IActionHandler
    {
        public string ActionName => "type";
        public Task<ActionResult> ExecuteAsync(ActionContext ctx)
        {
            ran.Add(ctx.GetString("value") ?? "");
            return Task.FromResult(ActionResult.Ok());
        }
    }

    /// <summary>Serves the script, and answers http://api.test/ with <see cref="Reply"/>, recording each body.</summary>
    private sealed class Server(string envelope) : HttpMessageHandler
    {
        public List<string> Bodies { get; } = [];
        public (HttpStatusCode Code, string Body) Reply { get; set; } = (HttpStatusCode.OK, "{\"done\":true,\"row\":5}");

        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken ct)
        {
            if (request.RequestUri!.Host == "api.test")
            {
                Bodies.Add(request.Content is null ? "" : await request.Content.ReadAsStringAsync(ct));
                return new HttpResponseMessage(Reply.Code) { Content = new StringContent(Reply.Body, Encoding.UTF8, "application/json") };
            }
            var body = JsonSerializer.Serialize(new
            {
                payload = Convert.ToBase64String(Encoding.UTF8.GetBytes(envelope)),
                contentHash = "unused",
            });
            return new HttpResponseMessage(HttpStatusCode.OK) { Content = new StringContent(body, Encoding.UTF8, "application/json") };
        }
    }

    private static string Step(string action, object parameters) =>
        "\"Action\":\"" + action + "\",\"Parameters\":" + JsonSerializer.Serialize(parameters);

    private static async Task<(RunState State, List<StepResult> Steps, List<string> Ran, Server Server)> Run(
        Dictionary<string, string> runParams, Action<Server>? configure, params string[] steps)
    {
        var envelope = "{\"script\":{\"Id\":\"t\",\"Name\":\"t\",\"Version\":\"1.0.0\",\"steps\":[" +
            string.Join(",", steps.Select((s, i) => "{\"StepNumber\":" + (i + 1) + "," + s + "}")) + "]}}";
        var ran = new List<string>();
        var server = new Server(envelope);
        configure?.Invoke(server);
        var engine = new ScriptExecutionEngine(
            new ActionDispatcher([new Typed(ran), new HttpPostHandler(NullLogger<HttpPostHandler>.Instance)], NullLogger<ActionDispatcher>.Instance),
            new HttpClient(server) { BaseAddress = new Uri("http://orchestrator.test/") },
            NullLogger<ScriptExecutionEngine>.Instance);
        var job = new JobContext
        {
            LeaseId = "l", AttemptId = "a", RunId = "r", ArtifactUrl = "artifacts/t/versions/1.0.0",
            ArtifactDigest = "", LeaseDurationMs = 60_000,
        };
        var (state, results) = await engine.RunAsync(job, runParams, new Dictionary<string, string>(), CancellationToken.None);
        return (state, results, ran, server);
    }

    private const string Tricky = "O'Brien \"Ltd\" C:\\data\\new";

    [Fact]
    public async Task A_value_with_quotes_and_backslashes_keeps_the_body_valid_and_the_reply_drives_the_if()
    {
        var r = await Run(new() { ["name"] = Tricky, ["row"] = "7" }, null,
            Step("http.post", new { url = "http://api.test/update", body = "{\"name\":\"${param.name}\",\"row\":${param.row}}", storeAs = "next" }),
            Step("if", new { left = "${next.done}", op = "equals", right = "true" }),
            Step("type", new { value = "done at ${next.row}" }),
            "\"Action\":\"endif\"");

        r.State.Should().Be(RunState.Succeeded, r.Steps.LastOrDefault()?.ErrorDetail);
        using var sent = JsonDocument.Parse(r.Server.Bodies.Single());
        sent.RootElement.GetProperty("name").GetString().Should().Be(Tricky);
        sent.RootElement.GetProperty("row").GetInt32().Should().Be(7);
        r.Ran.Should().Equal("done at 5");
    }

    [Fact]
    public async Task A_body_that_is_not_JSON_once_filled_in_fails_before_anything_is_sent()
    {
        var r = await Run(new() { ["row"] = "" }, null,
            Step("http.post", new { url = "http://api.test/update", body = "{\"row\":${param.row}}" }),
            Step("type", new { value = "after" }));

        r.State.Should().Be(RunState.Failed);
        r.Steps.Last().ErrorDetail.Should().Contain("not valid JSON");
        r.Server.Bodies.Should().BeEmpty();
        r.Ran.Should().BeEmpty();
    }

    [Fact]
    public async Task A_text_body_is_sent_as_written()
    {
        var r = await Run(new() { ["name"] = Tricky }, null,
            Step("http.post", new { url = "http://api.test/note", contentType = "text/plain", body = "name=${param.name}" }));

        r.State.Should().Be(RunState.Succeeded);
        r.Server.Bodies.Single().Should().Be("name=" + Tricky);
    }
}
