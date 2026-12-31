# Recipes

Created: 2026-11-02 | Last updated: 2026-12-31

Each recipe says whether it was **verified** (run on a Windows 11 machine with the real runtime) or only follows from how the runtime works. Step JSON is shown compactly; every value is a string in the real file.

**Waiting.** Wait for a window with `window.wait`, and for anything else (a popup closing, a file
written, a key that must take effect) with a check loop; never with a fixed `delay`, whose right
length differs between systems (`loops-and-conditions.md`, "Waiting: check, never sleep"). Where
a recipe below still shows a `delay` after an action, that is how it was first verified: replace
it with the check that fits.

Paths below use `C:\\Users\\<you>\\...` as JSON strings (doubled backslashes). Inside a `type` value that goes to the Run dialog the same string is typed as `C:\Users\...`.

---

## 1. Open an app and wait
**Verified** (`notepad.exe`, `explorer.exe`).

```json
{ "stepNumber": 1, "action": "app.launch", "description": "Open Notepad", "parameters": { "executable": "notepad.exe" } },
{ "stepNumber": 2, "action": "window.wait", "description": "Wait for the window", "parameters": { "window": "Untitled - Notepad", "timeoutMs": "30000" } }
```

Open File Explorer on a folder: `"executable": "explorer.exe", "args": "C:\\Users\\me\\Documents"` (path without spaces), then `window.wait` with the folder's name (`Documents`).

## 2. Run a shell command or open anything: the Run dialog
**Verified.** This is the workhorse for everything `app.launch` cannot do: console commands, documents, browsers, apps that are already running.

```json
{ "stepNumber": 1, "action": "key",   "description": "Open the Run dialog", "parameters": { "key": "{LWIN}r" } },
{ "stepNumber": 2, "action": "while", "description": "Check every half second until the Run dialog is in front (30 s limit)", "parameters": { "maxIterations": "60", "onError": "stop" } },
{ "stepNumber": 3, "action": "window.exists", "description": "Look for the Run window", "parameters": { "window": "Run", "storeAs": "run" } },
{ "stepNumber": 4, "action": "break", "description": "The title is exactly Run", "parameters": { "left": "${run.title}", "op": "equals", "right": "Run" } },
{ "stepNumber": 5, "action": "delay", "description": "Wait 500 ms", "parameters": { "ms": "500" } },
{ "stepNumber": 6, "action": "endwhile", "description": "End of the loop" },
{ "stepNumber": 7, "action": "type",  "description": "Command to run", "parameters": { "value": "cmd /c mkdir C:\\Users\\me\\Documents\\archive" } },
{ "stepNumber": 8, "action": "key",   "description": "Run it", "parameters": { "key": "Enter" } },
{ "stepNumber": 9, "action": "while", "description": "Check until the folder exists (30 s limit)", "parameters": { "maxIterations": "60", "onError": "stop" } },
{ "stepNumber": 10, "action": "file.exists", "description": "Check whether the folder exists", "parameters": { "path": "C:\\Users\\me\\Documents\\archive", "type": "folder", "storeAs": "made" } },
{ "stepNumber": 11, "action": "break", "description": "Leave the loop once it is there", "parameters": { "left": "${made.found}", "op": "equals", "right": "true" } },
{ "stepNumber": 12, "action": "delay", "description": "Wait 500 ms", "parameters": { "ms": "500" } },
{ "stepNumber": 13, "action": "endwhile", "description": "End of the loop" }
```

The loop on the Run dialog compares the whole title: `window.exists` matches part of a title, and
`Run` is part of many. The second loop checks the command's effect (the folder) rather than
waiting a guessed time. **Verified** with fixed delays in place of the loops.

Rules:
- Open, check, type, run, check the effect, for each command. Repeat the block for several commands.
- The command is typed as plain text: use full paths, no `{ENTER}`. `${now.date}` and other variables are expanded before typing (**verified**: `moved-${now.date}.txt` became `moved-2026-11-02.txt`).
- A console window flashes briefly. Nothing is captured: the script cannot read the command's output or exit code, and a failed command still reports success. Check the effect afterwards.
- Paths with spaces: wrap in quotes inside the value, `"value": "cmd /c copy \"C:\\My Files\\a.txt\" C:\\out\\"` (the quoting reaches `cmd`; a Word launch with a quoted path started correctly).
- Give the effect's check loop a limit that fits the slowest disk or largest copy; it ends as soon as the effect is there.

