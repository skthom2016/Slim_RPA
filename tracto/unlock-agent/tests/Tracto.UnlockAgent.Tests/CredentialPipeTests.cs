using System.IO.Pipes;
using System.Text;
using System.Text.Json;
using FluentAssertions;
using Tracto.UnlockAgent;
using Xunit;

namespace Tracto.UnlockAgent.Tests;

public class CredentialPipeTests
{
    private static AgentOptions Options() => new() { PipeName = "TractoUnlockAgentTest" + Guid.NewGuid().ToString("N"), ConsoleMode = true };

    [Fact]
    public async Task Credentials_arrive_as_a_length_prefixed_json_frame()
    {
        var o = Options();
        const string password = "Pa\"ss\\wo/rd#<é😀>+'&";
        var deliver = new CredentialPipe(o).DeliverAsync("r1", new Credentials("MACHINE\\robot", password), TimeSpan.FromSeconds(10), CancellationToken.None);

        using var client = new NamedPipeClientStream(".", o.PipeName, PipeDirection.In);
        await client.ConnectAsync(10_000);
        var lenBytes = new byte[4];
        await client.ReadExactlyAsync(lenBytes);
        var body = new byte[BitConverter.ToInt32(lenBytes)];
        await client.ReadExactlyAsync(body);

        (await deliver).Should().BeTrue();
        using var doc = JsonDocument.Parse(body);
        doc.RootElement.GetProperty("requestId").GetString().Should().Be("r1");
        doc.RootElement.GetProperty("username").GetString().Should().Be("MACHINE\\robot");
        doc.RootElement.GetProperty("password").GetString().Should().Be(password);
    }

    [Fact]
    public async Task Without_a_client_it_gives_up_after_the_timeout()
    {
        var ok = await new CredentialPipe(Options()).DeliverAsync("r1", new Credentials("u", "p"), TimeSpan.FromMilliseconds(300), CancellationToken.None);
        ok.Should().BeFalse();
    }
}
