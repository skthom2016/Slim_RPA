---
name: tracto-desktop-rpa
description: Use when asked to create, edit, clean, review or validate a Tracto desktop RPA script (the JSON flow the Desktop Runtime executes on Windows): opening apps, typing, keyboard shortcuts, clicks, saving files, copying/moving/deleting files, calling APIs, reading Excel/Google/SharePoint sheets, moving data between apps, and typing or sending a stored password without putting it in the script. Covers a flow built from several desktop segments that hand values to each other, and a single-segment flow. Contains everything needed to write a correct script without reading the project's code or schema. Use it for the desktop segments of a flow. A flow may also contain browser segments; this skill covers only how they join on, and the tracto-browser-rpa skill covers the browser segment itself. A flow may also contain terminal segments (PowerShell, cmd or bash commands, docker and other command-line tools); write those with the tracto-terminal-rpa skill. Covers the inline flow (if / elseif / else / endif, a segment when, a Go API answer branched on, while loops inside a segment and loops over segments, all in one script with no child jobs) and the main-child architecture (a Go service running one child job per item). Not for publishing or running.
---

# Tracto desktop RPA scripts

Created: 2026-11-02 | Last updated: 2026-12-31

A script is one JSON file. It holds an ordered list of **segments**, and each segment holds an
ordered list of **steps**. The Desktop Runtime (Windows) runs a desktop segment's steps top to
bottom, driving the real desktop with keystrokes, mouse clicks and window activation, reading
text files and the clipboard, and calling HTTP APIs.

**Any Windows application can be driven**, not only the ones named in these examples. The
runtime sends real keystrokes and clicks to whatever window is in front, so Word, Excel,
PowerPoint, Outlook, Calculator, File Explorer, a line-of-business app and a console tool are
all fair game. Notepad appears throughout only because it is on every machine and makes short
examples. Nothing in the runtime knows what Notepad is, apart from the one `notepad.type`
convenience action; everything else is `app.launch`, `key`, `type`, `click` and window titles.
What decides whether an app can be automated is whether the job can be done from the keyboard,
and whether its windows have titles you can match.

A flow can be:

- **several desktop segments**, each a stage of the same job, handing values forward;
- **one desktop segment**, which is the simplest case and may be written in the short flat form;
- **desktop and browser segments mixed**, where the browser part is written from its own
  reference (see "Browser segments" below);
- **desktop and terminal segments mixed** (and browser too), where the terminal part is written
  with the `tracto-terminal-rpa` skill (see "Terminal segments" below).

You do not need to read the repository to write one. This skill is the reference.

Everything here was checked against the runtime code and, where marked **verified**, by running
it on a Windows 11 machine. Where something was not verified, it says so.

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

1. Decide the **architecture** (above) and the **segments**: one per stage that can stand on its own. One segment is fine.
2. Break each segment into small desktop steps (open, wait, act, save, close). Every wait is a
   **check** (`window.wait` or a check loop), never a fixed `delay` (rule 7). If a step needs a
   password, key or per-installation value, read `references/credentials.md` first. When the
   group does not exist yet, give the user its setup checklist and wait for the group number.
3. For each step, pick the primitive in `references/actions.md`. For common jobs use the ready
   recipe in `references/recipes.md` (file copy/move/delete, save a file, open a PDF/Excel/URL,
   call an API, paste between apps, hand a value to the next segment).
4. If a step needs something the runtime cannot do, read `references/limits.md` and tell the
   developer plainly; do not invent an action.
5. Write the file with a file-writing tool (not a shell `echo` or heredoc: shells can halve the
   backslashes in Windows paths and silently produce `C:data` plus a line break). Start from a
   template in `references/templates/` when one fits.
6. Validate: `node "${CLAUDE_PLUGIN_ROOT}/skills/tracto-desktop-rpa/scripts/validate.js" <file>.json`. Fix all
   `ERROR`s and read every `warn`.
7. Hand back the file with: what each segment and step does, what must be true beforehand (apps
   installed, folders exist, services up), and what to check after a run. Do not publish or run it.

## The format