## 3. Create a text file with content
**Verified.**

```json
{ "stepNumber": 1, "action": "app.launch", "description": "Open Notepad",   "parameters": { "executable": "notepad.exe" } },
{ "stepNumber": 2, "action": "delay", "description": "Wait 1500 ms",        "parameters": { "ms": "1500" } },
{ "stepNumber": 3, "action": "notepad.type", "description": "Content", "parameters": { "text": "Hello from Tracto ${now.local}" } },
{ "stepNumber": 4, "action": "file.saveAs",  "description": "Save it", "parameters": { "filePath": "C:\\Users\\me\\Documents\\note1.txt" } }
```

Notes:
- The folder must exist (create it first with recipe 4).
- **Win 11 Notepad titles its window after the content.** An empty new document is `Untitled - Notepad`. As soon as text is pasted the title becomes the first line of the text with a `*`, for example `*Hello from Tracto - Notepad`. After saving it is the file name, `note1.txt - Notepad`. So: paste with `windowTitle` `"Untitled - Notepad"` while the document is empty, then save with `windowTitle` set to the text of the first line, and close with the file name. Make the first line distinctive. The template `create-text-file.json` does exactly this (**verified**).
- Put a 1000 ms `delay` between the paste and `file.saveAs` so the title has updated.
- Notepad may already hold restored tabs from earlier sessions; the window title shows only the active tab.

Multi-line text: `"text": "Line 1\r\nLine 2\r\nLine 3"`.

## 4. Create folder, copy, move, rename, delete (files and folders)
**Verified** for mkdir, copy, move, del via the Run dialog (recipe 2). The others use the same mechanism and standard Windows commands but were not run.

| Job | Value to type in the Run dialog |
|---|---|
| Create folder | `cmd /c mkdir C:\data\archive` (also creates any missing parent folders; **verified**) |
| Copy file | `cmd /c copy /Y C:\data\a.txt C:\data\archive\a.txt` |
| Move file | `cmd /c move /Y C:\data\a.txt C:\data\archive\a-${now.date}.txt` |
| Delete file | `cmd /c del /Q C:\data\a.txt` |
| Rename file | `cmd /c ren C:\data\a.txt b.txt` (new name only, no path) |
| Copy folder tree | `cmd /c xcopy C:\data\in C:\data\out /E /I /Y` |
| Delete folder | `cmd /c rmdir /S /Q C:\data\old` |

`del` and `rmdir` are permanent (no Recycle Bin). Double-check the path; there is no undo and no confirmation. A path or command typo fails silently.

## 5. Copy or delete through File Explorer keystrokes
**Verified** on a Windows 11 machine. Use when you want Recycle Bin behaviour or a visible, human-like flow.

```json
{ "stepNumber": 1, "action": "app.launch", "description": "Open File Explorer", "parameters": { "executable": "explorer.exe", "args": "C:\\data" } },
{ "stepNumber": 2, "action": "delay", "description": "Wait 2500 ms",      "parameters": { "ms": "2500" } },
{ "stepNumber": 3, "action": "navigate",   "description": "Window is titled with the folder name", "parameters": { "window": "data" } },
{ "stepNumber": 4, "action": "type",       "description": "Typing a file name selects it", "parameters": { "value": "a.txt" } },
{ "stepNumber": 5, "action": "key", "description": "Copy the selected text",        "parameters": { "key": "Ctrl+C" } },
{ "stepNumber": 6, "action": "key",        "description": "Pasting in the same folder makes 'a - Copy.txt'", "parameters": { "key": "Ctrl+V" } }
```

