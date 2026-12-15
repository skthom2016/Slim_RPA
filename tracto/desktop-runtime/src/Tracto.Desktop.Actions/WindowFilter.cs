#nullable enable
namespace Tracto.Desktop.Actions;

/// <summary>Decides whether a top-level window is one a script's <c>window</c> parameter may mean.</summary>
public static class WindowFilter
{
    /// <summary>WS_EX_TOOLWINDOW: tooltips and floating tool palettes.</summary>
    public const long ToolWindowStyle = 0x80;

    /// <summary>
    /// True when the window is visible, is not a tool window, and its title contains
    /// <paramref name="titleHint"/> (case-insensitive).
    /// </summary>
    public static bool IsScriptTarget(bool visible, long exStyle, string title, string titleHint)
        => visible
           && (exStyle & ToolWindowStyle) == 0
           && title.Length > 0
           && title.Contains(titleHint, StringComparison.OrdinalIgnoreCase);
}
