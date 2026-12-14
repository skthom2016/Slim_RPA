#nullable enable
using System.Diagnostics;
using Microsoft.Extensions.Logging;

namespace Tracto.Desktop.Actions.Handlers;

/// <summary>
/// Looks for a window and stores whether it is open. Unlike <c>window.wait</c> it never fails
/// when the window is absent, so an <c>if</c> can act on the answer: a dialog that appears only
/// sometimes ("Confirm Save As", "Do you want to replace it?").
///
/// Action name: window.exists
/// Inputs:
///   window  (string, required) — part of the window title, case-insensitive
///   waitMs  (string, optional) — keep looking up to this long before answering "false"; default 0, at most 300000
/// Outputs:
///   found   (string) — "true" or "false"
///   title   (string) — the full title found, or empty
/// </summary>
public sealed class WindowExistsHandler : IActionHandler
{
    public const int MaxWaitMs = 300_000;
    private const int PollMs   = 200;

    private readonly ILogger<WindowExistsHandler> _logger;

    public string ActionName => "window.exists";

    public WindowExistsHandler(ILogger<WindowExistsHandler> logger) => _logger = logger;

    public async Task<ActionResult> ExecuteAsync(ActionContext ctx)
    {
        var window = ctx.GetString("window");
        if (string.IsNullOrWhiteSpace(window))
            return ActionResult.Fail("CONFIGURATION", "Input 'window' is required for window.exists");
        if (!Probe.TryWaitMs(ctx, MaxWaitMs, out var waitMs, out var error))
            return ActionResult.Fail("CONFIGURATION", "window.exists: " + error);

        var clock = Stopwatch.StartNew();
        while (true)
        {
            var hwnd = NativeMethods.FindWindowByTitle(window, out var title);
            if (hwnd != IntPtr.Zero)
            {
                _logger.LogInformation("window.exists: '{Window}' is open as '{Title}'", window, title);
                return Probe.Answer(true, ("title", title));
            }
            if (clock.ElapsedMilliseconds >= waitMs)
            {
                _logger.LogInformation("window.exists: '{Window}' is not open", window);
                return Probe.Answer(false, ("title", string.Empty));
            }
            await Task.Delay(PollMs, ctx.CancellationToken);
        }
    }
}
