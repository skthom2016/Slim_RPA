# Tracto Desktop Runtime — Action Catalog

Created: 2026-10-28 | Last updated: 2026-12-15

All parameter values are strings in JSON (the runtime casts to int/bool as needed).
`storeAs` is a universal optional parameter on any action — it namespaces that step's outputs into variables (e.g. `storeAs: "api"` → `${api.body}`, `${api.statusCode}`).

---

## `key`
Sends a keyboard shortcut or key press to the active window.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `key` | ✅ | Key string. Human-readable (`"Enter"`, `"Alt+F4"`, `"Ctrl+S"`) OR SendKeys syntax (`"{ENTER}"`, `"%{F4}"`, `"^s"`). Use `"{LWIN}s"` for Win+S. |
| `window` | ❌ | Partial window title to activate before sending. |

**Outputs:** `sendKeysValue`

**Key syntax cheatsheet:**
- `{LWIN}s` — Windows key + S (opens Search)
- `{ENTER}` — Enter
- `%{F4}` — Alt+F4
- `^s` — Ctrl+S
- `{F12}` — F12

---

## `type`
Types text into the active window using OS-level keystrokes.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `value` | ✅ | Text to type. Supports variable expansion: `"${api.body}"`. Use `\n` for newline. |
| `window` | ❌ | Partial window title to activate first. |

**Outputs:** `charactersTyped`

---

## `delay`
Pauses execution for a fixed duration.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `ms` | ✅ | Milliseconds to wait (max 30000). |

---

## `click`
Moves the mouse to screen coordinates and clicks.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `coordinates` | ✅ | `"x,y"` screen coordinates (e.g. `"960,540"`). |
| `window` | ❌ | Partial window title to activate first. |
| `rightClick` | ❌ | `"true"` for right-click (default: left-click). |

**Outputs:** `x`, `y`

---

## `scroll`
Scrolls the mouse wheel at a screen position.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `coordinates` | ✅ | `"x,y"` screen coordinates. |
| `delta` | ❌ | Wheel delta — positive = scroll up, negative = down (default: `"120"`). |
| `window` | ❌ | Partial window title to activate first. |

---

## `navigate`
Brings a window to the foreground by matching its title.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `window` | ✅ | Partial window title to match (case-insensitive). |

**Outputs:** `windowHandle`

---

## `focus`
Activates a control or window for subsequent input.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `window` | ❌ | Partial window title to activate. |
| `target` | ❌ | Control / automation ID (informational, used in logs). |

**Outputs:** `windowHandle`

---

## `app.launch`
Launches a Windows application (or attaches to an existing instance).

| Parameter | Required | Description |
|-----------|----------|-------------|
| `executable` | ✅ | Process name or full path (e.g. `"notepad"` or `"C:\\Windows\\notepad.exe"`). |
| `args` | ❌ | Space-separated command-line arguments. |
| `timeoutMs` | ❌ | Max wait for process to idle (default: `"10000"`). |
| `attachIfRunning` | ❌ | `"true"` to attach to existing process before launching. |

**Outputs:** `processId`, `windowTitle`

---

## `http.get`
Makes an HTTP GET request and stores the response. Works the same in desktop, browser and terminal segments.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `url` | ✅ | Full URL including query string. |
| `timeoutMs` | ❌ | Request timeout in ms (default: `"30000"`). |
| `storeAs` | ❌ | Variable namespace prefix for outputs (e.g. `"api"`). |

**Outputs:** `statusCode`, `body`, `json` (only when the reply is valid JSON), and every top-level string, number and boolean field of a JSON object reply (`${api.status}`). Booleans read `true` / `false`. A reply that is not 2xx fails the step.

**Variable chaining example:**
```json
{ "action": "http.get", "parameters": { "url": "http://localhost:3000/api/hello", "storeAs": "api" } }
{ "action": "type",     "parameters": { "value": "${api.body}" } }
```

---

## `http.post`
Makes an HTTP POST request with a body and stores the response. Works the same in desktop, browser and terminal segments.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `url` | ✅ | Full URL. |
| `body` | ❌ | Request body. With a JSON content type, a `${...}` value that lands inside a JSON string is escaped, so a quote, backslash or line break in it cannot break the body; a value outside a string goes in as written (`"row":${next.row}`). A body that is not valid JSON once filled in fails the step and nothing is sent. Any other content type is sent as written. |
| `contentType` | ❌ | Default `application/json`. |
| `timeoutMs` | ❌ | Default `"30000"`. |

