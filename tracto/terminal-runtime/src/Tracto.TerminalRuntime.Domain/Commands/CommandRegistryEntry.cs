using Tracto.TerminalRuntime.Domain.Shells;

namespace Tracto.TerminalRuntime.Domain.Commands;

/// <summary>
/// Immutable registry entry describing a pre-approved command.
/// </summary>
/// <param name="CommandRef">Logical identifier used in job definitions.</param>
/// <param name="ExecutablePath">Absolute path to the script or binary on disk.</param>
/// <param name="ExpectedSha256">
/// Hex-encoded SHA-256 digest of the executable; Infrastructure verifies this
/// before any process is launched.
/// </param>
/// <param name="IsApproved">When false the entry is present but disabled.</param>
/// <param name="SupportedShells">
/// Shells permitted to invoke this command; a request using a different shell
/// is rejected as wrong-runtime.
/// </param>
/// <param name="AllowsBackground">
/// When <see langword="true"/> the command template explicitly supports scripts
/// that spawn background child processes (Bash <c>&amp;</c>, PowerShell Start-Job, etc.).
/// Defaults to <see langword="false"/>; background patterns are rejected at launch
/// time unless this flag is set (TER-US-015 AC-7).
/// </param>
public sealed record CommandRegistryEntry(
    string CommandRef,
    string ExecutablePath,
    string ExpectedSha256,
    bool IsApproved,
    ShellType[] SupportedShells,
    bool AllowsBackground = false);
