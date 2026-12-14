using System.Windows.Forms;
using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Tracto.Desktop.Actions;
using Tracto.Desktop.Actions.Handlers;
using Xunit;

namespace Tracto.Desktop.Actions.Tests;

public class WindowFilterTests
{
    [Fact]
    public void A_visible_normal_window_whose_title_contains_the_hint_matches()
        => WindowFilter.IsScriptTarget(true, 0x110, "SAP Easy Access  -  User Menu For ROBOT", "sap easy access")
            .Should().BeTrue();

    [Fact]
    public void A_tool_window_such_as_the_SAP_tooltip_does_not_match()
        => WindowFilter.IsScriptTarget(true, 0x88, "SAP Easy Access Logon Screen", "SAP Easy Access")
            .Should().BeFalse();

    [Fact]
    public void A_hidden_window_does_not_match()
        => WindowFilter.IsScriptTarget(false, 0x110, "SAP Easy Access", "SAP Easy Access")
            .Should().BeFalse();

    [Fact]
    public void A_window_whose_title_lacks_the_hint_does_not_match()
        => WindowFilter.IsScriptTarget(true, 0x110, "SAP Logon 800", "SAP Easy Access")
            .Should().BeFalse();
}

public class WindowWaitHandlerTests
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

    private static WindowWaitHandler Handler() => new(NullLogger<WindowWaitHandler>.Instance);

    [Fact]
    public async Task Fails_when_the_window_does_not_appear_in_time()
    {
        var result = await Handler().ExecuteAsync(Context(new()
        {
            ["window"] = "No such window " + Guid.NewGuid(),
            ["timeoutMs"] = "600",
        }));

        result.Success.Should().BeFalse();
        result.ErrorCategory.Should().Be("WINDOW_NOT_FOUND");
    }

    [Fact]
    public async Task Requires_a_window()
    {
        var result = await Handler().ExecuteAsync(Context(new() { ["timeoutMs"] = "100" }));
        result.ErrorCategory.Should().Be("CONFIGURATION");
    }

    [Theory]
    [InlineData("soon")]
    [InlineData("-1")]
    [InlineData("300001")]
    public async Task Refuses_a_timeout_it_cannot_use(string timeout)
    {
        var result = await Handler().ExecuteAsync(Context(new() { ["window"] = "x", ["timeoutMs"] = timeout }));
        result.ErrorCategory.Should().Be("CONFIGURATION");
    }

    [Fact]
    public async Task Finds_a_window_that_opens_while_it_waits()
    {
        var title = "Tracto window.wait test " + Guid.NewGuid();
        var ready = new ManualResetEventSlim();
        Form? form = null;
        var ui = new Thread(() =>
        {
            Thread.Sleep(700);
            form = new Form { Text = title, ShowInTaskbar = false, Width = 200, Height = 100 };
            form.Shown += (_, _) => ready.Set();
            Application.Run(form);
        });
        ui.SetApartmentState(ApartmentState.STA);
        ui.Start();

        try
        {
            var result = await Handler().ExecuteAsync(Context(new()
            {
                ["window"] = title,
                ["timeoutMs"] = "10000",
                ["activate"] = "false",
            }));

            result.Success.Should().BeTrue(result.ErrorDetail);
            result.Outputs!["windowTitle"].Should().Be(title);
            ((int)result.Outputs["waitedMs"]!).Should().BeGreaterThan(0);
        }
        finally
        {
            ready.Wait(5000);
            form?.Invoke(() => form.Close());
            ui.Join(5000);
        }
    }
}
