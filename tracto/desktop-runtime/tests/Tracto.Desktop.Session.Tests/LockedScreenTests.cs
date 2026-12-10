using FluentAssertions;
using Tracto.Desktop.Session;
using Xunit;

namespace Tracto.Desktop.Session.Tests;

public sealed class LockedScreenTests
{
    // On a locked screen (and during a UAC prompt) Windows refuses a user program the input desktop.
    // That has to read as Locked, or a locked machine looks the same as "no desktop at all".
    [Theory]
    [InlineData(1u)]
    [InlineData(2u)]
    public void Refused_input_desktop_in_a_user_session_is_locked(uint session) =>
        WindowsSessionStateProvider.ClassifyUnopenableInputDesktop(session).Should().Be(SessionState.Locked);

    [Fact]
    public void Refused_input_desktop_in_session_zero_is_a_service_with_no_desktop() =>
        WindowsSessionStateProvider.ClassifyUnopenableInputDesktop(0).Should().Be(SessionState.NonInteractive);

    // Windows 11 shows the lock screen picture on the normal desktop, so the session flag is what
    // tells a locked session from an unlocked one.
    [Theory]
    [InlineData(0, 0, SessionState.Locked)]
    [InlineData(0, 1, SessionState.Interactive)]
    [InlineData(0, -1, SessionState.Interactive)]
    [InlineData(4, 1, SessionState.Disconnected)]
    [InlineData(4, 0, SessionState.Disconnected)]
    public void Windows_session_flag_decides_locked(int connectState, int flags, SessionState expected) =>
        WindowsSessionStateProvider.ClassifyWts(connectState, flags).Should().Be(expected);
}