**Outputs:** `statusCode`, `body`, `json`, and every top-level string/number/boolean field of a JSON object reply (so `${storeAs.field}` works). A non-2xx reply fails the step.

```json
{ "action": "http.post", "parameters": {
    "url": "http://localhost:5090/update",
    "body": "{\"source\":{\"path\":\"${param.sheet}\",\"sheet\":\"Invoices\"},\"rows\":[{\"row\":${param.row},\"values\":{\"Item\":\"${item}\"}}]}",
    "storeAs": "saved" } }
```

In a terminal segment `${env:GP100_X}` may be used in `url` and `body`; `${secret:...}` may not. Neither nested objects nor arrays in a reply are reachable.

---

## `notepad.type`
Pastes text into Notepad through the clipboard. Use for long or multi-line text.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `text` | ✅ | Text to paste. Use `
` for new lines. |
| `windowTitle` | ❌ | Partial title to match (default `"Notepad"`). |

**Outputs:** `charactersTyped`

---

## `file.saveAs`
Saves a document via the host application's Save As dialog (Ctrl+S).

| Parameter | Required | Description |
|-----------|----------|-------------|
| `filePath` | ✅ | Full destination path including filename (e.g. `"%USERPROFILE%\\Downloads\\output.txt"`). Env vars expanded. |
| `windowTitle` | ❌ | Window title to trigger Save As on (default: `"Notepad"`). |
| `overwrite` | ❌ | `"true"` to auto-dismiss "file exists" dialog (default: `"true"`). |
| `saveAsShortcut` | ❌ | SendKeys to open Save As (default: `"^s"`; use `"{F12}"` for Excel). |

**Outputs:** `savedPath`, `fileSizeBytes`

---

## `file.read`
Reads a text file into variables.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | ✅ | Full path of the file. `%USERPROFILE%`-style variables are expanded. |
| `maxChars` | ❌ | Longest text returned (default: `"100000"`). |
| `storeAs` | ❌ | Variable namespace prefix for outputs (e.g. `"doc"`). |

**Outputs:** `text` (content with line endings normalised to `\n`, trailing blank lines and spaces removed), `firstLine` (first non-empty line), `lineCount`.

Fails with `NOT_FOUND` when the file does not exist and `EXECUTION_FAILED` when it is larger than 5 MB or cannot be read. UTF-8 and UTF-8/16/32 with a byte-order mark are read correctly.

```json
{ "action": "file.read",    "parameters": { "path": "C:\\data\\input.txt", "storeAs": "doc" } }
{ "action": "notepad.type", "parameters": { "text": "${doc.firstLine}" } }
```

---