Delete: select the file the same way, `key Delete`, then **handle the confirmation dialog**: `key Enter` with `window` `"Delete File"` (on the test machine the dialog appeared; the run without it reported success and deleted nothing). `delay` 1500 after. Close the window with `key Alt+F4` and `window` set to the folder name.

Notes: type-ahead selection needs the exact start of the name and works within about a second of typing; type the whole name. To paste into a different folder, go there first with `key Ctrl+L`, `type` the path, `key Enter`.

## 6. Open a file or URL with a chosen program
Through the Run dialog (recipe 2); the value to type is the program followed by its argument:

| Open | Value to type | Status |
|---|---|---|
| PDF in Edge | `msedge --new-window file:///C:/Users/me/Documents/invoice.pdf` | **verified** (opened) |
| URL in Edge | `msedge --new-window https://example.com` | same mechanism |
| Text file in Notepad | `notepad C:\data\a.txt` | not run |
| Excel workbook | `excel "C:\data\book.xlsx"` | not run |
| Word document | `winword "C:\data\doc.docx"` | started; Word showed a long "Opening" splash on the test machine |
| Folder in Explorer | `explorer C:\data` | not run |

Wait after opening: 4000-6000 ms for documents. The window title of a PDF in a browser starts with the file name (`invoice.pdf - ...`).

## 7. Copy data from one app and paste into another
Source app: click in or focus it, select, `Ctrl+C`. Target app: focus, `Ctrl+V`.

```json
{ "stepNumber": 1, "action": "key", "description": "Select all in the source", "parameters": { "key": "Ctrl+A", "window": "source.txt - Notepad" } },
{ "stepNumber": 2, "action": "key", "description": "Copy", "parameters": { "key": "Ctrl+C" } },
{ "stepNumber": 3, "action": "key", "description": "Paste in the target", "parameters": { "key": "Ctrl+V", "window": "target.txt - Notepad" } }
```

**Verified:** Select all + copy in Notepad puts the text on the clipboard. **Not reliable:** copying text out of a PDF open in a browser (see recipe 9).

To look at the copied text instead of pasting it, use `clipboard.get` (recipe 14). `notepad.type` also sets the clipboard, so a later `Ctrl+V` pastes the last `notepad.type` text.

## 8. Close windows
`key` with `Alt+F4` and a specific `window` (**verified**).

- A document that is **saved** closes silently. Use the file name as the title: `"window": "note1.txt - Notepad"`.
- A document with **unsaved changes** shows "Do you want to save changes to ...?" with Save (default), Don't save and Cancel. To discard (**verified**): `key Alt+F4` with the window, `delay` 1000, `key Tab` (moves to Don't save), `key Enter`. To keep it, save first (recipe 3).
- The prompt is modal. While it is open, other keystrokes, including the Run dialog shortcut, go astray or are lost. Always resolve it before the next step.
- If the Alt+F4 target window is not found, the keys go to the active window and can close the wrong thing, then `Tab` and `Enter` land in another app. Give the window a specific title.

## 9. Open a PDF and copy part of its text into Notepad
**Opening works. Copying text out of the PDF did not work on the test machine.**

What was run: open the PDF in Edge or Chrome via the Run dialog (opens, **verified**); `key Ctrl+A` then `Ctrl+C` in the viewer; paste into Notepad. Result: the Notepad document was empty.
- Edge's built-in PDF viewer showed no selection after `Ctrl+A`, and no drag selection either; nothing reached the clipboard.
- Chrome's PDF viewer highlighted the whole page after `Ctrl+A`, but `Ctrl+C` and the right-click Copy menu both left the clipboard unchanged (the clipboard change counter did not move). Copy in Notepad worked on the same machine, so the clipboard itself is fine.
- Word (converts PDFs on open) hung on its "Opening in Protected View" splash and was not pursued.

So: do not promise PDF text extraction by keyboard copy. Options, in order of reliability:
1. Ask the core team for a `pdf.extractText` action (best; see `limits.md`).
2. Try the target machine's own PDF reader (Acrobat Reader desktop app, Word). Check manually first that Ctrl+A / Ctrl+C in it fills the clipboard (paste into Notepad by hand). If it does, the flow is: open via Run dialog, `delay`, click inside the page (`click` with `window` and `offset`), `key Ctrl+A`, `key Ctrl+C`, then paste into Notepad as in recipe 7.
3. For a fixed PDF layout, type the needed values into the script (not RPA reading).

