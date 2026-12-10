using System.Runtime.InteropServices;

namespace Tracto.UnlockAgent;

/// <summary>
/// Reads the state of the console session (the one on the screen) from Windows. The service runs
/// outside every user session, so it asks Windows about the console session instead of looking at
/// its own desktop. Returns the words the Orchestrator expects: <c>interactive</c> (signed in and
/// not locked), <c>locked</c>, <c>disconnected</c> or <c>noninteractive</c> (nobody is signed in).
/// </summary>
public interface ISessionProbe
{
    string GetState();
}

public sealed class WtsSessionProbe : ISessionProbe
{
    private const uint NoSession = 0xFFFFFFFF;
    private const int WTSSessionInfoEx = 25;
    private const int WtsActive = 0;
    private const int SessionLocked = 0;   // WTS_SESSIONSTATE_LOCK
    private const int SessionUnlocked = 1; // WTS_SESSIONSTATE_UNLOCK

    [DllImport("kernel32.dll")]
    private static extern uint WTSGetActiveConsoleSessionId();

    [DllImport("wtsapi32.dll", SetLastError = true)]
    private static extern bool WTSQuerySessionInformationW(nint server, uint sessionId, int infoClass, out nint buffer, out uint bytes);

    [DllImport("wtsapi32.dll")]
    private static extern void WTSFreeMemory(nint memory);

    public string GetState()
    {
        var session = WTSGetActiveConsoleSessionId();
        if (session == NoSession) return "noninteractive";
        if (!WTSQuerySessionInformationW(0, session, WTSSessionInfoEx, out var buffer, out var bytes) || bytes < 20)
            return "noninteractive";
        try
        {
            // WTSINFOEXW: Level (4 bytes), then WTSINFOEX_LEVEL1_W. That part holds 64-bit values, so it
            // starts at offset 8, not 4: SessionId at 8, SessionState at 12, SessionFlags at 16.
            // (Checked on Windows 11: an unlocked console session reads 2, 0, 1 at those offsets.)
            if (Marshal.ReadInt32(buffer, 0) != 1) return "noninteractive";
            var connectState = Marshal.ReadInt32(buffer, 12);
            var flags = Marshal.ReadInt32(buffer, 16);
            return Classify(connectState, flags);
        }
        finally { WTSFreeMemory(buffer); }
    }

    /// <summary>Turns the two values Windows reports into the state word. Kept apart so it can be tested.</summary>
    internal static string Classify(int connectState, int sessionFlags)
    {
        if (connectState != WtsActive) return "disconnected";
        if (sessionFlags == SessionLocked) return "locked";
        return sessionFlags == SessionUnlocked ? "interactive" : "noninteractive";
    }
}
