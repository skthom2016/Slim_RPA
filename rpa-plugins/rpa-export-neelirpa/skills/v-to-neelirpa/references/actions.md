# Actions

Created: 2026-12-31 | Last updated: 2026-12-31

Parameters and traps of each NeeliRPA action are in the `tracto-desktop-rpa`, `tracto-browser-rpa`,
`tracto-terminal-rpa` and `tracto-sap-rpa` skills. Status is as in [document.md](document.md). "See solution design"
means the `tracto-solution-design` skill: no NeeliRPA action does this, so do not invent one.

An action not listed here (`proposed`) is built from the step's `intent`, with the same rules.

## app

| Action | NeeliRPA | Status |
|---|---|---|
| `app.open` | Desktop `app.launch` (`executable`, `args` without spaces inside a value), then `window.wait`. Documents, console tools and running browsers: the Run dialog | not run |
| `app.close` | Desktop `key` `Alt+F4` on a specific window, then a check loop until `window.exists` is `false`; handle a save prompt. A browser closes by itself at the end of its segment | verified |
| `app.activate` | Desktop `focus` or `navigate`, which do not fail when the window is missing: follow with `window.wait` | not run |
| `app.kill` | `shell.run` `Stop-Process -Name <process> -Force -ErrorAction SilentlyContinue`. Ending a browser before web work is not needed: a browser segment starts its own, and leaving it out keeps a person's windows open | verified |

`app.close` and `app.kill` are verified only as the browser case, where no step is needed.

## ui

A browser step names its element by role, label, placeholder or CSS. A desktop script cannot see the screen: keys and
window titles first, pixel `offset` clicks last.

| Action | NeeliRPA | Status |
|---|---|---|
| `ui.click` | Browser `click` (verified), `dblclick`. Desktop `key` route, else `click` with `window` and `offset`; no double click | verified |
| `ui.type` | Browser `fill`, which replaces the content; `type` where the page reacts to keys. An empty value ends the run: put `if ... notEmpty` around the step. Desktop `type` or `notepad.type`; `clear` `true`: `Ctrl+A` first (desktop). A password: group variable, no `storeAs` | verified |
| `ui.key` | Browser `press` (`Enter`, `Tab`, `Control+a`); desktop `key` (`{ENTER}`, `^a`). Translate the source's key codes; a hold or a key sequence becomes several steps | not run |
| `ui.readText` | Browser `wait`, then `getText`, `getValue` or `getAttr` with `storeAs` (`getText` verified). Desktop: copy with keys, then `clipboard.get`; text that cannot be copied: see solution design | verified |
| `ui.select` | Browser `select` with the option's value; desktop keys. An empty item ends the run: `if ... notEmpty` | verified |
| `ui.check` | Browser `check` or `uncheck` (sets the state; a source that only clicks would toggle). Desktop: `{SPACE}` toggles and the state cannot be read; make sure of the start state or see solution design. `uncheck` and desktop not run | verified |
| `ui.waitFor` | `state` `present`: browser `wait` (verified), desktop `window.wait` for a window. `gone`: check loop with `exists` or `window.exists` until `false`. `attribute`: check loop with `getAttr` | verified |
| `ui.exists` | Browser `exists`; desktop `window.exists` (windows only; an element inside a window cannot be probed). Then `if` | not run |
| `ui.extractTable` | Browser `getTexts` over cells or rows, split by a command; paging is a step loop. A table is not held as rows: write each row where it belongs. Desktop: the application's export, else see solution design | not run |

## web

