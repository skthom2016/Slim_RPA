#nullable enable
using System.Diagnostics;
using Microsoft.Extensions.Logging;

namespace Tracto.Desktop.Actions.Handlers;

/// <summary>
/// Stores whether a file or folder exists, so an <c>if</c> can choose before acting: save straight
/// away or expect the "replace it?" dialog, create a folder or reuse it. Never fails because the
/// path is missing.
///
/// Action name: file.exists
/// Inputs:
///   path    (string, required) — full path of the file or folder; %VARIABLES% are expanded
///   type    (string, optional) — what counts: "any" (default), "file" or "folder"
///   waitMs  (string, optional) — keep looking up to this long before answering "false"; default 0, at most 300000
/// Outputs:
///   found      (string) — "true" when something of the asked type is at the path, else "false"
///   kind       (string) — "file" or "folder" when found, else empty
///   sizeBytes  (string) — a file's size; empty for a folder or when not found
/// </summary>
public sealed class FileExistsHandler : IActionHandler
{
    public const int MaxWaitMs = 300_000;
    private const int PollMs   = 200;
    private static readonly string[] Types = ["any", "file", "folder"];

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
        var type = (ctx.GetString("type") ?? string.Empty).Trim().ToLowerInvariant();
        if (type.Length == 0) type = "any";
        if (!Types.Contains(type))
            return ActionResult.Fail("CONFIGURATION", $"file.exists: type must be any, file or folder, got '{ctx.GetString("type")}'");

        var path = Environment.ExpandEnvironmentVariables(raw.Trim());
        var clock = Stopwatch.StartNew();
        while (true)
        {
            if (type != "folder")
            {
                var info = new FileInfo(path);
                if (info.Exists)
                {
                    _logger.LogInformation("file.exists: file '{Path}' exists ({Size} bytes)", path, info.Length);
                    return Answer(true, "file", info.Length.ToString());
                }
            }
            if (type != "file" && Directory.Exists(path))
            {
                _logger.LogInformation("file.exists: folder '{Path}' exists", path);
                return Answer(true, "folder", string.Empty);
            }
            if (clock.ElapsedMilliseconds >= waitMs)
            {
                _logger.LogInformation("file.exists: no {Type} at '{Path}'", type == "any" ? "file or folder" : type, path);
                return Answer(false, string.Empty, string.Empty);
            }
            await Task.Delay(PollMs, ctx.CancellationToken);
        }
    }

    private static ActionResult Answer(bool found, string kind, string size) =>
        ActionResult.Ok(new Dictionary<string, object?>
        {
            ["found"]     = found ? "true" : "false",
            ["kind"]      = kind,
            ["sizeBytes"] = size,
        });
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
