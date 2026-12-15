# Control flow inside a desktop script: waits, if/else and loops

Created: 2026-12-11 | Last updated: 2026-12-14

Status: design. Built so far (desktop runtime, see `docs/action-catalog.md`): `window.wait` (appears only; `window`, `timeoutMs` default 30000, `activate`; outputs `windowTitle`, `waitedMs`; fails with `WINDOW_NOT_FOUND`), `window.exists` and `file.exists` (`waitMs`; outputs `found`, plus `title` or `sizeBytes`), and `if` / `elseif` / `else` / `endif` with the conditions of section 2 (plus `left2` ... `left9` and `match` `all`/`any`), in desktop, browser (with the `exists` probe) and terminal segments; desktop verified live with `tracto/demo/if-else/` (both branches). The Designer indents block contents, shows each marker's condition in words, marks pairing mistakes on the row, and edits a segment's first `when` condition. Segment conditions (`when` on a segment, checked by the Orchestrator; skipped segments are `SKIPPED`), verified with `tracto/demo/role-flow/`. Loops, `break`, `continue`, `fail` and `sheet.rows` are not built. Scope: the Desktop Runtime first; the Browser and Terminal Runtimes need the same later.

## Problem

A script is a straight line. Three needs cannot be met that way:

1. **Waiting for the screen.** A fixed `delay` is too short on a slow PC and wasted time on a fast one. The script should continue as soon as the next window is there.
2. **A step that sometimes applies.** Saving a file may or may not raise "file already exists, replace?". Only the live screen knows. Go cannot decide this, because the question arises in the middle of a segment, on the screen.
3. **Repeating steps.** Doing the same steps for each record of a sheet, or retrying a stage up to N times, inside one script without a main job and a child job.

## Today

- `ScriptExecutionEngine.RunStepsAsync` is a `foreach` over the steps. The first failed step ends the run.
- Variables are flat strings. `storeAs` writes `name.field`; built-ins are `${now.*}`; `${param.*}` are the run's parameters. An unresolved `${...}` is left in the text, not reported.
- Steps may carry a `condition` field. The Designer writes it and every runtime ignores it.
- `focus`, `navigate`, `type`, `key` and `click` succeed when their window is not found.
- A window can be looked up by title (`NativeMethods.FindWindowByTitle`, `FindVisibleWindowByTitle`). Nothing exposes that to a script as a wait or a test.
- The Orchestrator moves from segment to segment in order (`advanceSegments` takes the next index). Each hop is a new run, picked up on the worker's pull (every 5 s), so segment jumps cannot serve waits or screen decisions.
- sheet-service has `POST /batch` (rows `startRow..endRow`, at most 5000), `POST /cell` (one value, read as `${name.value}`), `POST /update`, `POST /apply` and the `/process` batch.

## Goals and non-goals

Goals:

- Waits that return as soon as the condition holds, and fail with a clear message when it never does.
- `if` / `else`, `while`, a counted `repeat`, `foreach` over sheet rows, `break` and `continue`, nested.
- Every loop has a limit, so a script cannot hold a worker for ever.
- A script without the new actions behaves exactly as today.

Non-goals:

- Reading text from the screen, OCR, UI Automation or SAP GUI Scripting. A condition can only test what a probe can observe (see "Probes"). Anything beyond window titles is a separate piece of work.
- Arithmetic and string functions beyond the loop counter. A script that needs them, or needs many conditions at once, calls a Go API (section 10).
- Jumping between segments. Each hop is a new run and loses live screen state; it is only suitable for decisions across runtimes, which is out of scope here.
- Removing the batch (`/process/start`). It stays the right tool for large or audited loops (see "When to use which").

## Design

### 1. Blocks are flat marker steps

The step list stays flat, with every value a string, so the Designer's step grid, the recorder and the schema keep working. A block is a pair of marker steps:

```json
{ "stepNumber": 5, "action": "window.exists", "parameters": { "window": "Confirm Save As", "waitMs": "1500", "storeAs": "dlg" } },
{ "stepNumber": 6, "action": "if",    "parameters": { "left": "${dlg.found}", "op": "equals", "right": "true" } },
{ "stepNumber": 7, "action": "key",   "parameters": { "key": "%y", "window": "Confirm Save As" } },
{ "stepNumber": 8, "action": "else" },
{ "stepNumber": 9, "action": "delay", "parameters": { "ms": "200" } },
{ "stepNumber": 10, "action": "endif" }
```

Markers: `if`, `else`, `endif`, `while`, `endwhile`, `repeat`, `endrepeat`, `foreach`, `endforeach`, `break`, `continue`, `fail`.

The engine checks the pairing before the first step and fails the run at once if a marker has no partner or blocks overlap. It then builds a table from each marker to its partner and runs with a position counter instead of a plain `foreach`. Nesting needs nothing more. `break` and `continue` apply to the innermost loop.

A step in a branch that is not taken is neither run nor reported as failed, and its `${...}` are not expanded.

### 2. Conditions

Parameters `left`, `op`, `right`, all strings, used by `if` and `while`.

| `op` | True when |
|---|---|
| `equals`, `notEquals` | the two texts are the same (`ignoreCase: "true"` to ignore case; default is case-sensitive) |
| `contains`, `startsWith`, `endsWith` | `left` has `right` in it, at its start, at its end |
| `isEmpty`, `notEmpty` | `left` is empty or not (`right` is not used) |
| `gt`, `gte`, `lt`, `lte` | both are numbers and the comparison holds; a non-number fails the step |

Rules:

- **An unresolved `${...}` in `left` or `right` fails the step** with `CONFIGURATION` and names the variable. It is never compared as text. This differs from other parameters, where an unresolved reference is left as written.
- `${env:...}` values may not be used in a condition.
- A condition compares two values; there is no `and`, `or` or `not`. Probes can be combined by nesting `if` blocks.

### 3. Probes: how a script observes the screen

A probe is an ordinary action that stores `true` or `false` (and details) under its `storeAs`. It does not fail when the thing is absent. The control-flow markers only compare what probes stored.

| Action | Parameters | Outputs |
|---|---|---|
| `window.exists` | `window` (title substring), optional `waitMs` (poll up to this long, default 0), `visibleOnly` (default `true`) | `found`, `title`, `handle` |
| `window.wait` | `window`, `timeoutMs` (default 15000), `until` = `appears` (default) or `gone` | `title`, `handle`, `waitedMs`; **fails** with `TIMEOUT` if the condition is never met |
| `file.exists` | `path`, optional `waitMs` | `found`, `sizeBytes` |
| `file.waitFor` | `path`, `timeoutMs`, `until` = `appears` or `gone` | `waitedMs`; fails with `TIMEOUT` |

Polling is every 200 ms and observes cancellation. `window.wait` and `file.waitFor` need no control flow, so they replace most fixed `delay` steps on their own.

Limit: a window probe sees titles only. When a screen changes without a new window title (SAP often does this inside one window), a title probe cannot tell. A later probe type, SAP GUI Scripting or UI Automation, would plug into the same `found` / `if` shape.

### 4. Loops

Sections 4 to 7 are replaced by `loop-design.md` (step loops and segment loops in all three runtimes). They are kept for reference.


```json
{ "action": "while",  "parameters": { "left": "${w.found}", "op": "equals", "right": "false", "maxIterations": "20", "as": "try" } }
{ "action": "repeat", "parameters": { "count": "3", "as": "attempt" } }
{ "action": "foreach", "parameters": { "list": "rows", "as": "row", "onError": "continue" } }
```