```json
{
  "id": "invoice-run",
  "name": "Invoice Run",
  "version": "1.0.0",
  "params": { "inPath": "C:\\data\\in.txt", "outPath": "C:\\data\\out.txt" },
  "segments": [
    {
      "name": "Read the invoice",
      "runtime": "desktop",
      "steps": [
        { "stepNumber": 1, "action": "file.read", "description": "Read the file",
          "parameters": { "path": "${param.inPath}", "storeAs": "invoice" } }
      ]
    },
    {
      "name": "Write the summary",
      "runtime": "desktop",
      "steps": [
        { "stepNumber": 1, "action": "app.launch", "description": "Open Notepad",
          "parameters": { "executable": "notepad.exe" } },
        { "stepNumber": 2, "action": "window.wait", "description": "Wait for the window",
          "parameters": { "window": "Untitled - Notepad", "timeoutMs": "30000" } },
        { "stepNumber": 3, "action": "notepad.type", "description": "Type what was read",
          "parameters": { "text": "First line: ${param.invoice.firstLine}",
                          "windowTitle": "Untitled - Notepad" } }
      ]
    }
  ]
}
```

- Top level has exactly: `id`, `name`, `version`, optional `params`, `segments`.
  **There is no top-level `targetRuntime` and no top-level `steps`.** The runtime is named
  inside each segment.
- A segment has `runtime` (`desktop`, `browser` or `terminal`, lower case), `steps`, an optional
  `name`, an optional `when` (any runtime: the segment runs only when its condition holds, see
  `references/loops-and-conditions.md`, "Segment branch"), and — **browser segments only** —
  optional `mode` and `profile`. No other fields.
- `id`: lowercase letters, digits and hyphens, not starting or ending with a hyphen.
  `version`: `1.0.0` style.
- Each step has `stepNumber` (1, 2, 3, no gaps, **restarting at 1 in every segment**), `action`,
  `parameters` and `description`. **Every step needs a description**, also `else`, `endif`,
  `finally` and `endwhile`: the Designer rejects a script without one. Any segment may branch with the marker steps
  `if`, `elseif`, `else` and `endif`, and loop with `while`, `break`, `continue`, `finally` and
  `endwhile` (rule 1); there is no `retry`, `timeout` or `label` on a step. A `condition` field is accepted and **ignored** by every runtime; the Designer writes
  it, so leave it alone if it is there and never rely on it.
- **Every parameter value is a string**, including numbers and booleans: `"ms": "1500"`,
  `"overwrite": "true"`.
- `params` are defaults that a job can override. Read them in any segment as `${param.name}`.
- Save the file as `<id>_<version>.json`.
- Do not write a `{"schemaVersion","script"}` envelope or a `payload`: publishing adds those.
  The file's `id` and `version` must equal the artifact id and version it is published under.

### The short form, for one desktop segment

A one-segment flow may be written flat, which is what a recording produces:

```json
{
  "id": "open-notepad", "name": "Open Notepad", "version": "1.0.0",
  "targetRuntime": "desktop",
  "steps": [ { "stepNumber": 1, "action": "app.launch", "description": "Open Notepad",
               "parameters": { "executable": "notepad.exe" } } ]
}
```

It behaves exactly like a single segment. Use `segments` whenever there is more than one stage,
and never mix the two shapes in one file.

## Several desktop segments in one flow

Each segment is queued as its own run and starts only when the one before it succeeded. Split a
job when a stage is worth seeing, retrying or reading on its own:

- a stage produces a value the rest of the job needs, and you want it recorded;
- the stages are far apart in time or meaning (fetch, then process, then file);
- you want the Orchestrator to show which stage failed, with that stage's outputs.

Keep it as one segment when the steps only make sense together, because every boundary costs
you the two rules below.

**1. The next segment may run on a different machine.** A segment is handed to whichever
desktop worker claims it first; nothing pins consecutive segments to one worker. With a single
desktop worker they are the same machine in practice, but that is a property of the deployment,
not a promise of the platform.

