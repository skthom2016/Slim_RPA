---
name: tracto-terminal-rpa
description: Use when asked to create, edit, clean, review or validate a Tracto terminal segment or terminal script (the JSON the Terminal Runtime executes): running PowerShell, PowerShell 7, cmd or bash (WSL) commands, docker or other command-line tools, scripts registered on the worker, copying or moving files with robocopy, checking exit codes, and passing a command's output to later steps or segments. Covers giving a command a password or key from an Orchestrator group variable without it appearing in the command text. Also covers a flow that mixes terminal, desktop and browser segments, and a child job run once per sheet row that has terminal segments; for the desktop and browser segments' own actions use the tracto-desktop-rpa and tracto-browser-rpa skills. Covers the inline flow (if / elseif / else / endif, a segment when, a Go API answer branched on, while loops inside a segment and loops over segments, all in one script with no child jobs) and the main-child architecture (a Go service running one child job per item). Not for SSH or remote servers; not for publishing or running.
---

# Tracto terminal scripts

Created: 2026-12-07 | Last updated: 2026-12-31

A terminal segment is an ordered list of `shell.run` steps. The Terminal Runtime (a Windows worker)
runs each command, waits for it, and stores its output. This skill has everything needed to
write a correct script.

## Inline flow or main-child architecture

Before writing anything that decides or repeats, pick one of the two ways Tracto builds it. When
the developer names one, use it and only it.

| Name | Use it for | How |
|---|---|---|
| **Inline flow** | One script that decides and repeats for itself: a dialog that appears only sometimes, a role that picks different stages, a rule answered by a Go API, every row of a sheet, every invoice with its lines | Branches: `if` / `elseif` / `else` / `endif` in a segment, `when` on a segment. Loops: `while` ... `endwhile` in a segment (**step loop**), `loops` over segments (**segment loop**). Go APIs answer a question or hand out the next item (`http.post` + `storeAs`). **No child jobs.** |
| **Main-child architecture** | Items that must each be their own run (own retry, own line in the Orchestrator), or Go picking which script runs | A short main job calls a Go service (sheet-service `/process/start`) and ends; Go runs one child job per item |

- **"Use inline flow":** one script only. Never start a batch, queue a child or write a child
  script.
- **"Use main-child":** main job, child script and the Go call, as in
  `references/loops-and-conditions.md`, "Main-child architecture".
- **Neither named:** inline flow. Say which you chose and why.

Which loop, in an inline flow:

| The work for one item | Loop |
|---|---|
| One runtime can do it (plus `http.post` calls) | **Step loop** in that segment: fastest, the app or browser stays open |
| Needs several runtimes (browser, then terminal, then desktop) | **Segment loop** over those segments |
| Items with sub-items (invoices and lines) | **Segment loop** for the items, **step loop** inside one segment for the sub-items. An inner loop stays in one runtime |

Every loop needs a way out: a `break` (or a condition on `while`) in a step loop, a `breakWhen`
in a segment loop. For a sheet with a status column, each pass asks sheet-service `/row/next` for one
row and leaves when it answers `done`; for a sheet without one, see `references/loops-and-conditions.md`,
"A sheet without a status column". Details, examples and rules: `references/loops-and-conditions.md`.
Choosing the design, or a task that needs something no action or service does: the `tracto-solution-design` skill.

## How to work

0. Decide the **architecture** (above).
1. Break the request into commands. One step per command whose result matters (its exit code or
   output); several small commands may share a step. If a command needs a password, key, token or
   per-installation value, read `references/credentials.md` first. When the group does not exist
   yet, give the user its setup checklist and wait for the group number.
2. Write the file with a file-writing tool, not a shell `echo`: shells mangle quotes and backslashes.
   Start from a template in `references/templates/` when one fits. For working out a value, looking
   a row up in a sheet, adding a report row or sending a mail, start from `references/recipes.md`.
3. Validate: `node "${CLAUDE_PLUGIN_ROOT}/skills/tracto-terminal-rpa/scripts/validate.js" <file>.json`. It checks
   terminal and desktop steps in full and browser steps structurally. Fix every `ERROR` and read
   every `warn`.
4. Hand back the file with what each step does, what must be true on the worker (tools installed,
   folders, the shells and working roots the worker allows, registered commands) and what to check
   after a run. Do not publish or run it.

## Format

A flat script has `"targetRuntime": "terminal"`; in a segmented script the segment has
`"runtime": "terminal"`. Steps number from 1. Every parameter value is a string.
**Every step needs a `description`**, in desktop, browser and terminal segments, also `else`,
`endif`, `finally` and `endwhile`: the Designer rejects a script without one (`VAL-011`), and so does
the validator.

