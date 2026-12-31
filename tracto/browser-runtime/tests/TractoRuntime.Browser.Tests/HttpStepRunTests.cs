using System.Net;
using System.Text;
using System.Text.Json;
using FluentAssertions;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Playwright;
using Tracto.Testing;
using TractoRuntime.Browser.Diagnostics;
using TractoRuntime.Browser.Host;

namespace TractoRuntime.Browser.Tests;

/// <summary>http.get / http.post in a browser segment: values read off a page go into a JSON body safely,
/// and the reply's fields drive an if.</summary>
public sealed class HttpStepRunTests : IDisposable
{
    private readonly string _root = Path.Combine(Path.GetTempPath(), "tracto-http-" + Guid.NewGuid().ToString("N"));

    public HttpStepRunTests() => Directory.CreateDirectory(_root);

    public void Dispose()
    {
        try { Directory.Delete(_root, recursive: true); } catch { /* best effort */ }
    }

    private sealed class Orchestrator(string script) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage req, CancellationToken ct)
        {
            if (req.Method == HttpMethod.Get && req.RequestUri!.AbsolutePath.Contains("/artifacts/"))
                return Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK)
                {
                    Content = new StringContent(JsonSerializer.Serialize(new { payload = Convert.ToBase64String(Encoding.UTF8.GetBytes(script)) }),
                        Encoding.UTF8, "application/json"),
                });
            return Task.FromResult(new HttpResponseMessage(HttpStatusCode.NotFound));
        }
    }

    private const string Tricky = "O'Brien \"Ltd\" C:\\data";

    private string Page()
    {
        var file = Path.Combine(_root, "invoice.html");
        File.WriteAllText(file, "<!doctype html><html><body><p id=\"name\">" + WebUtility.HtmlEncode(Tricky) + "</p></body></html>");
        return new Uri(file).AbsoluteUri;
    }

    private static string Step(int n, string action, object parameters) =>
        "{\"stepNumber\":" + n + ",\"action\":\"" + action + "\",\"parameters\":" + JsonSerializer.Serialize(parameters) + "}";

    private static string Script(params string[] steps) =>
        "{\"id\":\"http-test\",\"name\":\"Http test\",\"version\":\"1.0.0\",\"targetRuntime\":\"browser\",\"steps\":[" +
        string.Join(",", steps) + "]}";

    private async Task<RunOutcome?> RunAsync(string script)
    {
        using var playwright = await Playwright.CreateAsync();
        try
        {
            await using var probe = await playwright.Chromium.LaunchAsync(new BrowserTypeLaunchOptions { Headless = true });
        }
        catch (PlaywrightException ex) when (ex.Message.Contains("Executable doesn't exist", StringComparison.Ordinal))
        {
            return null;
        }

        var client = new OrchestratorClient(new HttpClient(new Orchestrator(script)) { BaseAddress = new Uri("http://orchestrator.test/") },
            NullLogger<OrchestratorClient>.Instance);
        using var loggers = LoggerFactory.Create(_ => { });
        var options = new BrowserHostOptions { Mode = "headless", FileRoots = _root, WorkerId = "w-test", PauseAfterRunMs = 0 };
        var engine = new BrowserRunEngine(options, playwright, client, loggers);
        var lease = new JobLease("run-1", "att-1", "lease-1", "http-test", "1.0.0", "", new Dictionary<string, string> { ["row"] = "7", ["blank"] = "" });
        return await engine.RunAsync(lease, CancellationToken.None);
    }

    [Fact]
    public async Task Text_read_off_a_page_goes_into_a_JSON_body_safely_and_the_reply_drives_the_if()
    {
        await using var api = new TinyApi { Reply = q => q.Path == "/health" ? (200, "{\"status\":\"ok\"}") : (200, "{\"done\":false,\"Id\":\"349236\"}") };
        var outcome = await RunAsync(Script(
            Step(1, "navigate", new { url = Page() }),
            Step(2, "getText", new { css = "#name", storeAs = "name" }),
            Step(3, "http.post", new { url = api.Url + "/row/next", body = "{\"name\":\"${name}\",\"row\":${param.row}}", storeAs = "next" }),
            Step(4, "if", new { left = "${next.done}", op = "equals", right = "false" }),
            Step(5, "http.get", new { url = api.Url + "/health", storeAs = "health" }),
            Step(6, "endif", new { })));
        if (outcome is null) return;

        outcome.TerminalState.Should().Be("Succeeded", outcome.Message);
        var post = api.Requests.First(q => q.Method == "POST");
        post.ContentType.Should().StartWith("application/json");
        using var sent = JsonDocument.Parse(post.Body);
        sent.RootElement.GetProperty("name").GetString().Should().Be(Tricky);
        sent.RootElement.GetProperty("row").GetInt32().Should().Be(7);
        outcome.Outputs["next.Id"].Should().Be("349236");
        outcome.Outputs["next.done"].Should().Be("false");
        outcome.Outputs["health.status"].Should().Be("ok");
    }

    [Fact]
    public async Task A_reply_that_is_not_2xx_fails_the_run()
    {
        await using var api = new TinyApi { Reply = _ => (500, "{\"error\":\"sheet is locked\"}") };
        var outcome = await RunAsync(Script(
            Step(1, "http.post", new { url = api.Url + "/update", body = "{}" }),
            Step(2, "navigate", new { url = Page() })));
        if (outcome is null) return;

        outcome.TerminalState.Should().Be("Failed");
        outcome.Message.Should().Contain("500").And.Contain("sheet is locked");
        outcome.Steps.Should().HaveCount(1);
    }

    [Fact]
    public async Task A_body_that_is_not_JSON_once_filled_in_fails_and_nothing_is_sent()
    {
        await using var api = new TinyApi();
        var outcome = await RunAsync(Script(
            Step(1, "http.post", new { url = api.Url + "/update", body = "{\"row\":${param.missing}}" })));
        if (outcome is null) return;

        outcome.TerminalState.Should().Be("Failed");
        outcome.Message.Should().Contain("not valid JSON");
        api.Requests.Should().BeEmpty();
    }

    [Fact]
    public async Task A_loop_takes_items_from_an_API_reads_the_page_for_each_and_writes_back()
    {
        var queue = new Queue<string>(["A", "B"]);
        await using var api = new TinyApi
        {
            Reply = q => q.Path == "/next"
                ? (200, queue.Count == 0 ? "{\"done\":true}" : "{\"done\":false,\"Id\":\"" + queue.Dequeue() + "\"}")
                : (200, "{}")
        };
        var outcome = await RunAsync(Script(
            Step(1, "navigate", new { url = Page() }),
            Step(2, "while", new { maxIterations = "5" }),
            Step(3, "http.post", new { url = api.Url + "/next", body = "{}", storeAs = "next" }),
            Step(4, "break", new { left = "${next.done}", op = "equals", right = "true" }),
            Step(5, "getText", new { css = "#name", storeAs = "name" }),
            Step(6, "http.post", new { url = api.Url + "/update", body = "{\"id\":\"${next.Id}\",\"name\":\"${name}\"}" }),
            Step(7, "endwhile", new { })));
        if (outcome is null) return;

        outcome.TerminalState.Should().Be("Succeeded", outcome.Message);
        var updates = api.Requests.Where(q => q.Path == "/update").ToList();
        updates.Should().HaveCount(2);
        using var second = JsonDocument.Parse(updates[1].Body);
        second.RootElement.GetProperty("id").GetString().Should().Be("B");
        second.RootElement.GetProperty("name").GetString().Should().Be(Tricky);
    }

