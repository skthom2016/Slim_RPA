using System.IO.Pipes;
using System.Security.AccessControl;
using System.Security.Principal;
using System.Text;
using System.Text.Json;

namespace Tracto.UnlockAgent;

/// <summary>The account and password to hand to the sign-in extension.</summary>
public sealed record Credentials(string Username, string Password);

/// <summary>Hands credentials to the sign-in extension on the lock screen.</summary>
public interface ICredentialSink
{
    /// <summary>
    /// Waits up to <paramref name="timeout"/> for the sign-in extension to connect, then sends the
    /// credentials. Returns false when nothing connected in time.
    /// </summary>
    Task<bool> DeliverAsync(string requestId, Credentials credentials, TimeSpan timeout, CancellationToken ct);
}

/// <summary>
/// The local pipe between this service and the sign-in extension. Only SYSTEM may open it (the lock
/// screen process and this service both run as SYSTEM). One message is sent per connection: four
/// bytes of length, then JSON with the request id, the account and the password. The pipe is only
/// open while an unlock is in progress.
/// </summary>
public sealed class CredentialPipe(AgentOptions options) : ICredentialSink
{
    public async Task<bool> DeliverAsync(string requestId, Credentials credentials, TimeSpan timeout, CancellationToken ct)
    {
        using var server = Create();
        using var cts = CancellationTokenSource.CreateLinkedTokenSource(ct);
        cts.CancelAfter(timeout);
        try { await server.WaitForConnectionAsync(cts.Token); }
        catch (OperationCanceledException) when (!ct.IsCancellationRequested) { return false; }

        var json = JsonSerializer.SerializeToUtf8Bytes(new { requestId, username = credentials.Username, password = credentials.Password });
        var frame = new byte[4 + json.Length];
        BitConverter.GetBytes(json.Length).CopyTo(frame, 0);
        json.CopyTo(frame, 4);
        try
        {
            await server.WriteAsync(frame, ct);
            await server.FlushAsync(ct);
            return true;
        }
        finally
        {
            Array.Clear(json);
            Array.Clear(frame);
        }
    }

    private NamedPipeServerStream Create()
    {
        var security = new PipeSecurity();
        security.AddAccessRule(new PipeAccessRule(new SecurityIdentifier(WellKnownSidType.LocalSystemSid, null),
            PipeAccessRights.FullControl, AccessControlType.Allow));
        if (options.ConsoleMode)
        {
            // Trying the program by hand: let the current user connect too.
            using var me = WindowsIdentity.GetCurrent();
            if (me.User is not null)
                security.AddAccessRule(new PipeAccessRule(me.User, PipeAccessRights.ReadWrite, AccessControlType.Allow));
        }
        return NamedPipeServerStreamAcl.Create(options.PipeName, PipeDirection.Out, 1,
            PipeTransmissionMode.Byte, PipeOptions.Asynchronous, 0, 0, security);
    }
}
