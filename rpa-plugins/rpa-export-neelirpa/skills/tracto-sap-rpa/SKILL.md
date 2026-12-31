---
name: tracto-sap-rpa
description: Use when asked to automate SAP with Tracto (SAP GUI for Windows, SAP Logon, S/4HANA or ECC): logging on to an SAP system with a user, password and client kept in the Orchestrator, starting a transaction code (T-code) such as SE16N, VF03 or VA03, reading a table or a report, filtering it, exporting a result list to a spreadsheet or local file, and running one child job per exported row (for example once per invoice or billing document). Covers choosing the method (SAP GUI keyboard driving, SAP GUI Scripting, RFC/BAPI/OData, Fiori in a browser, a background export), what to ask the client's SAP team, SAP-specific traps, and what has been verified. The desktop steps themselves follow the tracto-desktop-rpa skill; browser (Fiori) steps the tracto-browser-rpa skill; command-line steps the tracto-terminal-rpa skill. Not for publishing or running.
---

# Tracto and SAP

Created: 2026-12-14 | Last updated: 2026-12-31

This skill is a reference. Every client has its own SAP system, its own users and its own way of
working: other T-codes, other tables, other fields, other values. The examples here (SAP Logon,
SE16N, table VBRK, billing type F2) show **how** a step is done, not what a client needs. Take the
T-codes, tables, fields and values from the client, and put them in `params` so one script serves
several of them.

A Tracto SAP script is an ordinary Tracto script. Write its desktop segments with the rules of the
`tracto-desktop-rpa` skill (format, `stepNumber`, all values as strings, `${param.x}`, `storeAs`,
the validator). This skill adds what is particular to SAP.
**Every step needs a `description`**, in desktop, browser and terminal segments, also `else`,
`endif`, `finally` and `endwhile`: the Designer rejects a script without one (`VAL-011`), and so does
the validator.

Values worked out from exported data, looking a row up in a sheet, report rows (`/append`) and mail
(`integration-service`) follow `../tracto-terminal-rpa/references/recipes.md`; choosing the design, and anything no action or
service does, follow the `tracto-solution-design` skill.

Everything about SAP is in this skill: the client questions and robot PC setup in
`references/client-questions.md`, and the worked example in `templates/`.

## 1. Choose the method first

| Method | How | Needs | Locked screen | Strength | Weakness |
|---|---|---|---|---|---|
| **Keyboard driving of SAP GUI** | Desktop segment: `type`, `key`, `delay` into the SAP GUI window | SAP GUI installed, a robot user | Must be unlocked (the unlock service on the robot PC signs it in before a desktop job) | Works today with no SAP-side change; logon, table read, grid filter and export all done by keys | Timing and layout dependent; cannot read the screen; slow (fixed delays) |
| **SAP GUI Scripting** | A script that talks to the SAP GUI's scripting interface (COM), for example from a terminal segment | Scripting allowed on the server (profile parameter `sapgui/user_scripting`) **and** in the SAP GUI options of the robot PC | Not needed for input | Reads fields, the status bar and screen state; presses buttons by id; knows when a screen is ready | Often switched off by SAP teams; **not tried in Tracto yet** |
| **RFC / BAPI / OData** | A Go service or a terminal command calls SAP directly | A technical user, network access, the SAP team's approval | Not needed | Fast, exact, no screen | Needs SAP-side access; **not tried in Tracto yet** |
| **Fiori or SAP GUI for HTML** | Browser segment | A Fiori launchpad or Web GUI URL | Not needed | Browser waits and reads text | Only for apps the client exposes in Fiori; **not tried in Tracto yet** |
| **Background export** | SAP writes a file by a scheduled job; Tracto reads the file | An SAP job and a shared folder | Not needed | No GUI at all | Needs the SAP team |

Ask before writing anything: which methods does this client allow? Keyboard driving is the
fallback when none of the others is allowed. It is the only one verified so far, end to end in the worked example.

## 2. What to ask the client's SAP team

