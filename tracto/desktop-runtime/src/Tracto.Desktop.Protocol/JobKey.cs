#nullable enable
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace Tracto.Desktop.Protocol;

/// <summary>
/// The key pair one job reads its variables with. A new pair is made when a job starts and is
/// dropped when the job ends; the private key never leaves this process. The Orchestrator answers a
/// variable request only in sealed form: the values encrypted with a one-time AES-256-GCM key, and
/// that key encrypted with this job's public key (RSA-OAEP, SHA-256). The run id is bound to the
/// reply, so the reply of another run does not open.
/// </summary>
public sealed class JobKey : IDisposable
{
    public const string Algorithm = "RSA-OAEP-256+A256GCM";
    public const int Bits = 3072;
    private const int TagSize = 16;

    private readonly RSA _rsa;

    private JobKey(RSA rsa)
    {
        _rsa = rsa;
        PublicKey = Convert.ToBase64String(rsa.ExportSubjectPublicKeyInfo());
    }

    /// <summary>Base64 of the public key's DER SubjectPublicKeyInfo, as the Orchestrator expects it.</summary>
    public string PublicKey { get; }

    /// <summary>Makes a new key pair for one job.</summary>
    public static JobKey Create() => new(RSA.Create(Bits));

    /// <summary>
    /// Opens the <c>encrypted</c> object of a reply made for this job and run, and returns the JSON
    /// inside. Throws <see cref="SealedReplyException"/> when it was not made for this key and run,
    /// or was changed on the way.
    /// </summary>
    public byte[] Open(JsonElement encrypted, string runId)
    {
        string Field(string name) =>
            encrypted.ValueKind == JsonValueKind.Object && encrypted.TryGetProperty(name, out var v) &&
            v.ValueKind == JsonValueKind.String ? v.GetString()! : throw new SealedReplyException("the reply is not sealed");

        if (Field("alg") != Algorithm)
            throw new SealedReplyException($"the reply is sealed with {Field("alg")}, not {Algorithm}");

        byte[] wrapped, nonce, data;
        try
        {
            wrapped = Convert.FromBase64String(Field("key"));
            nonce = Convert.FromBase64String(Field("nonce"));
            data = Convert.FromBase64String(Field("data"));
        }
        catch (FormatException) { throw new SealedReplyException("the sealed reply is damaged"); }
        if (data.Length < TagSize) throw new SealedReplyException("the sealed reply is damaged");

        byte[]? aesKey = null;
        try
        {
            aesKey = _rsa.Decrypt(wrapped, RSAEncryptionPadding.OaepSHA256);
            using var gcm = new AesGcm(aesKey, TagSize);
            var cipher = data.AsSpan(0, data.Length - TagSize);
            var tag = data.AsSpan(data.Length - TagSize);
            var plain = new byte[cipher.Length];
            gcm.Decrypt(nonce, cipher, tag, plain, Encoding.UTF8.GetBytes(runId));
            return plain;
        }
        catch (CryptographicException)
        {
            throw new SealedReplyException("the sealed reply cannot be opened: it was made for another job or run, or changed on the way");
        }
        finally
        {
            if (aesKey is not null) CryptographicOperations.ZeroMemory(aesKey);
        }
    }

    public void Dispose() => _rsa.Dispose();
}

/// <summary>A variable reply that is not sealed for this job, or does not open.</summary>
public sealed class SealedReplyException(string message) : Exception(message);
