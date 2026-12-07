using Tracto.TerminalRuntime.Host;

var builder = Host.CreateApplicationBuilder(args);

var options = TerminalHostOptions.FromConfiguration(builder.Configuration);

// What the worker logs goes to the console and, while a job runs, to the sink, which sends it to
// the Orchestrator with the run. The run's secret values are masked in both.
var runLogSink = new RunLogSink();
builder.Logging.ClearProviders();
builder.Logging.AddConsole(o => o.FormatterName = MaskingConsoleFormatter.FormatterName);
builder.Logging.AddConsoleFormatter<MaskingConsoleFormatter, Microsoft.Extensions.Logging.Console.ConsoleFormatterOptions>();
builder.Logging.AddProvider(new RunLogForwarder(runLogSink));

Console.WriteLine($"[Terminal Host] Orchestrator: {options.OrchestratorUrl}  Worker: {options.WorkerId}  Shells: {options.Shells}"
    + (options.RegisteredOnly ? "  Registered commands only" : ""));

var http = new HttpClient
{
    BaseAddress = new Uri(options.OrchestratorUrl.TrimEnd('/') + "/"),
    Timeout = TimeSpan.FromSeconds(30),
};

builder.Services.AddSingleton(options);
builder.Services.AddSingleton(runLogSink);
builder.Services.AddSingleton(http);
builder.Services.AddSingleton<OrchestratorClient>();
builder.Services.AddSingleton<ShellRunner>();
builder.Services.AddSingleton<TerminalRunEngine>();
builder.Services.AddHostedService<Worker>();

using var host = builder.Build();
await host.RunAsync();