**2. Only `storeAs` outputs cross the boundary.** Anything on the screen does not. An app the
previous segment left open, a window title, the clipboard, the focused control: none of it is
guaranteed. Each desktop segment must open what it needs and leave the machine in a state it
does not depend on later.

So a segment that opens Notepad and a segment that types into it belong **together**, in one
segment. A segment that reads a file and a segment that files the result elsewhere are a good
split, because all they share is a value.

## Getting values in, and passing them on

### Into the first segment: `params`

`params` at the top of the file are the flow's inputs and its defaults. Any segment reads them
as `${param.name}`, including the first, which has nothing before it to read from:

```json
"params": { "title": "Monthly report", "notePath": "C:\\data\\report.txt" }
```

```json
{ "stepNumber": 3, "action": "notepad.type", "description": "Type the title",
  "parameters": { "text": "${param.title}", "windowTitle": "Untitled - Notepad" } }
```

A job can override any of them when it is submitted, which is how one script serves many inputs
without being edited:

```powershell
$body = @{
    schemaVersion    = "1"
    scriptArtifactId = "skill-one-segment"
    scriptVersion    = "1.0.0"
    triggerType      = "Manual"
    params           = @{ title = "Overridden at job time"; notePath = "C:\data\other.txt" }
} | ConvertTo-Json
Invoke-RestMethod -Uri "http://localhost:5080/jobs" -Method POST -Body $body -ContentType "application/json"
```

**Verified:** the same published script wrote `Monthly report` to its default path on one run,
and the overridden text to the overridden path on the next. An override replaces one name; the
`params` not mentioned keep their defaults.

### Between steps and segments: `storeAs`

A step publishes its outputs by carrying a `storeAs`:

```json
{ "stepNumber": 1, "action": "file.read", "description": "Read the note",
  "parameters": { "path": "${param.notePath}", "storeAs": "note" } }
```

How it is read depends only on **where you are reading it from**:

| Reading from | Written as | Example |
|---|---|---|
| A later step in the **same** segment | `${name.field}` | `${note.firstLine}` |
| A later **segment** | `${param.name.field}` | `${param.note.firstLine}` |

Getting that prefix wrong does not fail the run. The reference is left in the text exactly as
you wrote it, and you find out when `${param.note.firstLine}` turns up in the saved file.

One segment often uses both at once, which is the clearest way to see the difference:

```json
{ "stepNumber": 1, "action": "file.read", "description": "Read what segment 1 saved",
  "parameters": { "path": "${param.source.savedPath}", "storeAs": "note" } },
{ "stepNumber": 4, "action": "notepad.type", "description": "Write the summary",
  "parameters": { "text": "From: ${param.source.savedPath}\nFirst line: ${note.firstLine}",
                  "windowTitle": "Untitled - Notepad" } }
```

`source` came from the segment before, so it carries `param.`. `note` was produced three steps
earlier in this same segment, so it does not.

### Outputs pile up

Every finished segment adds its outputs to the pool the later ones read. Segment 3 can read
segment 1 directly; it does not have to be passed along the chain.

**Verified** in a three-segment flow: segment 3 read `${param.one.savedPath}` from segment 1 and
`${param.read1.firstLine}` from segment 2, and both appeared in the file it saved.

The fields each action produces are listed in `references/actions.md`: `file.read` gives `text`,
`firstLine` and `lineCount`, `file.saveAs` gives `savedPath` and `fileSizeBytes`. Outputs flow
**forward only**; a later segment cannot change an earlier one, and when two segments publish
the same name the later value is the one that survives.

To move text that is only on screen, copy it first: `key Ctrl+C`, then `clipboard.get` with a
`storeAs`. There is no way to read a screen otherwise.

## Browser segments

A flow may mix desktop and browser segments; the Orchestrator routes each segment to a worker of
its runtime and passes `${param...}` across exactly as above. That part is covered here. What is
**not** covered here is how to write a browser segment's own steps, which have their own actions
(`fill`, `click`, `getText`) and their own way of naming elements.

Write those with the **`tracto-browser-rpa`** skill, which covers the browser actions, how an
element is named, and how to sign in without a password in the script. This skill's validator
checks a browser segment's structure and variable references only; that one checks it in full.

