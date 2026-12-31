using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Tracto.Testing;
using Tracto.TerminalRuntime.Host;

namespace Tracto.TerminalRuntime.Integration.Tests.Terminal;

/// <summary>
/// The terminal worker's engine against a fake Orchestrator, running real PowerShell and cmd
/// commands on this machine.
/// </summary>
public sealed class TerminalRunEngineTests : IDisposable
{
    private const string Pass = "S3cr&t|Pw^42";
    private readonly string _root = Path.Combine(Path.GetTempPath(), "tracto-terminal-tests-" + Guid.NewGuid().ToString("N"));

    public TerminalRunEngineTests() => Directory.CreateDirectory(_root);

    public void Dispose()
    {
        SecretMask.Clear();
        try { Directory.Delete(_root, recursive: true); } catch (IOException) { }
    }

    // ── plain commands ───────────────────────────────────────────────────────

    [Fact]
    public async Task PowerShell_output_is_stored_and_chained_into_the_next_step()
    {
        var r = await Run(
            Step(1, ("command", "Write-Output \"hello ${param.who}\""), ("storeAs", "greet")),
            Step(2, ("shell", "cmd"), ("command", "echo got ${greet}"), ("storeAs", "echoed")));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["greet"].Should().Be("hello world");
        r.Outputs["greet.exitCode"].Should().Be("0");
        r.Outputs["echoed"].Should().Be("got hello world");
        r.Outputs["echoed.lineCount"].Should().Be("1");
    }

    [Fact]
    public async Task A_non_zero_exit_code_fails_the_step_unless_it_is_listed()
    {
        var failed = await Run(Step(1, ("command", "[Console]::Error.WriteLine('disk full'); exit 3")));
        failed.TerminalState.Should().Be("Failed");
        failed.ErrorCategory.Should().Be("ENVIRONMENT");
        failed.Message.Should().Contain("exit code 3").And.Contain("disk full");

        var ok = await Run(Step(1, ("command", "exit 3"), ("okExitCodes", "0,3"), ("storeAs", "x")));
        ok.TerminalState.Should().Be("Succeeded", ok.Message);
        ok.Outputs["x.exitCode"].Should().Be("3");
    }

    [Fact]
    public async Task A_PowerShell_error_fails_the_step()
    {
        var r = await Run(Step(1, ("command", "Get-Item 'C:\\no\\such\\file.txt'")));
        r.TerminalState.Should().Be("Failed");
        r.Message.Should().Contain("exit code 1");
    }

    [Fact]
    public async Task A_command_over_its_time_limit_is_stopped()
    {
        var started = DateTime.UtcNow;
        var r = await Run(Step(1, ("command", "Start-Sleep -Seconds 30"), ("timeoutMs", "1500")));
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("TIMEOUT");
        (DateTime.UtcNow - started).Should().BeLessThan(TimeSpan.FromSeconds(20));
    }

    [Fact]
    public async Task The_command_runs_in_its_working_folder()
    {
        File.WriteAllText(Path.Combine(_root, "a.txt"), "x");
        var r = await Run(Step(1, ("shell", "cmd"), ("command", "dir /b"), ("workingDir", _root), ("storeAs", "files")));
        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["files"].Should().Be("a.txt");
    }

    // ── variables ────────────────────────────────────────────────────────────

    [Fact]
    public async Task A_secret_reaches_PowerShell_as_an_environment_variable_and_not_as_text()
    {
        var r = await Run(Step(1,
            ("command", $"if (${{env:GP100_PASS}} -eq '{Pass}') {{ 'match' }} else {{ 'no match' }}"),
            ("storeAs", "check")));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["check.firstLine"].Should().Be("match");
        r.Fake.EnvRequests.Should().ContainSingle().Which.Should().Equal("GP100_PASS");
    }

    [Fact]
    public async Task A_secret_with_special_characters_reaches_cmd_intact()
    {
        var r = await Run(Step(1, ("shell", "cmd"),
            ("command", "if \"${env:GP100_PASS}\"==\"" + Pass + "\" (echo match) else (echo no match)"),
            ("storeAs", "check")));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["check"].Should().Be("match");
    }

    [Fact]
    public async Task A_variable_name_can_be_built_from_a_job_parameter()
    {
        var r = await Run(Step(1, ("command", "Write-Output ${env:GP100_${param.site}_USER}"), ("storeAs", "user")));
        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["user"].Should().Be("site1-user");
        r.Fake.EnvRequests.Single().Should().Equal("GP100_SITE1_USER");
    }

