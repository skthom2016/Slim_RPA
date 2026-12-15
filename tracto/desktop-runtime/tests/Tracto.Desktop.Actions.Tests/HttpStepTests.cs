#nullable enable
using System.Net;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using FluentAssertions;
using Tracto.Http;
using Xunit;

namespace Tracto.Desktop.Actions.Tests;

/// <summary>The shared http.get / http.post code and JSON-safe bodies used by all three runtimes.</summary>
public sealed class HttpStepTests
{
    private static readonly Regex Token = new(@"\$\{([^}]+)\}");

    private static string Expand(string template, Dictionary<string, string> vars) =>
        JsonBody.Expand(template, Token, m => vars.TryGetValue(m.Groups[1].Value, out var v) ? v : null);

    [Fact]
    public void A_value_inside_a_JSON_string_is_escaped()
    {
        var tricky = "O'Brien \"Ltd\" C:\\data\\new\nline";
        var body = Expand("{\"name\":\"${n}\",\"note\":\"by ${n}!\"}", new() { ["n"] = tricky });

        using var doc = JsonDocument.Parse(body);
        doc.RootElement.GetProperty("name").GetString().Should().Be(tricky);
        doc.RootElement.GetProperty("note").GetString().Should().Be("by " + tricky + "!");
    }

    [Fact]
    public void A_value_outside_a_string_goes_in_as_written()
    {
        var body = Expand("{\"row\":${row},\"ok\":${ok}}", new() { ["row"] = "5", ["ok"] = "true" });
        body.Should().Be("{\"row\":5,\"ok\":true}");
    }

    [Fact]
    public void An_escaped_quote_in_the_template_does_not_end_the_string()
    {
        var body = Expand("{\"a\":\"say \\\"${x}\\\"\",\"b\":${n}}", new() { ["x"] = "q\"", ["n"] = "1" });
        using var doc = JsonDocument.Parse(body);
        doc.RootElement.GetProperty("a").GetString().Should().Be("say \"q\"\"");
        doc.RootElement.GetProperty("b").GetInt32().Should().Be(1);
    }

    [Fact]
    public void A_reference_that_is_not_set_is_left_as_written()
    {
        Expand("{\"a\":\"${missing}\"}", new()).Should().Be("{\"a\":\"${missing}\"}");
    }

    [Fact]
    public void A_body_that_is_not_JSON_is_refused()
    {
        var act = () => JsonBody.Check("{\"row\":}");
        act.Should().Throw<JsonBodyException>().WithMessage("*not valid JSON*");
        JsonBody.Check("");
        JsonBody.Check("{\"a\":1}");
    }

    [Theory]
    [InlineData(null, true)]
    [InlineData("", true)]
    [InlineData("application/json", true)]
    [InlineData("application/problem+json; charset=utf-8", true)]
    [InlineData("text/plain", false)]
    public void Json_content_types(string? contentType, bool json) =>
        JsonBody.IsJson(contentType).Should().Be(json);

    [Fact]
    public void Top_level_fields_become_outputs_with_booleans_and_numbers_as_written()
    {
        var o = HttpStep.Outputs(200, "{\"done\":true,\"row\":5,\"price\":1.50,\"Id\":\"349236\",\"nested\":{\"a\":1},\"list\":[1]}");
        o["statusCode"].Should().Be("200");
        o["done"].Should().Be("true");
        o["row"].Should().Be("5");
        o["price"].Should().Be("1.50");
        o["Id"].Should().Be("349236");
        o.Should().NotContainKey("nested").And.NotContainKey("list");
        o["json"].Should().StartWith("{\"done\":true");
    }

    [Fact]
    public void A_reply_that_is_not_JSON_gives_status_and_body_only()
    {
        var o = HttpStep.Outputs(200, "plain text");
        o.Keys.Should().BeEquivalentTo("statusCode", "body");
    }

