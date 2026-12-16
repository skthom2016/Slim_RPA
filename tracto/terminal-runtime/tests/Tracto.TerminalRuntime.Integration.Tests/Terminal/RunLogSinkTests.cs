using FluentAssertions;
using Microsoft.Extensions.Logging;
using Tracto.TerminalRuntime.Host;
using Xunit;

namespace Tracto.TerminalRuntime.Integration.Tests.Terminal;

/// <summary>The buffer that keeps what the terminal worker logged while it ran a job.</summary>
public sealed class RunLogSinkTests
{
    private static RunLogSink Started(int capacity)
    {
        var sink = new RunLogSink(capacity);
        sink.BeginRun("run-1");
        return sink;
    }

    [Fact]
    public void Add_KeepsErrorsAfterTheInfoCapIsReached()
    {
        var sink = Started(capacity: 3);
        for (var i = 0; i < 10; i++)
            sink.Add(LogLevel.Information, $"info {i}");
        sink.Add(LogLevel.Error, "the failure");

        var entries = sink.EndRunAndDrain();

        entries.Select(e => e.Message).Should().Contain("the failure");
        entries.Count(e => e.Level == "Info").Should().Be(3);
        entries.Last().Message.Should().Contain("7 further log entries were dropped");
    }

    [Fact]
    public void Add_StopsAtCapacityForErrorsToo()
    {
        var sink = Started(capacity: 3);
        for (var i = 0; i < 10; i++)
            sink.Add(LogLevel.Error, $"line {i}");

        var entries = sink.EndRunAndDrain();

        entries.Should().HaveCount(4);
        entries[3].Message.Should().Contain("7 further log entries were dropped");
    }
}