    [Fact]
    public async Task A_secret_printed_by_the_command_cannot_be_stored_as_an_output()
    {
        var r = await Run(Step(1, ("command", "Write-Output ${env:GP100_PASS}"), ("storeAs", "leak")));
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("CREDENTIAL_IN_OUTPUT");
        r.Outputs.Should().BeEmpty();
        SecretMask.Apply("printed " + Pass).Should().Be("printed " + SecretMask.Dots);
    }

    [Fact]
    public async Task A_secret_is_refused_outside_the_shell_text()
    {
        var r = await Run(Step(1, ("command", "echo hi"), ("workingDir", "${env:GP100_PASS}")));
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("can only be used in command, args or env").And.NotContain(Pass);
    }

    [Fact]
    public async Task A_plain_variable_may_be_used_anywhere()
    {
        var r = await Run(Step(1, ("shell", "cmd"), ("command", "cd"), ("workingDir", "${env:GP100_DIR}"), ("storeAs", "where")));
        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["where"].Should().BeEquivalentTo(_root);
    }

    [Fact]
    public async Task A_refused_variable_fails_the_run_before_any_command()
    {
        var marker = Path.Combine(_root, "ran.txt");
        var r = await Run(
            [Step(1, ("command", $"Set-Content '{marker}' x")), Step(2, ("command", "echo ${env:GP100_PASS}"))],
            refuseEnv: true);
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("POLICY_DENIED");
        File.Exists(marker).Should().BeFalse();
    }

    // ── checks before anything runs ──────────────────────────────────────────

    [Theory]
    [InlineData("{\"stepNumber\":1,\"action\":\"type\",\"parameters\":{\"value\":\"x\"}}", "unknown action")]
    [InlineData("{\"stepNumber\":1,\"action\":\"shell.run\",\"parameters\":{\"command\":\"x\",\"cwd\":\"C:\\\\\"}}", "unknown parameter")]
    [InlineData("{\"stepNumber\":1,\"action\":\"shell.run\",\"parameters\":{\"shell\":\"bash\",\"command\":\"x\"}}", "unknown shell")]
    [InlineData("{\"stepNumber\":1,\"action\":\"shell.run\",\"parameters\":{}}", "either 'command' or 'commandRef'")]
    [InlineData("{\"stepNumber\":1,\"action\":\"shell.run\",\"parameters\":{\"command\":\"x\",\"timeoutMs\":\"abc\"}}", "timeoutMs")]
    [InlineData("{\"stepNumber\":1,\"action\":\"shell.run\",\"parameters\":{\"command\":\"x\",\"okExitCodes\":\"0;1\"}}", "okExitCodes")]
    [InlineData("{\"stepNumber\":1,\"action\":\"shell.run\",\"parameters\":{\"command\":\"x\",\"storeAs\":\"a.b\"}}", "storeAs")]
    public async Task A_step_that_cannot_run_as_written_is_refused(string step, string expected)
    {
        var marker = Path.Combine(_root, "ran.txt");
        var r = await Run([Step(1, ("command", $"Set-Content '{marker}' x")), step.Replace("\"stepNumber\":1", "\"stepNumber\":2")]);
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain(expected);
        File.Exists(marker).Should().BeFalse();
    }

    [Fact]
    public async Task A_shell_the_worker_does_not_allow_is_refused()
    {
        var r = await Run([Step(1, ("shell", "cmd"), ("command", "echo hi"))], o => o.Shells = "powershell");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("not allowed on this worker");
    }

    [Fact]
    public async Task A_working_folder_outside_the_roots_is_refused()
    {
        var r = await Run([Step(1, ("command", "echo hi"), ("workingDir", "C:\\Windows"))], o => o.WorkingRoots = _root);
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("outside the folders");
    }

    [Fact]
    public async Task A_script_for_another_runtime_is_refused()
    {
        var r = await Run([Step(1, ("command", "echo hi"))], runtime: "desktop");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("only runs 'terminal'");
    }

    [Fact]
    public async Task An_artifact_that_does_not_match_its_hash_is_refused()
    {
        var r = await Run([Step(1, ("command", "echo hi"))], hash: new string('0', 64));
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("hash mismatch");
    }

    // ── registered commands ──────────────────────────────────────────────────

