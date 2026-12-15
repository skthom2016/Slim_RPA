# Loops in a script: design

Created: 2026-12-14 | Last updated: 2026-12-15

Status: the step loop is built and tested in all three runtimes, with `http.get` / `http.post`
in every runtime, JSON-safe body values and sheet-service `/row/next` and `/row/reset`. It ran live
on ACME (`demo/acme-loop`). The segment loop and held pulls are built in the Orchestrator and the
three runtimes, and ran live across browser, terminal and desktop segments
(`demo/acme-segment-loop`) and with a step loop inside a segment loop (`demo/nested-loop`). The
run view groups a loop's segment runs by pass, the Designer edits loops, and the three RPA skills
describe both loops as part of the inline flow. It replaces sections 4 to 7 of
`script-control-flow-design.md` (loops, `foreach`, errors inside a loop, reporting), which planned
loops for the desktop runtime only.

## Problem

An **inline flow** (one script that decides for itself, with no child jobs) can branch today:
`if` / `elseif` / `else` / `endif` inside a segment, `when` on a segment, and a Go API answer
branched on. It cannot repeat. Repeating today needs the **main-child architecture**: a main job
asks sheet-service to run one child job per row.

Many processes are naturally "for each item, do these steps":

- for each invoice in a sheet, search it on a website and write the result back;
- for each invoice, download its documents in the browser, create a folder for it with a terminal
  command, write a file into the folder, then open the folder on the desktop and work on it;
- for each person in a list, create accounts in a web portal and send an email.

The work for one item may use **one runtime or several, in any order**. The loop must be written
in the script, controlled by the script, and end on a condition the script states.

## Goals and non-goals

Goals:

- Repeat steps, or whole segments, inside one script, until a stated condition says stop.
- Items come **one at a time from a Go API**; the API also says when there are no more.
- One pass may use any runtimes in any order, on the same machine, so files made by one runtime
  are there for the next.
- A failed item does not stop the others.
- A loop can never run without an exit: publishing refuses a loop with no break condition.
- The same feature in desktop, browser and terminal segments.

Non-goals:

- Replacing the main-child architecture. It stays, unchanged, for processes that want one child
  run per item spread over several machines.
- Running items in parallel. A loop runs one item at a time on one machine.
- Jumping to arbitrary segments, or back to a segment before the loop.
- Nested segment loops (a step loop inside a segment of a segment loop is allowed).

## Two kinds of loop