```json
{ "id": "nightly-checks", "name": "Nightly Checks", "version": "1.0.0", "targetRuntime": "terminal",
  "steps": [
    { "stepNumber": 1, "action": "shell.run", "description": "Running containers",
      "parameters": { "command": "docker ps --format '{{.Names}}'", "storeAs": "containers" } },
    { "stepNumber": 2, "action": "shell.run", "description": "Files waiting",
      "parameters": { "shell": "cmd", "command": "dir /b *.csv", "workingDir": "C:\\Inbox", "okExitCodes": "0,1", "storeAs": "files" } }
  ] }
```

| Parameter | Meaning |
|---|---|
| `shell` | `powershell` (default, Windows PowerShell 5.1), `pwsh`, `cmd`, `wsl` (bash). |
| `command` | The command text. Exactly one of `command` and `commandRef`. A PowerShell command may span several lines (`\n` in the JSON). |
| `commandRef` | A command registered on the worker (needed when the worker runs registered commands only). |
| `args` | Text added after the command or registered command. |
| `env` | `${env:...}` variables to give the process without writing them in the command. |
| `workingDir` | Start folder; must be inside the worker's working roots. Without it the step starts in the first root, or in `work` beside the worker. |
| `timeoutMs` | Time limit (default 300000); the command and its children are stopped at the limit. |
| `okExitCodes` | Exit codes that mean success, comma separated (default `0`). |
| `storeAs` | Name for the outputs: letters, digits, `_`. |

Outputs of `storeAs: "x"`: `${x}` (= `${x.value}`, the output trimmed), `${x.exitCode}`,
`${x.stdout}`, `${x.stderr}`, `${x.firstLine}`, `${x.lineCount}`. A later segment reads them as
`${param.x}`, `${param.x.firstLine}`.

### Calling an API: `http.get`, `http.post`

Call an API from the terminal segment itself: sheet-service, a Go decision service, any REST
endpoint. No page is involved. **No request headers can be set**, so an API that needs an `Authorization` or API-key header cannot be called with `http.get` / `http.post` (the `tracto-solution-design` skill).

| Parameter | Meaning |
|---|---|
| `url` | Required. An absolute `http://` or `https://` URL. |
| `body` | `http.post` only. With a JSON content type (the default), a `${...}` that lands inside a JSON string is escaped, so a quote, backslash or line break in the value cannot break the body; outside a string it goes in as written (`"row":${param.row}`). A body that is not valid JSON once filled in fails the step and nothing is sent. |
| `contentType` | `http.post` only. Default `application/json`; any other type is sent as written. |
| `timeoutMs` | Default 30000. |
| `storeAs` | Name for the outputs. |

Outputs: `statusCode`, `body`, `json` (the reply as text), and every top-level string, number and
boolean field of a JSON object reply, so `{"done":false,"row":5}` gives `${x.done}` = `false`
and `${x.row}` = `5`. Nested objects and arrays are not reachable. A reply that is not 2xx fails
the step with the status and the start of the reply.

```json
{ "stepNumber": 5, "action": "http.post", "description": "Write the values back",
  "parameters": { "url": "http://localhost:5090/update",
    "body": "{\"source\":{\"path\":\"${param.sheet}\",\"sheet\":\"Invoices\"},\"rows\":[{\"row\":${param.row},\"values\":{\"Item\":\"${item}\"}}]}",
    "storeAs": "saved" } }
```

In an http step a group variable (`${env:GP100_X}`) may be used in `url` and `body` and is masked
in logs; a worker secret (`${secret:...}`) may not.

## Rules the runtime follows

1. **Steps run in order, except where a branch or a loop says otherwise** (`if` / `elseif` /
   `else` / `endif`, a segment's `when`, `while` ... `endwhile`, the script's `loops`). The first
   failure ends the run, unless it is inside a loop with `onError` `continue`. A loop or condition over data a single command
   handles can also go inside the command itself (PowerShell `foreach`, `if`).
2. **Exit code decides.** Exit code not in `okExitCodes`: the step fails (`ENVIRONMENT`) with the
   first line of stderr. A PowerShell error (a cmdlet failing) exits with 1. `robocopy` and some
   other tools use non-zero codes for success: list them in `okExitCodes` (robocopy: `0,1,2,3,4,5,6,7`).
3. **No input.** Standard input is closed: a command that asks a question gets no answer and
   usually fails. Use the tool's non-interactive switches (`-Force`, `/Y`, `-Confirm:$false`).
4. **Checked first.** Unknown actions or parameters (a step is `shell.run`, `http.get` or `http.post`), a missing `command`/`commandRef`, a shell the
   worker does not allow, a bad `timeoutMs` or `okExitCodes` fail the run before any step runs.
