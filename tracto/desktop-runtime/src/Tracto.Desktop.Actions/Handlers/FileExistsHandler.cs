#nullable enable
using System.Diagnostics;
using Microsoft.Extensions.Logging;

namespace Tracto.Desktop.Actions.Handlers;

/// <summary>
/// Stores whether a file exists, so an <c>if</c> can choose before acting: save straight away,
/// or expect the "replace it?" dialog. Never fails because the file is missing.
///
/// Action name: file.exists
/// Inputs:
///   path    (string, required) — full path of the file; %VARIABLES% are expanded
///   waitMs  (string, optional) — keep looking up to this long before answering "false"; default 0, at most 300000
/// Outputs:
///   found      (string) — "true" when a file (not a folder) is at the path, else "false"
///   sizeBytes  (string) — its size, or empty
/// </summary>
public sealed class FileExistsHandler : IActionHandler
{
    public const int MaxWaitMs = 300_000;
    private const int PollMs   = 200;

    private readonly ILogger<FileExistsHandler> _logger;

    public string ActionName => "file.exists";

    public FileExistsHandler(ILogger<FileExistsHandler> logger) => _logger = logger;

    public async Task<ActionResult> ExecuteAsync(ActionContext ctx)
    {
        var raw = ctx.GetString("path");
        if (string.IsNullOrWhiteSpace(raw))
            return ActionResult.Fail("CONFIGURATION", "Input 'path' is required for file.exists");
        if (!Probe.TryWaitMs(ctx, MaxWaitMs, out var waitMs, out var error))
            return ActionResult.Fail("CONFIGURATION", "file.exists: " + error);

        var path = Environment.ExpandEnvironmentVariables(raw.Trim());
        var clock = Stopwatch.StartNew();
        while (true)
        {
            var info = new FileInfo(path);
            if (info.Exists)
            {
                _logger.LogInformation("file.exists: '{Path}' exists ({Size} bytes)", path, info.Length);
                return Probe.Answer(true, ("sizeBytes", info.Length.ToString()));
            }
            if (clock.ElapsedMilliseconds >= waitMs)
            {
                _logger.LogInformation("file.exists: '{Path}' does not exist", path);
                return Probe.Answer(false, ("sizeBytes", string.Empty));
            }
            await Task.Delay(PollMs, ctx.CancellationToken);
        }
    }
}

/// <summary>What the probe actions share.</summary>
internal static class Probe
{
    public static bool TryWaitMs(ActionContext ctx, int max, out int waitMs, out string error)
    {
        waitMs = 0;
        error = string.Empty;
        var text = ctx.GetString("waitMs");
        if (string.IsNullOrWhiteSpace(text)) return true;
        if (int.TryParse(text, out waitMs) && waitMs >= 0 && waitMs <= max) return true;
        error = $"waitMs must be a whole number from 0 to {max}, got '{text}'";
        return false;
    }

    public static ActionResult Answer(bool found, (string Name, string Value) detail) =>
        ActionResult.Ok(new Dictionary<string, object?>
        {
            ["found"]     = found ? "true" : "false",
            [detail.Name] = detail.Value,
        });
}