- **Limits are always applied.** `while` and `repeat` take `maxIterations` (default 100, hard ceiling 10 000). A loop also takes `maxSeconds` (default 600). Reaching a limit **fails the step** with `LOOP_LIMIT`; it never leaves the loop quietly and reports success. `onLimit: "exit"` makes leaving the loop an explicit choice.
- **Cancellation** is checked on every iteration, so a cancelled run leaves a loop within one step.
- **Loop variables** use the name in `as` (default `loop`): `${row.index}` (1-based), `${row.first}` and `${row.last}` (`true` or `false`). Nested loops use different names.
- **`repeat` count** may be a parameter reference (`"${param.attempts}"`); a non-number fails the step.

### 5. `foreach` over sheet rows

A variable holds one flat string, so a list is stored as numbered names. A new action reads rows from sheet-service (`POST /batch`) and stores:

```
rows.count        = "3"
rows.1.Invoice    = "494559"      rows.1.Total = "120.50"
rows.2.Invoice    = "815068"      ...
```

`foreach list=rows as=row` then runs once per row and binds `${row.Invoice}`, `${row.Total}`, `${row.index}` for that iteration. Capped at the 5000 rows of one `/batch` read.

```json
{ "action": "sheet.rows", "parameters": { "path": "C:/data/invoices.xlsx", "sheet": "Sheet1", "startRow": "2", "endRow": "200", "storeAs": "rows" } },
{ "action": "foreach",    "parameters": { "list": "rows", "as": "row", "onError": "continue" } },
  ...steps using ${row.Invoice}...
{ "action": "http.post",  "parameters": { "url": "http://localhost:5090/update", "body": "{...row ${row.index} Status...}" } },
{ "action": "endforeach" }
```

Until `sheet.rows` exists, the same loop works with `while`, `${loop.index}` and `POST /cell` (empty `value` ends the loop), so loops are not blocked on it.

Results go back through the existing `/update` call, written per row so that a run that stops half-way keeps what it finished.

### 6. Errors inside a loop

By default the first failed step ends the run, as today. A loop may set `onError: "continue"`:

- the failed iteration is abandoned at the failing step, the failure is recorded with its row/iteration number, and the next iteration starts;
- `${<as>.failures}` holds the count of failed iterations after the loop;
- the run does not turn `Failed` just because iterations failed; the script decides, using `fail` (a step that ends the run `Failed` with a message) in an `if` after the loop.

An iteration that fails may leave the screen in an unknown state (a dialog still open). `continue` is therefore for iterations that open and close what they use.

### 7. Reporting

Each step result carries the iteration number (`step.7#3`). A run records every step of the first 20 iterations of a loop and every failed step; later successful iterations are only counted. The run's outputs gain `<as>.iterations` and `<as>.failures` for each loop. This keeps a 5000-row loop from sending tens of thousands of records.

### 8. Compatibility

- A script with none of the new actions runs exactly as before.
- The old `condition` field stays ignored. Conditions use the new actions; reusing the field would change old scripts.
- Variables the script reads through `${env:...}` are collected from every step, including steps in branches not taken, and fetched before the first step as today.

### 9. Numbers and booleans as written

Step parameter values are strings today. This is enforced in `script.schema.json` (`additionalProperties: {type: string}`), in the desktop host (`IReadOnlyDictionary<string, string?>`), in the Designer's `ScriptStep`, and in the validator. The top-level `params` are already lenient: numbers and booleans are accepted and converted to text.

What strings give:

- `${...}` can sit in any parameter. A JSON number cannot hold a variable reference, so `"ms": "${param.wait}"` has to stay a string whatever else is allowed.
- Identifiers keep their exact text. `"0000123"`, file names and long ids lose leading zeros or precision when they are JSON numbers.
- Outputs and job parameters are `string -> string` in the Orchestrator, so a typed value would not survive a segment boundary.

What they cost:

- Writing `"ms": 1500` is rejected with "must be a string"; the validator has a dedicated message for it, which suggests it is a common mistake.
- `ActionContext.GetInt` and `GetBool` fall back to the default when the text does not parse. `"ms": "15OO"`, or an unresolved `${...}`, becomes the default with no error.