- The SAP system entry in SAP Logon (its name), the client number, and a **robot user** (not a person's user) with only the authorisations the process needs.
- Which T-codes the process uses, and whether the robot user may run them. `SE16N` is often not allowed in production; a business transaction or report may be needed instead (for billing documents, for example, `VF05` or `VF03`).
- The SAP GUI version and theme on the robot PC, and the logon language.
- Whether SAP GUI Scripting, RFC or OData may be used.
- Whether the robot user gets a "multiple logon" or system message popup at logon.
- Where exported files may be written.

The full list, and the robot PC setup, is in `references/client-questions.md`.

## 3. Credentials

Never put the user, password or client in the script. They are variables of an Orchestrator group,
read as `${env:GP<group number>_<name>}`. Ask for the group number; never guess it. The group must
list the script's id, or the run is refused. Conventional names:

| Variable | Kind |
|---|---|
| `SAP_USERNAME` | plain |
| `SAP_PASSWORD` | points to a secret |
| `SAP_CLIENT` | plain |
| `SAPLOGON_PATH` | plain: the full path of `saplogon.exe` on the robot PC, for example `C:\Program Files\SAP\FrontEnd\SAPGUI\saplogon.exe` |

The path is a group variable, not a script value, because SAP GUI is installed in a different
folder or drive on each PC. The script reads `${env:GP105_SAPLOGON_PATH}`; a PC with SAP on
another drive needs only the variable changed, not the script. Robot PCs with different paths
need one group each (each group has its own number).

The rules for groups and secrets are in the `tracto-desktop-rpa` skill, `references/credentials.md`.

## 4. Recipes

### 4.1 Log on through SAP Logon (verified)

Verified on a Windows 11 PC with SAP GUI for Windows, the system entry already selected in SAP
Logon.

| # | Action | Parameters | Why |
|---|---|---|---|
| 1 | `app.launch` | `executable` = `${env:GP105_SAPLOGON_PATH}`, `attachIfRunning` = `true` | Starts SAP Logon or uses the one that is open |
| 2-6 | check loop | until `SAP Logon` is open (4.2) | |
| 7 | `key` | `%l`, `window` = `SAP Logon` | Alt+L: Log On to the **selected** system entry |
| 8-12 | check loop | until the front SAP window's title is exactly `SAP` (4.2) | The logon screen. Its title is only `SAP`, and SAP Logon (`SAP Logon 800`) also holds `SAP`, so the loop compares the whole title |
| 13 | `type` | `${env:GP105_SAP_USERNAME}` | The cursor starts in User |
| 14 | `key` | `{TAB}` | To Password |
| 15 | `type` | `${env:GP105_SAP_PASSWORD}` | |
| 16 | `key` | `+{TAB}` | Back to User |
| 17 | `key` | `+{TAB}` | Back to Client; its pre-filled value is selected |
| 18 | `type` | `${env:GP105_SAP_CLIENT}` | Replaces it |
| 19 | `key` | `{ENTER}` | Log on |
| 20-24 | check loop | until `SAP Easy Access` is open (4.2) | |

Group 105 is the one on the test Orchestrator; use the client's group number. Copy
`templates/sap-logon_1.1.0.json`. The steps were verified with fixed waits; the check loops in
place of them, and the logon screen's title `SAP` (read on the test PC), are not yet verified in a
Tracto run.

What varies:

- **Which system.** Alt+L logs on to the entry selected in SAP Logon. SAP Logon remembers the last selection, so select the client's entry once by hand on the robot PC. Choosing an entry from the script is not covered yet.
- **Field order on the logon screen** can differ (language field, a custom logon screen). Check it once by hand: Tab from User, Shift+Tab back.
- **A popup after logon** (system messages, "multiple logon", password change) stops the flow. Agree with the SAP team that the robot user has none, or add steps that close it.

### 4.2 Wait for a screen with a check loop

A screen change takes as long as the SAP system needs, which changes with its load. Instead of a
fixed `delay`, check for the screen every half second, up to a limit:

```json
{ "action": "while", "description": "Repeat the steps of the loop",         "parameters": { "maxIterations": "120", "onError": "stop" } },
{ "action": "window.exists", "description": "Look for the SAP Easy Access window", "parameters": { "window": "SAP Easy Access", "storeAs": "screen3" } },
{ "action": "break", "description": "Leave the loop once it is there",         "parameters": { "left": "${screen3.found}", "op": "equals", "right": "true" } },
{ "action": "delay", "description": "Wait 500 ms",         "parameters": { "ms": "500" } },
{ "action": "endwhile", "description": "End of the loop" }
```

- The run goes on as soon as the screen is there. If it never comes, the loop ends after
  `maxIterations` passes (120 x 0.5 s = 60 s) and fails the run with `LOOP_LIMIT`, so no key goes
  to the wrong screen.
- `window.exists` sees visible windows only, the front one first, and stores its full `title`.
  When the wanted title is part of another window's title (the logon screen `SAP` and
  `SAP Logon 800`), break on `${screenN.title}` `equals` the whole title instead of `found`.