private string Form()
    {
        var file = Path.Combine(_root, "form.html");
        File.WriteAllText(file, "<!doctype html><html><body><input id=\"name\"></body></html>");
        return new Uri(file).AbsoluteUri;
    }

    [Theory]
    [InlineData("fill", "value")]
    [InlineData("type", "value")]
    [InlineData("press", "key")]
    public async Task A_value_that_is_empty_once_filled_in_ends_only_that_pass_of_a_loop(string action, string parameter)
    {
        var queue = new Queue<string>(["", "Enter"]);
        await using var api = new TinyApi
        {
            Reply = q => q.Path == "/next"
                ? (200, queue.Count == 0 ? "{\"done\":true}" : "{\"done\":false,\"Value\":\"" + queue.Dequeue() + "\"}")
                : (200, "{}")
        };
        var outcome = await RunAsync(Script(
            Step(1, "navigate", new { url = Form() }),
            Step(2, "while", new { maxIterations = "5" }),
            Step(3, "http.post", new { url = api.Url + "/next", body = "{}", storeAs = "next" }),
            Step(4, "break", new { left = "${next.done}", op = "equals", right = "true" }),
            Step(5, action, new Dictionary<string, string> { ["css"] = "#name", [parameter] = "${next.Value}" }),
            Step(6, "finally", new { }),
            Step(7, "http.post", new { url = api.Url + "/done", body = "{}" }),
            Step(8, "endwhile", new { })));
        if (outcome is null) return;

        outcome.TerminalState.Should().Be("Succeeded", outcome.Message);
        api.Requests.Count(q => q.Path == "/done").Should().Be(2);
        outcome.Steps.Where(x => !x.Succeeded).Should().ContainSingle()
            .Which.Error.Should().StartWith("VALIDATION").And.Contain(parameter);
    }

    [Fact]
    public async Task A_value_that_is_empty_once_filled_in_fails_the_run_outside_a_loop()
    {
        var outcome = await RunAsync(Script(
            Step(1, "navigate", new { url = Form() }),
            Step(2, "fill", new { css = "#name", value = "${param.blank}${param.blank}" }),
            Step(3, "navigate", new { url = Form() })));
        if (outcome is null) return;

        outcome.TerminalState.Should().Be("Failed", outcome.Message);
        outcome.ErrorCategory.Should().Be("VALIDATION");
        outcome.Message.Should().Contain("step.2").And.Contain("needs 'value'");
        outcome.Steps.Should().HaveCount(2);
    }

    [Fact]
    public async Task An_http_get_with_a_body_rejects_the_script()
    {
        var outcome = await RunAsync(Script(Step(1, "http.get", new { url = "http://127.0.0.1:1/x", body = "{}" })));
        if (outcome is null) return;
        outcome.TerminalState.Should().Be("Failed");
        outcome.Message.Should().Contain("body");
    }
}