    private sealed class Fake(HttpStatusCode code, string reply, TimeSpan? delay = null) : HttpMessageHandler
    {
        public HttpRequestMessage? Seen;
        public string? SeenBody;

        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken ct)
        {
            Seen = request;
            SeenBody = request.Content is null ? null : await request.Content.ReadAsStringAsync(ct);
            if (delay is { } d) await Task.Delay(d, ct);
            return new HttpResponseMessage(code) { Content = new StringContent(reply, Encoding.UTF8, "application/json") };
        }
    }

    private static Dictionary<string, string?> P(params (string K, string V)[] items) =>
        items.ToDictionary(i => i.K, i => (string?)i.V, StringComparer.OrdinalIgnoreCase);

    [Fact]
    public async Task A_post_sends_the_body_as_JSON_and_returns_the_fields()
    {
        var fake = new Fake(HttpStatusCode.OK, "{\"done\":false,\"row\":3}");
        var r = await HttpStep.RunAsync(new HttpClient(fake), "http.post",
            P(("url", "http://api.test/row/next"), ("body", "{\"a\":1}")), CancellationToken.None);

        r.Succeeded.Should().BeTrue();
        r.Outputs["done"].Should().Be("false");
        r.Outputs["row"].Should().Be("3");
        fake.Seen!.Method.Should().Be(HttpMethod.Post);
        fake.Seen.Content!.Headers.ContentType!.MediaType.Should().Be("application/json");
        fake.SeenBody.Should().Be("{\"a\":1}");
    }

    [Fact]
    public async Task A_get_reads_the_reply()
    {
        var fake = new Fake(HttpStatusCode.OK, "{\"status\":\"ok\"}");
        var r = await HttpStep.RunAsync(new HttpClient(fake), "http.get", P(("url", "http://api.test/health")), CancellationToken.None);
        r.Succeeded.Should().BeTrue();
        r.Outputs["status"].Should().Be("ok");
        fake.Seen!.Method.Should().Be(HttpMethod.Get);
    }

    [Fact]
    public async Task A_reply_that_is_not_2xx_fails_the_step_and_keeps_the_reply()
    {
        var r = await HttpStep.RunAsync(new HttpClient(new Fake(HttpStatusCode.Conflict, "{\"error\":\"file is open\"}")),
            "http.post", P(("url", "http://api.test/update"), ("body", "{}")), CancellationToken.None);
        r.Succeeded.Should().BeFalse();
        r.ErrorCategory.Should().Be("EXECUTION_FAILED");
        r.Error.Should().Contain("409").And.Contain("file is open");
        r.Outputs["statusCode"].Should().Be("409");
    }

    [Fact]
    public async Task A_slow_reply_times_out()
    {
        var r = await HttpStep.RunAsync(new HttpClient(new Fake(HttpStatusCode.OK, "{}", TimeSpan.FromSeconds(5))),
            "http.get", P(("url", "http://api.test/slow"), ("timeoutMs", "200")), CancellationToken.None);
        r.Succeeded.Should().BeFalse();
        r.ErrorCategory.Should().Be("TIMEOUT");
    }

    [Theory]
    [InlineData("api.test/x")]
    [InlineData("ftp://api.test/x")]
    [InlineData("${param.api}/x")]
    public async Task A_url_that_is_not_http_is_refused(string url)
    {
        var r = await HttpStep.RunAsync(new HttpClient(new Fake(HttpStatusCode.OK, "{}")), "http.get", P(("url", url)), CancellationToken.None);
        r.Succeeded.Should().BeFalse();
        r.ErrorCategory.Should().Be("CONFIGURATION");
    }

    [Fact]
    public void Problems_seen_before_the_run()
    {
        HttpStep.Problem("http.post", P(("url", "${param.api}/x"), ("body", "{}"), ("storeAs", "r"))).Should().BeNull();
        HttpStep.Problem("http.post", P(("body", "{}"))).Should().Contain("url");
        HttpStep.Problem("http.get", P(("url", "http://x"), ("body", "{}"))).Should().Contain("body");
        HttpStep.Problem("http.get", P(("url", "http://x"), ("timeoutMs", "0"))).Should().Contain("timeoutMs");
        HttpStep.Problem("http.get", P(("url", "http://x"), ("timeoutMs", "${param.t}"))).Should().BeNull();
        HttpStep.Problem("http.post", P(("url", "http://x"), ("window", "Notepad"))).Should().Contain("window");
    }
}
