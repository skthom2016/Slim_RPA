#nullable enable
using System.Runtime.InteropServices;
using System.Text;

namespace Tracto.Desktop.Actions;

internal static class NativeMethods
{
    [DllImport("user32.dll")]
    internal static extern bool SetForegroundWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern IntPtr GetForegroundWindow();

    [DllImport("user32.dll")]
    private static extern uint GetWindowThreadProcessId(IntPtr hWnd, IntPtr lpdwProcessId);

    [DllImport("kernel32.dll")]
    private static extern uint GetCurrentThreadId();

    [DllImport("user32.dll")]
    private static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);

    [DllImport("user32.dll")]
    private static extern bool BringWindowToTop(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool IsIconic(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);

    private const int SW_RESTORE = 9;

    /// <summary>
    /// Brings a window to the foreground and reports whether it got there. A plain
    /// SetForegroundWindow is refused when the calling process does not own the foreground,
    /// which is the normal case for a background worker, and the keystrokes that follow would
    /// land in whatever window the person was using. Attaching to the foreground thread's input
    /// queue for the call is the documented way for automation to take the foreground.
    /// </summary>
    internal static bool ActivateWindow(IntPtr hWnd)
    {
        if (hWnd == IntPtr.Zero || !IsWindow(hWnd)) return false;
        if (IsIconic(hWnd)) ShowWindow(hWnd, SW_RESTORE);
        if (GetForegroundWindow() == hWnd) return true;

        var foreground = GetForegroundWindow();
        var foregroundThread = foreground == IntPtr.Zero ? 0 : GetWindowThreadProcessId(foreground, IntPtr.Zero);
        var thisThread = GetCurrentThreadId();
        var attached = foregroundThread != 0 && foregroundThread != thisThread &&
                       AttachThreadInput(thisThread, foregroundThread, true);
        try
        {
            BringWindowToTop(hWnd);
            SetForegroundWindow(hWnd);
        }
        finally
        {
            if (attached) AttachThreadInput(thisThread, foregroundThread, false);
        }

        for (var i = 0; i < 10 && GetForegroundWindow() != hWnd; i++)
            Thread.Sleep(30);
        return GetForegroundWindow() == hWnd;
    }

    [DllImport("user32.dll")]
    internal static extern int GetWindowText(IntPtr hWnd, StringBuilder lpString, int nMaxCount);

    [DllImport("user32.dll")]
    internal static extern bool IsWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    internal static extern bool EnumWindows(EnumWindowsProc lpEnumFunc, IntPtr lParam);

    internal delegate bool EnumWindowsProc(IntPtr hWnd, IntPtr lParam);

    // ── Keyboard helpers (Win32 keys unsupported by SendKeys) ─────────────────

    [DllImport("user32.dll")]
    internal static extern void keybd_event(byte bVk, byte bScan, uint dwFlags, IntPtr dwExtraInfo);

    internal const byte VK_LWIN   = 0x5B;
    internal const byte VK_RWIN   = 0x5C;
    internal const uint KEYEVENTF_KEYUP = 0x0002;

    internal static void PressWinKey()
    {
        keybd_event(VK_LWIN, 0, 0, IntPtr.Zero);
        Thread.Sleep(50);
        keybd_event(VK_LWIN, 0, KEYEVENTF_KEYUP, IntPtr.Zero);
        Thread.Sleep(50);
    }

    internal static void PressWinPlusKey(char letter)
    {
        keybd_event(VK_LWIN, 0, 0, IntPtr.Zero);
        Thread.Sleep(30);
        keybd_event((byte)char.ToUpper(letter), 0, 0, IntPtr.Zero);
        Thread.Sleep(30);
        keybd_event((byte)char.ToUpper(letter), 0, KEYEVENTF_KEYUP, IntPtr.Zero);
        Thread.Sleep(30);
        keybd_event(VK_LWIN, 0, KEYEVENTF_KEYUP, IntPtr.Zero);
        Thread.Sleep(50);
    }

    // ── DPI ───────────────────────────────────────────────────────────────────

    [DllImport("user32.dll")]
    private static extern bool SetProcessDpiAwarenessContext(IntPtr value);

    private static readonly IntPtr PerMonitorAwareV2 = new(-4);

    /// <summary>
    /// Makes this process report and accept physical pixels. Without it, a display scaled above 100%
    /// makes cursor positioning land away from the coordinates the Designer recorded.
    /// </summary>
    internal static void EnableDpiAwareness()
    {
        try { SetProcessDpiAwarenessContext(PerMonitorAwareV2); } catch { }
    }

    // ── Mouse helpers ─────────────────────────────────────────────────────────

    [DllImport("user32.dll")]
    internal static extern bool SetCursorPos(int X, int Y);

    [DllImport("user32.dll")]
    internal static extern void mouse_event(uint dwFlags, uint dx, uint dy, uint dwData, IntPtr dwExtraInfo);

    internal const uint MOUSEEVENTF_LEFTDOWN  = 0x0002;
    internal const uint MOUSEEVENTF_LEFTUP    = 0x0004;
    internal const uint MOUSEEVENTF_RIGHTDOWN = 0x0008;
    internal const uint MOUSEEVENTF_RIGHTUP   = 0x0010;
    internal const uint MOUSEEVENTF_WHEEL     = 0x0800;

    internal static void LeftClick(int x, int y)
    {
        SetCursorPos(x, y);
        Thread.Sleep(50);
        mouse_event(MOUSEEVENTF_LEFTDOWN, 0, 0, 0, IntPtr.Zero);
        Thread.Sleep(30);
        mouse_event(MOUSEEVENTF_LEFTUP,   0, 0, 0, IntPtr.Zero);
    }

    internal static void RightClick(int x, int y)
    {
        SetCursorPos(x, y);
        Thread.Sleep(50);
        mouse_event(MOUSEEVENTF_RIGHTDOWN, 0, 0, 0, IntPtr.Zero);
        Thread.Sleep(30);
        mouse_event(MOUSEEVENTF_RIGHTUP,   0, 0, 0, IntPtr.Zero);
    }

    internal static void WheelScroll(int x, int y, int delta)
    {
        SetCursorPos(x, y);
        Thread.Sleep(50);
        mouse_event(MOUSEEVENTF_WHEEL, 0, 0, (uint)delta, IntPtr.Zero);
    }

    // ── Window helpers ────────────────────────────────────────────────────────

    /// <summary>
    /// Returns the first top-level window, in z-order, whose title contains
    /// <paramref name="titleHint"/> and that a script can type into: visible and not a tool
    /// window. Tool windows are tooltips and floating palettes; SAP GUI, for one, keeps a visible
    /// tooltip titled "SAP Easy Access Logon Screen" above the real "SAP Easy Access" window,
    /// and activating it sends the next keystrokes nowhere.
    /// </summary>
    internal static IntPtr FindWindowByTitle(string titleHint) => FindWindowByTitle(titleHint, out _);

    /// <inheritdoc cref="FindWindowByTitle(string)"/>
    internal static IntPtr FindWindowByTitle(string titleHint, out string title)
    {
        IntPtr found = IntPtr.Zero;
        string foundTitle = string.Empty;
        EnumWindows((hwnd, _) =>
        {
            var buf = new StringBuilder(512);
            GetWindowText(hwnd, buf, buf.Capacity);
            var text = buf.ToString();
            if (WindowFilter.IsScriptTarget(IsWindowVisible(hwnd), GetWindowLongPtr(hwnd, GWL_EXSTYLE).ToInt64(), text, titleHint))
            {
                found = hwnd;
                foundTitle = text;
                return false; // stop
            }
            return true;
        }, IntPtr.Zero);
        title = foundTitle;
        return found;
    }

    private const int GWL_EXSTYLE = -20;

    [DllImport("user32.dll", EntryPoint = "GetWindowLongPtrW")]
    private static extern IntPtr GetWindowLongPtr(IntPtr hWnd, int nIndex);

    [DllImport("user32.dll")]
    private static extern bool IsWindowVisible(IntPtr hWnd);

    [DllImport("user32.dll")]
    private static extern bool GetWindowRect(IntPtr hWnd, out Rect lpRect);

    [StructLayout(LayoutKind.Sequential)]
    internal struct Rect { public int Left, Top, Right, Bottom; }

    /// <summary>Same as <see cref="FindWindowByTitle(string)"/>; kept for the click handler.</summary>
    internal static IntPtr FindVisibleWindowByTitle(string titleHint) => FindWindowByTitle(titleHint);

    internal static bool TryGetWindowOrigin(IntPtr hwnd, out int left, out int top)
    {
        var ok = GetWindowRect(hwnd, out var r);
        left = r.Left;
        top = r.Top;
        return ok;
    }

    /// <summary>Escapes text for use with <c>SendKeys.SendWait</c>.</summary>
    internal static string EscapeForSendKeys(string text)
    {
        var sb = new StringBuilder(text.Length * 2);
        foreach (var ch in text)
        {
            if ("(){}[]^%~+".Contains(ch))
                sb.Append('{').Append(ch).Append('}');
            else
                sb.Append(ch);
        }
        return sb.ToString();
    }
}
