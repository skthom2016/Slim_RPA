#nullable enable
using System.Diagnostics;
using Microsoft.Extensions.Logging;

namespace Tracto.Desktop.Actions.Handlers;

/// <summary>
/// Waits until a window whose title contains the given text is open, then brings it to the
/// front. Fails the step, and so the run, when it does not appear in time. Used after every
/// step that opens a screen or a dialog, so the next keystrokes are not sent blind.
///
/// Action name: window.wait
/// Inputs:
///   window     (string, required) — part of the window title, case-insensitive
///   timeoutMs  (string, optional) — how long to wait; default 30000, at most 300000
///   activate   (string, optional) — "false" leaves the window where it is; default "true"
/// Outputs:
///   windowTitle (string) — the full title of the window found
///   waitedMs    (number) — how long it took to appear
/// </summary>
public sealed class WindowWaitHandler : IActionHandler
{
    public const int DefaultTimeoutMs = 30_000;
    public const int MaxTimeoutMs     = 300_000;
    private const int PollMs          = 250;

    private readonly ILogger<WindowWaitHandler> _logger;

    public string ActionName => "window.wait";

    public WindowWaitHandler(ILogger<WindowWaitHandler> logger) => _logger = logger;

    public async Task<ActionResult> ExecuteAsync(ActionContext ctx)
    {
        var window = ctx.GetString("window");
        if (string.IsNullOrWhiteSpace(window))
            return ActionResult.Fail("CONFIGURATION", "Input 'window' is required for window.wait");

        var timeoutText = ctx.GetString("timeoutMs");
        var timeoutMs = DefaultTimeoutMs;
        if (!string.IsNullOrWhiteSpace(timeoutText) &&
            (!int.TryParse(timeoutText, out timeoutMs) || timeoutMs < 0 || timeoutMs > MaxTimeoutMs))
            return ActionResult.Fail("CONFIGURATION",
                $"window.wait: timeoutMs must be a whole number from 0 to {MaxTimeoutMs}, got '{timeoutText}'");

        var activate = !string.Equals(ctx.GetString("activate"), "false", StringComparison.OrdinalIgnoreCase);

        var clock = Stopwatch.StartNew();
        while (true)
        {
            var hwnd = NativeMethods.FindWindowByTitle(window, out var title);
            if (hwnd != IntPtr.Zero)
            {
                if (activate)
                {
                    NativeMethods.ActivateWindow(hwnd);
                    await Task.Delay(200, ctx.CancellationToken);
                }
                var waited = (int)clock.ElapsedMilliseconds;
                _logger.LogInformation("window.wait: '{Window}' found as '{Title}' after {Ms} ms", window, title, waited);
                return ActionResult.Ok(new Dictionary<string, object?>
                {
                    ["windowTitle"] = title,
                    ["waitedMs"]    = waited,
                });
            }

            if (clock.ElapsedMilliseconds >= timeoutMs)
            {
                _logger.LogWarning("window.wait: '{Window}' did not appear within {Ms} ms", window, timeoutMs);
                return ActionResult.Fail("WINDOW_NOT_FOUND",
                    $"No window with '{window}' in its title appeared within {timeoutMs} ms");
            }

            await Task.Delay(PollMs, ctx.CancellationToken);
        }
    }
}