When a script opens a PDF it can still: show it on screen, print it (`key Ctrl+P` and confirm), and save it elsewhere (recipe 4).

## 10. Call an API and use the result
**Verified.**

```json
{ "stepNumber": 1, "action": "http.get", "description": "Call the API", "parameters": { "url": "http://localhost:3000/api/hello", "storeAs": "api" } },
{ "stepNumber": 2, "action": "app.launch", "description": "Open Notepad", "parameters": { "executable": "notepad.exe" } },
{ "stepNumber": 3, "action": "delay", "description": "Wait 1500 ms", "parameters": { "ms": "1500" } },
{ "stepNumber": 4, "action": "notepad.type", "description": "Type the result into Notepad", "parameters": { "text": "${now.local}: ${api.body}" } }
```

POST with a JSON body (inner quotes escaped):

```json
{ "stepNumber": 1, "action": "http.post", "description": "Create item",
  "parameters": { "url": "http://localhost:9000/items", "body": "{\"name\":\"widget\",\"qty\":3}", "storeAs": "created" } }
```

If the reply is `{"id":"42","status":"ok"}`, later steps can use `${created.id}` and `${created.status}`. `${created.body}` is the raw text. The step fails on any non-2xx status, and the failure text contains the reply.

Put values from earlier steps inside the body with `${...}`: `"body": "{\"id\":\"${created.id}\"}"`. Quote them so the result is valid JSON.

## 11. Rows from a sheet (Excel, Google Sheets, SharePoint) through sheet-service
**Verified** for a local `.xlsx` and a Google Sheet. SharePoint needs a one-time sign-in by a person.

sheet-service listens on `http://localhost:5090`. The path goes in `source`; credentials are never in the script. Row 1 is the header. Rows are numbered as in the sheet; columns are addressed by header name.

Read rows 2-21 (the `text` output is a tab-separated table, ready to paste):
```json
{ "stepNumber": 1, "action": "http.post", "description": "Read rows 2-21",
  "parameters": { "url": "http://localhost:5090/batch",
    "body": "{\"source\":{\"path\":\"C:/data/items.xlsx\",\"sheet\":\"Items\"},\"startRow\":2,\"endRow\":21}",
    "storeAs": "read" } }
```
Outputs: `${read.text}`, `${read.count}`, `${read.scanned}`, `${read.startRow}`, `${read.endRow}`, `${read.endOfData}`, `${read.nextStartRow}`.

Fill the next 2 rows that are not yet Approved/Rejected (one call, no loop needed):
```json
{ "stepNumber": 5, "action": "http.post", "description": "Process next 2 pending rows",
  "parameters": { "url": "http://localhost:5090/apply",
    "body": "{\"source\":{\"path\":\"C:/data/items.xlsx\",\"sheet\":\"Items\"},\"limit\":2,\"pending\":{\"column\":\"Approval_Status\",\"doneValues\":[\"Approved\",\"Rejected\"]},\"set\":{\"Approval_Status\":\"Approved\",\"Bot_Status\":\"SUCCESS\"}}",
    "storeAs": "apply" } }
```
Outputs: `${apply.updated}`, `${apply.text}`. `limit` and `set` are required and every `set` value is a string.

Write specific rows and columns in one call: `POST /update` with `{"source":{...},"rows":[{"row":5,"values":{"Bot_Status":"SUCCESS"}},{"row":6,"values":{"Bot_Status":"FAILED"}}]}`. Outputs `${upd.rows}`, `${upd.cells}`. Nothing is written if any row or column name is invalid.

Add rows below the data, for a report: `POST /append` with `{"source":{...},"rows":[{"Id":"1","Result":"Sent"}]}`, values by column name (**verified** with `.xlsx` from terminal segments; from a desktop segment **not run**). Looking a row up by value, and sending a mail: `../tracto-terminal-rpa/references/recipes.md`.

