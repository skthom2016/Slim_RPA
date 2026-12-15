#nullable enable
using System.Net;
using System.Net.Sockets;
using System.Text;

namespace Tracto.Testing;

/// <summary>
/// A small HTTP server on 127.0.0.1 for tests: it records every request and answers with
/// <see cref="Reply"/>. One request per connection.
/// </summary>
public sealed class TinyApi : IAsyncDisposable
{
    public sealed record Request(string Method, string Path, string ContentType, string Body);

    private readonly TcpListener _listener = new(IPAddress.Loopback, 0);
    private readonly CancellationTokenSource _stop = new();
    private readonly List<Request> _requests = [];
    private readonly Task _loop;

    /// <summary>The answer to a request: status code and JSON body. Default 200 with <c>{}</c>.</summary>
    public Func<Request, (int Status, string Body)> Reply { get; set; } = _ => (200, "{}");

    public TinyApi()
    {
        _listener.Start();
        _loop = Task.Run(LoopAsync);
    }

    public string Url => $"http://127.0.0.1:{((IPEndPoint)_listener.LocalEndpoint).Port}";

    public IReadOnlyList<Request> Requests
    {
        get { lock (_requests) return _requests.ToList(); }
    }

    private async Task LoopAsync()
    {
        while (!_stop.IsCancellationRequested)
        {
            TcpClient client;
            try { client = await _listener.AcceptTcpClientAsync(_stop.Token); }
            catch { return; }
            _ = Task.Run(() => HandleAsync(client));
        }
    }

    private async Task HandleAsync(TcpClient client)
    {
        using (client)
        {
            var stream = client.GetStream();
            var head = new StringBuilder();
            var one = new byte[1];
            while (!head.ToString().EndsWith("\r\n\r\n", StringComparison.Ordinal))
            {
                if (await stream.ReadAsync(one) == 0) return;
                head.Append((char)one[0]);
            }

            var lines = head.ToString().Split("\r\n", StringSplitOptions.RemoveEmptyEntries);
            var first = lines[0].Split(' ');
            var headers = lines.Skip(1)
                .Select(l => l.Split(':', 2))
                .Where(p => p.Length == 2)
                .ToDictionary(p => p[0].Trim(), p => p[1].Trim(), StringComparer.OrdinalIgnoreCase);

            var length = headers.TryGetValue("Content-Length", out var cl) ? int.Parse(cl) : 0;
            var body = new byte[length];
            var read = 0;
            while (read < length)
            {
                var n = await stream.ReadAsync(body.AsMemory(read, length - read));
                if (n == 0) break;
                read += n;
            }

            var request = new Request(first[0], first[1], headers.GetValueOrDefault("Content-Type") ?? "",
                Encoding.UTF8.GetString(body, 0, read));
            lock (_requests) _requests.Add(request);

            var (status, reply) = Reply(request);
            var bytes = Encoding.UTF8.GetBytes(reply);
            var response = $"HTTP/1.1 {status} {(status < 400 ? "OK" : "Error")}\r\nContent-Type: application/json\r\n" +
                           $"Content-Length: {bytes.Length}\r\nConnection: close\r\n\r\n";
            await stream.WriteAsync(Encoding.ASCII.GetBytes(response));
            await stream.WriteAsync(bytes);
            await stream.FlushAsync();
        }
    }

    public async ValueTask DisposeAsync()
    {
        _stop.Cancel();
        _listener.Stop();
        try { await _loop; } catch { /* stopping */ }
        _stop.Dispose();
    }
}