| | **Step loop** | **Segment loop** |
|---|---|---|
| What repeats | Steps inside one segment | A range of whole segments |
| Runtimes in one pass | One (the segment's) | Any number, in any order |
| Written as | `while` ... `endwhile` marker steps | A `loops` entry in the script |
| Who runs the loop | The runtime, on the worker | The Orchestrator, queueing each segment of each pass |
| Cost per pass | Milliseconds | About 1 s per runtime switch plus each app's start time (with the changes below) |
| Browser between passes | Stays open and signed in | Closes and reopens (the profile keeps the sign-in) |
| Record per item | One run; passes in its log | Every pass is its own set of segment runs |

**Which to use:** when one runtime can do the whole pass, use a **step loop**. When the work for
one item needs more than one runtime, use a **segment loop**. A browser that reads and writes the
sheet through Go needs only one runtime once the browser has `http.post` (see "Shared pieces").

## Shared pieces

Both kinds of loop rely on these, and they are worth building first.

### 1. `http.get` and `http.post` in every runtime

Built. The desktop, browser and terminal runtimes have the same actions, with
the same parameters (`url`, `body`, `contentType`, `timeoutMs`, `storeAs`) and the same outputs
(`statusCode`, `body`, `json`, plus the top-level fields of a JSON reply, booleans as `true` /
`false`). Any segment can ask a Go API for the next item and write a result back, without a
desktop segment in between. A reply that is not 2xx fails the step.

### 2. Values that are safe inside a JSON body

A value read from a page (`O'Brien "Ltd"`, a path with `\`) breaks a JSON body when it is put in
as plain text. When `contentType` is `application/json`, the runtime finds each `${...}` that sits
inside a JSON string in the body template and escapes the value it puts there. A body that is not
valid JSON once its values are put in fails the step before the request is sent. Built in all three
runtimes; the validators check the body template before publishing.

### 3. sheet-service `POST /row/next` and `POST /row/reset`

Hands out the next row to work on, one at a time, and marks it so it is not handed out again.

```json
{ "source": { "path": "C:\\data\\invoices.xlsx", "sheet": "Invoices" },
  "status": { "column": "Status", "doneValues": ["Done", "Failed"], "working": "Working" } }
```

- It returns the first row whose `Status` is empty or not in `doneValues` and not `working`, and in
  the same call writes `working` into its `Status`.
- The reply is flat, so a script reads every field directly:
  `{"done": false, "row": 5, "Id": "349236", "Status": "Working", ...}` with one field per header,
  or `{"done": true}` when nothing is left.
- `POST /row/reset` (same `source` and `status`) turns every `Working` row back to empty and
  answers `{"reset": 3}`. A script calls it once **before** the loop, so rows left `Working` by a
  run that crashed are picked up again.
- Because a handed-out row is marked at once, a loop never gets the same row twice in one run, even
  when the work on it failed and nothing was written back. That rules out a loop spinning on one
  bad row.
- Two runs on the same sheet never get the same row.
- The workbook must stay closed in Excel while the loop runs; a write to an open file is refused
  (`409`), and a step must not open that workbook on the desktop.

Writing the result back uses the existing `POST /update` (by row number, any columns).

### 4. Loop values

| Name | Step loop | Segment loop | Meaning |
|---|---|---|---|
| Pass number | `${loop.index}` | `${param.loop.index}` | 1 for the first pass |
| Last pass failed | `${loop.failed}` | `${param.loop.failed}` | `true` / `false` |
| Error of the failed step | `${loop.error}` | `${param.loop.error}` | Empty when nothing failed |

**Values are cleared at the start of each pass.** Everything stored inside the loop in the pass
before is removed, so a step that is skipped in this pass cannot leave the last item's value
behind. Values stored before the loop stay.

### 5. A break condition is required, and limits

- **Every loop must have a break condition.** A step loop needs a `while` condition or at least one
  `break` inside it; a segment loop needs `breakWhen`. The validators and the Orchestrator refuse
  to publish a loop without one, naming it.
- **`maxIterations`** is a safety net against a break condition that never holds, not a way to end
  a loop. Default `100000`; set it higher for larger sources. Reaching it **fails the run** with
  `LOOP_LIMIT` and says how many passes ran, so rows are never left over silently.
- **`timeoutMinutes`** (optional) fails the run with `LOOP_TIMEOUT` when the loop has run longer.
- Cancelling the run stops the loop at once.

### 6. A failed item

`onError` on the loop says what a failed step does:

- **`continue` (default):** the rest of that pass is skipped, the loop records the failure
  (`loop.failed`, `loop.error`) and starts the next pass. With `/row/next`, the failed row stays
  `Working`, so it is not tried again in this run and is visible in the sheet.
- **`stop`:** the run fails, as a failed step does outside a loop.

To mark a failed row `Failed` instead of leaving it `Working`, the loop can name a **cleanup
part** that runs at the end of every pass, also after a failure (see each loop kind). A step there
checks `loop.failed` and writes `Done` or `Failed`.

A run whose loop had failed passes ends `SUCCEEDED` with the count of failed passes in its result,
so a run that worked through 10,000 rows with 3 failures is not shown as failed. The failed passes
are listed in the run's log with their errors.

## Step loop

### Steps

| Marker | Parameters | Meaning |
|---|---|---|
| `while` | Optional condition (`left`, `op`, `right`, `left2` ... `right9`, `match`, `ignoreCase`), `maxIterations`, `timeoutMinutes`, `onError` | Start of the loop. The condition is checked before each pass; without one the loop runs until a `break` |
| `break` | Optional condition | Leave the loop now, without running `finally` (a break usually means there is no item left). With a condition, only when it holds |
| `continue` | Optional condition | End this pass, run `finally`, and start the next |
| `finally` | none | Optional. The steps from here to `endwhile` run at the end of every pass, also after a failed step |
| `endwhile` | none | End of the loop |

The condition keys are the ones `if` uses. `break` and `continue` with a condition save an
`if` ... `endif` around them. Loops nest inside `if` blocks and `if` blocks inside loops; a step
loop inside a step loop is allowed, and `break` leaves the innermost one.

### Example: an invoice lookup in one browser segment

```
segment "Fetch every invoice" (browser, profile default)
  0  http.post  sheet-service /row/reset                                (once, before the loop)
  1  while     maxIterations 20000, onError continue
  2    http.post  sheet-service /row/next                               storeAs next
  3    break      when ${next.done} equals true
  4    navigate / fill ${next.Id} / click Search
  5    getText item, total, date
  6    http.post  sheet-service /update  row ${next.row}: Item, Total, Date, Status Done
  7  finally
  8    if ${loop.failed} equals true
  9      http.post  sheet-service /update  row ${next.row}: Status Failed, Message ${loop.error}
 10    endif
 11  endwhile
```

### How it runs

The runtimes already plan `if` blocks before the first step and move between them with the shared
engine (`tracto/shared/flow/ControlFlow.cs`). Loops extend the same plan: `while` and `endwhile`
pair like `if` and `endif`, `break` and `continue` know their loop, and moving from `endwhile` goes
back to its `while`. An unpaired or misplaced marker fails the run before the first step.

### Variables inside the loop

| Name | Value |
|---|---|
| `${loop.index}` | The pass number, from 1 |
| `${loop.failed}` | `true` in `finally` when a step of this pass failed, else `false` |
| `${loop.error}` | The failed step's error, else empty |

A nested loop has its own values; the outer loop's come back when it ends. Values stored with
`storeAs` inside the loop are removed at the start of every pass, so a step skipped in this pass
never reads the last pass's value.

### Errors

| Code | When |
|---|---|
| `LOOP_LIMIT` | `maxIterations` passes ran (default 100000) and the loop did not end |
| `LOOP_TIMEOUT` | `timeoutMinutes` passed and the loop did not end |

Both fail the run. With `onError` `continue` (the default), a failed step ends only its pass: the
run goes to `finally` if there is one, then to the next pass. A step failing inside `finally`
also ends the pass. With `onError` `stop`, a failed step fails the run as outside a loop.

### Log size

The first 20 passes and every failed pass are logged step by step. Other passes are logged as one
line each (pass number, item, success). The run's result carries the number of passes and of
failed passes.

## Segment loop

### In the script

```json
{
  "id": "invoice-folders", "version": "1.0.0",
  "params": { "sheet": "C:\\data\\invoices.xlsx", "root": "C:\\data\\invoices" },
  "loops": [
    { "name": "invoices", "from": 2, "to": 5,
      "breakWhen": { "left": "${param.next.done}", "op": "equals", "right": "true" },
      "checkAfter": 2,
      "finallyFrom": 5,
      "onError": "continue", "maxIterations": "20000" }
  ],
  "segments": [
    { "name": "Reset leftover rows", "runtime": "terminal", "steps": [ ] },
    { "name": "Next invoice",        "runtime": "terminal", "steps": [ ] },
    { "name": "Download documents",  "runtime": "browser",  "steps": [ ] },
    { "name": "Make the folder and file", "runtime": "terminal", "steps": [ ] },
    { "name": "Open and finish on the desktop, write Status", "runtime": "desktop", "steps": [ ] },
    { "name": "Summary email",       "runtime": "browser",  "steps": [ ] }
  ]
}
```

| Field | Required | Meaning |
|---|---|---|
| `name` | yes | Shown in the run view and the log |
| `from`, `to` | yes | First and last segment of the loop, by number counted from 1 or by segment name (a name must belong to one segment only), `from` <= `to`. `checkAfter` and `finallyFrom` take numbers or names the same way |
| `breakWhen` | yes | The break condition, with the keys of `when`. It reads `${param...}` only |
| `checkAfter` | no | The segment after which `breakWhen` is checked. Default `from`, which suits a first segment that asks for the next item |
| `finallyFrom` | no | Segments from here to `to` run at the end of every pass, also after a failure |
| `onError` | no | `continue` (default) or `stop` |
| `maxIterations` | no | Default `100000` |
| `timeoutMinutes` | no | No default |
| `item` | no | Text with `${param...}` recorded for each pass after `checkAfter`, for example `invoice ${param.next.Id}`; shown in the run view |

A script may have several loops; they may not overlap or nest. Segments inside a loop may still
have a `when`; a segment skipped by its `when` does not end the pass.

### How the Orchestrator runs it

1. Segments before the loop run as today.
2. A pass starts: the values stored inside the loop in the last pass are removed from the run's
   parameters, `loop.index` goes up by one.
3. Each segment of the pass is queued in turn, as a run with its segment number **and pass
   number**. After the `checkAfter` segment succeeds, `breakWhen` is checked; if it holds, the
   loop ends and the segment after `to` runs next.
4. If a segment fails and `onError` is `continue`, the rest of the pass up to `finallyFrom` is
   skipped, the `finallyFrom` segments run with `loop.failed = true`, and the next pass starts.
5. After `to` succeeds, the next pass starts at `from`.
6. `maxIterations` reached: the run fails with `LOOP_LIMIT`. A value in `breakWhen` that is not
   set when it is checked fails the run, naming it.

The loop's state (pass number, segment, failures) is stored with the run, so an Orchestrator that
restarts carries on where it was. **Verified** with `demo/loop-restart-when`: the Orchestrator was stopped
while a segment of pass 2 ran, and started again 25 seconds later; the loop carried on from pass 2.
A worker that finishes while the Orchestrator is down keeps its result and sends it again (waits of
1, 2, 4, 8, then 15 seconds, for up to 10 minutes; only for no connection, a timeout, 408, 429 or
5xx), so the segment is not re-queued when its lease runs out and done twice. All three runtimes
share this (`tracto/shared/net/ResultDelivery.cs`).

### Workers on one machine

Files made in one segment must be there for the next. A job's desktop, browser and terminal
workers run on **one machine**, the machine the job belongs to, so every segment of a loop finds the
files the segments before it made. This design relies on that and adds no routing of its own.

When the Orchestrator later serves several machines, a job must run only on the workers of the
machine it was submitted or scheduled from (its input files, such as a configuration workbook,
are on that machine). One way to do it: workers sign in to the Orchestrator, and a job created by a signed-in user on a
machine is handed only to the workers signed in on that machine. That rule covers every job, not
only loops, and is designed separately.

A desktop segment on a locked machine goes through the existing unlock flow.

### Quick handoff between segments

Workers ask for work every 5 seconds, so each switch of runtime can wait up to 5 seconds. Workers
change to waiting on the Orchestrator instead: a pull is held open until a job for that worker is
ready or about 20 seconds pass, then the worker asks again. A segment then starts within about a
second of the one before ending. This also speeds up every segmented flow that is not a loop.

### Run view

The Logs tab shows the segments outside the loops in one table, then one table per loop: a row per
pass with its `item`, each segment's state (a link to that segment run's log) and why the pass
failed. The pass that found nothing left is labelled "nothing left: the loop ended". Only the last
50 passes are shown. `GET /jobs/{runId}` gives `loops` (name, state, `passes`, `failedPasses`,
`item`, and `passList` with each pass's item and error, the last 500 kept) and `segmentRuns` (one per
segment and pass, with `pass`, `state` and `error`).

The Designer has a **Loops** panel under the segment list: add or delete a loop, name it, pick its
first, last, check-after and run-after-every-pass segments from lists, set the break condition,
`onError`, `item`, `maxIterations` and `timeoutMinutes`. A segment inside a loop is marked in the
segment list. The loop follows its segments when they are renamed or moved, and is saved with
segment names (numbers when a name is shared). Its checks match the Orchestrator's.

## What a script author must do

- Every loop has a break condition. With `/row/next`, the condition is "the API answered
  `done`".
- Call `/row/reset` once before the loop.
- Write the result back in the last segment or step of the pass, and mark failures in the
  `finally` part when the sheet should show them.
- Keep the workbook closed while the loop runs.
- Set `maxIterations` above the largest expected number of items.

## Publishing checks

Refused at publish, with the loop and field named:

- a loop with no break condition (`while` without a condition and without a `break`; a segment
  loop without `breakWhen`);
- markers that do not pair (`endwhile` without `while`, `break` or `continue` outside a loop,
  `finally` twice in one loop, `finally` outside a loop);
- `from` or `to` out of range, `from` > `to`, overlapping or nested segment loops, `checkAfter` or
  `finallyFrom` outside the loop;
- a bad condition (unknown `op`, a reference other than `${param...}` in `breakWhen`);
- `maxIterations` not a whole number from 1 to 10,000,000, `onError` not `continue` or `stop`.

## What changes where

| Part | Changes |
|---|---|
| Shared engine | `while`, `break`, `continue`, `finally`, `endwhile` in the block plan; pass counting; clearing loop values per pass |
| Desktop, browser, terminal runtimes | Run step loops; log size rules; `http.get` / `http.post` in browser and terminal; JSON-safe body values; wait on the pull |
| Orchestrator | `loops` read and checked at publish; passes; `breakWhen`; `onError` and `finallyFrom`; held pulls; pass number on segment runs; loop state kept across restarts |
| sheet-service | `POST /row/next` (hands out a row and marks it `Working`) and `POST /row/reset` |
| UI | Segments table by pass; loop summary |
| Designer | Indent and colour loop blocks; loop markers in the step list; a loop editor on segments |
| Validators and schema | Loop markers, `loops`, the publishing checks above |
| Skills and docs | Step loop and segment loop in all three RPA skills, the action catalog, `CLAUDE.md` |

## Order of work

1. `http.get` / `http.post` in the browser and terminal runtimes, JSON-safe body values. **Done.**
2. sheet-service `/row/next` and `/row/reset`, with tests. **Done.**
3. Step loop in the shared engine and the three runtimes, with tests; validators, schema and the
   Designer's block view and checks. **Done.**
4. Live check: a browser-only invoice loop (search, read, write back) over a real sheet. **Done:** `demo/acme-loop`, 3 invoices `Done` and one unknown invoice `Failed` in one run.
5. Orchestrator: held pulls and segment loops;
   tests against the existing segment tests. **Done:** `loops` checked at publish, passes with
   `breakWhen`, `checkAfter`, `finallyFrom`, `onError`, `LOOP_LIMIT` and `LOOP_TIMEOUT`, values
   cleared each pass, loop state kept in the database; `waitMs` on `/jobs/pull` (at most 25 s,
   `PULL_WAIT_MS` on the workers, default 20 s). The validators, the schema and the Designer accept
   `loops`. A failed run's
   `errorMessage` is sent by every runtime and kept, so `${param.loop.error}` carries the reason.
6. UI and Designer. **Done:** the run view by pass with `item`, segment names in `loops`, the
   Designer's Loops panel with its checks, and a test with two loops and segments between them.
7. Live check: an invoice loop with browser download, terminal folder and file, and a desktop step,
   over several rows, with one row made to fail. **Done:** `demo/acme-segment-loop` (browser lookup,
   terminal folder and file, desktop write-back; 3 invoices `Done`, one `Failed` with the browser's
   reason, 83 s for 18 segment runs) and `demo/nested-loop` (a step loop over each invoice's lines
   inside a segment loop over invoices). A browser download inside the loop is not yet run.
8. Skills and docs. **Done:** the three RPA skills (`loops-and-conditions.md`, `SKILL.md`, limits
   and recipes) describe the inline flow with step loops, segment loops and a loop inside a loop,
   next to the main-child architecture.

## Risks

- **A long run holds the machine.** A loop over 10,000 items keeps its workers busy for hours;
  other jobs on that machine wait.
- **Several machines later.** Until jobs are tied to the machine they come from, an Orchestrator
  serving several machines could hand a loop's segments to workers on different machines. Do not
  run loops on a shared Orchestrator before that rule is built.
- **The machine fails mid-loop.** The run fails; rows in progress stay `Working` and the next run
  picks them up after `/row/reset`. Rows already `Done` are not done again.
- **Many segment runs.** A segment loop of 4 segments over 10,000 items creates 40,000 segment runs;
  the run view and the database must page and index by run and pass.
- **Held pulls** keep one connection per worker open; proxies with short idle timeouts need the hold
  below their limit.
- **Values from an API are trusted text.** A wrong `/row/next` reply makes the loop work on the
  wrong item; the API must be tested like any other part of the process.

## Open decisions

1. Whether a run with failed passes ends `SUCCEEDED` with a failure count (proposed) or a separate
   state such as `SUCCEEDED_WITH_FAILURES`.
2. The number of passes logged step by step (20 proposed) and shown in the run view (50 proposed).
