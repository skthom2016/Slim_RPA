# Terminal Runtime

Created: 2026-12-07 | Last updated: 2026-12-15

The terminal worker runs the `terminal` segments of a script: commands in Windows PowerShell,
PowerShell 7, cmd or bash in WSL. It works like the browser and desktop workers: it registers with
the Orchestrator as `runtimeType=terminal`, pulls one job at a time, sends heartbeats, runs the
steps, and submits the result and the run log.

## Start

```powershell
dotnet run --project terminal-runtime/src/Tracto.TerminalRuntime.Host
```

`ORCHESTRATOR_URL` (default `http://localhost:5080`) and `WORKER_ID` (default
`terminal-runtime-001`) are read from the environment. Other settings are in the `Terminal` section
of `appsettings.json`, or environment variables such as `Terminal__Shells`.

| Setting | Default | Meaning |
|---|---|---|
| `Shells` | `powershell,pwsh,cmd` | Shells a step may use. Add `wsl` to allow bash in WSL. A shell that is not installed is refused. |
| `WorkingRoots` | empty | Folders a step's `workingDir` must be inside, separated by `;`. Empty allows any folder. A step without `workingDir` starts in the first root, or in `work` beside the worker. |
| `StepTimeoutMs` | `300000` | A step's time limit when it sets none. |
| `MaxStepTimeoutMs` | `3600000` | The most a step may set. |
| `RunTimeoutMs` | `3600000` | The time limit of a whole run. |
| `MaxOutputChars` | `100000` | Output kept per stream; the rest is cut and the log says so. |
| `RegisteredOnly` | `false` | When true, a step may only run a registered command (`commandRef`). |
| `CommandsFile` | empty | The JSON file of registered commands. |
| `PollIntervalMs`, `HeartbeatIntervalMs` | `5000`, `15000` | How often the worker asks for work and reports a running job. |
| `PullWaitMs` | `20000` | How long the Orchestrator may hold a request for work open until a job is queued, so a job starts within a moment. `0` asks every `PollIntervalMs` instead. |

## A terminal step

A step runs a command with the action `shell.run`, or calls an API with `http.get` / `http.post`
(see "Calling an API" below). Parameter values are strings.

| Parameter | Meaning |
|---|---|
| `shell` | `powershell` (default), `pwsh`, `cmd` or `wsl`. |
| `command` | The command text. |
| `commandRef` | Instead of `command`: the name of a registered command. |
| `args` | Text added after the command or registered command. |
| `env` | Variables to hand to the command's process without writing them in the command, for example `${env:GP100_DB_PASSWORD}`. |
| `workingDir` | The folder the command starts in. |
| `timeoutMs` | The step's time limit. The command and everything it started are stopped at the limit. |
| `okExitCodes` | Exit codes that count as success, for example `0,1`. Default `0`. |
| `storeAs` | Name for the outputs. |

Outputs: `value` (the output, trimmed), `exitCode`, `stdout`, `stderr`, `firstLine`, `lineCount`.
`${name}` is the same as `${name.value}`, and a later segment reads it as `${param.name}`.

A step fails when the exit code is not in `okExitCodes` (`ENVIRONMENT`), when it runs past its time
limit (`TIMEOUT`), or when it cannot run as written (`VALIDATION`). In PowerShell an error also
fails the step with exit code 1. Every step is checked before the first one runs, so a mistake in
step 5 runs nothing.

```json
{ "name": "Machine checks", "runtime": "terminal", "steps": [
  { "stepNumber": 1, "action": "shell.run", "parameters": { "command": "docker ps --format '{{.Names}}'", "storeAs": "containers" } },
  { "stepNumber": 2, "action": "shell.run", "parameters": { "shell": "cmd", "command": "dir /b", "workingDir": "C:\\Reports", "storeAs": "files" } }
] }
```

### Choosing steps: `if` / `elseif` / `else` / `endif`

A terminal segment may branch on a command's output or exit code, with the same block markers as
desktop and browser segments (`docs/action-catalog.md`). List the exit codes you branch on in
`okExitCodes`, or a non-zero code fails the step before the `if` is reached.