`source.path` forms: local `C:/data/book.xlsx`; Google `https://docs.google.com/spreadsheets/d/<id>/edit` (a real Google Sheet, not an uploaded `.xlsx`, shared with the service account as Editor); SharePoint/OneDrive `https://<tenant>.sharepoint.com/...`. Use forward slashes in paths. A column name that does not match row 1 exactly fails with `column "X" not found in header`. A SharePoint 401 means the saved sign-in expired: a person must run `sheet-service login`; the script cannot fix it.

Read ONE cell into a variable. Use this, not `/batch`, when a later step needs a single value such as an ID: `/batch` returns a table with a header line, not a bare value.
```json
{ "stepNumber": 1, "action": "http.post", "description": "Read the invoice number",
  "parameters": { "url": "http://localhost:5090/cell",
    "body": "{\"source\":{\"path\":\"C:/data/invoices.xlsx\",\"sheet\":\"Invoices\"},\"row\":2,\"column\":\"InvoiceNumber\",\"required\":true}",
    "storeAs": "invoice" } }
```
Outputs: `${invoice.value}`, `${invoice.row}`, `${invoice.column}`, `${invoice.found}`. `required` makes an empty cell fail the step, which is what you want when the next step cannot work without it. In a later segment the value is `${param.invoice.value}`.

Show a result on screen: add `app.launch notepad.exe`, `delay`, then `notepad.type` with `${read.text}`.

## 12. Repeat something N times
Use a step loop: `while` with `maxIterations` N, the steps, `endwhile`. `${loop.index}` is the pass number from 1; `break` with a condition leaves early. For one pass per sheet row, ask sheet-service `/row/next` in each pass and `break` on `${next.done}` (`loops-and-conditions.md`, "Step loop"; without a status column, "A sheet without a status column"). A set-based call (recipe 11) is better when one call can change every row.

## 13. Paste a table into Excel
**Not run.** Excel splits tab-separated text across cells when it is pasted. The `text` from `/batch` is tab-separated, so: open Excel with the workbook (recipe 6), `delay` 5000, `notepad.type` with `windowTitle` `"Excel"` and the text (`notepad.type` pastes into any window it can match by title), or set the clipboard through a `notepad.type` into Notepad and copy it. Position the cursor first with `key Ctrl+Home` or `Ctrl+G` and a cell address. Verify on the target machine before relying on it.

## 14. Read a text file or the clipboard into variables

**Read a file** (`file.read`, **not verified by a run**):
```json
{ "stepNumber": 1, "action": "file.read", "description": "Read the input file", "parameters": { "path": "C:\\data\\input.txt", "storeAs": "doc" } },
{ "stepNumber": 2, "action": "notepad.type", "description": "Use its text", "parameters": { "text": "${doc.firstLine} (${doc.lineCount} lines)" } }
```
Outputs: `${doc.text}`, `${doc.firstLine}`, `${doc.lineCount}`. No window opens and nothing needs to be focused. The step fails when the file is missing, over 5 MB, or locked.

**Read what an app copied** (`clipboard.get`, **verified** with Notepad):
```json
{ "stepNumber": 1, "action": "key", "description": "Select all", "parameters": { "key": "Ctrl+A", "window": "input.txt - Notepad" } },
{ "stepNumber": 2, "action": "key", "description": "Copy", "parameters": { "key": "Ctrl+C", "window": "input.txt - Notepad" } },
{ "stepNumber": 3, "action": "delay", "description": "Let the clipboard settle", "parameters": { "ms": "500" } },
{ "stepNumber": 4, "action": "clipboard.get", "description": "Read the copied text", "parameters": { "storeAs": "copied" } }
```
Outputs: `${copied.text}`, `${copied.firstLine}`. The step fails when the clipboard has no text, which usually means the copy went to the wrong window. Read the clipboard before any `notepad.type`, which overwrites it. A PDF viewer in a browser does not reliably put text on the clipboard (recipe 9).

## 15. Pass text from a desktop step to a browser (segmented script)
**Verified** (`notepad-to-bing`: ran to `SUCCEEDED`; the first line of the note was searched on Bing).