    [Fact]
    public async Task Registered_only_refuses_a_written_command_and_runs_a_registered_one()
    {
        var script = Path.Combine(_root, "count.ps1");
        File.WriteAllText(script, "param([string]$Folder) (Get-ChildItem -LiteralPath $Folder -File).Count; if ($env:GP100_PASS) { 'has secret' }");
        var commands = WriteCommands(("count-files", script));
        File.WriteAllText(Path.Combine(_root, "one.txt"), "1");

        void Registered(TerminalHostOptions o) { o.RegisteredOnly = true; o.CommandsFile = commands; }

        var written = await Run([Step(1, ("command", "echo hi"))], Registered);
        written.ErrorCategory.Should().Be("VALIDATION");
        written.Message.Should().Contain("registered commands only");

        var ok = await Run([Step(1, ("commandRef", "count-files"), ("args", $"-Folder '{_root}'"),
            ("env", "${env:GP100_PASS}"), ("storeAs", "count"))], Registered);
        ok.TerminalState.Should().Be("Succeeded", ok.Message);
        ok.Outputs["count.firstLine"].Should().Be("3"); // count.ps1, commands.json, one.txt
        ok.Outputs["count.stdout"].Should().Contain("has secret");

        File.AppendAllText(script, "\n'changed'");
        var changed = await Run([Step(1, ("commandRef", "count-files"), ("args", $"-Folder '{_root}'"))], Registered);
        changed.ErrorCategory.Should().Be("VALIDATION");
        changed.Message.Should().Contain("has changed since it was registered");
    }

    // ── helpers ──────────────────────────────────────────────────────────────

    private sealed record Result(
        string TerminalState, string? ErrorCategory, string? Message,
        IReadOnlyDictionary<string, string> Outputs, FakeOrchestrator Fake);

    private static string Marker(int n, string action, params (string Key, string Value)[] parameters) =>
        JsonSerializer.Serialize(new
        {
            stepNumber = n,
            action,
            parameters = parameters.ToDictionary(p => p.Key, p => p.Value),
        });

    [Theory]
    [InlineData("C:\\Windows", "dir")]
    [InlineData("C:\\no\\such\\folder", "missing")]
    public async Task A_command_output_picks_the_branch(string path, string expected)
    {
        var r = await Run(
            Step(1, ("command", $"Test-Path -LiteralPath '{path}'"), ("storeAs", "probe")),
            Marker(2, "if", ("left", "${probe}"), ("op", "equals"), ("right", "true"), ("ignoreCase", "true")),
            Step(3, ("command", "Write-Output dir"), ("storeAs", "branch")),
            Marker(4, "else"),
            Step(5, ("command", "Write-Output missing"), ("storeAs", "branch")),
            Marker(6, "endif"));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["branch"].Should().Be(expected);
    }

    [Theory]
    [InlineData("0", "zero")]
    [InlineData("1", "one")]
    [InlineData("2", "other")]
    public async Task An_exit_code_chain_runs_one_branch(string code, string expected)
    {
        var r = await Run(
            Step(1, ("command", "exit " + code), ("okExitCodes", "0,1,2"), ("storeAs", "x")),
            Marker(2, "if", ("left", "${x.exitCode}"), ("op", "equals"), ("right", "0")),
            Step(3, ("command", "Write-Output zero"), ("storeAs", "branch")),
            Marker(4, "elseif", ("left", "${x.exitCode}"), ("op", "equals"), ("right", "1")),
            Step(5, ("command", "Write-Output one"), ("storeAs", "branch")),
            Marker(6, "else"),
            Step(7, ("command", "Write-Output other"), ("storeAs", "branch")),
            Marker(8, "endif"));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["branch"].Should().Be(expected);
    }

    [Fact]
    public async Task Unpaired_blocks_run_nothing()
    {
        var r = await Run(
            Step(1, ("command", "Write-Output first"), ("storeAs", "first")),
            Marker(2, "if", ("left", "a"), ("op", "equals"), ("right", "a")));
        r.TerminalState.Should().Be("Failed");
        r.Message.Should().Contain("endif");
        r.Outputs.Should().NotContainKey("first");
    }

    [Fact]
    public async Task A_condition_on_a_value_that_is_not_set_fails()
    {
        var r = await Run(
            Marker(1, "if", ("left", "${nothing.value}"), ("op", "equals"), ("right", "x")),
            Step(2, ("command", "Write-Output x")),
            Marker(3, "endif"));
        r.TerminalState.Should().Be("Failed");
        r.Message.Should().Contain("nothing.value");
    }