Two differences that catch people out:

- A browser segment may carry `mode` (`headed` or `headless`) and `profile` (a signed-in browser
  folder on the worker). **Neither is valid on a desktop segment.**
- A browser step matches an element's name, label or placeholder **whole**, while a desktop
  `window` is matched as a **substring** of the title. The same wording means different things
  on either side of a segment boundary.

**Verified:** `notepad-to-bing` (a desktop segment that reads a Notepad file through the
clipboard, then a browser segment that searches Bing for that text) ran to `SUCCEEDED` on a test
Orchestrator with a desktop worker and a browser worker, and the first line of the note reached
the Bing search box as `${param.note.firstLine}`. A failing browser segment ended the run as
`FAILED` with the next segment never starting, and cancelling during a browser segment ended the
run as `CANCELLED`. See `references/recipes.md` (recipes 14 and 15) and
`references/templates/segmented-notepad-to-bing.json`.

## Terminal segments

A flow may also have `terminal` segments: `shell.run` steps that the Terminal Runtime runs in
PowerShell, cmd or bash (WSL) on its worker, keeping each command's exit code and output. Use one
whenever a step is really a command (file copy or move, robocopy, docker, a script, a CLI tool)
and its result matters: a desktop Run dialog cannot read output or exit codes, a terminal step
can. Its outputs reach later segments the same way, `${param.name.value}`,
`${param.name.firstLine}`, `${param.name.exitCode}`.

Write those steps with the **`tracto-terminal-rpa`** skill. This skill's validator checks terminal
steps in full (parameters, shells, `okExitCodes`, secrets). A terminal segment has `runtime`,
`steps` and an optional `name`; `mode` and `profile` are not valid on it. Example:
`references/templates/terminal-mix-main.json` (desktop main job) and `terminal-mix-child.json` (child with terminal, browser and terminal segments).

## Verified runs

These ran on a live Orchestrator with a desktop worker on Windows 11 and reached `SUCCEEDED`,
with the files checked on disk afterwards. Templates for each are in `references/templates/`.

| Scenario | What it proved |
|---|---|
| **One segment** (`skill-one-segment`) | Launch an app, type, save, close. `file.saveAs` published `savedPath` and `fileSizeBytes`. |
| **One segment, params overridden** | The same script run with a job's `params` wrote different text to a different path. |
| **Two segments** (`skill-two-segments`) | Segment 2 read segment 1's `savedPath` and `fileSizeBytes` through `${param...}`, and its own `file.read` output through `${name...}` in the same breath. |
| **Three segments** (`skill-three-segments`) | Segment 3 read **segment 1's** output as well as segment 2's. Outputs pile up as the flow goes on. |
| **A different application** (`skill-calculator`) | `app.launch calc.exe`, `type "2+3"`, `key Enter`. Calculator's display read `Display is 5` afterwards. No Notepad involved. |

## Core rules (the runtime behaves exactly like this)

