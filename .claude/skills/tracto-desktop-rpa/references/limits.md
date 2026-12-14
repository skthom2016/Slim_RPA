# What the runtime cannot do (and what to do about it)

Created: 2026-11-02 | Last updated: 2026-12-14

Tell the developer plainly when a request hits one of these. Do not invent an action name; an unknown action fails the whole run with `UnknownAction:<name>`.

## Constructs that do not exist
| Missing | Workaround |
|---|---|
| Loops | Not in the script. A main job starts a sheet-service batch (`/process/start`) that runs one child job per sheet row; see `loops-and-conditions.md`. A set-based call (`/apply`, `/update`) covers a change to many rows with no child job. Copying steps is right only for a fixed, known count. |
| Conditions / branches | Not in the script. Choose which published script runs (a person, a scheduler or a main job), or let a column such as `Status` decide which rows a batch does. A decision that depends on a value is a main job that passes the values to a Go API, which checks the condition and queues the appropriate child. That branch API is **not built yet**: say so and create it first; see `loops-and-conditions.md`. |
| Running at a time, or repeating | Not in the script. An Orchestrator schedule (`POST /admin/schedules`) starts a published script on a cron pattern in a named time zone; see `scheduling.md`. Starting a run from an event is not built. |
| Error handling, retry, timeout per step | None. The first failure stops the run. Add `delay`s and specific window titles to avoid failures. |
| Setting or computing a variable | Only `storeAs` outputs and `${now.*}` exist. No string functions, no arithmetic. |
| Sub-flows, includes | None. Copy steps. A segmented script chains scripts in a fixed order but does not call one from another. |
| Branching between segments, retrying a segment | None. The first failed or cancelled segment ends the run and later segments never start. |

## Actions that do not exist
| Need | Today's workaround | Ask the core team for |
|---|---|---|
| Create / copy / move / delete / rename files and folders | Run dialog + `cmd /c` (recipe 4) or Explorer keystrokes (recipe 5). No result or error is visible to the script. | `file.copy`, `file.move`, `file.delete`, `file.mkdir`, `file.exists` that return success and fail on error |
| Read a file's text | `file.read` (text, first line, line count; recipe 14) | |
| Check whether a file exists, or read its size | `file.read` fails `NOT_FOUND` for a missing file; `file.saveAs` returns `fileSizeBytes` for files it saved. | `file.exists`, `file.info` |
| Write a file with given content | Notepad: `notepad.type` + `file.saveAs` (recipe 3) | `file.write` |
| Read the clipboard | `clipboard.get` after a keyboard copy (recipe 14) | |
| Set the clipboard directly | `notepad.type` sets it as a side effect | `clipboard.set` |
| Read text from a PDF | Keyboard copy from a viewer; did not work on the test machine (recipe 9) | `pdf.extractText` (with optional page and region) |
| Read text from the screen or a control | None. The script cannot see the screen. | UI Automation text read, OCR |
| Wait until a window appears | `window.wait` (fails the run when it does not come) | |
| Wait until a file appears | Fixed `delay` | `file.waitFor` |
| Check whether a window exists, or close one by handle | `key Alt+F4` with a window title | `window.exists`, `window.close` |
| Run a command and capture its output/exit code | A terminal segment with `shell.run` (`tracto-terminal-rpa` skill); a desktop Run dialog loses the output | |
| Double-click, drag, hold, mouse move | Only single left/right click | `click` variants |
| Type special keys inside text | Separate `key` steps | richer `type` |
| Excel / Word / Outlook / PowerPoint automation | Sheets via sheet-service; others by keystrokes only | Office actions, email read/send/attachments |
| Dialog/popup handling (appears sometimes) | Fixed handling only if the dialog always appears; use `key` with the dialog's title | conditional steps or `dialog.dismiss` |
| Browser automation | A browser segment in a segmented script (recipe 15). Its actions come from the browser runtime, not this skill. | |
| Terminal commands | A `terminal` segment, run by the Terminal Runtime on its own worker (`tracto-terminal-rpa` skill). Commands run on that worker only; SSH and remote servers are not supported. | SSH / remote commands |
| Pass a value to a script at run time | The script's `params` (defaults) and the `params` of the job (`POST /jobs`), read as `${param.name}` | |
| Pass a value from one runtime to the next | Segmented script: `storeAs` in one segment, `${param.name.field}` in a later one (recipe 15) | |
| Pass a value from a later segment back to an earlier one | None. Outputs flow forward only. | |

## Behaviour to design around
- **Success is not proof.** See SKILL.md rule 2. Key and click steps report success when sent.
- **One desktop, one keyboard.** A person using the machine, a notification, a lock screen or a different foreground window breaks keystroke steps. The machine must be unlocked, awake and idle.
- **Window titles change.** Win 11 Notepad shows the active tab only. Browsers show the page title. A title that matched yesterday may not match today.
- **Pixel clicks are fragile.** Coordinates and offsets depend on screen size, scale, theme, window size and app version. Keyboard shortcuts survive changes better.
- **Foreground rules.** Windows may refuse to bring a window forward in some situations. If a `navigate` seems ignored, the next keystroke goes elsewhere.
- **Per-machine differences.** Default apps, installed software, browser policies and Explorer's delete-confirmation setting differ between machines. Examples seen: no `.pdf` handler installed; browsers that would not put PDF text on the clipboard; Delete confirmation on. Write scripts that survive these, and state assumptions in the hand-over.
- **Arguments with spaces** in `app.launch` `args` cannot be passed (split on spaces). Use the Run dialog with quotes.
- **No documented secrets mechanism for desktop steps.** Never put passwords in a script or in `params`. The browser runtime reads `${secret:NAME}` from the environment variable `TRACTO_SECRET_NAME` on its own machine; the desktop runtime has no such reference.
- **Flat bare scripts are rejected by the Desktop Host.** A flat script uploaded without the `{"schemaVersion":"1","script":{...}}` envelope fails when run (verified). Segmented scripts must also be uploaded inside the envelope.

## Adding something to the runtime (for the core team)
A new action is a class implementing `IActionHandler` in `tracto/desktop-runtime/src/Tracto.Desktop.Actions/Handlers/`, registered in `tracto/desktop-runtime/src/Tracto.Desktop.Host/Program.cs`. After adding one, update `scripts/actions.json` and `references/actions.md` in this skill; the validator warns when a handler exists that it does not know.

## A step whose action is literally `action` does nothing

The Desktop Runtime has a catch-all handler registered under the name `action`. It logs the
step's inputs, touches nothing, and reports **success**. The Designer gives every newly added
step that name until a real one is chosen, and a recording uses it for any event it could not
map, so a half-finished script runs green while doing nothing at all.

The validator in this skill rejects it (`unknown action "action"`), which is the only thing that
catches it before a run. Never leave one in a script you hand over.