```json
{ "stepNumber": 1, "action": "shell.run", "parameters": { "command": "Test-Path -LiteralPath C:\\Reports", "storeAs": "probe" } },
{ "stepNumber": 2, "action": "if",        "parameters": { "left": "${probe.value}", "op": "equals", "right": "true", "ignoreCase": "true" } },
{ "stepNumber": 3, "action": "shell.run", "parameters": { "command": "Get-ChildItem C:\\Reports", "storeAs": "files" } },
{ "stepNumber": 4, "action": "else" },
{ "stepNumber": 5, "action": "shell.run", "parameters": { "command": "New-Item -ItemType Directory C:\\Reports" } },
{ "stepNumber": 6, "action": "endif" }
```

### Calling an API: `http.get` / `http.post`

The same actions as in desktop and browser segments, run by the terminal worker itself:
`url`, `body`, `contentType`, `timeoutMs`, `storeAs`. A value put into a JSON body is
escaped, so command output with quotes or backslashes cannot break it. Outputs are
`statusCode`, `body`, `json` and the reply's top-level fields; a reply that is not 2xx fails
the step. A group variable (`${env:GP100_X}`) may be used in `url` and `body` and is masked
in logs; a worker secret (`${secret:...}`) may not.

```json
{ "stepNumber": 3, "action": "http.post", "parameters": {
    "url": "http://localhost:5090/update",
    "body": "{\"source\":{\"path\":\"${param.sheet}\",\"sheet\":\"Invoices\"},\"rows\":[{\"row\":${param.row},\"values\":{\"Folder\":\"${folder}\"}}]}" } }
```

## Variables and secrets

In a terminal step, `${env:NAME}` always means an Orchestrator group variable, read by its full name
(`${env:GP100_DB_PASSWORD}`). The worker fetches the variables after accepting the job, with the
reply sealed for a key pair made for that job only.

- In `command`, `args` and `env`, a variable is given to the command's process as an environment
  variable of the same name, and the command text refers to it the shell's own way:
  `${env:NAME}` in PowerShell, `!NAME!` in cmd, `${NAME}` in bash. The value never appears in the
  command text, so it does not show in a process list.
- In PowerShell, write the reference outside single quotes: `"user ${env:GP100_USER}"`, not
  `'user ${env:GP100_USER}'`.
- In cmd a step that reads a variable runs with delayed expansion, so `&`, `|` and `^` in a
  value are safe, and a `!` in the command text marks a variable.
- In bash, quote the reference: `"${GP100_DB_PASSWORD}"`.
- In the other parameters (`workingDir`, `timeoutMs`, ...) a plain variable is written in as text
  and a secret is refused.
- The machine's own environment variables are written the shell's way: `$env:COMPUTERNAME`,
  `%COMPUTERNAME%`.
- Secret values are masked (`●●●●`) in the console, the run log, error messages and outputs. A step
  with `storeAs` whose output holds a secret fails with `CREDENTIAL_IN_OUTPUT`.
- `${secret:NAME}` reads `TRACTO_SECRET_NAME` from the worker's own environment, in `command`,
  `args` and `env` only.

## Registered commands

With `RegisteredOnly` set, a step can only name a command an administrator registered on the
worker. The commands file lists each command's file and its SHA-256; a file changed since it was
registered is refused.

```json
{ "commands": [
  { "ref": "archive-bank-files", "path": "C:\\Tracto\\commands\\archive.ps1",
    "sha256": "<hex SHA-256 of the file>", "shells": ["powershell"] }
] }
```

```powershell
(Get-FileHash C:\Tracto\commands\archive.ps1 -Algorithm SHA256).Hash
```

A step runs it with `"commandRef": "archive-bank-files"` and optional `args`. Variables the script
reads go in `env`; the script reads them as `$env:GP100_...`. Registered commands run in
`powershell`, `pwsh` or `cmd`, not in `wsl`.

## Tests

```powershell
dotnet test terminal-runtime/tests/Tracto.TerminalRuntime.Integration.Tests --filter "FullyQualifiedName!~CF10"
dotnet test terminal-runtime/tests/Tracto.TerminalRuntime.Unit.Tests
```

`Terminal/TerminalRunEngineTests` runs real PowerShell and cmd commands against a fake Orchestrator.
`CF10_IndependentBuildTest` runs `dotnet build` from inside the test run and is left out here.