1. **Steps run in order, except where a branch or a loop says otherwise.** Branches: `if` /
   `elseif` / `else` / `endif` and a segment's `when`. Loops: `while` ... `endwhile` and the
   script's `loops`. The first failed step stops the run and the segments after it never start,
   unless it is inside a loop with `onError` `continue` (then only that pass ends). There are no
   retries. Read
   `references/loops-and-conditions.md` before writing anything that repeats or branches, and
   pick **inline flow** or **main-child architecture** (see "Inline flow or main-child
   architecture" above).
   - **Inline flow (one script decides):** a probe (`window.exists`, `file.exists`) or any
     earlier output stores a value, and `if` compares it: a dialog that appears only
     sometimes, a file that may already exist, a role that picks a few different steps. A
     `when` on a segment runs or skips a whole stage (`SKIPPED`), often in another runtime.
     A rule too hard for `if` (many conditions, arithmetic, dates, lookups) is asked of a Go
     API with `http.post` + `storeAs`, and an `if` or `when` acts on its answer. Always write
     the `else`, so an unexpected answer is handled. No child job is queued.
   - **Inline flow, loops:** `while` ... `endwhile` repeats steps in this segment (**step loop**);
     `loops` at the top of the script repeats a range of segments in any runtimes (**segment loop**).
     Each pass asks a Go API for one item (sheet-service `/row/next`, stored as `next`) and a
     `break` on `${next.done}` (or the segment loop's `breakWhen`) leaves when none is left. A
     `finally` part (or `finallyFrom` segment) marks a failed item; a failed item ends only its pass.
   - **Main-child architecture (Go runs the items):** when each item must be its own run, a loop
     over any source of items (rows of a sheet, invoices in a PDF, files in a folder, records
     from an API) is a short main job
     that asks sheet-service (Go) to start a batch and ends; Go runs one child job per item. If
     no API reads that kind of source yet, say so and create the matching API first (see
     "Any other source of items"). Go may also pick which child runs; no such branch API exists
     yet, so say so and design it first.
   - Do not copy a block of steps N times when N can change.
   - **A script that must run at a time or on a repeating pattern (daily, hourly, weekly, on
     the 1st) is started by an Orchestrator schedule, not by anything inside the script.** Read
     `references/scheduling.md` for when a schedule, a continuation or a batch is the right
     choice.
2. **Success does not mean it worked.** The runtime reports a step as succeeded when the
   keystrokes were sent. Many actions are silent when something is wrong (see rule 3), and
   dialogs can swallow keys. The run state alone proves nothing; design for observable effects
   (a saved file, a changed cell) and tell the developer how to check them.
3. **Silent no-ops.** `navigate` and `focus` succeed even when the window is not found. `type`,
   `key`, `click` and `scroll` with an unmatched `window` carry on and act on whatever window is
   active. Only `notepad.type`, `file.saveAs` and `window.wait` fail when their window is missing. Put a
   `window.wait` after anything that opens a window (it fails the run if the window never
   comes), and use specific window titles.
4. **Window matching.** `window` is a case-insensitive **substring** of the title; the first
   matching window wins (Windows' own z-order enumeration). Hidden windows and tool windows
   (tooltips, floating palettes) are skipped: SAP GUI keeps a visible tooltip titled
   `SAP Easy Access Logon Screen` above the real window, and matching it lost every keystroke. `"Notepad"` matches every Notepad window and
   any window with Notepad in its title. Use the most specific title you can, for example the
   file name: `"report.txt - Notepad"`.
5. **Variables.** `${name}` in any parameter value is replaced before the step runs. Built-ins:
   `${now.iso}` (UTC), `${now.local}` (`2026-11-02 16:04:33`), `${now.date}` (`2026-11-02`),
   `${now.time}`, `${now.stamp}` (`20261102-160433`, for file names: `now.time` has colons, which Windows refuses in a name); all but `now.iso` are the machine's local time. They are read when each step
   starts, so a name built from `${now.date}` in two steps can differ if the run crosses
   midnight. Substituted values are inserted as plain text and never expanded again, so braces in
   an API reply are safe. An unresolved `${...}` is **left as literal text**, not an error. The
   validator checks every reference.
6. **Only flat values.** `http.post` and `http.get` copy top-level string, number and boolean
   fields of a JSON reply into variables. Nested objects and arrays are not reachable.
   `file.read` and `clipboard.get` read a text file or the clipboard text into variables. A
   script still cannot read the screen.
7. **Wait by checking, never by a fixed time.** How long a window, a screen or a dialog takes
   depends on the PC and on how busy the app's system is, so a `delay` that works on one machine
   fails on another. After every step that opens or changes something, check for the result:
   `window.wait` for a window that opens, a **check loop** (`while`, `window.exists` or
   `file.exists`, `break` when it is there, a 500 ms `delay` between checks, `endwhile`) for
   anything else: a popup that closes, a title that is part of another, a file being written, or
   an action to repeat until it takes effect. The run goes on as soon as the check holds and
   fails with `LOOP_LIMIT` or `WINDOW_NOT_FOUND` when it never does. See
   `references/loops-and-conditions.md`, "Waiting: check, never sleep". A short `delay`
   (under 2 s) is allowed only where nothing can be checked (a window already open that takes
   typing a moment later, a context menu with no title); say why in its `description`. The
   validator warns on every `delay` outside a loop, so each one is a decision.
8. **Windows has one keyboard.** While a script runs, the machine should not be used by a
   person. Anything that steals focus (a Teams or Outlook notification, another window opening,
   a modal dialog such as Notepad's "save changes?" prompt) sends keystrokes to the wrong place
   or loses them. In testing, `Win+R` typed its command into an open Notepad document because a
   dialog and a notification held the focus. Resolve every dialog before the next step, and run
   on an idle, unlocked machine with notifications off.
9. **A window's title changes as you work, so match the title it has at that step.** Win 11
   Notepad is `Untitled - Notepad` when empty, then the first line of the text with a `*` while
   unsaved, then the file name once saved. Office apps do the same with the document name. This
   bites in a predictable place: typing retitles the window, so the very next `file.saveAs`
   must not still be looking for `Untitled - Notepad`. It will not find it, and `file.saveAs` is
   one of the two actions that fail outright when their window is missing.

   The sequence that works, verified:

   | Step | `window` / `windowTitle` to use |
   |---|---|
   | `notepad.type` into a new document | `Untitled - Notepad` |
   | `file.saveAs` straight after typing | `Notepad` (loose: the title is now the typed text) |
   | Anything after the save | `<file name> - Notepad` (exact and safe) |

10. **What is already open decides which titles exist.** A script that waits for
    `Untitled - Notepad` finds nothing when Notepad is already open on an unsaved file, because
    the window is called `*notes.txt - Notepad` instead. `notepad.type` then fails, since it is
    one of the two actions that fail outright when their window is missing. The same goes for
    Word, Excel and anything else that reuses one window or one process.

    **Verified**, twice over: the identical script failed with two unsaved Notepad windows open
    and succeeded minutes later once they were gone. Nothing in the script changed.

    So either run on a machine where the app is closed, or do not depend on the empty-document
    title at all: create the file first and open it by name, which gives a title you chose.

11. **A launcher is not the app.** Some apps ship a small stub that starts the real process and
    exits at once. `calc.exe` is 49 KB and does exactly that; the app that appears is
    `CalculatorApp` in a window titled `Calculator`. `app.launch` still works, and the window is
    still matched by title, but do not expect the process it started to still be running, and do
    not use `attachIfRunning` to reason about it. Match the **window title**, never the process.

## Which tool for the job

| I need to... | Use |
|---|---|
| Start a GUI app (`notepad.exe`, `explorer.exe`, `calc.exe`) | `app.launch` |
| Start a console tool, open a document, open a browser, run any command | Run dialog: `key {LWIN}r`, a check loop until `window.exists` `Run` has the `title` exactly `Run` (a plain `Run` would also match any title holding it), `type`, `key Enter` (**verified** with a fixed delay in place of the loop) |
| Put text into Notepad | `notepad.type` (clipboard paste) |
| Read a text file into variables | `file.read` |
| Read what was copied (Ctrl+C) in any app | `key Ctrl+C`, then `clipboard.get` |
| Use a value from an earlier step, same segment | `storeAs`, then `${name.field}` |
| Use a value from an earlier segment | `storeAs`, then `${param.name.field}` |
| Type short text into another app | `type` |
| Press a shortcut or special key | `key` |
| Save the open Notepad document to a path | `file.saveAs` |
| Create / copy / move / delete files and folders | A terminal segment (`tracto-terminal-rpa`), or the Run dialog with `cmd /c ...` (**verified**) or File Explorer keystrokes (**verified**) |
| Run a command and use its output or exit code | A terminal segment with `shell.run` (`tracto-terminal-rpa` skill) |
| Call a REST API or sheet-service | `http.get` / `http.post` (no request headers) |
| Work out a value (change a text, format a number, choose between values) | A terminal segment (`../tracto-terminal-rpa/references/recipes.md`) |
| Look a row up by value, add a report row (`/append`), send a mail (`integration-service` `/mail/send`) | `../tracto-terminal-rpa/references/recipes.md` |
| Do some steps only when something is true (inline flow) | `if` / `elseif` / `else` / `endif`, with a probe or an earlier output |
| Check whether a window, file or folder is there, without failing | `window.exists`, `file.exists` |
| Run or skip a whole stage (inline flow) | `when` on the segment |
| Decide by a rule too hard for `if` (inline flow) | `http.post` to a Go API with `storeAs`, then `if` on its answer |
| Repeat steps for each row, in one runtime (inline flow) | Step loop: `while`, `/row/next` with `storeAs`, `break` on `${next.done}`, the work, `/update`, `finally`, `endwhile` (`templates/inline-nested-loop.json`, segment 3) |
| Repeat several segments for each item, across runtimes (inline flow) | Segment loop: `loops` with `from`, `to`, `breakWhen` (`templates/inline-segment-loop.json`) |
| Items with sub-items (inline flow) | Segment loop for the items, step loop in one segment for the sub-items (`templates/inline-nested-loop.json`) |
| Repeat for each row or item, each its own run (main-child) | Main job `http.post` to sheet-service `/process/start`; one child job per item |
| Wait for a window to open | `window.wait` |
| Wait for anything else (a popup to close, a file to be written, an action to take effect) | A check loop: `while`, a probe, `break`, a 500 ms `delay` between checks, `endwhile` (`references/loops-and-conditions.md`, "Waiting: check, never sleep") |
| Switch to a window | `navigate` or `focus` |
| Click something | `click` with `window` + `offset`, only when no keyboard route exists |

## Files in this skill

- `references/actions.md`: every desktop action with parameters, outputs, behaviour and traps,
  and the `if` and loop markers.
- `references/recipes.md`: step-by-step patterns for common desktop jobs and for multi-segment
  flows, each marked verified or not.
- `references/loops-and-conditions.md`: the two architectures. **Inline flow**: step branches
  (`if` / `elseif` / `else` / `endif`), segment branches (`when`), a Go decision call, step loops
  (`while` ... `endwhile`), segment loops (`loops`) and a loop inside a loop, in one script. **Main-child architecture**: sheet-service running a child job per row from a main
  job that ends at once. Requests, rules, what is verified and what is not built.
- `references/scheduling.md`: what can start a run (a person, an Orchestrator schedule, a continuation, an event that is not built) and when the scheduler is the right choice; the schedule request, what it guarantees and what it does not, and how to write a script that runs unattended.
- `references/credentials.md`: typing or sending a password without putting it in the script: `${env:GP100_NAME}` (a group variable kept in the Orchestrator database, plain or backed by a secret; 100 is the group's number), the `GP<number>_` naming, masking.
- `references/limits.md`: what the runtime cannot do, workarounds, and what to ask the core team
  to add.
- `references/templates/*.json`: working scripts to copy. The verified ones from the table
  above are `skill-one-segment.json`, `skill-two-segments.json`, `skill-three-segments.json`
  and `skill-calculator.json`; `segmented-notepad-to-bing.json` is desktop then browser.
  Inline flow: the `inline-*.json` files, each a copy of a script that ran, listed with what they
  show in `references/loops-and-conditions.md`. `terminal-mix-main.json` / `terminal-mix-child.json`
  (main and child with terminal, browser and terminal segments), `many-sites-main.json` and
  `desktop-credential-check.json` (group variables in a desktop segment).
- `scripts/validate.js`: offline validator (needs only Node) for segmented and flat files.
  `scripts/actions.json`: the desktop action table it uses.

## Without the NeeliRPA repository

This skill writes and validates scripts without it. Running them needs a NeeliRPA installation:
the Orchestrator, a worker (runtime) of each kind the script uses, and `sheet-service` or
`integration-service` when the script calls them. None of these is part of the plugin. They come
from the NeeliRPA repository: ask Neelitech for it, or for the addresses of a running
installation.

A path that starts with `tracto/`, and a source file such as `StepTranslator.cs`, names a file of
that repository. With it, read the file there; without it, rely on this skill.
