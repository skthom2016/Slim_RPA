using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Tracto.UnlockAgent;

// Run as a Windows service (sc.exe create ... binPath=...), or by hand with --console to try it.
var builder = Host.CreateApplicationBuilder(args);
builder.Services.AddWindowsService(o => o.ServiceName = "TractoUnlockAgent");

var options = AgentOptions.FromEnvironment(builder.Configuration.GetSection("UnlockAgent").Get<AgentOptions>() ?? new AgentOptions());
options.ConsoleMode = args.Contains("--console");
builder.Services.Configure<AgentOptions>(o =>
{
    o.OrchestratorUrl = options.OrchestratorUrl; o.WorkerId = options.WorkerId; o.OrchestratorToken = options.OrchestratorToken;
    o.PollSeconds = options.PollSeconds; o.IdleReportSeconds = options.IdleReportSeconds;
    o.DeliverSeconds = options.DeliverSeconds; o.UnlockSeconds = options.UnlockSeconds;
    o.PipeName = options.PipeName; o.ConsoleMode = options.ConsoleMode;
});

builder.Services.AddSingleton(options);
builder.Services.AddSingleton<ISessionProbe, WtsSessionProbe>();
builder.Services.AddSingleton<ICredentialSink, CredentialPipe>();
builder.Services.AddSingleton<IOrchestratorClient>(sp => new HttpOrchestratorClient(new HttpClient(), sp.GetRequiredService<AgentOptions>()));
builder.Services.AddHostedService<UnlockWorker>();
builder.Logging.SetMinimumLevel(LogLevel.Information);
builder.Logging.AddProvider(new FileLogProvider(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData), "Tracto", "unlock-agent.log")));

await builder.Build().RunAsync();
