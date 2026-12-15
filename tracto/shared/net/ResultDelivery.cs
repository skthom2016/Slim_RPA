namespace Tracto.Net;

using System.Net;

/// <summary>
/// Sends a run's result to the Orchestrator and keeps trying while the Orchestrator cannot be
/// reached. Without it, a run that finishes while the Orchestrator is restarting loses its result:
/// the Orchestrator re-queues the run when its lease runs out, and the work is done a second time.
///
/// <para>Only a failure to reach the Orchestrator is retried: no connection, a timeout, or a reply
/// of 408, 429 or 5xx. Any other reply (accepted, or refused with 4xx) is returned at once. The
/// Orchestrator records a result for an attempt once and ignores a copy, so sending again is safe.</para>
/// </summary>
public static class ResultDelivery
{
    /// <summary>How long to keep trying before giving up. Longer than an Orchestrator restart, shorter than most leases.</summary>
    public static readonly TimeSpan DefaultGiveUpAfter = TimeSpan.FromMinutes(10);

    /// <summary>The longest wait between two tries.</summary>
    public static readonly TimeSpan MaxWait = TimeSpan.FromSeconds(15);

    /// <summary>
    /// Calls <paramref name="send"/> until it gets a reply that is not a temporary failure, waiting
    /// 1, 2, 4, 8, then 15 seconds between tries. Returns that reply. Throws the last error when
    /// <paramref name="giveUpAfter"/> has passed, or at once when <paramref name="ct"/> is cancelled.
    /// </summary>
    public static async Task<HttpResponseMessage> SendAsync(
        Func<CancellationToken, Task<HttpResponseMessage>> send,
        Action<int, string> onRetry,
        CancellationToken ct,
        TimeSpan? giveUpAfter = null,
        Func<TimeSpan, CancellationToken, Task>? wait = null,
        Func<DateTimeOffset>? now = null)
    {
        wait ??= Task.Delay;
        now ??= () => DateTimeOffset.UtcNow;
        var deadline = now() + (giveUpAfter ?? DefaultGiveUpAfter);
        var pause = TimeSpan.FromSeconds(1);

        for (int attempt = 1; ; attempt++)
        {
            string why;
            try
            {
                var resp = await send(ct).ConfigureAwait(false);
                if (!IsTemporary(resp.StatusCode)) return resp;
                why = $"the Orchestrator answered {(int)resp.StatusCode}";
                if (now() + pause > deadline) return resp;
                resp.Dispose();
            }
            catch (Exception ex) when (!ct.IsCancellationRequested &&
                                       ex is HttpRequestException or TaskCanceledException or TimeoutException)
            {
                why = ex.Message;
                if (now() + pause > deadline) throw;
            }

            onRetry(attempt, why);
            await wait(pause, ct).ConfigureAwait(false);
            pause = TimeSpan.FromTicks(Math.Min(pause.Ticks * 2, MaxWait.Ticks));
        }
    }

    /// <summary>A reply that means "try again later".</summary>
    public static bool IsTemporary(HttpStatusCode code) =>
        code is HttpStatusCode.RequestTimeout or HttpStatusCode.TooManyRequests || (int)code >= 500;
}