- To wait until a popup has **closed**, break on `found` `equals` `false`.
- Give each loop its own `storeAs` name (`screen1`, `screen2`, ...).
- Keep a short `delay` after the loop where the fields need time to take typing (SE16N's Table
  box, about 1.5 s), and after keys that open a menu (Shift+F10): a menu has no title to check.
- The two SAP GUI Security prompts have the same title, so the wait between them stays a fixed
  `delay`: a loop could not tell the first from the second.

### 4.3 Start a transaction

**Ctrl+/** puts the cursor in the command field from any SAP screen (verified). Press it first
rather than trusting where the cursor is.

```json
{ "action": "key", "description": "Go to the command field",  "parameters": { "key": "^/", "window": "SAP Easy Access" } },
{ "action": "type", "description": "Type the transaction code", "parameters": { "value": "/n${param.tcode}" } },
{ "action": "key", "description": "Press Enter",  "parameters": { "key": "{ENTER}" } },
{ "action": "delay", "description": "Wait 5000 ms", "parameters": { "ms": "5000" } }
```

`/n` ends the transaction that is open and starts the new one, so the step works from any screen.
`/o` would open it in a new session window instead. `/nex` logs off and closes every session
without asking; use it as the last step of a flow.

### 4.4 Read a table with SE16N (verified to the result list)

Verified with `T001` and `VBRK`.

| # | Action | Parameters | Screen (window title) |
|---|---|---|---|
| 1 | `key`, `type`, `key` | `^/`, `/nSE16N`, `{ENTER}` | General Table Display |
| 2 | `delay` | `5000`, then `2000` | The Table box needs the extra wait before typing |
| 3 | `type` | `${param.table}` | The cursor starts in the Table box |
| 4 | `key` | `{F8}` | `<TABLE>: Display of Entries Found`. F8 works straight from the Table box; Enter first (to fill the selection criteria) is only needed to enter selection values |
| 5 | `delay` | `10000` | |

Do not press Tab on the SE16N selection screen without knowing where it lands: the **Maintain
Entries** checkbox is on that screen, and a key that ticks it opens the table for change.

### 4.5 Filter the result grid by a column value (verified)

Verified on `VBRK: Display of Entries Found` (SAP GUI for Windows, Quartz theme, 1536x864), billing
type `F2`: 46 rows became 23.

| # | Action | Parameters | What happens |
|---|---|---|---|
| 1 | `key` | `{TAB}` five times | Insert Column box, its two buttons, the grid toolbar, then the grid's first cell (first column, first row) |
| 2 | `key` | `{RIGHT}` as many times as needed | To the column to filter (one for Billing Type in VBRK) |
| 3 | `key` | `+{F10}` | The cell menu: Copy Text, Optimize Width, Find..., **Set Filter...**, Delete Filter, **Spreadsheet...** |
| 4 | `key` | `s`, then `{ENTER}` | `s` highlights the first entry starting with S (Set Filter...); Enter chooses it |
| 5 | | | **Determine Values for Filter Criteria** opens for that column only, pre-filled with the cell's value |
| 6 | `key`, `type`, `key` | `{HOME}+{END}`, the value, `{ENTER}` | The grid keeps only the matching rows; the column header shows a filter mark |

The Tab count and the column position depend on the screen layout and the display variant. Check
them once on the client's screen.

### 4.6 Export a result list to a spreadsheet (verified)

From the grid, after 4.5 or without it:

| # | Action | Parameters | Window after it |
|---|---|---|---|
| 1 | `key` | `+{F10}`, then `s`, `s`, `{ENTER}` | Two `s`: past Set Filter... to **Spreadsheet...**. Opens **Export as** (File name `EXPORT_<date>_<time>`, Format Microsoft Excel (*.xlsx), Destination Local) |
| 2 | `key` | `{ENTER}` | Export to...: Windows **Save As**, the name selected in the File name box |
| 3 | `type` + `key` | full path ending in `.xlsx`, `{ENTER}` | **SAP GUI Security**: "attempting to create the file ... grant the permission to modify the parent directory?" (focus on Deny) |
| 4 | `key` | `%a` (Allow) | The file is written. A second **SAP GUI Security**: "attempting to execute the following program or display the file" (open it in Excel) |
| 5 | `key` | `%d` (Deny) | **Information**: "Application cannot be started automatically." |
| 6 | `key` | `{ENTER}` | Back on the result list |

The exported file held exactly the filtered rows (23, all `F2`), with a header row of the column
names (`Billing Document`, `Billing Type`, ...).

The two SAP GUI Security prompts appear on every run unless a rule exists. The steady setup is a
rule in the SAP GUI options of the robot PC (Security, Security Settings) that allows the export
folder, after which steps 4 and 5 are removed; ticking **Remember My Decision** in the prompt does
the same. Keep the script and the PC in step: with a rule in place, the `%a` and `%d` steps would
go to the SAP window instead. A file name that already exists raises a "replace?" prompt, so the
example builds the name from `${now.stamp}` (date and time, `20261214-104416`), so every run writes a new file.

### 4.7 Working through the exported rows

**Inline flow (one script):** after the export, add a `Status` column to the file (a terminal
step), then a step loop in a desktop segment: `while`, `http.post` sheet-service `/row/next` with
`storeAs: "next"`, `break` on `${next.done}`, the SAP steps for `${next.<column>}` (`/n<T-code>`
first, so every pass starts from a known screen), `/update` the row, and a `finally` that marks a
failed row. SAP stays logged on between rows. Results can also go to a separate report with `/append`. See the `tracto-desktop-rpa` skill,
`references/loops-and-conditions.md`, "Step loop". **Not run on SAP yet.**

**Main-child architecture:** export the list to a fixed path, then let sheet-service run a child job per row (main job:
`http.post` to `/process/start`; see the `tracto-desktop-rpa` skill,
`references/loops-and-conditions.md`). The sheet needs a `Status` column; the export does not have
one, so it is added before the batch starts. A child opens its own SAP session (or `/n` into the
open one) and works on one document number from `${param.<name>}`.

## 5. Which keys hold on every SAP system

Standard in SAP GUI for Windows; safe to reuse as they are:

| Key | Meaning |
|---|---|
| `{F8}` | Execute |
| `^/` (Ctrl+/) | Cursor to the command field |
| `/n<T-code>` | End the open transaction and start another |
| `/nex` | Log off and close every session **without asking**; unsaved data is lost. `/nend` asks first |
| `{F3}` / `{F12}` | Back / Cancel |
| `+{F10}` (Shift+F10) | Context menu of the focused element (Windows standard; works in the ALV grid) |

Depend on the language, the screen or the PC's setup; check them on each client's system:

| Key in the example | Why it can change | What to do |
|---|---|---|
| `s`, `s` in the cell menu (Set Filter..., Spreadsheet...) | The letter comes from the English label. Some systems hide or grey out Set Filter (SAP knowledge-base articles 3624495, 3757046) | Fix the robot user's logon language; or take the letters from `params` |
| `%a` / `%d` (Allow / Deny) in SAP GUI Security | English labels. The prompt does not appear at all once a security rule exists (rules in `saprules.xml`, default action Ask) | Set a rule for the export folder on each robot PC and remove these steps |
| `%l` (Log On) in SAP Logon | English label | Same logon language and SAP GUI language on every robot PC |
| Five `{TAB}` and one `{RIGHT}` into the grid | Screen layout, theme, display variant and the table's column order | Count them once on the client's screen |
| `{ESC}` | Acts as Back and leaves the screen | Never use it |

SAP itself notes that the key for the same function can differ from screen to screen. Treat every
key outside the first table as something to confirm on the client's system.

## 6. SAP traps

- **Esc is Back.** In SAP, Esc closes a menu but also leaves the screen (the result list goes back to the selection screen, the selection screen to SAP Easy Access). Never use Esc to dismiss something in a flow; close popups with their own key.
- **Typing into SAP needs SAP in front and not in menu mode.** A lone Alt press puts SAP into menu mode, and the next typed text is lost.
- **Max. Number of Hits** in SE16N defaults to 500 (often 200 in SE16). A larger table is cut off silently. Raise or clear it.
- **Number of Hits** at the top of an SE16N result shows the rows read, not the rows left after a grid filter. Count rows in the exported file, not on the screen.
- **Leading zeros.** Document numbers such as `0000000006` lose their zeros when Excel reads them as numbers. Keep them as text.
- **Dates** follow the user's settings (`27.05.2026`). Agree the format for the robot user.
- **Language and theme** change labels, menus and window titles. Use one logon language and theme on every robot PC.
- **Window titles** change with every screen: `SAP Easy Access  -  User Menu For <USER>`, `General Table Display`, `VBRK: Display of Entries Found`. Popups have their own titles (`Determine Values for Filter Criteria`, `Export as`, `SAP GUI Security`, `Information`). Match the most specific title.
- **Check every screen with a check loop (4.2).** After each step that opens a screen or a popup, a check loop on its title waits only as long as needed and stops the run with `LOOP_LIMIT` if the screen never opens, instead of typing the next keys into the wrong screen. Keep a short `delay` after it: the window exists before its fields take typing (SE16N's Table box needs about 1.5 s).
- **SAP's tooltip window.** SAP GUI keeps a small visible tooltip window titled `SAP Easy Access Logon Screen`, above the real `SAP Easy Access` window. Before the Desktop Runtime skipped tool windows, a step with `window` = `SAP Easy Access` activated that tooltip and every key after it was lost (the logon worked, `/nSE16N` was never typed). A runtime from 2026-12-14 on skips it.
- **Session timeout.** SAP logs an idle user off. A flow must log on at its start and not rely on a session left open.
- **One robot, one SAP session.** Close what the flow opened (`/nex`), so the next run starts from SAP Logon.
- **Locked screen.** Keyboard driving needs the screen unlocked; the Orchestrator holds the job and the unlock service installed on the robot PC signs it in.
- **Mouse clicks** by coordinates depend on resolution, scaling and theme. Prefer keys; if a click is unavoidable, note the screen settings it was taken on.

## 7. Verified and not verified

| What | State |
|---|---|
| Log on through SAP Logon with group variables (4.1) | Verified |
| Ctrl+/ and `/n<T-code>` from the command field (4.3) | Verified with `SE16N` |
| SE16N table, F8 to the result list (4.4) | Verified with `T001` and `VBRK` |
| Grid filter by keyboard (4.5) | Verified in a Tracto run |
| Export to spreadsheet, Save As, both SAP GUI Security prompts (4.6) | Verified in a Tracto run; file checked (23 rows, all `F2`) |
| The whole worked example, `sap-invoice-list-export` 0.1.0 (logon to log off, `window.wait` on every screen) | Verified: run `SUCCEEDED` on the Desktop Runtime, `sap_invoice_list_20261214-112226.xlsx` held 23 rows, all `F2` |
| Check loops in place of fixed waits (4.2), SAP Logon path from the group variable `SAPLOGON_PATH`, `sap-invoice-list-export` 0.2.1 and `sap-logon` 1.1.0 | Partly verified: a Tracto run of 0.2.0 passed every check loop from SAP Logon to Save As (logon screen title `SAP`, SAP Easy Access, SE16N, result list, filter popup, Export as, Save As); it stopped at Save As because its export folder did not exist on the PC. 0.2.1 defaults the folder to `C:\Users\Public\Documents`; not yet run to the end |
| Selection values and Max. Number of Hits on the SE16N selection screen | Not verified |
| SAP GUI Scripting, RFC, OData, Fiori | Not tried |

The keys were first found by sending them one at a time to the live SAP GUI with a screenshot
after each, then run as a Tracto script. Mark a recipe verified only after a Tracto run that
reached `SUCCEEDED` **and** whose result was checked (the file exists, the rows are right).
Update this table, `references/client-questions.md` and the templates together.

## Files

- `templates/sap-logon_1.1.0.json`: the logon with check loops and the SAP Logon path from a group variable, ready to copy.
- `templates/sap-invoice-list-export_0.1.0.json`: the worked example (logon, SE16N, VBRK, filter F2,
  export to xlsx, log off), verified with `window.wait` and fixed waits. Its screens and keys are explained in sections 4.5 and 4.6.
- `templates/sap-invoice-list-export_0.2.1.json`: the same flow with a check loop (4.2) at every
  screen change and SAP Logon's path from the group variable `SAPLOGON_PATH`.
- `references/client-questions.md`: questions for the client and the robot PC setup.
- Validate with the desktop skill's validator: `node "${CLAUDE_PLUGIN_ROOT}/skills/tracto-desktop-rpa/scripts/validate.js" <file>.json`.

## Without the NeeliRPA repository

This skill writes and validates scripts without it. Running them needs a NeeliRPA installation:
the Orchestrator, a worker (runtime) of each kind the script uses, and `sheet-service` or
`integration-service` when the script calls them. None of these is part of the plugin. They come
from the NeeliRPA repository: ask Neelitech for it, or for the addresses of a running
installation.

A path that starts with `tracto/`, and a source file such as `StepTranslator.cs`, names a file of
that repository. With it, read the file there; without it, rely on this skill.

The unlock service that keyboard driving needs on a locked robot PC is also part of the NeeliRPA
repository.
