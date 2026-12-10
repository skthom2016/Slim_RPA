using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using FluentAssertions;
using Microsoft.Extensions.Logging.Abstractions;
using Microsoft.Extensions.Options;
using Tracto.UnlockAgent;
using Xunit;

namespace Tracto.UnlockAgent.Tests;

public class UnlockWorkerTests
{
    // Seals a reply the way the Orchestrator does: AES-256-GCM, the AES key wrapped with the
    // request key (RSA-OAEP, SHA-256), the request id as additional data.
    private static JsonElement Seal(RequestKey key, string requestId, string username, string password)
    {
        var rsa = RSA.Create();
        rsa.ImportSubjectPublicKeyInfo(Convert.FromBase64String(key.PublicKey), out _);
        var aes = RandomNumberGenerator.GetBytes(32);
        var nonce = RandomNumberGenerator.GetBytes(12);
        var plain = JsonSerializer.SerializeToUtf8Bytes(new { username, password });
        var cipher = new byte[plain.Length];
        var tag = new byte[16];
        using (var gcm = new AesGcm(aes, 16)) gcm.Encrypt(nonce, plain, cipher, tag, Encoding.UTF8.GetBytes(requestId));
        var data = cipher.Concat(tag).ToArray();
        var json = JsonSerializer.Serialize(new
        {
            alg = RequestKey.Algorithm,
            key = Convert.ToBase64String(rsa.Encrypt(aes, RSAEncryptionPadding.OaepSHA256)),
            nonce = Convert.ToBase64String(nonce),
            data = Convert.ToBase64String(data),
        });
        return JsonDocument.Parse(json).RootElement.Clone();
    }

    private sealed class FakeSink(bool takes) : ICredentialSink
    {
        public Credentials? Got; public string? RequestId;
        public Task<bool> DeliverAsync(string requestId, Credentials c, TimeSpan t, CancellationToken ct)
        { Got = c; RequestId = requestId; return Task.FromResult(takes); }
    }

    private sealed class FakeProbe(params string[] states) : ISessionProbe
    {
        private int _i;
        public string GetState() => states[Math.Min(_i++, states.Length - 1)];
    }

    private sealed class FakeOrchestrator : IOrchestratorClient
    {
        public bool? Succeeded; public string? Error; public string? Id;
        public Task<UnlockRequest?> PollAsync(string s, string k, CancellationToken ct) => Task.FromResult<UnlockRequest?>(null);
        public Task ReportAsync(string id, bool ok, string error, CancellationToken ct)
        { Id = id; Succeeded = ok; Error = error; return Task.CompletedTask; }
    }

    private static UnlockWorker Worker(ISessionProbe probe, IOrchestratorClient orch, ICredentialSink sink) =>
        new(Options.Create(new AgentOptions { UnlockSeconds = 1, DeliverSeconds = 1 }), probe, orch, sink, NullLogger<UnlockWorker>.Instance);

    [Fact]
    public async Task A_request_is_opened_handed_over_and_reported_as_unlocked()
    {
        using var key = RequestKey.Create();
        var sink = new FakeSink(true); var orch = new FakeOrchestrator();
        var req = new UnlockRequest("r1", "run1", Seal(key, "r1", "robot", "Robot#Pass"));

        await Worker(new FakeProbe("locked", "interactive"), orch, sink).HandleAsync(req, key, CancellationToken.None);

        sink.Got.Should().Be(new Credentials("robot", "Robot#Pass"));
        sink.RequestId.Should().Be("r1");
        orch.Succeeded.Should().BeTrue();
    }

    [Fact]
    public async Task A_reply_made_for_another_request_is_refused_and_nothing_is_typed()
    {
        using var key = RequestKey.Create();
        var sink = new FakeSink(true); var orch = new FakeOrchestrator();
        var req = new UnlockRequest("r1", "run1", Seal(key, "another-request", "robot", "Robot#Pass"));

        await Worker(new FakeProbe("interactive"), orch, sink).HandleAsync(req, key, CancellationToken.None);

        sink.Got.Should().BeNull();
        orch.Succeeded.Should().BeFalse();
        (orch.Error ?? "").Should().NotContain("Robot#Pass");
    }

    [Fact]
    public async Task A_reply_sealed_for_another_key_is_refused()
    {
        using var key = RequestKey.Create(); using var other = RequestKey.Create();
        var sink = new FakeSink(true); var orch = new FakeOrchestrator();
        var req = new UnlockRequest("r1", "run1", Seal(other, "r1", "robot", "Robot#Pass"));

        await Worker(new FakeProbe("interactive"), orch, sink).HandleAsync(req, key, CancellationToken.None);

        sink.Got.Should().BeNull();
        orch.Succeeded.Should().BeFalse();
    }

    [Fact]
    public async Task When_the_extension_does_not_take_the_credentials_the_failure_is_reported()
    {
        using var key = RequestKey.Create();
        var orch = new FakeOrchestrator();
        var req = new UnlockRequest("r1", "run1", Seal(key, "r1", "robot", "Robot#Pass"));

        await Worker(new FakeProbe("locked"), orch, new FakeSink(false)).HandleAsync(req, key, CancellationToken.None);

        orch.Succeeded.Should().BeFalse();
        orch.Error.Should().Contain("sign-in extension");
        orch.Error.Should().NotContain("Robot#Pass");
    }

    [Fact]
    public async Task When_the_screen_stays_locked_the_failure_is_reported()
    {
        using var key = RequestKey.Create();
        var orch = new FakeOrchestrator();
        var req = new UnlockRequest("r1", "run1", Seal(key, "r1", "robot", "Robot#Pass"));

        await Worker(new FakeProbe("locked"), orch, new FakeSink(true)).HandleAsync(req, key, CancellationToken.None);

        orch.Succeeded.Should().BeFalse();
        orch.Error.Should().Contain("stayed locked");
    }

    [Theory]
    [InlineData(0, 0, "locked")]
    [InlineData(0, 1, "interactive")]
    [InlineData(4, 1, "disconnected")]
    [InlineData(0, -1, "noninteractive")]
    public void Session_state_words(int connectState, int flags, string expected) =>
        WtsSessionProbe.Classify(connectState, flags).Should().Be(expected);

    private sealed class RecordingOrchestrator : IOrchestratorClient
    {
        public readonly List<string> States = new();
        public Task<UnlockRequest?> PollAsync(string s, string k, CancellationToken ct)
        { lock (States) States.Add(s); return Task.FromResult<UnlockRequest?>(null); }
        public Task ReportAsync(string id, bool ok, string error, CancellationToken ct) => Task.CompletedTask;
    }

    // The unlocked state used to be repeated only every 20 seconds, so a screen unlocked just now
    // stayed "locked" at the Orchestrator for a long time. A change is reported at once.
    [Fact]
    public async Task A_change_of_state_is_reported_at_once_not_at_the_next_idle_report()
    {
        var orch = new RecordingOrchestrator();
        var worker = new UnlockWorker(
            Options.Create(new AgentOptions { PollSeconds = 1, IdleReportSeconds = 3600 }),
            new FakeProbe("interactive", "interactive", "locked", "interactive"), orch, new FakeSink(true),
            NullLogger<UnlockWorker>.Instance);

        await worker.StartAsync(CancellationToken.None);
        await Task.Delay(TimeSpan.FromSeconds(4.5));
        await worker.StopAsync(CancellationToken.None);

        lock (orch.States) orch.States.Should().StartWith(new[] { "interactive", "locked", "interactive" });
    }
}