| Action | NeeliRPA | Status |
|---|---|---|
| `web.open` | Browser segment with `navigate`; `file:///` pages open. A sign-in that must be kept: `profile`. A browser a person already has open cannot be used | verified |
| `web.navigate` | `navigate` with an absolute address, then `wait` for the element needed. Written out as `file:///` from a folder: `([Uri]'<path>').AbsoluteUri` in a terminal step | verified |
| `web.close` | No step: the browser closes at the end of the segment | verified |
| `web.download` | `download` on the element that starts the file (`folder` inside the worker's file roots, `storeAs`). From an address without a page: `shell.run` `Invoke-WebRequest` | not run |
| `web.upload` | `upload` (`path` inside the file roots), then `click` the page's submit | not run |

## sap

| Action | NeeliRPA | Status |
|---|---|---|
| `sap.logon` | `tracto-sap-rpa`, recipe "Log on through SAP Logon"; user, password, client and program path from a group. Ask which method the client allows | not run |
| `sap.callTransaction` | `key` `^/`, `type` `/n<code>`, `{ENTER}`, then a check loop for the screen's title | not run |
| `sap.readStatusbar` | No action reads a screen. SAP GUI Scripting, RFC or an export: see the `tracto-sap-rpa` skill and solution design. Without one: `needs redesign`, propose checking the effect (next screen's title, exported file) | not run |

## file and folder

Terminal `shell.run` unless named. Text from data goes into a here-string (formulas.md). Paths take `-LiteralPath`.

| Action | NeeliRPA | Status |
|---|---|---|
| `file.read` | Desktop `file.read` (`text`, `firstLine`, `lineCount`, up to 5 MB); or `Get-Content -Raw -LiteralPath` with the source's encoding | not run |
| `file.write` | `[IO.File]::WriteAllText` or `AppendAllText` with the encoding named (Windows PowerShell's `UTF8` adds a byte order mark) | not run |
| `file.copy` | `Copy-Item -LiteralPath ... -Destination ...`; without overwrite, test the target first. Many files: `robocopy` with `okExitCodes` `0,1,2,3,4,5,6,7` | not run |
| `file.move` | `Move-Item`; it fails on an existing target unless `-Force` | not run |
| `file.delete` | `Remove-Item -LiteralPath`; no recycle bin | not run |
| `file.exists` | `[IO.File]::Exists` in a command (verified), or desktop `file.exists` | verified |
| `folder.list` | `Get-ChildItem`; one output, so give one file per pass by index, or work on all inside one command | not run |
| `folder.create` | `[IO.Directory]::CreateDirectory`; no error when it exists | verified |

## excel

Through sheet-service with `http.post` (`.xlsx`, Google Sheets, SharePoint; only `.xlsx` has been run). The workbook is
closed in Excel while the script runs. Rows are numbered as on the sheet, columns named by header text. A sheet without
a header row, `.xls`, a range that is not whole rows under a header: see solution design. `.csv`: `Import-Csv` and
`Export-Csv` in a command.

A cell comes back as displayed, not as stored: check number and date formats of columns that are compared or computed.

| Action | NeeliRPA | Status |
|---|---|---|
| `excel.readRange` | No table variable. Rows are used where they are read: per pass `/cell` (verified) or `/row/next`; for work over all rows, a command that pages through `/batch` (formulas.md, "Rows of a sheet") (verified) | verified |
| `excel.writeRange` | `/update` with row numbers and column names, for rows below an existing header. Creating a workbook, replacing a sheet or writing headers: see solution design | not run |
| `excel.appendRange` | `/append`: rows by column name; an unknown column is refused. Run on `.xlsx` | verified |
| `excel.readCell` | `/cell` with `row` and `column`; `required` `true` to fail on an empty cell. A cell address is turned into row and header name. The call is verified; the reply is trimmed | verified |
| `excel.writeCell` | `/update` with one row and column | not run |
| `excel.runMacro` | No action. See solution design (rebuild the macro's work, or Excel automation from a command where Excel is installed) | not run |

## table, text and var

| Action | NeeliRPA | Status |
|---|---|---|
| `table.filter` | `Where-Object` in the command that reads the rows; inside a loop, `if` around the pass. sheet-service's `pending` ignores letter case | not run |
| `table.addRow` | An in-memory row is not held: its values go straight into the `/append` body | verified |
| `table.copyStructure` | No step: rows are written by column name into the existing header | verified |
| `text.format` | Joining: `${...}` in the text. Number or date format: PowerShell `.ToString(format, culture)`; formulas.md | verified |
| `var.set` | A fixed value: written where used. Joining: `${...}`. A word that a later `if` reads: `shell.run` `cmd` `echo <word>` with `storeAs`. Computed: a PowerShell step, one value per step | verified |

## email

Through `integration-service` (needs its database). The account is part of the body, its password or client secret from a
group variable. A lost reply does not mean the mail was not sent: a rerun can send it twice.

| Action | NeeliRPA | Status |
|---|---|---|
| `email.send` | `http.post` `/mail/send` (`tracto-terminal-rpa`, `references/recipes.md`) with `account`, `to` and `cc` (lists), `subject`, `body` (plain text), `attachments` (paths under the service's data folder `SIS_DEMO_ROOT`). HTML, `bcc`, drafts, send-as: see solution design | verified |
| `email.read` | `/mail/fetch` with `account`, `folder`, `max`, `subjectContains`, `sinceDays`. The reply is a list: call it from a PowerShell step (`Invoke-RestMethod`), not `http.post`. Messages already marked with `/mail/processed` are left out; nothing is marked read; other filters, unread only included, are applied in the command | not run |
| `email.saveAttachments` | `/mail/save` with `account`, `id`, `what` (`attachments` or `eml`), `folder` (under the data folder) | not run |

`email.send` is verified with the IMAP/SMTP account form against a local test mail server. The Outlook (`graph-app`)
form and real mail accounts are not run.

```json
{ "action": "http.post", "description": "<V id>: send the message",
  "parameters": { "url": "${param.mailService}/mail/send", "timeoutMs": "150000",
    "body": "{\"account\":{\"name\":\"gmail\",\"kind\":\"imap\",\"imap\":{\"smtpHost\":\"${param.smtpHost}\",\"smtpPort\":${param.smtpPort},\"smtpTls\":\"${param.smtpTls}\",\"user\":\"${env:GP<number>_MAIL_USER}\",\"password\":\"${env:GP<number>_MAIL_PASSWORD}\"}},\"to\":[\"${recipient.value}\"],\"subject\":\"<subject>\",\"body\":\"<text>\"}" } }
```

Gmail takes `smtp.gmail.com`, port `465`, `tls` and an app password; Outlook takes `"kind":"graph-app"` with `tenantId`,
`clientId`, `clientSecret`, `mailbox`. Ask which account the bot sends from.

## http, db and command

| Action | NeeliRPA | Status |
|---|---|---|
| `http.call` | `http.get` / `http.post` (flat fields of a JSON reply become values; a non-2xx reply fails the step). Headers, other methods, nested replies: a PowerShell step with `Invoke-RestMethod`, the key as `$env:` from a group variable | not run |
| `db.query` | No action. See solution design (a Go service that runs the query; a command-line client is the other way) | not run |
| `command.run` | `shell.run`: `command`, `workingDir` inside the worker's roots, `okExitCodes`, `storeAs`. No input can be typed into it | not run |

## queue, asset and credential

`integration-service` has work items (statuses `Pending`, `Running`, `Done`, `Failed`, `Held`, `Duplicate`). A queue of
the source tool that other processes fill or read stays with them: see solution design.

| Action | NeeliRPA | Status |
|---|---|---|
| `queue.add` | `http.post` `/workitems/add` with `queue`, `key` (the `reference`; the same key is not added twice), `payload`. Priority and dates: none | not run |
| `queue.next` | `/workitems/claim` with `queue`, `limit` `1`; the reply is a list, so call it from a PowerShell step and leave the loop when it is empty | not run |
| `queue.setStatus` | `http.post` `/workitems/update` with `id`, `status` (`Done`, `Failed`), `reason`, `attemptsDelta` | not run |
| `asset.get` | No step: a `param`, or a group variable `${env:GP<number>_<name>}` when it differs per installation or is secret | not run |
| `credential.get` | No step: group variables written where used (user plain, password a secret) | verified |

## run

| Action | NeeliRPA | Status |
|---|---|---|
| `run.log` | No log action. A terminal step prints the line and adds it to a log file; data goes into a here-string. In a browser segment there is none: log in a following terminal segment | verified |
| `run.delay` | `delay` (desktop at most 30000, browser 60000); a terminal segment has none, use `Start-Sleep -Milliseconds` in a `shell.run` step. A wait for something becomes a check | not run |
| `run.screenshot` | No action. The browser worker saves one on a failed step by itself. Otherwise see solution design | not run |
| `run.checkStop` | No step: a run is stopped by cancelling the job | not run |

## image and ocr

| Action | NeeliRPA | Status |
|---|---|---|
| `image.click` | `needs redesign`: no picture matching. Propose a named element (browser), a keyboard route or window offset (desktop), or an API of the application | not run |
| `image.exists` | `needs redesign`: propose `exists`, `window.exists`, `file.exists` on what the picture stands for | not run |
| `ocr.readText` | `needs redesign` for text read off the screen: propose copy and `clipboard.get`, the application's export, or its API. Text of a file (scan, PDF) can be read by a service: see solution design | not run |

The terminal and browser log line:

```json
{ "action": "shell.run", "description": "<V id>: log the outcome",
  "parameters": { "command": "$l = @'\n<text with ${values}>\n'@\nAdd-Content -LiteralPath '${param.logFile}' -Encoding UTF8 -Value (\"{0:yyyy-MM-dd HH:mm:ss}  {1}\" -f (Get-Date), $l)\n$l" } }
```
