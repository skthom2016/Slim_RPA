# Loops and conditions

Created: 2026-11-11 | Last updated: 2026-12-31

Tracto has two ways to build a process that decides or repeats. Use these names; a developer who names one gets that one.

| Name | What it is | Where the decisions and the repeating are |
|---|---|---|
| **Inline flow** | One script. It branches and loops inside itself and may ask a Go API for an answer or for the next item, then carries on. No child jobs. | `if` / `elseif` / `else` / `endif` and `while` ... `endwhile` in a segment, `when` on a segment, `loops` over segments, and Go APIs that answer a question or hand out the next item |
| **Main-child architecture** | A short main job asks a Go service to run a child job per item; Go may also pick which child runs. | In Go (sheet-service or another Go API) |

An inline flow has four tools; pick the smallest one that does the job:

| Tool | Decides or repeats | Who runs it | Runtimes inside |
|---|---|---|---|
| **Step branch** `if` ... `endif` | Some steps of a segment, or not | The runtime, on the PC or page | One (the segment's) |
| **Segment branch** `when` | A whole segment, or `SKIPPED` | The Orchestrator, before it queues the segment | Any |
| **Step loop** `while` ... `endwhile` | Some steps of a segment, again and again | The runtime | One (the segment's) |
| **Segment loop** `loops` | A range of segments, again and again | The Orchestrator | Any, in any order |

## Choosing

- **The developer says "inline flow":** build one script with the tools above, and a Go API call where the script needs an answer or the next item (see "Inline flow"). **Never** start a batch, queue a child or write a child script.
- **The developer says "main-child" or "main-child architecture":** build the main job, the child and the Go call as in "Main-child architecture".
- **Choosing the design, or a task that needs something no action or service does:** the `tracto-solution-design` skill.
- **Neither is named:** use an inline flow. Choose main-child only when the developer asks for it, or when each item must be its own run (its own retry, its own audit line in the Orchestrator, items started by Go one by one). Say which you chose and why, so the developer can correct it.

Which loop inside an inline flow:

| The work for one item | Use |
|---|---|
| Fits in one runtime (all browser, all desktop or all terminal, plus `http.post` calls) | **Step loop** in that segment. Fastest: the browser or app stays open between items. |
| Needs two or more runtimes per item (browser downloads, terminal makes folders, desktop writes Excel) | **Segment loop** over those segments. |
| An item has sub-items (invoices and their lines, folders and their files) | **Segment loop** for the items, and a **step loop** inside one of its segments for the sub-items. |
| A fixed, small, known number of repeats | Either loop with `maxIterations`, or just the steps written out. |

## The rule

- **Inside a segment:** steps run top to bottom, except where an `if` block runs or skips its steps and a `while` block repeats them. The first failed step stops the segment, unless it is inside a `while` whose `onError` is `continue` (the default): then only that pass ends. The `condition` field exists in the format but every runtime ignores it, so writing one changes nothing. There is no retry.
- **Across segments:** segments run in order, each when the one before succeeded, except that a `when` can skip a segment and a segment loop repeats its range.
- **A decision (inline flow):** an `if` block for steps, a `when` for whole segments, and a Go API call when the rule is too hard for `if` (many conditions, arithmetic, dates, lookups). See "Inline flow".
- **A loop over items (inline flow):** a step loop or a segment loop that asks a Go API for one item per pass (sheet-service `/row/next` for a sheet) and leaves when the API says nothing is left. See "Step loop" and "Segment loop".
- **A loop over items (main-child):** a short **main job** asks the Go service (sheet-service, port 5090) to start a batch, then ends. sheet-service queues a **child job** for each pending row, one at a time, waits for it, and writes its results back into the row. For any source other than a sheet, the same shape needs a matching Go API; see "Any other source of items".
- **A decision about which child runs (main-child):** a Go API checks the condition and queues the appropriate child. See "Main-child architecture: Go picks the child".

In main-child the main job is not the loop and does not wait for it. It only starts it. In an inline flow the script is the loop, and the Go API only answers each call.

## Main-child architecture: one child job per row

```
Main job (desktop)  --POST /process/start-->  sheet-service (Go, 5090)
 ends in seconds                                for each row whose Status is not Done, in order:
                                                  queue the child job with that row's value(s)
                                                  wait for it to end
                                                  write its outputs, Status and Message into the row
```

Build three things.

**1. A workbook** (or Google Sheet / SharePoint file) with one row per item. Row 1 is the header. It needs the input column(s), one column for each value the child returns, a `Status` column and, usefully, a `Message` column. Nothing else.

| Id | InvoiceItem | Total | Date | Status | Message |
|---|---|---|---|---|---|
| 494559 | | | | | |
| 815068 | | | | | |

**2. A child script**: one unit of work, for one item. It receives the row's value as a parameter, returns values with `storeAs`, and never touches the sheet. It is published on its own. This one is a browser child (verified):

```json
{
  "id": "acme-child-fetch-invoice",
  "name": "ACME Child: Fetch One Invoice",
  "version": "1.0.0",
  "params": { "invoiceId": "349236" },
  "segments": [
    {
      "name": "Search one invoice on ACME",
      "runtime": "browser",
      "profile": "default",
      "steps": [
        { "stepNumber": 1, "action": "navigate", "description": "Open the invoice search page", "parameters": { "url": "https://acme-test.uipath.com/invoices/search" } },
        { "stepNumber": 2, "action": "wait", "description": "Wait for the invoice number box", "parameters": { "css": "#invoiceNumber", "timeoutMs": "15000" } },
        { "stepNumber": 3, "action": "fill", "description": "Enter the invoice number", "parameters": { "css": "#invoiceNumber", "value": "${param.invoiceId}" } },
        { "stepNumber": 4, "action": "click", "description": "Click Search", "parameters": { "role": "button", "name": "Search" } },
        { "stepNumber": 5, "action": "wait", "description": "Wait for the search result", "parameters": { "css": "table.table td:nth-child(3)", "timeoutMs": "15000" } },
        { "stepNumber": 6, "action": "getText", "description": "Read the invoice item", "parameters": { "css": "table.table td:nth-child(3)", "storeAs": "invItem" } },
        { "stepNumber": 7, "action": "getText", "description": "Read the invoice total", "parameters": { "css": "table.table td:nth-child(4)", "storeAs": "invTotal" } },
        { "stepNumber": 8, "action": "getText", "description": "Read the invoice date", "parameters": { "css": "table.table td:nth-child(5)", "storeAs": "invDate" } }
      ]
    }
  ]
}
```

The `params` default is only used when the child is run on its own; the batch overrides it for every row. A child can equally be a desktop script.

**3. A main script**: one `http.post` step. Desktop, browser and terminal segments all have `http.post`; the examples here use a desktop script. Give it `params` so the workbook path can be overridden when the job is submitted:

```json
{ "stepNumber": 1, "action": "http.post", "description": "Start the batch; this job then ends",
  "parameters": {
    "url": "http://localhost:5090/process/start",
    "body": "{\"source\":{\"path\":\"${param.excelPath}\",\"sheet\":\"${param.sheetName}\"},\"child\":{\"artifactId\":\"acme-child-fetch-invoice\",\"version\":\"1.0.0\"},\"params\":{\"invoiceId\":\"Id\"},\"outputs\":{\"invItem.value\":\"InvoiceItem\",\"invTotal.value\":\"Total\",\"invDate.value\":\"Date\"},\"statusColumn\":\"Status\",\"messageColumn\":\"Message\",\"timeoutSeconds\":180}",
    "storeAs": "batch" } }
```

### The request

| Field | Meaning |
|---|---|
| `source` | The sheet: `path` and `sheet` (tab name). Forward slashes in the path. |
| `child` | `artifactId` and `version` of the published child script. |
| `params` | Child parameter name -> the column that supplies it. The child reads `${param.<name>}`. |
| `outputs` | Optional. Name the child published -> the column it is written to. Leave it out for a child that only does something, such as sending an email: its row still gets `Status`. |
| `statusColumn` | Holds `Done` or `Failed` per row. A row is pending until it holds a `doneValues` entry (default `["Done"]`). Default column name `Status`. |
| `messageColumn` | Optional. Says why a row failed; on success it is cleared, or set to `successMessage`. |
| `successMessage` | Optional, needs `messageColumn`. Text written there when a row succeeds, for example `Message sent`. |
| `timeoutSeconds` | How long one child may run before it is cancelled. Default 300. |

**Output names are `storeAs` plus the field.** A `getText` stored as `invItem` publishes `invItem.value`, so the request says `"invItem.value"`. `getTexts` publishes `.value` and `.count`. A `http.post` publishes `.statusCode`, `.body` and the top-level fields of a JSON reply.

The reply is `{"batchId": "...", "state": "Running", "total": 9}`, readable in a later step as `${batch.batchId}`.

### What it does, row by row

- Rows run **one at a time, in sheet order**.
- A child that succeeds but lacks a requested output is recorded `Failed`, never written half-empty.
- A child that fails or overruns `timeoutSeconds` is recorded `Failed`; an overrunning child is cancelled so it does not hold the worker. `Message` carries the runtime's own error line.
- **A failed row does not stop the others.**
- **Run the batch again to retry:** only rows whose `Status` is not `Done` are processed.
- Every child is queued with the batch id as its `businessJobId`, so a batch's runs can be traced together in the Orchestrator.

### Following and stopping a batch

```
GET  http://localhost:5090/process/<batchId>          state, counts, each row with its child run id and message
POST http://localhost:5090/process/<batchId>/cancel   cancels the child in flight and stops
```

Batch states: `Running`, `Completed`, `CompletedWithErrors`, `Cancelled`, `Stopped` (gave up; see its message), `Interrupted` (sheet-service restarted mid-batch; start it again to carry on).

**The main job succeeding means the batch started, not that it finished.** The result is in the batch, not in the main job's state. Anything that needs to know the outcome reads `GET /process/<batchId>` or the sheet.

### Rules to follow

- **Publish the child first.** Starting a batch for an unpublished child is refused (`400`), so the main job fails with the reason.
- **No job may start another job and wait for it. Only Go waits.** Workers run one job at a time. A job that waits for another holds its worker, and if the job it waits for needs the same kind of worker, the run hangs for ever with no error. This applies to the main job and to every child alike: a main job that waited for its children, or a child that called Go to start a sub-child and waited for it, deadlocks the same way (a chain of waiting jobs holds one worker per link). The main job therefore starts the batch and ends at once, and a child never starts another job. Go (sheet-service) waits for each job, and it holds no worker while it does.
- **One batch per sheet.** A second start on the same sheet is refused (`409`, with the running `batchId`).
- **Children run sequentially.** A signed-in browser profile can only be used by one run at a time, so do not run a second browser worker on the same profile to speed it up.
- **A child must be safe to run again**, because a retry runs it again for the rows that failed.
- **Every column named in the request must be in row 1, and none may be used twice** (as a param, an output, the status or the message column). Otherwise the start is refused.
- **Close the workbook in Excel.** A result that cannot be written stops the batch (`Stopped`) rather than losing work.
- sheet-service needs to reach the Orchestrator (default `http://127.0.0.1:5080`, setting `SHEET_SERVICE_ORCHESTRATOR_URL`). Three rows in a row that cannot reach it stop the batch.

The request, the rules and the reply above are all a script needs. The full sheet-service API is
in the sheet service's own `README.md`, for people changing the service.

### Changing the child later

The main job does not hold a job id. It names the child by **artifact id and version**, written as text in its `http.post` body (`"child":{"artifactId":"...","version":"1.0.0"}`); sheet-service queues a new run of that published script for each row.

- A published version can never be replaced with different content: publishing it again returns `VERSION_CONFLICT`. A changed child therefore needs a **new version number** (`1.0.1`), published under the same id.
- The main job keeps running the old child until its body names the new version. That edit changes the main script, so it gets a new version too.
- So a change to the child is three edits: bump and publish the child; point the main body at the new child version; bump and publish the main. Keep the id the same.
- A version of `latest` is not supported; the version is required.

### A child that returns nothing

`outputs` is optional. A child that only does something, such as sending an email, returns no value, and its row still gets `Status`. To show something in the sheet, set `messageColumn` and `successMessage` (for example `"Message sent"`); that text is written to the message column when the row succeeds. `successMessage` is a fixed text, not something the child read from the page.

### Any other source of items: build the API that calls the child

`/process/start` reads the items from a sheet. The pattern is not tied to sheets: the items could be the invoice numbers in a PDF, the files in a folder, the records an API returns, or a list in a database. **In main-child, whatever is done once per item is a main job and a child job, with a Go API in between.** The script of a main job or a child holds no loop over the items. (An inline flow loops inside the script instead.) Never copy steps.

1. **Is there an API that already reads this kind of source?** Today only sheets are covered (`/process/start`: `.xlsx`, Google Sheets, SharePoint/OneDrive). If the items are in a sheet, use it.
2. **If not, a matching API has to be created before the flow can be written.** Tell the developer this plainly, name the source, and add the API as a piece of work of its own (a Go endpoint, in sheet-service or another Go service). Do not work around it with a script. A PDF with many invoices needs an endpoint that extracts the invoice ids and then runs the child once per id.
3. **Then write the child and the main job as usual.** The main job is the same single `http.post` to the new endpoint, and the child takes one item as `${param.<name>}`.

What every such API must do, so that it behaves like `/process/start`:

- **Read the items once, at start, in Go.** The script never sees the whole list.
- **Refuse a request that cannot run, before anything starts:** the child is not published (`400`), a named field or column is missing, or a batch is already running on the same source (`409`).
- **Reply at once** with a batch id (`202`) and do the work in the background, so the main job ends in seconds.
- **Run the child once per item, one at a time:** queue it through the Orchestrator (`POST /jobs` with the child's artifact id and version, the item's values as `params`, the batch id as `businessJobId` and `batchId:itemKey` as `eventId`), poll `GET /jobs/{runId}` until it ends, and cancel it (`POST /jobs/{runId}/cancel`) if it overruns its timeout. Go waits; no job waits for another job.
- **Record each item's result where a person can see it:** `Done` or `Failed`, the child's outputs if any, and the runtime's own error line for a failure. For a sheet that is the row; for a PDF or an API it is a result sheet, a file or a store.
- **A failed item does not stop the others.** A rerun does only the items that are not `Done`. A result that cannot be recorded, or an Orchestrator that cannot be reached three times in a row, stops the batch.
- **Offer `GET /<route>/<batchId>` for progress and `POST /<route>/<batchId>/cancel`**, and mark a batch `Interrupted` if the service restarts mid-batch.
- **Test it against a fake Orchestrator**, as `internal/process/runner_test.go` does: order, failure of one item, rerun, timeout and cancel, refusal before start.

What can be reused: `tracto/sheet-service/internal/process/orch.go` is the Orchestrator client (submit, get, cancel, check a script is published, first error line) and works for any source. The batch loop in `runner.go` and the store in `store.go` are written around sheet rows; a source whose items have no row number needs them generalised to an item key, or a record of its own.

## Inline flow

One script decides and repeats on its own:

1. **Step branch:** `if` / `elseif` / `else` / `endif` inside a segment, decided by the runtime on the PC or page.
2. **Segment branch:** `when` on a segment, decided by the Orchestrator before it queues that segment.
3. **Go decision call:** a step asks a Go API, stores its answer, and a step or segment branch acts on it. For rules too hard for `if`.
4. **Step loop:** `while` ... `endwhile` inside a segment, repeated by the runtime.
5. **Segment loop:** `loops` over a range of segments, repeated by the Orchestrator.

No child job is queued in an inline flow.

Templates to start from, all in this skill's `references/templates/` (the same files are in the
desktop, browser and terminal skills). Each is a copy of a script that ran; paths are
`C:\data\...` placeholders and every sign-in comes from group variables. Sheets are not included:
make one with the columns listed and a `Status` and `Message` column.

| Template | Shows | Sheet columns it reads |
|---|---|---|
| `inline-if-dialog.json` | `window.exists`, then `if` / `else` on a dialog that appears only sometimes (Notepad's **Confirm Save As**) | none |
| `inline-branch-every-runtime.json` | Step branches (`if`, `elseif`, `else`, `match` `any`/`all`) in desktop, browser and terminal segments, and a segment `when` | none |
| `inline-when-segments.json` | A value read through a Go API (sheet-service `/cell`), then segments run or `SKIPPED` by `when` (manager / developer) | the cell holding the role |
| `inline-step-loop-sheet.json` | A step loop in one browser segment: sign in once, then one sheet row per pass | `Id` |
| `inline-step-loop-rows.json` | A step loop in one terminal segment: one command per sheet row | `Id` |
| `inline-segment-loop.json` | A segment loop over terminal, browser and desktop segments, segments named in `loops` | `Id` |
| `inline-nested-loop.json` | A step loop over each item's lines inside a segment loop over the items | items: `Id`, `Customer`; lines sheet per item: `Line`, `Item`, `Amount` |
| `inline-loop-restart-when.json` | A segment loop with no sheet (pass counter in a terminal step) and a `when` on the loop's last segment | none |

### Waiting: check, never sleep

**Never wait a fixed time for something to happen.** How long a window, a page, a file or a
service takes depends on the PC, the network and how busy the other system is; a `delay` that is
enough on one machine is too short on another and wastes time on a third. Wait by **checking**:
look for the thing that shows the step is done, go on as soon as it is there, and stop the run
when it never comes.

1. **A waiting action, when one fits.** It is a check loop in one step:
   desktop `window.wait` (a window opens; fails `WINDOW_NOT_FOUND`), browser `wait` (an element
   becomes visible) and every browser action (each waits for its element on its own).
2. **A check loop**, for everything else: a probe every half second, `break` when it shows the
   step is done, and `maxIterations` as the limit. A loop that reaches it fails the run with
   `LOOP_LIMIT`, so nothing goes on into the wrong screen.

   ```json
   { "action": "while", "description": "Repeat the steps of the loop",         "parameters": { "maxIterations": "60", "onError": "stop" } },
   { "action": "window.exists", "description": "Look for the Export as window", "parameters": { "window": "Export as", "storeAs": "screen1" } },
   { "action": "break", "description": "Leave the loop once it is there",         "parameters": { "left": "${screen1.found}", "op": "equals", "right": "true" } },
   { "action": "delay", "description": "Wait 500 ms",         "parameters": { "ms": "500" } },
   { "action": "endwhile", "description": "End of the loop" }
   ```

   60 passes x 0.5 s = a 30 s limit. The `delay` here is the pause **between checks**, not a
   guess at how long the step takes, and is the only kind of `delay` a script should have.

| Runtime | Probe | Done when |
|---|---|---|
| Desktop | `window.exists` (`found`, `title`) | a window opened: `found` `equals` `true`; a popup closed: `found` `equals` `false`; a title that is part of another (`SAP` in `SAP Logon 800`): `title` `equals` the whole title |
| Desktop | `file.exists` (`found`, `sizeBytes`) | a file was written: `found` `equals` `true` |
| Browser | `exists` (`found`, `count`) | an element appeared or went away; a URL or text: `getText` / `getValue` then `contains` |
| Terminal | `shell.run` with `okExitCodes` so a "not yet" does not fail the step | `Test-Path`, a service's status, a port answering, a row in a log: its `${x.value}` or `${x.exitCode}` |

- **Retry the action, not only the wait.** When a key or click is sometimes lost (a page that
  attaches its handlers late, an app still starting), put the action inside the loop: act, probe
  with a short `waitMs`, `break` when it worked. The action is repeated only when it had no effect.
- **A loop per wait, each with its own `storeAs`** (`screen1`, `screen2`, ...).
- **Pick the limit from the slowest system expected**, not the usual one: the loop ends as soon as
  the check holds, so a generous limit costs nothing on a fast system.
- **What cannot be checked.** A few things leave no trace to look for: the moment a window that
  is already open takes typing, a context menu (no title), two popups with the same title. There,
  a short `delay` (under 2 s) is allowed; say in its `description` why nothing can be checked.
- A terminal command waits inside itself the same way: a PowerShell `do { ... } until (...)`
  loop with a limit, never a bare `Start-Sleep 30`.

### Step branch: `if` / `elseif` / `else` / `endif`

The same blocks work in desktop, browser and terminal segments. For a choice about what is on this PC or page now, or about a value already read. A probe stores what it sees, and `if` compares it:

```json
{ "stepNumber": 10, "action": "window.exists", "description": "Look for the Confirm Save As window", "parameters": { "window": "Confirm Save As", "waitMs": "2000", "storeAs": "replace" } },
{ "stepNumber": 11, "action": "if", "description": "Check whether replace.found is true",   "parameters": { "left": "${replace.found}", "op": "equals", "right": "true" } },
{ "stepNumber": 12, "action": "key", "description": "Confirm replacing the file",  "parameters": { "key": "%y", "window": "Confirm Save As" } },
{ "stepNumber": 13, "action": "else", "description": "Otherwise" },
{ "stepNumber": 14, "action": "delay", "description": "Wait 200 ms", "parameters": { "ms": "200" } },
{ "stepNumber": 15, "action": "endif", "description": "End of the condition" }
```

- `left` and `right` may hold any `${...}` that is set by then: a probe's `found`, an earlier output, `${param.role}`. A name that is **not set fails the step** instead of being compared as text. `${env:...}` and `${secret:...}` may not be used in a condition.
- Operators: `equals`, `notEquals`, `contains`, `startsWith`, `endsWith` (`ignoreCase: "true"` to ignore case), `isEmpty`, `notEmpty` (no `right`), `gt`, `gte`, `lt`, `lte` (both sides must be numbers).
- **`elseif`** takes the same parameters as `if` and is checked only when every `if` and `elseif` above it in the same block did not hold. `else` is optional and comes last. Blocks nest. One chain needs one `endif`:

  ```json
  { "stepNumber": 2, "action": "if", "description": "Check whether role.value is Manager",     "parameters": { "left": "${role.value}", "op": "equals", "right": "Manager" } },
  { "stepNumber": 4, "action": "elseif", "description": "Otherwise check whether role.value is Developer", "parameters": { "left": "${role.value}", "op": "equals", "right": "Developer" } },
  { "stepNumber": 6, "action": "else", "description": "Otherwise" },
  { "stepNumber": 8, "action": "endif", "description": "End of the condition" }
  ```

- **Several conditions in one `if`, `elseif` or `when`:** add `left2` / `op2` / `right2`, `left3` ... up to `left9`. `match` combines them: `all` (the default, AND) or `any` (OR). `ignoreCase` applies to all of them.

  ```json
  { "action": "if", "description": "Check whether any of the conditions holds", "parameters": { "match": "any",
      "left": "${role.value}", "op": "equals", "right": "Manager",
      "left2": "${role.value}", "op2": "equals", "right2": "Lead" } }
  ```

  A mistake in a later condition names it (`op2`, `left3`).
- The engine pairs every `if`, `else` and `endif` before the first step; a script whose blocks do not match fails at once.
- A value stored by a step inside a branch that did not run is not set; an `if` that reads it later fails, and other steps type the `${...}` literally. Store it on both branches, or read it only inside the branch.
- **Probes per runtime.** Desktop: `window.exists`, `file.exists`. Browser: `exists` (the element as any browser step names it, `waitMs` 0 to 300000; outputs `found`, `count`). Terminal: any `shell.run` output (`${x.value}`, `${x.exitCode}` with `okExitCodes` so a non-zero code does not fail the step), for example `Test-Path` stores `True`/`False`.
- The run log shows each decision, for example `if 'true' equals 'true' is true: running its steps`. Steps in a branch that is not taken are neither run nor reported.
- Full example: `templates/inline-if-dialog.json`. **Verified** on Windows 11: the first run found no file, saw no Replace dialog and ran the `else` steps; the second run saw **Confirm Save As**, ran the `if` steps (Alt+Y) and replaced the file. Both `SUCCEEDED`.

### Segment branch: `when` on a segment

For a choice between whole stages of one flow, often in different runtimes (a manager gets files and one email, a developer another email). Give each stage its own segment and a `when`. The Orchestrator checks it just before it would queue that segment: when it holds the segment runs, otherwise the segment is `SKIPPED` and the next one is checked. The run only moves forward; there are no jumps.

```json
{ "name": "Manager: send the manager email", "runtime": "browser",
  "when": { "left": "${param.role.value}", "op": "equals", "right": "Manager", "ignoreCase": "true" },
  "steps": [ ... ] }
```

- Same keys and operators as `if`, including `left2` ... `left9` and `match`. Any runtime.
- It reads **`${param.<name>}` only**: the job's params and the outputs of earlier segments. A name that is not set **fails the run**, naming it. A bad `op` is refused at publish time.
- A skipped segment produces no outputs; a later segment that reads them must have the same condition, or check with `if`.
- When the last segments are all skipped, the run ends `SUCCEEDED`. `GET /jobs/{runId}` lists a skipped segment as `SKIPPED`; the journal has `SEGMENT_SKIPPED` with the values compared, and `SEGMENT_CONDITION_MET` for one that ran.
- Several conditions: `left2` / `op2` / `right2` with `match` `all` or `any`. A catch-all "any other role" segment is `match: all` with `notEquals` for each named role.
- **Verified** with the script in `templates/inline-when-segments.json` (read the role from Excel; manager: files and manager email; developer: developer email; any other role: both skipped), all three roles `SUCCEEDED` with the expected segments skipped.

### Go decision call: ask a Go API, then branch

When the rule is more than `if` can say (many conditions together, arithmetic, dates, a lookup in a database or sheet, a business rule that changes without republishing the script), send the values to a Go API, store its answer, and branch on the answer. The script then carries on; nothing else is queued.

```json
{ "stepNumber": 4, "action": "http.post", "description": "Ask Go what to do for this invoice",
  "parameters": { "url": "${param.rulesApi}/decide/invoice", "contentType": "application/json",
                  "body": "{\"amount\":\"${param.invoice.amount}\",\"vendor\":\"${param.invoice.vendor}\"}",
                  "storeAs": "decision" } },
{ "stepNumber": 5, "action": "if", "description": "Check whether decision.action is approve",     "parameters": { "left": "${decision.action}", "op": "equals", "right": "approve" } },
{ "stepNumber": 6, "action": "...approve steps..." },
{ "stepNumber": 7, "action": "elseif", "description": "Otherwise check whether decision.action is hold", "parameters": { "left": "${decision.action}", "op": "equals", "right": "hold" } },
{ "stepNumber": 8, "action": "...hold steps..." },
{ "stepNumber": 9, "action": "else", "description": "Otherwise" },
{ "stepNumber": 10, "action": "...record the unexpected answer ${decision.action} and ${decision.reason}..." },
{ "stepNumber": 11, "action": "endif", "description": "End of the condition" }
```

- **Who calls it, per runtime.** Every runtime the same way: an `http.post` (or `http.get`) step with `storeAs`, so the top-level fields of a JSON reply become `${decision.<field>}` in the same segment and `${param.decision.<field>}` in later ones. A value put into the JSON body is escaped, so text read off a page or out of a command cannot break it. A segment's `when` can branch on an answer an earlier segment got.
- **The answer reaches a later segment** as `${param.decision.<field>}`, so a `when` can pick whole segments by it.
- **Only flat fields.** Nested objects and arrays in the reply cannot be read. Design the reply as top-level strings, numbers or booleans: for example `action` and `reason`.
- **A reply that is not 2xx fails the step**, and with it the run. A rule the API cannot decide should answer 200 with an `action` such as `unknown`, so the script's `else` handles it.
- **Always write the `else`.** It catches an answer the script does not know, so a new value in the API is seen instead of silently doing nothing.
- **The API answers at once.** It decides and replies; it does not queue a job or wait for one. (A Go API that queues a child is main-child, below.)
- **A value one command can work out** (a text, a number format, a date, a lookup in a sheet) can also come from a terminal step (terminal skill, `references/recipes.md`).
- **No decision API exists yet.** sheet-service answers questions about sheets (`/cell`, which `templates/inline-when-segments.json` uses to read the role and then branch on it), not business rules. When a task needs a rule API, say so and design the endpoint (route, request fields, reply fields, what it answers when no rule matches) before writing the script against it. Do not invent a request shape for an endpoint that does not exist.
- **Values sent are plain text in the request.** Never send a `${env:...}` secret to a decision API.

### Step loop: `while` ... `endwhile`

The same blocks work in desktop, browser and terminal segments. For repeating steps that one runtime can do on its own, for example looking up every invoice of a sheet on a website. The app or browser stays open between passes, so it is the fastest loop.

**Every step needs a `description`**, in desktop, browser and terminal segments, also `else`,
`endif`, `finally` and `endwhile`: the Designer rejects a script without one (`VAL-011`), and so does
the validator.

| Marker | Parameters | Meaning |
|---|---|---|
| `while` | Optional condition (the keys of `if`), `maxIterations`, `timeoutMinutes`, `onError` (`continue` default, or `stop`) | Start of the loop. A condition is checked before each pass; without one the loop runs until a `break` |
| `break` | Optional condition | Leave the loop now, **without** running `finally`. With a condition, only when it holds |
| `continue` | Optional condition | End this pass, run `finally`, start the next |
| `finally` | none | Optional. The steps from here to `endwhile` run at the end of every pass, also after a failed step |
| `endwhile` | none | End of the loop: go back to its `while` |

**A loop must have a way out**: a condition on `while`, or a `break` inside it. A loop with neither is refused before the first step (and by the validators and the Designer).

The usual shape, one sheet row per pass (verified, `templates/inline-step-loop-sheet.json`, browser):

```json
{ "stepNumber": 6,  "action": "http.post", "description": "Reset the row pointer", "parameters": { "url": "${param.sheetApi}/row/reset",
    "body": "{\"source\":{\"path\":\"${param.excelPath}\",\"sheet\":\"${param.sheet}\"}}" } },
{ "stepNumber": 7,  "action": "while", "description": "Repeat the steps of the loop",     "parameters": { "maxIterations": "1000", "onError": "continue" } },
{ "stepNumber": 8,  "action": "http.post", "description": "Take the next row", "parameters": { "url": "${param.sheetApi}/row/next",
    "body": "{\"source\":{\"path\":\"${param.excelPath}\",\"sheet\":\"${param.sheet}\"}}", "storeAs": "next" } },
{ "stepNumber": 9,  "action": "break", "description": "Leave the loop when no row is left",     "parameters": { "left": "${next.done}", "op": "equals", "right": "true" } },
{ "stepNumber": 10, "action": "...the work for one row, reading ${next.Id}..." },
{ "stepNumber": 18, "action": "http.post", "description": "Write the result back to the row", "parameters": { "url": "${param.sheetApi}/update",
    "body": "{\"source\":{...},\"rows\":[{\"row\":${next.row},\"values\":{\"Status\":\"Done\",\"Message\":\"pass ${loop.index}\"}}]}" } },
{ "stepNumber": 19, "action": "finally", "description": "Steps that run after every pass" },
{ "stepNumber": 20, "action": "if", "description": "Check whether loop.failed is true",        "parameters": { "left": "${loop.failed}", "op": "equals", "right": "true" } },
{ "stepNumber": 21, "action": "http.post", "description": "Write the result back to the row", "parameters": { "url": "${param.sheetApi}/update",
    "body": "{\"source\":{...},\"rows\":[{\"row\":${next.row},\"values\":{\"Status\":\"Failed\",\"Message\":\"${loop.error}\"}}]}" } },
{ "stepNumber": 22, "action": "endif", "description": "End of the condition" },
{ "stepNumber": 23, "action": "endwhile", "description": "End of the loop" }
```

How it repeats: the runtime walks the steps by position. `endwhile` sends it back to `while`; `break` sends it past `endwhile`. A failed step (with `onError` `continue`) sends it to `finally`, then the next pass. Nothing is copied.

- **Inside the loop:** `${loop.index}` (pass number from 1), `${loop.failed}` (`true` in `finally` when a step of this pass failed), `${loop.error}` (that step's error). A loop inside a loop has its own; the outer values come back when it ends. `break` leaves the innermost loop.
- **Values stored inside the loop are removed at the start of every pass**, so a step skipped in this pass never reads the last item's value.
- **Limits:** `maxIterations` (default 100000) fails the run with `LOOP_LIMIT` when reached; `timeoutMinutes` fails it with `LOOP_TIMEOUT`. They are a safety net, not the way out: set `maxIterations` above the largest expected number of items.
- **A failed item:** with `onError` `continue` (default) only that pass ends; with `stop` the run fails as outside a loop. The run still ends `SUCCEEDED` when some passes failed; the sheet's `Status` and `Message` say which.
- **Log:** the first 20 passes and every failed pass are logged step by step; later passes get one line each, ending with "N passes, M failed".
- Loops and `if` blocks nest in each other; blocks may not overlap.

### Segment loop: `loops` over segments

For repeating several segments per item, in any runtimes and any order: a browser downloads an invoice, a terminal makes its folder, a desktop segment writes Excel, then the next invoice. The Orchestrator repeats them. `loops` sits at the top of a segmented script:

```json
"loops": [
  { "name": "invoices",
    "from": "Take the next invoice row",
    "to": "Write the result back to Excel",
    "checkAfter": "Take the next invoice row",
    "finallyFrom": "Write the result back to Excel",
    "item": "invoice ${param.next.Id}",
    "onError": "continue",
    "maxIterations": "1000",
    "breakWhen": { "left": "${param.next.done}", "op": "equals", "right": "true" } }
]
```

| Field | Required | Meaning |
|---|---|---|
| `name` | yes | Shown in the run view and the log |
| `from`, `to` | yes | The first and last segment of the loop, **by name** (as above) or by number counted from 1. A name must belong to one segment only. Segments before `from` run once before the loop; segments after `to` run once after it |
| `breakWhen` | yes | The way out: the keys of a `when`, reading `${param...}` only. A script without it is refused at publish time |
| `checkAfter` | no | The segment after which `breakWhen` is checked; default `from`. Put the segment that asks for the next item here |
| `finallyFrom` | no | From this segment to `to`, segments run at the end of every pass, also after a failed segment. Put the write-back here |
| `onError` | no | `continue` (default): a failed segment ends only its pass. `stop`: it fails the run |
| `item` | no | Text with `${param...}` shown for each pass in the run view, for example `invoice 494559` |
| `maxIterations`, `timeoutMinutes` | no | `LOOP_LIMIT` (default 100000 passes) and `LOOP_TIMEOUT`, as for a step loop |

One pass runs `from` .. `to` in order; after `to` the next pass starts at `from`:

```
1 → [2 → 3 → 4 → 5] → [2 → 3 → 4 → 5] → … → 2 (next.done = true) → 6
```

- **Inside the loop's segments:** `${param.loop.index}`, `${param.loop.failed}`, `${param.loop.error}` (the failing segment's real error, as the runtime reported it). Outside the loop they are not set; the validators warn.
- **Outputs stored by the loop's segments are cleared at the start of every pass.** The segments after the loop should read totals from the sheet, not the last item's values.
- **A failed segment** (with `continue`) skips the rest of the pass up to `finallyFrom`; the `finallyFrom` segments run with `${param.loop.failed}` `true`, then the next pass starts.
- **Several loops in one script** are fine, with segments that run once between them. Loops may **not overlap or nest**; a loop inside a loop is a step loop inside a segment (below).
- **Speed:** each segment is its own run, handed to a waiting worker within about a second. A browser segment starts its browser again in every pass (a signed-in profile keeps the login, or sign in again with group variables in that segment). Expect a few seconds per segment; a step loop is faster when one runtime can do the work.
- **One machine.** Every segment of a job runs on the workers of one machine, so a file one segment makes is there for the next.
- **The run view** (Orchestrator UI, Logs tab) shows one row per pass: its `item`, each segment's state and why a pass failed; the last row says "nothing left: the loop ended". `GET /jobs/{runId}` gives the same in `loops` (`passes`, `failedPasses`, `passList`) and `segmentRuns` (one per segment and pass).
- The Designer edits loops in the **Loops** panel under the segment list, choosing the segments from lists.

### A loop inside a loop

The outer loop is a **segment loop** over the items; one of its segments holds a **step loop** over each item's sub-items. Verified with `templates/inline-nested-loop.json` (invoices, and each invoice's lines):

```
segment 1  terminal  reset the invoice rows                          (once)
loop "invoices", segments 2 to 4:
  segment 2  terminal  /row/next on sheet Invoices → next             (checkAfter; breakWhen ${param.next.done})
  segment 3  terminal  while: /row/next on sheet L${param.next.Id} → line … endwhile
  segment 4  desktop   mark the invoice Done or Failed                 (finallyFrom)
segment 5  terminal  report the end                                   (once)
```

| In segment 3 | Belongs to |
|---|---|
| `${param.loop.index}`, `${param.loop.failed}`, `${param.loop.error}` | the outer segment loop (invoices) |
| `${loop.index}`, `${loop.failed}`, `${loop.error}` | the inner step loop (lines) |

- A bad sub-item fails only its inner pass (its `finally` marks it `Failed`); the segment still succeeds and the item ends `Done`.
- A failure outside the inner loop (the lines sheet missing) fails the segment, so the outer pass fails; the item is marked `Failed` and the outer loop goes on.
- **The inner loop stays in one runtime**, because a step loop lives in one segment. If every sub-item needs browser, then desktop, then browser again, either loop over the sub-items as the outer items (the item id becomes a column of each sub-item row), or split the inner work into two step loops in two segments: one does every sub-item's browser part and records it in the sheet, the next does every sub-item's desktop part.

### Getting one item per pass from Go

A loop does not read a sheet or a folder itself. Each pass asks a Go API for the next item and leaves when the API says there is none. For a sheet that API is sheet-service (port 5090):

| Call | Body | Reply |
|---|---|---|
| `POST /row/reset` | `{"source":{"path":"…xlsx","sheet":"Invoices"}}` | `{"reset": 3}`; clears `Working` left by a run that stopped. Call it **once, before the loop** |
| `POST /append` | `{"source":{…},"rows":[{"Id":"1","Result":"Sent"}]}` | `{"rows":1,"row":12,"lastRow":12}`; adds rows after the data, for a report sheet. An unknown column is a `400` and nothing is written. Run on `.xlsx` only |
| `POST /row/next` | the same, optionally `"status": {"column":"Status","doneValues":["Done","Failed"],"working":"Working"}` | `{"done":false,"row":5,"Id":"494559",…}`, one field per column, and the row is marked `Working`; `{"done":true}` when no row is left |
| `POST /update` | `{"source":{…},"rows":[{"row":${next.row},"values":{"Status":"Done",…}}]}` | writes the cells |
| `POST /cell` | `{"source":{…},"row":2,"column":"Id"}` | `{"row":2,"column":"Id","value":"494559","found":true}`; one cell, as displayed and trimmed |
| `POST /batch` | `{"source":{…},"startRow":2,"endRow":5001}` | `header`, `rows` (`row`, `values`), `endOfData`, `nextStartRow`; `rows` is `null` when there is none |

- A row handed out is never handed out again until its `Status` changes, so a failed row is not retried in the same run. Rows already `Done` or `Failed` are skipped, so running the loop again does only what is left; to redo everything, clear `Status`.
- Read a column as `${next.<Column>}` in the step loop's segment, `${param.next.<Column>}` in a segment loop's later segments.
- Keep the workbook closed in Excel while the loop runs.
- For any other source of items (files in a folder, records of an API, pages of a PDF), the same shape needs a Go API that hands out one item per call and answers `done` at the end. If none exists, say so and design it first (route, request, flat reply with `done`), as for the main-child "Any other source of items".

#### A sheet without a status column

`/row/next` needs a status column. Without one, work the row number out from the pass, read the
row's cells with `/cell`, and stop after the last row. **Verified** with `.xlsx` files, as a step
loop in a terminal segment and as a segment loop. The row number needs a `shell.run` step, so a
step loop of this kind is in a terminal segment; for a browser or desktop step loop use
`/row/next`, or make it a segment loop.

1. Before the loop, one terminal step prints the last row number and stores it as `last`:

   ```powershell
   $root = @'
   ${param.workFolder}
   '@
   $w = New-Object Net.WebClient; $w.Encoding = [Text.Encoding]::UTF8
   $rows = @(); $from = 2
   do {
     $w.Headers['Content-Type'] = 'application/json'
     $q = @{ source = @{ path = "$root/Data/Items.xlsx"; sheet = 'Sheet1' }; startRow = $from; endRow = $from + 4999 } | ConvertTo-Json
     $b = $w.UploadString('${param.sheetService}/batch', $q) | ConvertFrom-Json
     $rows += @($b.rows | Where-Object { $_ })
     $from = $b.nextStartRow
   } until ($b.endOfData)
   if ($rows.Count) { $rows[-1].row } else { 1 }
   ```

   On a terminal worker built before 2026-12-31, also refuse cell text that would end a
   here-string, before the last line:

   ```powershell
   $bad = @($rows | Where-Object { $_.values.PSObject.Properties | Where-Object { [string]$_.Value -match "(^|[\r\n])\s*['\u2018-\u201B]@" } })
   if ($bad.Count) { throw "row $($bad[0].row) holds a text that would end a here-string" }
   ```

2. In a **step loop**:

   ```json
   { "action": "while", "description": "Repeat the steps of the loop", "parameters": { "maxIterations": "100000", "onError": "stop" } },
   { "action": "shell.run", "description": "Work out the next row number", "parameters": { "shell": "cmd", "command": "set /a ${loop.index}+1", "storeAs": "row" } },
   { "action": "break", "description": "Leave the loop after the last row", "parameters": { "left": "${row.value}", "op": "gt", "right": "${last.value}" } },
   { "action": "http.post", "description": "Read one cell of the row", "parameters": { "url": "${param.sheetService}/cell",
       "body": "{\"source\":{\"path\":\"${param.workFolder}/Data/Items.xlsx\",\"sheet\":\"Sheet1\"},\"row\":${row.value},\"column\":\"Id\"}",
       "storeAs": "id" } },
   { "action": "...the work for one row, reading ${id.value}..." },
   { "action": "endwhile", "description": "End of the loop" }
   ```

3. In a **segment loop**, the first segment of the loop takes the next row, and says when none is
   left:

   ```json
   { "action": "shell.run", "description": "Work out the next row number", "parameters": { "shell": "cmd", "command": "set /a ${param.loop.index}+1", "storeAs": "row" } },
   { "action": "if", "description": "Check whether row.value is at most last.value", "parameters": { "left": "${row.value}", "op": "lte", "right": "${param.last.value}" } },
   { "action": "...the /cell calls, then a step that stores state..." },
   { "action": "else", "description": "Otherwise" },
   { "action": "shell.run", "description": "Set the starting state", "parameters": { "shell": "cmd", "command": "echo none", "storeAs": "state" } },
   { "action": "endif", "description": "End of the condition" }
   ```

   with `"breakWhen": { "left": "${param.state.value}", "op": "equals", "right": "none" }`, and a
   `when` on the other segments of the loop for the items they handle.

Nothing marks a finished row. To skip finished items on a rerun, look them up in the report
(terminal skill, `references/recipes.md`).

## Main-child architecture: Go picks the child

What exists today:

- **A column as the condition.** The batch only processes rows whose `Status` is not `Done`. Setting a row's `Status` to `Done` (or any `doneValues` entry) skips it, so a sheet can say which rows to do.
- **The caller chooses the script.** A person or a scheduler submits one published script or another. Two scripts are two branches; each stays a straight line. When the choice depends on a value, a Go branch API makes it (below).
- **A technical check that stops the run.** The browser `assert` action fails the run when the page is not as expected (an element missing, text different). It stops the run; it does not pick a different path.
- **A reason a row failed.** A child that cannot do its work fails, and the row says why in `Message`; the rest carry on.

**In main-child, a decision that depends on a value (if this, run that) is a main job and a child job with a Go API between them.** The main job does not compare anything. The main job passes the values to a Go API and ends; the Go API checks the condition and queues the appropriate child.

```
Main job (desktop or browser)  --POST /<branch route>-->  Go API
 passes the values, then ends                               checks the rule on the values it was given
                                                            queues child A, B or C (Orchestrator POST /jobs)
                                                            waits for it, records which branch ran and the result
```

The values come from the flow: a parameter of the main job, or a value an earlier segment read (`${param.price.value}`), or, for a loop, the row's cells or an earlier item's result. The last segment of the main job is the desktop `http.post` that hands them over.

**Not built yet.** No branch endpoint exists today. When a task needs one, tell the developer plainly that the branch API is missing and that creating it is a piece of work of its own (a Go endpoint, in sheet-service or another Go service); then write the main job and the children against it. Do not put the comparison in the main job, and do not invent a request shape for an endpoint that does not exist: design the endpoint first.

What a branch API must do:

- **Take the values in the request**, not read them from the screen. The rule is part of the request (a field, an operator, a value, the child to run) or of the endpoint's own code. The Go API runs the chosen child itself; the main job does not wait for the answer and act on it.
- **Always say what happens when no rule matches** (a default child, or refuse the request). A silent no-match must not run nothing and report success.
- **Refuse before anything runs** when a named child is not published (`400`).
- **Reply at once** (`202` with a batch id) and run the chosen child in the background, like `/process/start`; the main job ends.
- **Queue the chosen child through the Orchestrator** (`POST /jobs`, the values as `params`, the batch id as `businessJobId`), poll it, cancel it on timeout. Go waits; no job waits for another job.
- **Record which branch ran, why and what came of it**, where a person can see it, so a wrong choice can be traced.
- **Offer progress and cancel routes**, and test it against a fake Orchestrator.

**A decision inside a loop** is the same API called per item. Go runs child A for the row, checks its rule on A's returned value or on the row's cells, then runs child B or C and writes the result into the row:

```
Go, for one row:
  run child A  -> A returns a value and ends          (A holds a worker only while it runs)
  Go checks its rule on that value                    (Go waits and holds no worker)
  run child B or child C                              (a worker is free again)
  write the result into the row
```

A script never calls Go and waits for a sub-job (see the rule above: it deadlocks). A child that calls Go and ends at once does not deadlock, but it has finished before the chosen child runs, so its row cannot receive that child's result. So the decision is always made where Go already owns the loop: in the batch, or in a branch API called by a main job that ends.

The browser runtime also refuses business predicates in `assert` by design (it checks the screen, it does not make business decisions), so a comparison such as "price above 100" cannot be written there.

## Why not copy the steps

Copying a block of steps N times looks like a loop but is not one. The number of copies is fixed in the file. If the real count is smaller, the extra copies still run, and an unresolved `${...}` is left in the step as literal text instead of failing, so a copy can search for `${param.invoiceId8}` and a read can return the "not found" page. The run succeeds with wrong data and nothing says so. Use a loop (inline flow) or the batch (main-child) whenever the count can change. Copying steps is only right for a fixed, small, known count.

## Adding a new main-child loop

1. Write the child: one item, parameters in, `storeAs` out, no sheet access. Validate it, publish it.
2. Make the workbook: input column(s), one column per output, `Status`, `Message`.
3. Write the main job: the one `http.post` above, with the child's id and version and the column mappings. Validate and publish it. When the child changes later, see "Changing the child later".
4. Run the main job. Read `GET /process/<batchId>` and the sheet for the result.

## Verified and not verified

- **Inline flow, run live:** step branches in desktop, browser and terminal segments, `elseif` chains, `match` `all`/`any`, and segment `when` (`templates/inline-branch-every-runtime.json`, `templates/inline-when-segments.json`); values read through a Go API (sheet-service `/cell`) and branched on. **Not run:** a Go decision API for business rules, because none exists yet.
- **Inline loops, run live** on Windows 11 with a real Orchestrator and workers: a step loop in one browser segment over an ACME sheet (`templates/inline-step-loop-sheet.json`: 3 invoices `Done`, the unknown one `Failed` by `finally`, `break` on `done`); a segment loop over browser, terminal and desktop segments (`templates/inline-segment-loop.json`: 5 passes, 1 failed, 83 s for 18 segment runs, segments named in `loops`, `item` shown per pass); a step loop inside a segment loop (`templates/inline-nested-loop.json`); a segment `when` inside a loop, including on the loop's last segment, and an Orchestrator restart in the middle of a loop, where the loop carried on from the same pass and no segment ran twice (`templates/inline-loop-restart-when.json`). Step loops in desktop and terminal segments are covered by automated tests and the nested-loop run (terminal).
- **Inline loops without a status column** ("A sheet without a status column"), and adding report rows with `/append`: run on a test bench with `.xlsx` files.
- **Inline loops, automated tests only:** `LOOP_LIMIT`, `onError` `stop`, two segment loops in one script with segments between them.
- **A restart of the Orchestrator:** a worker that finishes while the Orchestrator is down keeps its result and sends it again (every 1 to 15 seconds, for up to 10 minutes), so the run is not queued and done a second time.
- **Inline loops, not run and not tested:** `timeoutMinutes` (`LOOP_TIMEOUT`), and a browser file download inside a loop.
- **Main-child, run live** (real Orchestrator, browser worker and workbook): starting a batch, one child per row in order, results written back into the row, a failing row marked `Failed` with the runtime's error while the next row still ran, and a second start on the same sheet refused with `409`.
- **Main-child, automated tests only:** cancelling a batch, a child overrunning its timeout, a restart marking the batch `Interrupted`, stopping when the Orchestrator is unreachable, an unpublished child being refused.
- **Main-child, not run:** the main job's own `http.post` step (it is validated only), and a desktop child.
- **Main-child, not built:** Go-side branching, running children in parallel, and handing a batch's result to a later step of another job.

A terminal child is a segment of `shell.run` steps (see `SKILL.md`); its `storeAs` outputs are written back with names like `hash.value`. Worked example: `templates/terminal-mix-main.json` and `templates/terminal-mix-child.json`. The main job is a desktop script: its `http.post` step and the other desktop actions are in the `tracto-desktop-rpa` skill.