Proposal, in two parts:

1. **Accept numbers and booleans as written** in step parameters. The loader converts them to text, so everything inside the runtime stays a string. Changes: the schema (`oneOf` string, number, boolean), the validator, the desktop host's reader, the Designer's loader. A number is converted with its plain decimal text; a parameter that must keep leading zeros or a long digit string is still written as a string. Both spellings stay valid and mean the same.
2. **Stop the silent fallback.** A parameter that is present but does not parse as the number or boolean the action needs fails the step with `CONFIGURATION` and names the parameter. An absent parameter still takes its default.

Not proposed: typed variables (integers, lists, typed comparisons). They would only exist inside one segment, because values return to text at every segment boundary, and the conditions in section 2 already compare numbers by parsing the text. The control-flow actions do not depend on typed values.

### 10. Decisions made by a Go API

A script can call a Go API in the middle of a run and branch on the reply. This needs no new mechanism: `http.post` and `http.get` copy the top-level string, number and boolean fields of a JSON reply into variables (`${r.action}`), a non-2xx reply fails the step, and a call that takes longer than `timeoutMs` (default 30 000) fails with `TIMEOUT`. The existing rule that no job waits for another job concerns starting a sub-job and waiting for it; a call that answers in milliseconds holds no second worker.

Before `if` existed, a script could receive such a reply but not act on it. With `if`, the reply decides the path:

```json
{ "action": "http.post", "parameters": { "url": "http://localhost:5100/decide/invoice", "body": "{\"amount\":\"${row.Total}\",\"vendor\":\"${row.Vendor}\"}", "storeAs": "r" } },
{ "action": "if",        "parameters": { "left": "${r.action}", "op": "equals", "right": "approve" } },
  ...
{ "action": "else" },
  ...
{ "action": "endif" }
```

Two uses:

- **A rule that is too large for a condition.** The script sends the values; Go applies any number of rules (`and`, `or`, lookups, dates) and returns flat fields: the action to take and a reason. The script logs the reason.
- **A loop driven by Go.** Each pass calls `/next`; the reply holds one record's fields and `done`. `while` needs only `done` not equal to `true`. A stateless variant reads by `${loop.index}` through the existing `POST /cell`. The cursor form keeps state in the service, so a restart or two runs at once need handling.

Compared with deciding in the script:

| | In the script (`if`, probes) | Go API |
|---|---|---|
| Sees the screen (a dialog, a window) | yes, through probes | no; the script has to pass in what it saw |
| Several conditions, `and` / `or`, lookups, dates, arithmetic, strings | no | yes |
| Rules changed without republishing a script | no | yes |
| Decision logged with its reason | in the run log | in the service, and in the run log if the reply carries a reason |
| Needs another service running on the machine | no | yes; today only sheet-service exists, so a decision service or endpoints have to be built |
| Fails when the service is down or slow | no | yes; the step fails or times out |
| Reply shape | any variable | flat fields only; nested objects and arrays are not reachable |

Rules for such an API, so that a wrong reply cannot pass silently:

- It always returns the field the script branches on. A missing field is an unresolved `${...}` in the condition, which fails the step (section 2).
- It always returns a `reason` the script can log.
- An unknown or unmatched case returns an explicit value such as `action: "review"`, never an empty reply.
- It does not queue or wait for another job inside the call.

The two tools cover different needs: probes and `if` for what is on the screen and for simple checks, a Go call for rules that are large or need data the script does not have. The smaller the in-script condition language stays, the more the Go call is the route for anything complex; the cost is another service to run.

## Where it is used

| Case | Use |
|---|---|
| An optional dialog, a retry of a few steps, waiting for a window | `window.wait`, `window.exists`, `if`, `repeat` / `while` in the script |
| Dozens to a few hundred records, one app, one worker, no per-record audit | `foreach` in the script |
| Thousands of records, or each record needs its own run, log and retry in the Orchestrator | the batch (`/process/start`): a child run per row |
| Rules with many conditions, lookups, dates or arithmetic inside a run | a call to a Go API, then `if` on its reply (section 10) |
| A decision between runtimes, or between whole stages | a Go branch API (not built) |