5. **`${...}` is filled in before the command runs**: `${param.x}`, `${x.value}`, `${now.date}`
   are inserted as text, so a value can become part of the code. For text you do not control (a sheet
   cell, a web page title, a file's contents), put it in a PowerShell single-quoted here-string and
   nowhere else: not inside `'...'` or `"..."`, not in `@"..."@`, not bare, and not in `cmd` or bash.
   `@'` ends its line and `'@` starts its own:

   ```json
   "command": "$title = @'\n${param.first.value}\n'@\nAdd-Content -LiteralPath 'C:\\Reports\\log.txt' -Value $title.Trim()"
   ```

   A here-string keeps quotes, `&`, `|`, `%` and `$` as they are, but a value with a line that starts
   with `'@` (or a curly quote and `@`) ends it, and the rest runs as commands. The Terminal Runtime
   refuses to run a PowerShell step with such a value in `command` or `args` (`VALIDATION`). A worker built
   before 2026-12-31 does not: there, check the value first with `if` … `contains` `'@`, or have the
   command read the text itself from the file or the API.
6. **Output is text.** Up to 100000 characters per stream are kept. For structured data print one
   value per line or JSON and read `firstLine`, or pass the whole `value` on.
7. **Wait by checking, never by a fixed time.** How long a file, a service, a container or a
   download takes differs between machines and loads, so `Start-Sleep 30` (or `timeout /t`,
   `sleep 30`) is either too short or wasted time. Check for the result instead, with a limit:
   inside the command, a loop that ends as soon as the check holds and fails when the limit is
   reached:

   ```powershell
   $limit = (Get-Date).AddSeconds(120)
   do { if (Test-Path 'C:\data\export.csv') { break }; Start-Sleep -Milliseconds 500 } until ((Get-Date) -gt $limit)
   if (-not (Test-Path 'C:\data\export.csv')) { Write-Error 'export.csv did not appear within 120 s'; exit 1 }
   ```

   or, across steps, a check loop (`while`, a `shell.run` probe with `okExitCodes`, `break` when it
   shows the step is done, `endwhile`); see `references/loops-and-conditions.md`, "Waiting:
   check, never sleep". The pause between checks (500 ms) is the only sleep a script should have.
   The validator warns on a command that sleeps without a loop.

## Variables and secrets

`${env:GP100_NAME}` always means an Orchestrator group variable, written by its full name (ask for
the group number; never guess it). The name part after `GP100_` may be built from job parameters.
How the user creates the secrets, the group and its variables: `references/credentials.md`.

- In `command`, `args` and `env`, the variable becomes an environment variable of the command's
  process, and the reference is rewritten the shell's way: PowerShell keeps `${env:NAME}`, cmd gets
  `!NAME!`, bash gets `${NAME}`. The value never appears in the command text.
- PowerShell: write it outside single quotes. `"user ${env:GP100_USER}"` works,
  `'user ${env:GP100_USER}'` prints the text literally.
- cmd: a step that reads a variable runs with delayed expansion; avoid `!` in that command's text.
- bash: quote it, `"${GP100_DB_PASSWORD}"`.
- In other parameters a plain variable is inserted as text and a secret is refused.
- The machine's own variables are written the shell's way: `$env:COMPUTERNAME`, `%TEMP%`.
- Secret values are masked as `●●●●` in logs, errors and outputs. If a step with `storeAs` prints a
  secret, the step fails with `CREDENTIAL_IN_OUTPUT`; drop `storeAs` or do not print it.
- Hand a secret to another tool as an environment variable, not as a command-line argument: other
  processes on the machine can read command lines. `docker exec -e NAME` passes `NAME` by name.
- Never write a password, key or token in a script.

## Flows with other runtimes

A segmented script may put terminal segments before, between or after desktop and browser
segments. Each segment goes to a worker of its runtime, in order; a step's `storeAs` outputs reach
later segments as `${param.x.value}`, `${param.x.firstLine}`, `${param.x.exitCode}`, and a terminal
step reads a browser or desktop output the same way. Write the desktop and browser segments with
the `tracto-desktop-rpa` and `tracto-browser-rpa` skills. A terminal segment has `runtime`,
`steps`, an optional `name` and an optional `when` (the segment runs only when its condition holds;
see the desktop skill, `references/loops-and-conditions.md`); `mode` and `profile` belong to browser segments only.

A child job run once per sheet row (sheet-service `/process/start` from a main job) may contain
terminal segments; the outputs the batch writes back are named `storeAs.field`
(`"hash.value": "Sha256"`). Worked example: `references/templates/terminal-mix-main.json` and `terminal-mix-child.json` (desktop main job; child
with terminal, browser and terminal segments).

Every runtime in the flow needs a worker running. Without a terminal worker the run stays
`RUNNING` and its terminal segment stays `QUEUED`. The start script starts one
(with the name `terminal-runtime` it adds one to a running setup).

## Inline flow and main-child architecture in a terminal segment

**Inline flow.** Branch with `if` / `elseif` / `else` / `endif` on a command's output or exit
code: store it, then compare `${x.value}` or `${x.exitCode}`; list the code you branch on in
`okExitCodes` so it does not fail the step. A `when` on the segment runs or skips it. A rule too
hard for `if` is asked of a Go API with an `http.post` step and the answer branched on; always
write the `else`. No child job is queued. Sample: `references/templates/inline-branch-every-runtime.json`
(segment 1: exit code 0 or 3 picks the branch).

**Inline flow, loops.** `while` ... `endwhile` repeats `shell.run` and `http.post` steps in this
segment; `loops` repeats a range of segments, terminal ones included. Each pass asks sheet-service
`/row/next` for one row (`storeAs: next`, read as `${next.<Column>}`), a `break` on `${next.done}`
leaves when none is left, and a `finally` marks a failed row. Use a step loop when the commands
alone can do each item; use a PowerShell `foreach` inside one command when one command can do all
items at once and no step needs to see them one by one. Sample: `references/templates/inline-nested-loop.json`
(segment 3: a step loop over each invoice's lines, inside a segment loop over the invoices).

**Main-child architecture.** When each item must be its own run, repeating for each item (rows of
a sheet, files in a folder, records from an API), and Go choosing which child runs, are done
outside the script:

- Write a **child script** for one item. The item arrives as `${param.<name>}` and results leave
  as `storeAs` outputs.
- Write a short **main job** (a desktop script with one `http.post`) that calls a Go API and ends at
  once. The API does the loop (`/process/start`: one child run per sheet row, in order, results
  written back into the row with `Status` and `Message`) or picks the child. No job waits for
  another job; only Go waits.
- If no API reads the kind of source the task needs, or no branch API exists yet, say so plainly and
  create the API first. Never copy steps N times.

Read `references/loops-and-conditions.md` before writing anything that repeats or branches.

## Registered commands

When the worker sets `RegisteredOnly`, a step runs only commands an administrator registered
(`commandRef`), each pinned to the SHA-256 of its file. Pass values in `args` and variables in
`env`; the registered script reads them as parameters and `$env:GP100_...`.

## Limits

- Runs on the worker machine only. No action connects to a remote server: SSH, SFTP and the like need a tool on
  the worker or a Go service (`tracto-solution-design` skill).
- A PowerShell command longer than about 11,000 characters after filling in does not start.
- One step at a time. Do not start background processes that keep the step's output open: the
  step waits for them and they are stopped at its time limit.
- `wsl` needs WSL installed and allowed on the worker; registered commands do not run in `wsl`.

## Files in this skill

- `references/credentials.md`: secrets, groups and variables: where they live, how the user
  creates them (with a checklist to hand over), and how a command uses them without exposing them.
- `references/loops-and-conditions.md`: the two architectures. **Inline flow**: step branches,
  segment branches (`when`), a Go decision call, step loops, segment loops and a loop inside a
  loop, in one script. **Main-child architecture**: a
  main job calls a Go API, the API loops or picks the child and runs it.
- `references/recipes.md`: work out a value and hand it on, look a row up in a sheet, add a report
  row, send a mail through `integration-service`.
- `scripts/validate.js`: offline validator (needs only Node). It runs the desktop skill's
  validator, which holds the terminal checks.
- `references/templates/inline-step-loop-rows.json`: the inline flow's step loop in a terminal
  segment: one folder per sheet row (`/row/next`, `break`, `shell.run`, `/update`, a `finally` that
  marks a failed row). Built from the verified pattern; this file itself has not been run.
- `references/templates/docker-check.json`: Docker is up and a named container is running.
- `references/templates/robocopy-move.json`: move files with robocopy, exit codes 0 to 7 allowed,
  counts before and after.
- `references/templates/password-step.json`: a password from a group variable given to a tool as
  an environment variable, never in a command line.
- `references/templates/terminal-then-desktop.json`: numbers collected in a terminal segment and
  written into Notepad by a desktop segment.
- `references/templates/terminal-mix-main.json`, `terminal-mix-child.json`: a desktop main job and a
  child with terminal, browser and terminal segments.
- `references/templates/inline-*.json`: inline flow branches and loops, listed in
  `references/loops-and-conditions.md`.

## Without the NeeliRPA repository

This skill writes and validates scripts without it. Running them needs a NeeliRPA installation:
the Orchestrator, a worker (runtime) of each kind the script uses, and `sheet-service` or
`integration-service` when the script calls them. None of these is part of the plugin. They come
from the NeeliRPA repository: ask Neelitech for it, or for the addresses of a running
installation.

A path that starts with `tracto/`, and a source file such as `StepTranslator.cs`, names a file of
that repository. With it, read the file there; without it, rely on this skill.
