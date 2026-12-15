namespace Tracto.TerminalRuntime.Unit.Tests.Net;

using System.Net;
using FluentAssertions;
using Tracto.Net;
using Xunit;

public class ResultDeliveryTests
{
    private static readonly DateTimeOffset Start = new(2026, 12, 15, 10, 0, 0, TimeSpan.Zero);

    // A clock that moves only when the helper waits, so the tests take no real time.
    private sealed class Clock
    {
        public DateTimeOffset Now = Start;
        public List<TimeSpan> Waits = [];
        public Task Wait(TimeSpan t, CancellationToken _) { Waits.Add(t); Now += t; return Task.CompletedTask; }
    }

    [Fact]
    public async Task Keeps_trying_while_the_Orchestrator_is_down_then_returns_its_answer()
    {
        var clock = new Clock();
        int calls = 0;
        var retries = new List<int>();
        using var resp = await ResultDelivery.SendAsync(
            _ => ++calls <= 3 ? throw new HttpRequestException("refused") : Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK)),
            (n, _) => retries.Add(n), CancellationToken.None, wait: clock.Wait, now: () => clock.Now);

        resp.StatusCode.Should().Be(HttpStatusCode.OK);
        calls.Should().Be(4);
        retries.Should().Equal(1, 2, 3);
        clock.Waits.Should().Equal(TimeSpan.FromSeconds(1), TimeSpan.FromSeconds(2), TimeSpan.FromSeconds(4));
    }

    [Fact]
    public async Task Retries_a_server_error_but_returns_a_refusal_at_once()
    {
        var clock = new Clock();
        var replies = new Queue<HttpStatusCode>([HttpStatusCode.ServiceUnavailable, HttpStatusCode.Conflict]);
        using var resp = await ResultDelivery.SendAsync(
            _ => Task.FromResult(new HttpResponseMessage(replies.Dequeue())),
            (_, _) => { }, CancellationToken.None, wait: clock.Wait, now: () => clock.Now);

        resp.StatusCode.Should().Be(HttpStatusCode.Conflict);
        clock.Waits.Should().ContainSingle();
    }

    [Fact]
    public async Task Waits_at_most_15_seconds_and_gives_up_after_the_limit()
    {
        var clock = new Clock();
        var act = () => ResultDelivery.SendAsync(
            _ => throw new HttpRequestException("refused"),
            (_, _) => { }, CancellationToken.None, giveUpAfter: TimeSpan.FromMinutes(2), wait: clock.Wait, now: () => clock.Now);

        await act.Should().ThrowAsync<HttpRequestException>();
        clock.Waits.Max().Should().Be(ResultDelivery.MaxWait);
        (clock.Now - Start).Should().BeLessThanOrEqualTo(TimeSpan.FromMinutes(2));
    }

    [Fact]
    public async Task Stops_at_once_when_the_worker_shuts_down()
    {
        using var cts = new CancellationTokenSource();
        cts.Cancel();
        var act = () => ResultDelivery.SendAsync(
            c => throw new TaskCanceledException("stopping", null, c),
            (_, _) => { }, cts.Token, wait: (_, _) => Task.CompletedTask);

        await act.Should().ThrowAsync<TaskCanceledException>();
    }
}
