using System.Security.Cryptography;
using System.Text;

namespace Tracto.TerminalRuntime.Integration.Tests.Terminal;

/// <summary>The Orchestrator's side of a sealed variable reply, for fakes in tests.</summary>
internal static class ReplySealer
{
    public static object Seal(string publicKey, string json, string runId)
    {
        using var rsa = RSA.Create();
        rsa.ImportSubjectPublicKeyInfo(Convert.FromBase64String(publicKey), out _);

        var aesKey = RandomNumberGenerator.GetBytes(32);
        var nonce = RandomNumberGenerator.GetBytes(12);
        var plain = Encoding.UTF8.GetBytes(json);
        var data = new byte[plain.Length + 16];
        using (var gcm = new AesGcm(aesKey, 16))
            gcm.Encrypt(nonce, plain, data.AsSpan(0, plain.Length), data.AsSpan(plain.Length), Encoding.UTF8.GetBytes(runId));

        return new
        {
            alg = "RSA-OAEP-256+A256GCM",
            key = Convert.ToBase64String(rsa.Encrypt(aesKey, RSAEncryptionPadding.OaepSHA256)),
            nonce = Convert.ToBase64String(nonce),
            data = Convert.ToBase64String(data),
        };
    }

    /// <summary>The size in bits of a public key as a worker sends it.</summary>
    public static int Bits(string publicKey)
    {
        using var rsa = RSA.Create();
        rsa.ImportSubjectPublicKeyInfo(Convert.FromBase64String(publicKey), out _);
        return rsa.KeySize;
    }
}
