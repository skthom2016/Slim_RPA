# Actions

Created: 2026-11-02 | Last updated: 2026-12-31

Seventeen desktop actions exist, plus the block markers `if`, `elseif`, `else`, `endif` and the loop markers `while`, `break`, `continue`, `finally`, `endwhile`. Anything else fails with `UnknownAction:<name>`. (A browser segment of a segmented script uses the browser runtime's own actions, which are not listed here.) All parameter values are strings. Every action also accepts `storeAs` (a name) to expose its outputs as `${name.output}`; without `storeAs` the outputs go to bare names such as `${statusCode}`, which collide between steps, so always set `storeAs` when you will use an output.

Job parameters: a job can carry named values (a segmented script's `params`, the `params` of `POST /jobs`, and the outputs of earlier segments). Any parameter value of any action may use them as `${param.name}`; the validator warns when a name is not declared.

Error categories you will see in the runtime log: `CONFIGURATION` (a required parameter is missing or malformed), `NOT_FOUND` (window not found), `WINDOW_NOT_FOUND` (`window.wait` gave up), `EXECUTION_FAILED` (the action threw or an HTTP call returned non-2xx), `TIMEOUT`.

Window parameters (`window`, `windowTitle`) are case-insensitive substrings of a window's title. The first match in Windows' window order wins. Hidden windows and tool windows (tooltips, floating palettes) are skipped. Be specific.

---

## `app.launch`
Starts a program through the Windows shell and waits until it is idle.

| Parameter | Required | Notes |
|---|---|---|
| `executable` | yes | Program name or full path: `"notepad.exe"`, `"explorer.exe"`, `"C:\\Windows\\System32\\calc.exe"` |
| `args` | no | Split on spaces into separate arguments. A path with a space cannot be passed. |
| `timeoutMs` | no | Wait for idle, default `"10000"` |
| `attachIfRunning` | no | `"true"`: attach to an already running process with that name instead of starting one. Fails over to launching if none is found. |

Outputs: `processId`, `windowTitle`.

Works (**verified**): `notepad.exe`; `explorer.exe` with a folder path as `args` opens that folder.

**Does not work for these, even though they may start:**
- **Console programs** (`cmd.exe`, `powershell.exe`, `robocopy.exe`, `xcopy.exe`): the command runs but the step fails, because the runtime waits for a window message queue. **Verified.** Use the Run dialog recipe.
- **Document paths** (`.pdf`, `.docx`, `.xlsx`, `.txt`): needs a registered default app and fails otherwise. On the test machine, `.pdf` pointed to an uninstalled Acrobat and the step failed. **Verified.** Open documents with an explicit program from the Run dialog.
- **Browsers already running** (`msedge.exe`, `chrome.exe`): the window opens but the step fails, because several processes share the name and the runtime cannot pick one. **Verified** with Edge.
- Programs that hand off to an existing instance and exit (modern Notepad does this and is handled; others may not be).

Win 11 Notepad is a tabbed app with session restore. Launching it may open a new window or add a tab to an existing window, and restored tabs from earlier sessions can already be present. The window title shows the active tab only, and it is the **first line of the text** while unsaved (`*Hello - Notepad`), `Untitled - Notepad` while empty, and the file name once saved (`note1.txt - Notepad`).

---

## `notepad.type`
Pastes text into a window using the clipboard (`Ctrl+V`). The right way to enter long or multi-line text.

| Parameter | Required | Notes |
|---|---|---|
| `text` | yes | Use `\r\n` for line breaks in the JSON string. `${...}` is expanded. |
| `windowTitle` | no | Default `"Notepad"`. Any title substring. |

Outputs: `charactersTyped`.

Fails (`NOT_FOUND`) if no window matches. It overwrites the clipboard. Appends at the caret; it does not select or clear existing text. By its code it can paste into any window (set `windowTitle` to that app's title), but only Notepad was exercised. Unicode (Chinese) is fine because it uses the clipboard.

---

## `type`
Types text with simulated keystrokes into the active window, or into the window matched by `window` (activated first).

| Parameter | Required | Notes |
|---|---|---|
| `value` | yes | Plain text. The characters `( ) { } [ ] ^ % ~ +` are typed literally. |
| `window` | no | Title substring to activate first. If not found, it types into whatever window is active. |

Outputs: `charactersTyped`.

It cannot press Enter, Tab or Escape: `{ENTER}` is typed as text. Use `key` for those. For long text or anything non-ASCII prefer `notepad.type`. Typing is subject to the target app's own autocomplete and focus.

---

## `key`
Presses a key or shortcut in the active window, or in `window` if given (activated first).

| Parameter | Required | Notes |
|---|---|---|
| `key` | yes | See below |
| `window` | no | Title substring to activate first. If not found, the key goes to the active window. |

Output: `sendKeysValue`.

Accepted forms:
- Readable: `"Enter"`, `"Tab"`, `"Esc"`, `"Delete"`, `"Backspace"`, `"Home"`, `"End"`, `"PageUp"`, `"PageDown"`, `"Up"`, `"Down"`, `"Left"`, `"Right"`, `"F1"`..`"F12"`, `"Space"`, and combinations `"Ctrl+S"`, `"Alt+F4"`, `"Shift+Tab"`, `"Ctrl+Shift+N"`. Modifiers: `Ctrl`, `Alt`, `Shift`.
- SendKeys syntax when the first character is one of `^ % + { ~`: `"^s"` Ctrl+S, `"%{F4}"` Alt+F4, `"{ENTER}"`.
- `"{LWIN}r"`, `"{LWIN}e"`, `"{LWIN}s"`: Windows key plus one letter, sent at OS level. `"{LWIN}"` alone opens Start. Only the first token may be `{LWIN}`.

Verified: `Ctrl+A`, `Ctrl+C`, `Ctrl+V`, `Enter`, `Delete`, `Alt+F4`, `{LWIN}r`.

---

## `click`
Left-clicks (or right-clicks) at a position.

| Parameter | Required | Notes |
|---|---|---|
| `window` | no | Visible window whose title contains this; it is brought to the front first |
| `offset` | no | `"x,y"` in pixels from that window's top-left corner. Used when the window is found. Survives the window moving. |
| `coordinates` | one of | `"x,y"` absolute screen pixels. Used when there is no `window`/`offset`. |
| `rightClick` | no | `"true"` for a right click |

Outputs: `x`, `y`. With neither `coordinates` nor a usable `offset`, it does nothing and succeeds. Only a single click exists: no double-click, no drag, no hold. Pixel positions depend on screen size, scaling and window size, so they are fragile; prefer keyboard routes. Click targets are found by looking at a screenshot of the target app, not from the script.

---

## `scroll`
Scrolls the mouse wheel at a screen position.

| Parameter | Required | Notes |
|---|---|---|
| `coordinates` | yes | `"x,y"` |
| `delta` | no | Default `"120"`; positive scrolls up, negative down, 120 is one notch |
| `window` | no | Title substring to activate first |

Without `coordinates` it does nothing and succeeds.

---

## `navigate`
Brings a window to the front by title. Does **not** fail when no window matches (output `windowHandle` is `"0"`). Required: `window`. Output: `windowHandle`.

## `focus`
Same as `navigate` with optional `window` and an informational `target`. Without `window` it does nothing.

---

## `delay`
Pauses a fixed time. Required `ms` (`"500"`), capped at `30000`. **Not a way to wait for something to happen**: how long a window or a dialog takes differs between systems. Wait with `window.wait` or a check loop (`references/loops-and-conditions.md`, "Waiting: check, never sleep"). Use `delay` only as the pause between checks inside such a loop (500 ms), or, short, where nothing can be checked (a window already open that takes typing a moment later, a context menu with no title); say why in the `description`. The validator warns on a `delay` outside a loop.

---

## `file.saveAs`
Saves the document in a window using its Save As dialog: sends the save shortcut, waits up to 5 s for a window titled "Save As", clears the filename box, types the path, presses Enter, and confirms an overwrite prompt.

| Parameter | Required | Notes |
|---|---|---|
| `filePath` | yes | Full destination path. `%USERPROFILE%`-style variables are expanded here (and only here). The folder must already exist. |
| `windowTitle` | no | Default `"Notepad"`. Fails (`NOT_FOUND`) if no match. |
| `overwrite` | no | Default `"true"`: confirms "file already exists" |
| `saveAsShortcut` | no | Default `"^s"`. Use `"{F12}"` for Excel. |

Outputs: `savedPath`, `fileSizeBytes` (0 if the file is not there afterwards).

**Verified:** pasting text then `file.saveAs` in Notepad created the file with the right content. The Save As dialog is titled "Save as"; matching is case-insensitive so this works. It saves the window that matches `windowTitle` first, so pass a specific title: once text is pasted, Notepad's title is the first line of that text (see `app.launch`), so use that, not `"Untitled - Notepad"`. If the title no longer matches, the step fails with `NOT_FOUND`. If the Save As dialog cannot be driven (for example the destination folder does not exist), the step can still report success while the dialog stays open or nothing is saved. If the document already has a name, Ctrl+S saves silently without showing the dialog, and the path is ignored. A failed save still reports success; check `fileSizeBytes`.

---

## `file.read`
Reads a text file into variables.

| Parameter | Required | Notes |
|---|---|---|
| `path` | yes | Full path. `%USERPROFILE%`-style variables are expanded. A relative path resolves against the Host's working directory, so use a full path. |
| `maxChars` | no | Longest text returned, default `"100000"` |

Outputs (with `storeAs: "x"`): `${x.text}` (content with line endings normalised to `\n`, trailing blank lines and spaces removed), `${x.firstLine}` (first non-empty line, trimmed), `${x.lineCount}`.

Fails `NOT_FOUND` when the file does not exist, and `EXECUTION_FAILED` when it is larger than 5 MB or cannot be read (for example locked by another program). Encodings: UTF-8, plus UTF-8/16/32 with a byte-order mark; other encodings may show wrong characters. The file is read directly and no application is opened. **Not verified by a run.**

## `clipboard.get`
Reads the text currently on the clipboard into variables. Pair it with a copy in the source app: `key Ctrl+A`, `key Ctrl+C` (with that app's `window`), a short `delay`, then `clipboard.get`.

No parameters except `storeAs`.

Outputs (with `storeAs: "x"`): `${x.text}` (line endings normalised to `\n`, trailing blank lines and spaces removed) and `${x.firstLine}` (first non-empty line, trimmed).

Fails `EXECUTION_FAILED` when the clipboard holds no text (for example the copy went to the wrong window). It retries a few times if another program holds the clipboard briefly. **Verified** in the Notepad to Bing run: Ctrl+A and Ctrl+C in a Notepad window, `clipboard.get`, and `${note.firstLine}` held the file's text. `notepad.type` overwrites the clipboard, so read it before any `notepad.type`.

---

## `window.wait`
Waits until a window whose title contains `window` is open, brings it to the front, and **fails the run** (`WINDOW_NOT_FOUND`) if it does not appear within `timeoutMs` (default `30000`, at most `300000`). `activate: "false"` leaves it where it is. Outputs `windowTitle` and `waitedMs`.

Use it after every step that opens a window, screen or dialog, instead of a long fixed `delay`: the run carries on as soon as the window is there, and stops with a clear error when it never comes, rather than typing into the wrong place. It sees only that the window exists, not that its content has loaded; where its fields take typing a moment later and nothing else can be checked, a short `delay` (under 2 s) after it is allowed. It cannot wait for a window to close, nor tell a title from a longer one holding it: use a check loop with `window.exists` for those (`found` `equals` `false`, or `title` `equals` the whole title).

```json
{ "stepNumber": 4, "action": "window.wait", "description": "Stop if Notepad did not open",
  "parameters": { "window": "Notepad", "timeoutMs": "15000" } }
```

**Verified** by unit tests (a window that opens while it waits is found; a missing one fails after the timeout). On SAP GUI, see the `tracto-sap-rpa` skill.

## `window.exists`
Stores whether a window whose title contains `window` is open: `found` is `"true"` or `"false"`, `title` the full title or empty. `waitMs` (default `0`, at most `300000`) keeps looking that long before answering `"false"`. **Never fails** because the window is absent; that is what makes it usable in an `if`. Same matching as every `window` parameter (hidden and tool windows skipped).

```json
{ "action": "window.exists", "description": "Look for the Confirm Save As window", "parameters": { "window": "Confirm Save As", "waitMs": "2000", "storeAs": "replace" } }
```

Use `window.wait` when the window must appear (it fails the run); use `window.exists` when it may or may not.

## `file.exists`
Stores whether a file or folder is at `path` (`%VARIABLES%` expanded): `found` `"true"`/`"false"`, `kind` `file`/`folder`/empty, `sizeBytes` a file's size (empty for a folder). Optional `type`: `any` (default), `file` or `folder`, to count only one of them. `waitMs` as above. Never fails because the path is missing.

## `if`, `elseif`, `else`, `endif`
Block markers; the same in desktop, browser and terminal segments. `if` and `elseif` take `left`, `op`, `right` and optional `ignoreCase`, plus `left2`/`op2`/`right2` ... up to `left9` and `match` (`all`, the default, or `any`) for several conditions. The steps after `if`, up to its next `elseif`, `else` or `endif`, run only when it holds; an `elseif` is checked only when everything above it in the block did not hold; the steps between `else` and `endif` run when none held. `else` and `endif` take no parameters. Steps in the branch not taken are neither run nor reported.

| `op` | True when |
|---|---|
| `equals`, `notEquals` | the texts are (not) the same; `ignoreCase: "true"` ignores case |
| `contains`, `startsWith`, `endsWith` | `left` holds `right`, starts or ends with it |
| `isEmpty`, `notEmpty` | `left` is empty or blank (no `right`) |
| `gt`, `gte`, `lt`, `lte` | both sides are numbers and the comparison holds; otherwise the step fails |

A `${...}` in `left` or `right` that is not set **fails the step** (`CONFIGURATION`), naming it. `${env:...}` and `${secret:...}` are refused. Unpaired blocks fail the run before its first step. Booleans stored by a step read as `true`/`false`. See `loops-and-conditions.md`, "Inline flow", and `templates/inline-if-dialog.json`, `templates/inline-branch-every-runtime.json`.

**Verified** with `window.exists` + `if` on Notepad's **Confirm Save As** dialog: both branches ran in live runs (dialog absent: `else`; dialog open: `if`, Alt+Y replaced the file).

## Loop markers: `while`, `break`, `continue`, `finally`, `endwhile`
Loop markers (a **step loop**); the same in desktop, browser and terminal segments, and they nest with `if` blocks.

| Marker | Parameters | Meaning |
|---|---|---|
| `while` | optional condition (the keys of `if`), `maxIterations` (default `100000`), `timeoutMinutes`, `onError` (`continue` default, or `stop`) | Start of the loop; a condition is checked before each pass |
| `break` | optional condition | Leave the loop now, without running `finally` |
| `continue` | optional condition | End this pass, run `finally`, start the next |
| `finally` | none | Optional; the steps from here to `endwhile` run after every pass, also after a failed step |
| `endwhile` | none | Go back to the `while` |

A loop needs a way out: a condition on `while` or a `break` inside it, or the run is refused before its first step. Inside the loop `${loop.index}` is the pass number from 1, and in `finally` `${loop.failed}` (`true`/`false`) and `${loop.error}` say whether a step of this pass failed and why. Values stored inside the loop are removed at the start of every pass. Reaching `maxIterations` fails the run with `LOOP_LIMIT`, `timeoutMinutes` with `LOOP_TIMEOUT`.

The usual pass asks sheet-service `/row/next` for one row (`storeAs: "next"`), `break`s on `${next.done}` equals `true`, does the work, writes the row back with `/update`, and marks a failed row in `finally`. Full rules and examples: `loops-and-conditions.md`, "Step loop", "Segment loop" and "A loop inside a loop".

## `http.get`
| Parameter | Required | Notes |
|---|---|---|
| `url` | yes | Full URL |
| `timeoutMs` | no | Default `"30000"` |

Outputs: `statusCode`, `body`, `json` (when the body is valid JSON). Any non-2xx status fails the step.

## `http.post`
| Parameter | Required | Notes |
|---|---|---|
| `url` | yes | Full URL |
| `body` | no | A JSON body is a string inside the JSON file, so inner quotes are `\"`. With a JSON content type, a `${...}` inside a JSON string is escaped, so quotes and line breaks in a value cannot break the body; a body that is not valid JSON once filled in fails the step. |
| `contentType` | no | Default `application/json` |
| `timeoutMs` | no | Default `"30000"` |

Outputs: `statusCode`, `body`, `json`, and each top-level string/number/boolean field of a JSON object reply as its own output (`${api.updated}`, `${api.text}`). A non-2xx reply fails the step, and the failure message contains the reply body, which usually explains the problem. Only `http://`/`https://` URLs work (no `file://`). **No request headers can be set** on `http.get` or `http.post`, so an API that needs an `Authorization` or API-key header cannot be called with them (the `tracto-solution-design` skill).