One file, two segments. The desktop segment reads the text; the browser segment uses it as `${param.note.firstLine}`. The full file is `references/templates/segmented-notepad-to-bing.json`; the shape is:

```json
{
  "id": "notepad-to-bing", "name": "Notepad To Bing", "version": "1.0.0",
  "params": { "notePath": "C:\\data\\search-text.txt", "noteName": "search-text.txt" },
  "segments": [
    { "name": "Read the note", "runtime": "desktop", "steps": [
      { "stepNumber": 1, "action": "app.launch", "description": "Open Notepad", "parameters": { "executable": "notepad.exe", "args": "${param.notePath}" } },
      { "stepNumber": 2, "action": "delay", "description": "Wait 2000 ms", "parameters": { "ms": "2000" } },
      { "stepNumber": 3, "action": "key", "description": "Select all the text", "parameters": { "key": "Ctrl+A", "window": "${param.noteName} - Notepad" } },
      { "stepNumber": 4, "action": "key", "description": "Copy the selected text", "parameters": { "key": "Ctrl+C", "window": "${param.noteName} - Notepad" } },
      { "stepNumber": 5, "action": "delay", "description": "Wait 500 ms", "parameters": { "ms": "500" } },
      { "stepNumber": 6, "action": "clipboard.get", "description": "Read the clipboard", "parameters": { "storeAs": "note" } },
      { "stepNumber": 7, "action": "key", "description": "Close the window", "parameters": { "key": "Alt+F4", "window": "${param.noteName} - Notepad" } }
    ] },
    { "name": "Search Bing", "runtime": "browser", "steps": [
      { "stepNumber": 1, "action": "navigate", "description": "Open Bing", "parameters": { "url": "https://www.bing.com/" } },
      { "stepNumber": 2, "action": "fill", "description": "Enter the search text", "parameters": { "css": "#sb_form_q", "value": "${param.note.firstLine}" } }
    ] }
  ]
}
```

- The desktop segment stores the text as `note`; inside that segment it is `${note.firstLine}`, in the next segment it is `${param.note.firstLine}`.
- `params` supply defaults (here the file path and name). A job can override them, so the same script can read a different file per run.
- The file must be saved (no `*` in the title), so Alt+F4 closes Notepad without a prompt. Match the Notepad title by file name.
- For the reverse direction (browser result into a desktop step), store the value in the browser step (`storeAs: "first"`) and use `${param.first}` in a later desktop segment. The browser host also exposes the same value as `${param.first.value}`. This direction was not run; the forward direction above was.
- Run it with a desktop worker and a browser worker both online; each segment waits until a worker of its runtime pulls it. The desktop machine must be idle and unlocked (SKILL.md rule 8).

---

## 16. Split one desktop job into stages (several desktop segments)

**Not verified end to end.** The mechanism is the same one recipe 15 uses across runtimes, which
is verified; two desktop segments in a row have not been run on a live worker.

Use this when a stage produces a value worth recording, or when you want the Orchestrator to
show which stage failed. Template: `references/templates/segmented-desktop-stages.json`.

```json
{
  "id": "desktop-stages",
  "name": "Desktop Stages",
  "version": "1.0.0",
  "params": { "inPath": "C:\\data\\note.txt", "outPath": "C:\\data\\summary.txt" },
  "segments": [
    { "name": "Read the note", "runtime": "desktop", "steps": [
      { "stepNumber": 1, "action": "file.read", "description": "Read the note into variables",
        "parameters": { "path": "${param.inPath}", "storeAs": "note" } }
    ] },
    { "name": "Write the summary", "runtime": "desktop", "steps": [
      { "stepNumber": 1, "action": "app.launch", "description": "Open Notepad",
        "parameters": { "executable": "notepad.exe" } },
      { "stepNumber": 2, "action": "delay", "description": "Wait for the window",
        "parameters": { "ms": "2000" } },
      { "stepNumber": 3, "action": "notepad.type", "description": "Type what the first segment read",
        "parameters": { "text": "First line: ${param.note.firstLine}",
                        "windowTitle": "Untitled - Notepad" } }
    ] }
  ]
}
```

