---
name: tracto-browser-rpa
description: Use when asked to create, edit, clean, review or validate a Tracto browser segment or browser RPA script (the JSON the Browser Runtime executes with Playwright): opening pages, filling and typing into fields, clicking, selecting, checking, waiting, asserting, reading text, values or attributes off a page, and downloading a file from a page or uploading one into a file field. Covers signing in without putting a password in the script: a secret and group variables kept in the Orchestrator (one site or hundreds), a signed-in browser profile, or a secret on the worker. Also covers a flow that mixes browser and desktop segments and passes values between them; for the desktop segment's own actions use the tracto-desktop-rpa skill. A flow may also contain terminal segments (PowerShell, cmd or bash commands, docker and other command-line tools); write those with the tracto-terminal-rpa skill. Covers the inline flow (if / elseif / else / endif, a segment when, a Go API answer branched on, while loops inside a segment and loops over segments, all in one script with no child jobs) and the main-child architecture (a Go service running one child job per item). Not for publishing or running.
---

# Tracto browser RPA scripts

Created: 2026-11-06 | Last updated: 2026-12-31

A script is one JSON file holding an ordered list of **segments**, each with an ordered list of
**steps**. The Browser Runtime runs a browser segment's steps top to bottom in Playwright
Chromium, naming elements by what they are rather than where they sit.

A flow can be:

- **one browser segment**, which may be written in the short flat form;
- **several browser segments**, each a stage of the same job;
- **browser and desktop segments mixed**, passing values between them. Write the desktop
  segments with the `tracto-desktop-rpa` skill; the shapes and the hand-off are identical;
- **browser and terminal segments mixed** (and desktop too): a terminal segment runs commands
  (PowerShell, cmd, bash, docker) and passes their output on. Write it with the
  `tracto-terminal-rpa` skill. Example: `references/templates/terminal-mix-main.json` and `terminal-mix-child.json` (terminal, browser, terminal).

Everything here was checked against `TractoRuntime.Browser.Host/StepTranslator.cs`, which
rejects a bad script before a browser opens. Where something was run on a live worker it says
**verified**.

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

1. Decide the **architecture** (above) and the **segments**: one per stage that can stand on its own.
2. Decide how the site is reached: signed in through a profile, or not signed in at all. Read
   `references/credentials.md` before writing any sign-in step. When the secrets and group do
   not exist yet, give the user its setup checklist and wait for the group number.
3. Break each segment into steps: navigate, wait, act, read.
4. For each step pick the action from the table in `references/recipes.md`, check its mandatory
   parameters in `references/actions.md`, and name its element by role, label or placeholder
   before reaching for CSS. Start from a recipe when one fits.
5. Write the file with a file-writing tool (not a shell heredoc: shells halve backslashes).
   Start from `references/templates/` when one fits.
6. Validate: `node "${CLAUDE_PLUGIN_ROOT}/skills/tracto-browser-rpa/scripts/validate.js" <file>.json`.
   Fix all `ERROR`s and read every `warn`.
7. Hand back the file with: what each step does, what must be true beforehand (the profile
   signed in, secrets set on the worker), and what to check after a run. Do not publish or run it.

## The format

```json
{
  "id": "price-check",
  "name": "Price Check",
  "version": "1.0.0",
  "params": { "query": "Wonderla" },
  "segments": [
    {
      "name": "Search and read the first result",
      "runtime": "browser",
      "mode": "headed",
      "steps": [
        { "stepNumber": 1, "action": "navigate", "description": "Open Bing",
          "parameters": { "url": "https://www.bing.com/" } },
        { "stepNumber": 2, "action": "fill", "description": "Type the search",
          "parameters": { "placeholder": "Search the web", "value": "${param.query}" } },
        { "stepNumber": 3, "action": "while", "description": "Press Enter until results show",
          "parameters": { "maxIterations": "5", "onError": "stop" } },
        { "stepNumber": 4, "action": "press", "description": "Search",
          "parameters": { "placeholder": "Search the web", "key": "Enter" } },
        { "stepNumber": 5, "action": "exists", "description": "Did the results come?",
          "parameters": { "css": "#b_results .b_algo h2 >> nth=0", "waitMs": "4000", "storeAs": "results" } },
        { "stepNumber": 6, "action": "break", "description": "They did",
          "parameters": { "left": "${results.found}", "op": "equals", "right": "true" } },
        { "stepNumber": 7, "action": "endwhile", "description": "End of the loop" },
        { "stepNumber": 8, "action": "getText", "description": "Read the first heading",
          "parameters": { "css": "#b_results .b_algo h2 >> nth=0", "storeAs": "headline" } }
      ]
    }
  ]
}
```