    // ── http.get / http.post ─────────────────────────────────────────────────

    private static string Http(int n, string action, params (string Key, string Value)[] parameters) =>
        JsonSerializer.Serialize(new
        {
            stepNumber = n,
            action,
            parameters = parameters.ToDictionary(p => p.Key, p => p.Value),
        });

    [Fact]
    public async Task A_command_output_goes_into_a_JSON_body_safely_and_the_reply_drives_the_if()
    {
        await using var api = new TinyApi { Reply = _ => (200, "{\"done\":true,\"row\":5,\"Id\":\"349236\"}") };
        var r = await Run(
            Step(1, ("command", "Write-Output 'O''Brien \"Ltd\" C:\\data'"), ("storeAs", "name")),
            Http(2, "http.post", ("url", api.Url + "/row/next"),
                ("body", "{\"name\":\"${name}\",\"who\":\"${param.who}\",\"n\":${name.exitCode}}"), ("storeAs", "next")),
            Marker(3, "if", ("left", "${next.done}"), ("op", "equals"), ("right", "true")),
            Step(4, ("command", "Write-Output \"row ${next.row} id ${next.Id}\""), ("storeAs", "branch")),
            Marker(5, "endif"),
            Http(6, "http.get", ("url", api.Url + "/health"), ("storeAs", "health")));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        var post = api.Requests.First(q => q.Method == "POST");
        post.Path.Should().Be("/row/next");
        post.ContentType.Should().StartWith("application/json");
        using var sent = JsonDocument.Parse(post.Body);
        sent.RootElement.GetProperty("name").GetString().Should().Be("O'Brien \"Ltd\" C:\\data");
        sent.RootElement.GetProperty("who").GetString().Should().Be("world");
        sent.RootElement.GetProperty("n").GetInt32().Should().Be(0);
        r.Outputs["next.done"].Should().Be("true");
        r.Outputs["branch"].Should().Be("row 5 id 349236");
        api.Requests.Should().Contain(q => q.Method == "GET" && q.Path == "/health");
        r.Outputs["health.statusCode"].Should().Be("200");
    }

    [Fact]
    public async Task A_reply_that_is_not_2xx_fails_the_run()
    {
        await using var api = new TinyApi { Reply = _ => (409, "{\"error\":\"file is open\"}") };
        var r = await Run(
            Http(1, "http.post", ("url", api.Url + "/update"), ("body", "{}")),
            Step(2, ("command", "Write-Output after"), ("storeAs", "after")));

        r.TerminalState.Should().Be("Failed");
        r.Message.Should().Contain("409").And.Contain("file is open");
        r.Outputs.Should().NotContainKey("after");
    }

    [Fact]
    public async Task A_body_that_is_not_JSON_once_filled_in_fails_and_nothing_is_sent()
    {
        await using var api = new TinyApi();
        var r = await Run(
            Step(1, ("command", "Write-Output ''"), ("storeAs", "empty")),
            Http(2, "http.post", ("url", api.Url + "/update"), ("body", "{\"row\":${empty}}")));

        r.TerminalState.Should().Be("Failed");
        r.Message.Should().Contain("not valid JSON");
        api.Requests.Should().BeEmpty();
    }

    [Fact]
    public async Task A_group_variable_may_go_into_a_request_and_is_masked()
    {
        await using var api = new TinyApi();
        var r = await Run(
            Http(1, "http.post", ("url", api.Url + "/login"), ("body", "{\"user\":\"${env:GP100_SITE1_USER}\",\"pass\":\"${env:GP100_PASS}\"}")));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        using var sent = JsonDocument.Parse(api.Requests.Single().Body);
        sent.RootElement.GetProperty("user").GetString().Should().Be("site1-user");
        sent.RootElement.GetProperty("pass").GetString().Should().Be(Pass);
    }

    [Theory]
    [InlineData("http.get", "body")]
    [InlineData("http.post", "shell")]
    public async Task An_unknown_parameter_rejects_the_script(string action, string key)
    {
        var r = await Run(Http(1, action, ("url", "http://127.0.0.1:1/x"), (key, "x")));
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain(key);
    }

    [Fact]
    public async Task A_worker_secret_is_refused_in_an_http_step()
    {
        var r = await Run(Http(1, "http.post", ("url", "http://127.0.0.1:1/x"), ("body", "{\"k\":\"${secret:API_KEY}\"}")));
        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("worker secret");
    }

    // ── while loops ──────────────────────────────────────────────────────────

