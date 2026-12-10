using System.Text.Json;
using FluentAssertions;
using Tracto.UnlockAgent;
using Xunit;

namespace Tracto.UnlockAgent.Tests;

/// <summary>
/// A reply sealed by the Orchestrator's own code (Go, vault.SealReply) opens here. The key pair and
/// the reply below were produced once by that code, for the request id "req-123".
/// </summary>
public class OrchestratorCompatibilityTests
{
    private const string PrivateKey = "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";
    private const string Sealed = """{"alg":"RSA-OAEP-256+A256GCM","key":"qLAgKSjCbFmsqSmqENyjBH8vT503HVdtzNXvcwnXdiWSaRr7TvI2m+5eNbipDo2jaJ0Iqfoua8AEthWVOZ/IgG6tnARbv9sF1mM5kb2WaIJffoqtySviwNp5sG4rP6L/ZBDE2On+nV0U6BvNRKwIXNZTp7dggAvLJmQVPoCFL/uP0u6jnzXGdqVH3hV7UXczfgFOelsNvrQ3np2GBylKOhEfvT1sZcMNYvibBs2cX2u7V8OyC+jgbcSSsCTfkmLHsSm668xECht8xl6r185Irc+dTj0hVsbjRpOkvvP/Nk+VoE/+dqT6IKPtOlLSPWa2SA54uwDk+XmYkWlCLgykXf+6nxYyPmV+P7+UzgEhSTmesHzphV4VtaDBdj7lskEFP1zmcVV7SYlPQ0bAr8fSM2DJ759ymPxr07mXVwDBWLHr5DLy0gI33c5cOInH4r4sAbkmYszGTkv/Bdff5Ht2IPIqFS/HiAQGKnlIjZNfVbPUv+Ktrfng5Mbb9GHsPhqU","nonce":"o58XBRNoIka0cKop","data":"KHrbQ/MS80MIZ1zt7jN6ivaymjPuJp2t2ippdKMhkSJHGahTCU6PglLNfj1JHQeOMqQMTRMCrtL7YbI7JQnG"}""";

    [Fact]
    public void A_reply_sealed_by_the_orchestrator_opens()
    {
        using var key = RequestKey.FromPrivateKey(PrivateKey);
        var plain = key.Open(JsonDocument.Parse(Sealed).RootElement, "req-123");
        JsonDocument.Parse(plain).RootElement.GetProperty("password").GetString().Should().Be("Robot#Pass-42");
    }

    [Fact]
    public void The_same_reply_does_not_open_for_another_request_id()
    {
        using var key = RequestKey.FromPrivateKey(PrivateKey);
        var act = () => key.Open(JsonDocument.Parse(Sealed).RootElement, "req-999");
        act.Should().Throw<SealedReplyException>();
    }
}
