using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace Tracto.UnlockAgent;

/// <summary>
/// The key pair one unlock request is opened with. The Orchestrator seals the password with a new
/// AES-256-GCM key, encrypts that key with this public key (RSA-OAEP, SHA-256) and binds the
/// request id to the reply, so a reply made for another request does not open. The private key
/// never leaves this process and is dropped as soon as the request has been opened.
/// </summary>
public sealed class RequestKey : IDisposable
{
    public const string Algorithm = "RSA-OAEP-256+A256GCM";
    public const int Bits = 3072;
    private const int TagSize = 16;

    private readonly RSA _rsa;

    private RequestKey(RSA rsa)
    {
        _rsa = rsa;
        PublicKey = Convert.ToBase64String(rsa.ExportSubjectPublicKeyInfo());
    }

    /// <summary>Base64 of the public key's DER SubjectPublicKeyInfo, as the Orchestrator expects it.</summary>
    public string PublicKey { get; }

    public static RequestKey Create() => new(RSA.Create(Bits));

    /// <summary>Loads a known key pair (base64 PKCS#8). Used by tests only.</summary>
    internal static RequestKey FromPrivateKey(string pkcs8Base64)
    {
        var rsa = RSA.Create();
        rsa.ImportPkcs8PrivateKey(Convert.FromBase64String(pkcs8Base64), out _);
        return new RequestKey(rsa);
    }

    /// <summary>Opens the <c>encrypted</c> object of a reply made for this key and request id.</summary>
    public byte[] Open(JsonElement encrypted, string requestId)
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
            gcm.Decrypt(nonce, cipher, tag, plain, Encoding.UTF8.GetBytes(requestId));
            return plain;
        }
        catch (CryptographicException)
        {
            throw new SealedReplyException("the sealed reply cannot be opened: it was made for another request, or changed on the way");
        }
        finally
        {
            if (aesKey is not null) CryptographicOperations.ZeroMemory(aesKey);
        }
    }

    public void Dispose() => _rsa.Dispose();
}

public sealed class SealedReplyException(string message) : Exception(message);