    /// <summary>An API that hands out items one at a time, like sheet-service /row/next.</summary>
    private static TinyApi Items(params string[] ids)
    {
        var queue = new Queue<string>(ids);
        var api = new TinyApi();
        api.Reply = q => q.Path == "/next"
            ? (200, queue.Count == 0 ? "{\"done\":true}" : "{\"done\":false,\"Id\":\"" + queue.Dequeue() + "\"}")
            : (200, "{}");
        return api;
    }

    [Fact]
    public async Task A_loop_takes_items_from_an_API_until_it_says_done_and_writes_each_back()
    {
        await using var api = Items("A", "B", "C");
        var r = await Run(
            Marker(1, "while", ("maxIterations", "10")),
            Http(2, "http.post", ("url", api.Url + "/next"), ("body", "{}"), ("storeAs", "next")),
            Marker(3, "break", ("left", "${next.done}"), ("op", "equals"), ("right", "true")),
            Step(4, ("command", "Write-Output \"item ${next.Id}\""), ("storeAs", "work")),
            Http(5, "http.post", ("url", api.Url + "/update"), ("body", "{\"id\":\"${next.Id}\",\"pass\":${loop.index},\"result\":\"${work}\"}")),
            Marker(6, "endwhile"));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        var updates = api.Requests.Where(q => q.Path == "/update").Select(q => q.Body).ToList();
        updates.Should().Equal(
            "{\"id\":\"A\",\"pass\":1,\"result\":\"item A\"}",
            "{\"id\":\"B\",\"pass\":2,\"result\":\"item B\"}",
            "{\"id\":\"C\",\"pass\":3,\"result\":\"item C\"}");
    }

    [Fact]
    public async Task A_failed_command_in_a_pass_runs_finally_and_the_loop_carries_on()
    {
        await using var api = Items("A", "B", "C");
        var r = await Run(
            Marker(1, "while"),
            Http(2, "http.post", ("url", api.Url + "/next"), ("body", "{}"), ("storeAs", "next")),
            Marker(3, "break", ("left", "${next.done}"), ("op", "equals"), ("right", "true")),
            Step(4, ("command", "if ('${next.Id}' -eq 'B') { exit 5 } else { Write-Output ok }")),
            Marker(5, "finally"),
            Http(6, "http.post", ("url", api.Url + "/update"), ("body", "{\"id\":\"${next.Id}\",\"failed\":${loop.failed}}")),
            Marker(7, "endwhile"));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        api.Requests.Where(q => q.Path == "/update").Select(q => q.Body).Should().Equal(
            "{\"id\":\"A\",\"failed\":false}", "{\"id\":\"B\",\"failed\":true}", "{\"id\":\"C\",\"failed\":false}");
    }

    [Fact]
    public async Task A_loop_without_a_way_out_runs_nothing()
    {
        var r = await Run(
            Step(1, ("command", "Write-Output first"), ("storeAs", "first")),
            Marker(2, "while"),
            Step(3, ("command", "Write-Output x")),
            Marker(4, "endwhile"));
        r.TerminalState.Should().Be("Failed");
        r.Message.Should().Contain("no way out");
        r.Outputs.Should().NotContainKey("first");
    }

    private static string Step(int n, params (string Key, string Value)[] parameters) =>
        JsonSerializer.Serialize(new
        {
            stepNumber = n,
            action = "shell.run",
            parameters = parameters.ToDictionary(p => p.Key, p => p.Value),
        });

    // Step 1 produces the text; step 2 puts it between @' and '@.
    [Theory]
    [InlineData("39", "")]
    [InlineData("39", "first$([char]10)")]
    [InlineData("39", "first$([char]13)$([char]10)")]
    [InlineData("0x2019", "first$([char]10)")]
    public async Task A_value_that_would_end_a_here_string_is_refused(string quote, string before)
    {
        var bad = Path.Combine(_root, "bad.txt");
        var produce = "Write-Output \"" + before + "$([char]" + quote + ")@; Set-Content '" + bad + "' x\"";
        var r = await Run(
            Step(1, ("command", produce), ("storeAs", "v")),
            Step(2, ("command", "@'\n" + "$" + "{v}\n'@")));

        r.TerminalState.Should().Be("Failed");
        r.ErrorCategory.Should().Be("VALIDATION");
        r.Message.Should().Contain("here-string").And.NotContain("Set-Content");
        File.Exists(bad).Should().BeFalse();
    }