What makes this work, and what breaks it:

- The first segment publishes with `storeAs: "note"`. The second reads it as
  `${param.note.firstLine}`, with the `param.` prefix, because it is a different segment.
  Inside one segment it would be `${note.firstLine}`.
- **The second segment opens its own Notepad.** It cannot use one the first segment left open:
  segments are separate runs and may be claimed by different desktop workers, so nothing on the
  screen is guaranteed to survive the boundary.
- Put steps that must share the screen in the **same** segment. Opening an app in one segment
  and typing into it from the next is the single most common way to get this wrong.
- Step numbers restart at 1 in every segment.

Split on values, not on convenience: if two stages share anything other than a `storeAs` output,
they belong in one segment.

## 17. Use a file a browser segment downloaded

**Not run as a mixed flow.** The desktop runtime has no download of its own: a file from a
website or a mailbox is fetched by a browser segment with `download` (the `tracto-browser-rpa`
skill), and its full path reaches the desktop segment as `${param.<storeAs>.path}`.

```json
{ "name": "Fetch the report", "runtime": "browser", "steps": [
  { "stepNumber": 2, "action": "download", "description": "Download the report", "parameters": { "role": "link", "name": "Download report", "storeAs": "report" } }
] },
{ "name": "Use the report", "runtime": "desktop", "steps": [
  { "stepNumber": 1, "action": "file.read", "description": "Read the file", "parameters": { "path": "${param.report.path}", "storeAs": "doc" } }
] }
```

- The saved name carries the date and time (`report_2026-11-27_14-14-21.csv`); always use the
  path from `${param.report.path}`, never a fixed name.
- The path is on the **browser worker's** machine. It works when both workers run on the same
  machine or the folder is shared.
- To open the file in an app, use recipe 6 with the path; to copy or move it, recipe 4.

---

## 18. Use a stored secret and variable

**Verified end to end** (a desktop worker sent a stored user id and password to a local listener;
a run that tried to store the echoed password as an output was refused).

```json
{ "stepNumber": 1, "action": "http.post", "description": "Sign in to the API",
  "parameters": { "url": "https://erp.example.com/login",
                  "body": "user=${env:GP100_ERP_USERNAME}&pw=${env:GP100_ERP_PASSWORD}",
                  "storeAs": "reply" } }
```

`ERP_USERNAME` is a plain variable and `ERP_PASSWORD` points at a secret, both in a group on the
Orchestrator's Groups page that lists this script. The script reads them with the group's number
in front (`GP100_`, where 100 is the number shown on the group page). Do not put the password in the script, a
parameter or a sheet. `references/credentials.md` has the rules (the name, masking, why `reply`
cannot hold the password). Files:
`templates/desktop-credential-check.json`.

---
## When a script misbehaves

| Symptom | Likely cause |
|---|---|
| Run succeeded but nothing happened | Keystrokes went to the wrong window, a dialog swallowed them, or the step went on before the screen was ready. Check for each screen (`window.wait` or a check loop), use specific titles, look for confirmation dialogs. |
| Text appeared in the wrong Notepad window or tab | `"Notepad"` matched several windows. Use the file name or `"Untitled - Notepad"`. |
| Step failed right after a program started | Console program, document path or running browser used with `app.launch`. Use the Run dialog. |
| `UnknownAction:<name>` | The action does not exist, or the Host running the job is an older build. |
| `CONFIGURATION` on a step | A required parameter is missing or empty, or a number/boolean/coordinate is malformed. |
| Literal `${something}` in typed text | The variable was never defined, or the `storeAs` name differs. Run the validator. For a value from an earlier segment, write `${param.name.field}`; for a job parameter, check it is in `params` or in the job's `params`. |
| A later segment never starts | The earlier segment failed or was cancelled, or no worker of that runtime is online. |
| `HTTP 4xx/5xx: ...` | The reply body after the colon says why. |
| Script has no steps / malformed | An envelope or `payload` was written by hand. Use the flat format. |