A looping run holds its desktop worker for the whole loop, and it does not resume after a crash; a restarted run starts from the first row. Writing each row's `Status` back as it finishes, and reading only rows that are not `Done`, makes a restart cheap.

## Work and order

Each phase is usable on its own.

1. **Waits and probes:** `window.wait`, `window.exists`, `file.exists`, `file.waitFor`. Small. Tests: a window that appears late, one that never appears (`TIMEOUT`), one that is already there, cancellation during a wait.
2. **`if` / `else` / `endif`:** marker pairing check, position-counter engine, conditions, the unresolved-variable rule. Tests: both branches, nested blocks, unpaired markers refused before the first step, an unresolved variable failing the step, a branch not taken not expanding its variables. Live test: the replace-file dialog with the file present and absent.
3. **`while`, `repeat`, `break`, `continue`, `fail`:** limits, cancellation, loop variables. Tests: the limit fails and does not pass quietly, break and continue in nested loops, cancel mid-loop.
4. **`sheet.rows` and `foreach`,** with `onError`, iteration reporting and the `Status` write-back pattern. Tests: 3 rows with the 2nd failing, `onError` both ways, 5000 rows reporting size, a restart reading only the rows not `Done`.

In every phase the same pieces change: the engine and handlers in `desktop-runtime`, `script.schema.json`, the validator in the `tracto-desktop-rpa` skill (`scripts/validate.js`, `scripts/actions.json`), the Designer's action list and step grid (indentation for blocks), and the recorder (unchanged unless it should emit probes).

## Documents to change when built

- `.claude/skills/tracto-desktop-rpa/SKILL.md`, core rule 1 ("Straight line only") and rule 7 (timing), `references/limits.md` and `references/loops-and-conditions.md` (the batch stays, the in-script loop is added), `references/actions.md`, `references/recipes.md`.
- `tracto/CLAUDE.md` (action reference) and `tracto/docs/action-catalog.md`.
- `tracto/sheet-service/README.md` if `sheet.rows` needs a new reply shape.

## Risks

- **An endless or very long loop holds a worker.** Limits are mandatory and fail loudly; the run's `Deadline` and cancel still apply.
- **A wrong condition hides a failed step.** A condition that never holds skips the work and the run still succeeds, as a missing dialog would. The unresolved-variable rule and `fail` help; a script should still check an observable result.
- **A title probe can match the wrong window,** because a title is matched as a substring. Use the most specific title available.
- **`onError: continue` can leave the screen in an unexpected state** for the next iteration.
- **A long loop is exposed to the screen locking.** The unlock check in `unlocking-locked-machines.md` happens before a run's first step only. A PC that locks in the middle of a loop stops its keystrokes reaching the app, and a title probe then times out.

## Open decisions

1. Per-row failure policy: is `onError: "continue"` (opt-in per loop, default `stop`) the right default, or should `foreach` default to `continue`?
2. Is a 20-iteration full record plus all failures enough, or should the number be a setting?
3. Condition operators beyond the table (a numeric range, a regular expression).
4. Whether `sheet.rows` is a desktop-runtime action or the sheet-service reply is flattened by an `http.post` option so that any API returning an array can feed `foreach`.
5. Hard ceilings: 10 000 iterations and 600 s per loop are starting values and should be confirmed against real workloads.
6. Numbers and booleans as written (section 9): accept them in step parameters, keep strings only, or go further to typed variables. Whether the fallback to a default on an unparseable value becomes a failure (section 9, part 2) for all existing actions at once, or action by action.
7. A decision service (section 10): one general service with an endpoint per decision, or one endpoint set inside sheet-service; where it runs and how a script authenticates to it.