- Top level: `id`, `name`, `version`, optional `params`, `segments`. **No top-level
  `targetRuntime` and no top-level `steps`.** The runtime is named inside each segment.
- A browser segment takes `runtime`, `steps`, optional `name`, optional `when` (the segment runs only
  when its condition holds; see the desktop skill, `references/loops-and-conditions.md`), and two of its own:
  **`mode`** (`headed` or `headless`, overriding the host's own setting) and **`profile`**
  (a signed-in browser folder; see `references/credentials.md`). Neither is valid on a desktop
  segment.
- Each step has `stepNumber` (restarting at 1 in every segment), `action`, `parameters` and
  `description`. **Every step needs a description**, also `else`, `endif`, `finally` and
  `endwhile`: the Designer rejects a script without one. A `condition` field is accepted and ignored.
- **Every parameter value is a string**, including numbers: `"ms": "800"`, `"limit": "5"`.
- Save the file as `<id>_<version>.json`. Do not write a `{"schemaVersion","script"}` envelope;
  publishing adds it.

A single browser segment may be written flat with `"targetRuntime": "browser"` and a top-level
`steps`, which is what a recording produces. It behaves exactly the same.

## Naming the element

Every action that works on an element needs exactly one way of naming it. They are tried in
this order, and the first that matches **exactly one** element wins:

| Parameter | Matches | Use when |
|---|---|---|
| `role` (+ `name`) | ARIA role and accessible name | First choice. `role: button`, `name: Send` |
| `label` | A form label, or `aria-label` | A field with a visible label |
| `placeholder` | Placeholder text | An input with no label |
| `testId` | `data-testid` | The page sets one |
| `text` | Visible text | Nothing better is available |
| `css` | CSS selector | Last resort. May be switched off by host policy |
| `xpath` | XPath | CSS cannot express it |

Four rules that decide whether a step works:

1. **Values are matched whole.** `name: "New"` finds the element whose accessible name is
   exactly `New`, not `Newsletters`. The same goes for `label`, `placeholder` and `text`.
   Naming only part of a value gives **not found**, not a lucky match.
2. **Two matches is a failure, not a choice.** The runtime never clicks the first of several.
   Narrow it with `role` + `name`, a `css` with `>> nth=0`, or a more specific value.
3. **`name` only works with `role`.** On its own it is rejected; it describes a role rather
   than standing alone.
4. **A generated id is not a selector.** Many apps rebuild ids per session
   (`MSG_66b5df4d3f8_SUBJECT`). Match the stable part: `css: "input[id$='_SUBJECT']"`.

## Getting values in, and passing them on

Identical to a desktop flow, so the two mix freely.

**Into the first segment:** `params` at the top of the file are the inputs and their defaults,
read anywhere as `${param.name}`. A job overrides any of them when it is submitted.

**Between steps and segments:** a step with `storeAs` publishes its outputs.

| Reading from | Written as | Example |
|---|---|---|
| A later step in the **same** segment | `${name.field}` | `${headline.value}` |
| A later **segment** | `${param.name.field}` | `${param.headline.value}` |

`getText`, `getValue` and `getAttr` each publish one field, `value`. `getTexts` publishes
`value` and also `count`, how many elements it read. `download` publishes `path`, `fileName`
and `size` of the saved file (and `value`, the same as `path`); `upload` publishes `path`. Every
other action publishes nothing, so a `storeAs` on one does nothing.

Getting the prefix wrong does not fail the run: the reference is left in the page or the file
exactly as written. The validator catches it.

**Verified:** a browser segment read a Bing result heading with `getText` and `storeAs`, and a
desktop segment after it typed `${param.headline.value}` into Notepad and saved it.

## Signing in

**Never put a password in a script.** Three supported ways, all in
`references/credentials.md`:

1. **An environment variable from the Orchestrator** — for a site with a user id and a password
   (one site or hundreds), an API key, or any plain setting. People keep the password on the
   Secrets page, then add variables to a group on the Groups page: a plain value
   (`ACME_USERNAME`) or a variable that points at a secret (`ACME_PASSWORD`). The group lists the
   scripts that may read it. These are the script's environment variables: they live in the
   Orchestrator database, never in a service's `.env` or `PORT`-style settings. Each group has a
   number (100, 101, ...) shown on the group page, and a variable's full name is
   `GP<number>_<name>`, so names never clash between groups. Ask the user for the number. The
   script writes `${env:GP100_ACME_USERNAME}` and `${env:GP100_ACME_PASSWORD}`. After the prefix
   the name is written out or built from job parameters (`${env:GP100_${param.site}_PASSWORD}`).
   The run fails at once, naming the variable, if the script may not read it. Secret values are
   masked in every log and output, and a secret cannot be stored as an output.
2. **A signed-in profile** — a person signs in once with `dotnet run -- --login <profile>`, and
   the segment names that `profile`. The script holds no password. One run at a time per
   profile, and sign-ins expire.
3. **`${secret:NAME}`** — read from the environment variable `TRACTO_SECRET_NAME` on the worker
   machine, never logged, and the run is refused before a browser opens if it is not set. For
   sites that keep no cookie and demand a login every visit.

Without a profile every run gets an empty browser with nothing signed in, which is the right
choice for a search or any public page and lets several runs go at once.

## Core rules

1. **Steps run in order, except where a branch or a loop says otherwise** (`if` / `elseif` /
   `else` / `endif`, a segment's `when`, `while` ... `endwhile`, the script's `loops`). The first
   failure stops the run and the segments after it never start, unless it is inside a loop with
   `onError` `continue`. No retries. Read `references/loops-and-conditions.md`
   before writing anything that repeats or branches, and pick **inline flow** or **main-child
   architecture** (above).
   - **Inline flow:** branch with `if`, usually on the `exists` probe:
     `{ "action": "exists", "description": "Look for the Accept button", "parameters": { "role": "button", "name": "Accept", "waitMs": "2000", "storeAs": "banner" } }`
     stores `found` (`true`/`false`) and `count`, and never fails when the element is missing.
     A `when` on the segment runs or skips it as a whole. A rule too hard for `if` is asked of a
     Go API with an `http.post` step (here or in an earlier segment); branch on its answer. Always
     write the `else`. No child job is queued.
   - **Inline flow, loops:** `while` ... `endwhile` repeats steps in this segment (**step loop**);
     `loops` at the top of the script repeats a range of segments in any runtimes (**segment loop**).
     Each pass asks a Go API for one item (sheet-service `/row/next`, stored as `next`) and a
     `break` on `${next.done}` (or the segment loop's `breakWhen`) leaves when none is left. A
     `finally` part (or `finallyFrom` segment) marks a failed item; a failed item ends only its pass.
     A step loop keeps the browser open and signed in between items: sign in once before the
     `while` (verified, `references/templates/inline-step-loop-sheet.json`).
   - **Main-child architecture:** when each item must be its own run, to repeat for each item (rows of a sheet, invoices in a PDF,
     files in a folder, records from an API), write a small child script for one item (the item
     arrives as `${param.<name>}`, the results leave as `storeAs`), and let a main job start a
     sheet-service batch that runs the child once per item. If no API reads that kind of source
     yet, say so and create the matching API first. Go may also pick which child runs; no such
     branch API exists yet, so say so and design it first.
   - Do not copy steps N times when N can change.
   - **A script that must run at a time or on a repeating pattern (daily, hourly, weekly, on the
     1st) is started by an Orchestrator schedule, not by anything inside the script.** Read
     `references/scheduling.md` for when a schedule, a continuation or a batch is the right choice.
2. **A bad script is rejected before a browser opens.** An unknown action, a missing required
   parameter, a step with no element, a `name` without a `role`, a missing secret: all are
   refused up front, so the failure names the step rather than a timeout.
3. **Not found and ambiguous are both failures.** A locator that matches nothing fails with
   `TARGET_NOT_FOUND`; one that matches several fails rather than guessing.
4. **Wait by checking, never by a fixed time.** How long a page takes depends on the network
   and on how busy the site is, so a `delay` that works once fails on another day. Every action
   already waits for its own element; `navigate` waits for DOM ready, not for the page to settle.
   For anything else, check: `wait` on the element you need next, or a **check loop** (`while`,
   `exists`, `break` when it shows the step is done, `endwhile`); see
   `references/loops-and-conditions.md`, "Waiting: check, never sleep". When an action is
   sometimes lost, repeat it inside the loop until its effect shows: pressing Enter straight
   after `fill` on Bing is swallowed while the page attaches its handlers, so the example above
   presses, checks for results, and presses again only when none came. A `delay` belongs only
   between checks inside a loop, or, short, where nothing can be checked; the validator warns on
   any other.
5. **`fill` replaces, `type` presses keys.** Use `type` when the page reacts as you type, such
   as an autocomplete or a recipient box; `fill` sets the value in one go and may open no
   suggestion list at all.
6. **A browser `delay` caps at 60000 ms**, where a desktop one caps at 30000.
   **`fill`, `type` and `select` refuse an empty value**, which fails the step. A
   value that may be empty is filled inside `if` … `notEmpty` (`references/actions.md`).
7. **Only flat text comes back.** A read publishes a single `value`. There is no way to read a
   whole table into structured data; `getTexts` joins several elements into one string with a
   separator.
8. **Evidence on failure.** The host logs the page URL and title and saves a screenshot under
   `bin/Debug/net10.0/evidence/<runId>-<stepId>.png`. Look there first.
9. **Google refuses automated Chromium** with a CAPTCHA page. The runtime does not solve
   CAPTCHAs. Bing works.
10. **Files stay inside the worker's file roots.** `download` saves and `upload` reads only
    inside the folders in `BROWSER_FILE_ROOTS` on the browser worker (default: the Downloads
    folder of the user running it). Anything else fails with `POLICY_DENIED` before a byte is
    written. A downloaded file is on the **browser worker's** machine; a desktop segment can use
    its path only when it runs on the same machine or the folder is shared.

## Which action for the job

| I need to... | Use |
|---|---|
| Open a page | `navigate` (absolute URL) |
| Put text in a field | `fill` |
| Type so the page reacts, for autocomplete | `type` |
| Press a key, with or without a field | `press` (`Enter`, `Tab`, `Control+a`) |
| Click, double-click, hover, scroll | `click`, `dblclick`, `hover`, `scroll` |
| Tick a box, choose from a `<select>` | `check` / `uncheck`, `select` |
| Wait for something to appear | `wait` |
| Check there is exactly one of something | `find` |
| Read text, a field value, an attribute | `getText`, `getValue`, `getAttr` |
| Read every matching element at once | `getTexts` (with `limit`, `separator`) |
| Check the page is as expected | `assert` (`visible`, `enabled`, `checked`, `urlEquals`, `textEquals`) |
| Wait for something to appear, change or go away | `wait` on it, or a check loop with `exists` |
| Pause between checks inside a loop | `delay` |
| Save a file the page offers (report, export, invoice) | `download` (the button or link, optional `folder`, `storeAs`) |
| Put a file into an upload or import field | `upload` (the field or its button, `path`), then `click` the page's submit |
| Sign in with a stored user id and password | `${env:GP100_NAME_USERNAME}`, `${env:GP100_NAME_PASSWORD}` in `fill` (100 = the group's number) |
| Use a value in a later desktop or terminal segment | `storeAs`, then `${param.name.value}` there |
| Call an API | `http.get` / `http.post` (no request headers) |
| Work out a value, look a row up, add a report row, send a mail | `../tracto-terminal-rpa/references/recipes.md` |

## Files in this skill

- `references/actions.md`: every action with its mandatory and optional parameters, what it
  publishes, and its traps.
- `references/recipes.md`: worked patterns — a search, a sign-in either way, an autocomplete
  field, a form, reading a list, asserting, handing a value to a desktop segment, downloading
  and uploading a file — each marked
  verified or not.
- `references/loops-and-conditions.md`: the two architectures. **Inline flow**: step branches,
  segment branches (`when`), a Go decision call, step loops, segment loops and a loop inside a
  loop, in one script. **Main-child architecture**: a
  main job, a Go API and a child job per item. Requests, rules, what is verified and what is not built.
- `references/scheduling.md`: what can start a run (a person, an Orchestrator schedule, a continuation, an event that is not built) and when the scheduler is the right choice; the schedule request, what it guarantees and what it does not, and how to write a script that runs unattended.
- `references/credentials.md`: signing in without a password in the script: the credential store, a signed-in profile, a worker secret.
- `references/limits.md`: what the runtime cannot do, and what to ask for.
- `references/templates/*.json`: scripts to copy. `inline-step-loop-sheet.json` is the inline
  flow's step loop in one browser segment: sign in once, then every row of a sheet (`/row/next`,
  `break`, `/update`, a `finally` that marks a failed row), copied from a verified run.
  The other inline flow templates (`inline-*.json`) and the table describing them are in
  `references/loops-and-conditions.md`.
- `scripts/validate.js`: offline validator (needs only Node) for flat and segmented files.
  `scripts/actions.json`: the action table it uses.

For a desktop segment's own actions, window titles and file handling, use the
`tracto-desktop-rpa` skill.

## Without the NeeliRPA repository

This skill writes and validates scripts without it. Running them needs a NeeliRPA installation:
the Orchestrator, a worker (runtime) of each kind the script uses, and `sheet-service` or
`integration-service` when the script calls them. None of these is part of the plugin. They come
from the NeeliRPA repository: ask Neelitech for it, or for the addresses of a running
installation.

A path that starts with `tracto/`, and a source file such as `StepTranslator.cs`, names a file of
that repository. With it, read the file there; without it, rely on this skill.