    [Fact]
    public async Task Quotes_and_signs_inside_a_here_string_stay_text()
    {
        var r = await Run(
            Step(1, ("command", "Write-Output \"O$([char]39)Brien said $([char]39)@ costs $([char]36)(1+1) & more\""), ("storeAs", "v")),
            Step(2, ("command", "Write-Output @'\n" + "$" + "{v}\n'@"), ("storeAs", "echoed")));

        r.TerminalState.Should().Be("Succeeded", r.Message);
        r.Outputs["echoed"].Should().Be(r.Outputs["v"]);
    }

    private Task<Result> Run(params string[] steps) => Run(steps, null);

    private async Task<Result> Run(
        string[] steps, Action<TerminalHostOptions>? configure = null, string runtime = "terminal",
        string? hash = null, bool refuseEnv = false)
    {
        var script = $"{{\"schemaVersion\":\"1\",\"script\":{{\"id\":\"t\",\"name\":\"T\",\"version\":\"1.0.0\",\"targetRuntime\":\"{runtime}\",\"steps\":[{string.Join(",", steps)}]}}}}";
        var raw = Encoding.UTF8.GetBytes(script);
        var fake = new FakeOrchestrator(raw, new Dictionary<string, (string, bool)>
        {
            ["GP100_PASS"] = (Pass, true),
            ["GP100_SITE1_USER"] = ("site1-user", false),
            ["GP100_DIR"] = (_root, false),
        }) { Refuse = refuseEnv };

        var options = new TerminalHostOptions { Shells = "powershell,cmd", StepTimeoutMs = 60_000 };
        configure?.Invoke(options);

        var http = new HttpClient(fake) { BaseAddress = new Uri("http://orchestrator.test/") };
        var engine = new TerminalRunEngine(options, new OrchestratorClient(http, NullLogger<OrchestratorClient>.Instance),
            new ShellRunner(), NullLogger<TerminalRunEngine>.Instance);
        var lease = new JobLease("run-1", "att-1", "lease-1", "t", "1.0.0",
            hash ?? Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant(),
            new Dictionary<string, string> { ["who"] = "world", ["site"] = "SITE1" });

        var outcome = SecretMask.Mask(await engine.RunAsync(lease, CancellationToken.None));
        return new Result(outcome.TerminalState, outcome.ErrorCategory, outcome.Message, outcome.Outputs, fake);
    }

    private string WriteCommands(params (string Ref, string Path)[] commands)
    {
        var file = Path.Combine(_root, "commands.json");
        File.WriteAllText(file, JsonSerializer.Serialize(new
        {
            commands = commands.Select(c => new
            {
                @ref = c.Ref,
                path = c.Path,
                sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(c.Path))),
                shells = new[] { "powershell" },
            }),
        }));
        return file;
    }

    private sealed class FakeOrchestrator(byte[] artifact, Dictionary<string, (string Value, bool Secret)> vars) : HttpMessageHandler
    {
        public List<string[]> EnvRequests { get; } = [];
        public bool Refuse { get; init; }

        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage req, CancellationToken ct)
        {
            var path = req.RequestUri!.AbsolutePath;
            if (req.Method == HttpMethod.Get && path.StartsWith("/artifacts/", StringComparison.Ordinal))
                return Json(HttpStatusCode.OK, new { payload = Convert.ToBase64String(artifact) });

            if (path.EndsWith("/env", StringComparison.Ordinal))
            {
                using var body = JsonDocument.Parse(await req.Content!.ReadAsStringAsync(ct));
                var names = body.RootElement.GetProperty("names").EnumerateArray().Select(n => n.GetString()!).ToArray();
                EnvRequests.Add(names);
                if (Refuse)
                    return Json(HttpStatusCode.Forbidden, new { message = $"script t may not read variable {names[0]}" });
                var values = new { values = names.ToDictionary(n => n, n => new { value = vars[n].Value, secret = vars[n].Secret }) };
                var publicKey = body.RootElement.GetProperty("publicKey").GetString()!;
                return Json(HttpStatusCode.OK, new { encrypted = ReplySealer.Seal(publicKey, JsonSerializer.Serialize(values), "run-1") });
            }

            return new HttpResponseMessage(HttpStatusCode.NotFound);
        }

        private static HttpResponseMessage Json(HttpStatusCode code, object body) =>
            new(code) { Content = new StringContent(JsonSerializer.Serialize(body), Encoding.UTF8, "application/json") };
    }
}
