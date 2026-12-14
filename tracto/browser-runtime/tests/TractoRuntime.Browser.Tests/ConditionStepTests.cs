using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Playwright;
using Tracto.Flow;
using TractoRuntime.Browser.Host;
using TractoRuntime.Browser.Locators;

namespace TractoRuntime.Browser.Tests;

/// <summary>
/// The <c>exists</c> step and the if / elseif / else / endif markers in a browser script: the
/// translator, the shared block plan, and a real headless page answering found / not found.
/// </summary>
public sealed class ConditionStepTests
{
    private static Dictionary<string, string?> P(params (string Key, string Value)[] items) =>
        items.ToDictionary(i => i.Key, i => (string?)i.Value, StringComparer.OrdinalIgnoreCase);

    [Fact]
    public void Exists_maps_to_the_exists_action_with_its_wait()
    {
        var step = StepTranslator.Translate("step.1", "exists",
            P(("role", "button"), ("name", "Accept cookies"), ("waitMs", "1500"), ("storeAs", "banner")), allowCss: true);
        step.Action.Should().Be(StepTranslator.ExistsAction);
        step.ListSelector.Should().NotBeNull();
        step.Timeout.Should().Be(TimeSpan.FromMilliseconds(1500));
        step.StoreAs.Should().Be("banner");
    }

    [Fact]
    public void Exists_needs_a_target()
        => FluentActions.Invoking(() => StepTranslator.Translate("step.1", "exists", P(), allowCss: true))
            .Should().Throw<ScriptValidationException>().WithMessage("*needs a target*");

    [Fact]
    public void Exists_refuses_a_bad_wait()
        => FluentActions.Invoking(() => StepTranslator.Translate("step.1", "exists", P(("text", "x"), ("waitMs", "-1")), allowCss: true))
            .Should().Throw<ScriptValidationException>().WithMessage("*waitMs*");

    [Fact]
    public void Markers_pair_up_in_a_browser_script()
    {
        var plan = ControlFlow.Plan([(1, "exists"), (2, "if"), (3, "click"), (4, "elseif"), (5, "click"), (6, "else"), (7, "click"), (8, "endif")]);
        plan.NextBranch(1).Should().Be(3);
        plan.NextBranch(3).Should().Be(5);
        plan.EndOf(5).Should().Be(7);
    }

    [Fact]
    public async Task A_real_page_answers_found_and_not_found()
    {
        using var playwright = await Microsoft.Playwright.Playwright.CreateAsync();
        IBrowser browser;
        try
        {
            browser = await playwright.Chromium.LaunchAsync(new BrowserTypeLaunchOptions { Headless = true });
        }
        catch (PlaywrightException ex) when (ex.Message.Contains("Executable doesn't exist", StringComparison.Ordinal))
        {
            return; // Chromium for Playwright is not installed on this machine.
        }
        await using var _ = browser;
        var page = await browser.NewPageAsync();
        await page.SetContentAsync("<button>Accept cookies</button><button style='display:none'>Hidden</button>");
        var strategy = new SelectorStrategy(NullLogger<SelectorStrategy>.Instance);

        async Task<IReadOnlyDictionary<string, object?>> Check(string name, int waitMs)
        {
            var step = StepTranslator.Translate("step.1", "exists",
                P(("role", "button"), ("name", name), ("waitMs", waitMs.ToString())), allowCss: true);
            var result = await BrowserRunEngine.ExistsAsync(page, step, strategy, CancellationToken.None);
            result.Succeeded.Should().BeTrue();
            return result.Evidence;
        }

        (await Check("Accept cookies", 0))["found"].Should().Be("true");
        (await Check("Hidden", 0))["found"].Should().Be("false");

        var started = DateTime.UtcNow;
        (await Check("Not on the page", 600))["found"].Should().Be("false");
        (DateTime.UtcNow - started).Should().BeGreaterThanOrEqualTo(TimeSpan.FromMilliseconds(500));

        var later = page.EvaluateAsync("setTimeout(() => document.body.insertAdjacentHTML('beforeend', '<button>Stay signed in</button>'), 300)");
        (await Check("Stay signed in", 3000))["found"].Should().Be("true");
        await later;

        var byCss = StepTranslator.Translate("step.1", "exists", P(("css", "button")), allowCss: true);
        var css = await BrowserRunEngine.ExistsAsync(page, byCss, strategy, CancellationToken.None);
        css.Evidence["found"].Should().Be("true");
        css.Evidence["count"].Should().Be("2");
    }
}