## `clipboard.get`
Reads the text on the clipboard into variables. Copy first in the source application (for example `key` `Ctrl+A`, `key` `Ctrl+C` with that application's `window`, then a short `delay`).

| Parameter | Required | Description |
|-----------|----------|-------------|
| `storeAs` | ❌ | Variable namespace prefix for outputs (e.g. `"note"`). |

**Outputs:** `text` (line endings normalised to `\n`, trailing blank lines and spaces removed), `firstLine` (first non-empty line).

Fails with `EXECUTION_FAILED` when the clipboard holds no text.

---

## `window.wait`
Waits until a window whose title contains `window` is open, then brings it to the front. Fails the step, and so the run, with `WINDOW_NOT_FOUND` when it does not appear within `timeoutMs`. Put it after every step that opens a screen or a dialog, so the next keys are not sent blind.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `window` | ✅ | Part of the window title, case-insensitive |
| `timeoutMs` | ❌ | How long to wait. Default `30000`, at most `300000`. A value that is not a whole number in that range fails the step with `CONFIGURATION` |
| `activate` | ❌ | `"false"` leaves the window where it is. Default `"true"` |
| `storeAs` | ❌ | Variable namespace prefix for outputs |

**Outputs:** `windowTitle` (the full title found), `waitedMs` (how long it took).

```json
{ "action": "window.wait", "parameters": { "window": "General Table Display", "timeoutMs": "30000" } }
```

It sees only that the window exists, not that its content has loaded; a short `delay` after it still helps on slow screens. It cannot wait for a window to close.

All actions that take a `window` skip hidden windows and tool windows (tooltips, floating palettes).

---

## `window.exists`
Stores whether a window whose title contains `window` is open. Never fails because it is absent, so an `if` can act on the answer.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `window` | ✅ | Part of the window title, case-insensitive |
| `waitMs` | ❌ | Keep looking this long before answering `false`. Default `0`, at most `300000` |
| `storeAs` | ❌ | Variable namespace prefix for outputs |

**Outputs:** `found` (`"true"` or `"false"`), `title` (the full title, or empty).

---

## `file.exists`
Stores whether a file or folder is at `path` (`%VARIABLES%` expanded). Never fails because the path is missing.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | ✅ | Full path of the file or folder |
| `type` | ❌ | What counts: `any` (default), `file` or `folder` |
| `waitMs` | ❌ | Keep looking this long before answering `false`. Default `0`, at most `300000` |
| `storeAs` | ❌ | Variable namespace prefix for outputs |

**Outputs:** `found` (`"true"` or `"false"`), `kind` (`file`, `folder` or empty), `sizeBytes` (a file's size; empty for a folder).

---

## `if`, `elseif`, `else`, `endif`
Block markers in desktop, browser and terminal segments. The steps after `if`, up to its next `elseif`, `else` or `endif`, run only when its condition holds. An `elseif` is checked only when every `if` and `elseif` above it in the same block did not hold. The steps between `else` and `endif` run when none held. Blocks nest; `elseif` and `else` are optional, `else` comes last. Every runtime pairs the markers before the first step and fails the run if they do not match.

| Parameter (`if`, `elseif`) | Required | Description |
|-----------|----------|-------------|
| `left` | ✅ | Value to test, usually a `${...}` |
| `op` | ✅ | `equals`, `notEquals`, `contains`, `startsWith`, `endsWith`, `isEmpty`, `notEmpty`, `gt`, `gte`, `lt`, `lte` |
| `right` | ❌ | Value to compare with; not used by `isEmpty` and `notEmpty` |
| `ignoreCase` | ❌ | `"true"` compares text without case, for every condition. Default `"false"` |
| `left2` … `left9`, `op2` … `op9`, `right2` … `right9` | ❌ | More conditions, numbered from 2 |
| `match` | ❌ | `all` (default: every condition must hold) or `any` (one is enough) |

A `${...}` that is not set fails the step (`CONFIGURATION`); `${env:...}` and `${secret:...}` are refused. `gt`, `gte`, `lt` and `lte` fail the step when a side is not a number. Steps in the branch not taken are neither run nor reported.

```json
{ "action": "window.exists", "parameters": { "window": "Confirm Save As", "waitMs": "2000", "storeAs": "replace" } },
{ "action": "if",    "parameters": { "left": "${replace.found}", "op": "equals", "right": "true" } },
{ "action": "key",   "parameters": { "key": "%y", "window": "Confirm Save As" } },
{ "action": "else" },
{ "action": "delay", "parameters": { "ms": "200" } },
{ "action": "endif" }
```

What to branch on in each runtime: desktop `window.exists` and `file.exists`; browser `exists` (below); terminal any `shell.run` output, such as `${x.value}` or `${x.exitCode}` (list the code in `okExitCodes` so it does not fail the step).

## `while`, `break`, `continue`, `finally`, `endwhile`
Loop markers in desktop, browser and terminal segments. The steps between `while` and `endwhile` run again and again. Every loop needs a way out: a condition on its `while`, or a `break` inside it; a loop with neither is refused before the first step. Loops nest inside `if` blocks and `if` blocks inside loops, but blocks may not overlap.

| Marker | Parameters | Meaning |
|---|---|---|
| `while` | Optional condition (the keys of `if`), `maxIterations`, `timeoutMinutes`, `onError` | Start of the loop. A condition is checked before each pass; without one the loop runs until a `break` |
| `break` | Optional condition | Leave the loop now, without running `finally` |
| `continue` | Optional condition | End this pass, run `finally`, start the next |
| `finally` | none | Optional, directly inside its loop. Its steps run at the end of every pass, also after a failed step |
| `endwhile` | none | End of the loop |

| `while` option | Default | Description |
|---|---|---|
| `maxIterations` | `100000` | After this many passes the run fails with `LOOP_LIMIT` |
| `timeoutMinutes` | none | After this long the run fails with `LOOP_TIMEOUT` |
| `onError` | `continue` | `continue`: a failed step ends only its pass. `stop`: it fails the run |

Inside the loop: `${loop.index}` (pass number from 1), `${loop.failed}` (`true`/`false`, for `finally`), `${loop.error}` (the failed step's error). Values stored inside the loop are removed at the start of every pass. The first 20 passes are logged step by step, later ones one line per pass; failed steps are always logged.

```json
{ "action": "while",     "parameters": { "maxIterations": "5000" } },
{ "action": "http.post", "parameters": { "url": "http://localhost:5090/row/next", "body": "{\"source\":{\"path\":\"C:\\\\data\\\\inv.xlsx\",\"sheet\":\"Invoices\"}}", "storeAs": "next" } },
{ "action": "break",     "parameters": { "left": "${next.done}", "op": "equals", "right": "true" } },
{ "action": "type",      "parameters": { "value": "${next.Id}" } },
{ "action": "endwhile" }
```

The sheet service's `/row/next` hands out one row at a time and marks it `Working`; see `sheet-service/README.md`. Design: `docs/loop-design.md`.

## Browser `exists`
Whether an element is on the page. Takes the element as any browser step names it (`role` + `name`, `label`, `css`, ...) and `waitMs` (0 to 300000, default 0): it waits up to that long for the element to appear. It never fails when the element is missing. Outputs `found` (`true`/`false`), `count` (visible matches) and `value` (same as `found`). Full name `browser.element.exists`.

```json
{ "action": "exists", "parameters": { "role": "button", "name": "Accept", "waitMs": "2000", "storeAs": "banner" } },
{ "action": "if",     "parameters": { "left": "${banner.found}", "op": "equals", "right": "true" } },
{ "action": "click",  "parameters": { "role": "button", "name": "Accept" } },
{ "action": "endif" }
```

---

## Built-in Variables (always available, no `storeAs` needed)

| Variable | Value |
|----------|-------|
| `${now.iso}` | UTC timestamp — `2026-10-26T14:30:00.000Z` |
| `${now.local}` | Local datetime — `2026-10-26 14:30:00` |
| `${now.date}` | Local date — `2026-10-26` |
| `${now.time}` | Local time — `14:30:00` |
| `${now.stamp}` | Local date and time for file names — `20261026-143000` |

---

## Job parameters and outputs

A run can carry named values. Any parameter value of any action may use them as `${param.name}`.

| Source of a parameter | Example |
|-----------------------|---------|
| The `params` object of a segmented script (default values) | `"params": { "notePath": "C:\\data\\a.txt" }` → `${param.notePath}` |
| The `params` of `POST /jobs` (override the defaults) | `{"params": {"notePath": "C:\\data\\b.txt"}}` |
| Outputs of an earlier segment | `storeAs: "note"` on a `clipboard.get` → `${param.note.firstLine}` in a later segment |

When a run finishes, the host reports its outputs to the Orchestrator: the desktop Host reports every `storeAs` output (`name.field`); the browser host reports the stored value as `name` and `name.value`. `GET /jobs/{runId}` returns `params` and `outputs`.

---

## Segmented scripts

A segmented script runs several scripts in order, each on its own runtime. It replaces the top-level `targetRuntime` and `steps` with `segments`.

```json
{
  "id": "notepad-to-bing",
  "name": "Notepad To Bing",
  "version": "1.0.0",
  "params": { "notePath": "C:\\data\\search-text.txt", "noteName": "search-text.txt" },
  "segments": [
    { "name": "Read the note", "runtime": "desktop", "steps": [ { "stepNumber": 1, "action": "..." } ] },
    { "name": "Search Bing",   "runtime": "browser", "steps": [ { "stepNumber": 1, "action": "..." } ] }
  ]
}
```

| Field | Rules |
|-------|-------|
| `id`, `name`, `version` | Same rules as a flat script. When published, `id` and `version` equal the artifact id and version. |
| `params` | Optional object of string (number, boolean or null) defaults. |
| `segments` | Non-empty array. |
| `segments[].name` | Optional label. |
| `segments[].runtime` | `desktop`, `browser` or `terminal`. |
| `segments[].steps` | Non-empty array of flat steps for that runtime; `stepNumber` restarts at 1 in every segment. |

Execution: `POST /jobs` on a segmented script returns one parent run. The Orchestrator queues segment 1 for a worker of its runtime; when it succeeds, segment 2 is queued with the parameters plus every output so far, and so on. A segment that fails or is cancelled ends the parent run with that state, and later segments stay `PENDING`. `GET /jobs/{runId}` lists each segment with `index`, `name`, `runtime`, `runId`, `state` and `outputs`. Each segment is stored as a hidden artifact `<id>.seg<n>`.

The script is uploaded wrapped as `{"schemaVersion":"1","script":{...}}` inside the base64 payload (see `tracto/CLAUDE.md`).
