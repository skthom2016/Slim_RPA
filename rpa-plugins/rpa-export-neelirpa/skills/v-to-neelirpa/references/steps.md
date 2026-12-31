# Step kinds, fields, flows, values and conditions

Created: 2026-12-31 | Last updated: 2026-12-31

Status is as in [document.md](document.md). The block markers (`if` ... `endif`, `while` ... `endwhile`) are the same in
desktop, browser and terminal segments.

## Step kinds

| Kind | NeeliRPA | Status |
|---|---|---|
| `action` | The steps of its action in [actions.md](actions.md). Without `impl`, build from `intent`; when the intent does not say how, ask | verified |
| `sequence` | No step of its own: its `steps` in order, each description with their own ids. Give the group's id to its first step | not run |
| `if` | `if`, `elseif` (one per `elseIf`), `else`, `endif`. A whole stage in another runtime: store the value and give the segments a `when` | verified |
| `switch` | `if` / `elseif` per case (`equals`, `ignoreCase` when the source compares so), `else` for `default`. Several values in one case: `left2` ... with `match` `any`. When cases cross runtimes, a `when` per segment, with a `notEquals` chain for the default | not run |
| `forEach` | A step loop or a segment loop, see [design.md](design.md). Over sheet rows the loop reads by row number or `/row/next`; over a small fixed list in code, one PowerShell `foreach` in one command when no step has to see the items one by one | verified |
| `while` | `while` with a condition, `endwhile`. A condition `if` cannot say: a command before the `while` and again at the end of each pass stores `true`/`false`. `checkAfter` `true`: `while` without condition, steps, `break` on the opposite condition as the last step. Always set `maxIterations` | not run |
| `break` | `break`, with the condition of the surrounding `if` when that is all the `if` holds. In a segment loop there is no `break`: set a value that `breakWhen` reads | verified |
| `continue` | `continue`. In a segment loop: a value that the `when` of the remaining segments reads | not run |
| `parallel` | Nothing runs side by side. Branches independent of each other: one after another, and say so in the report. Branches that wait for each other or need to run at the same time (watching for a popup while another branch works): `needs redesign`; propose an `exists` check with `if` at the places where the popup can appear, or one child job per branch started by a Go service | not run |
| `try` | See "Errors" below | not run |
| `retry` | `while` with `maxIterations` = `count` and `onError` `continue`: the `steps`, `break` (with `until` as its condition, else no condition), `finally`, a pause of `waitMs` between attempts (`delay`; in a terminal segment `Start-Sleep -Milliseconds` in a `shell.run` step), `endwhile`. All attempts used up fails the run with `LOOP_LIMIT`. Inside another loop it is the inner loop. Never repeat a step that sends or submits unless the source does | not run |
| `call` | No sub-flows: write the steps of the called flow in place, `args` substituted, `results` as the `storeAs` names. Called in several places: write it in each place. A flow that calls itself: `needs redesign`; propose a loop over a list of pending items | verified |
| `manual` | A script cannot wait for a person. Split the script there: the first one ends by saying what is to be done, the person starts the second. A decision a person records in a sheet or mail is read by a later scheduled run. Ask; see the `tracto-solution-design` skill `by`, `options`, `timeoutMs` and `onTimeout`, where given, go into that message and the report. | not run |
| `throw` | A `shell.run` step: `throw '<message>'`. It fails the run, or the pass inside a loop with `onError` `continue`. Start the message with the `errorKind`. A text from data goes into a here-string | not run |
| `code` | Translate to PowerShell in a `shell.run` step (formulas.md); code that uses the source tool's own objects or a library the worker lacks: see the `tracto-solution-design` skill (a Go service). Test it with the source's inputs | not run |
| `opaque` | Rebuild from `intent` and `sourceText` when the purpose is clear, and report it as `rebuilt from intent`. Otherwise `needs redesign`, with `reason` in the report and a question to the developer | not run |

## Errors (`try`, `catch`, `finally`)

| V shape | NeeliRPA | Status |
|---|---|---|
| `try` around the whole work of one loop item | The loop's `onError` `continue`; `catch` steps in `finally` (or `finallyFrom`) under `if ${loop.failed}` `equals` `true`, with `${loop.error}` | not run |
| `catch` that only logs and goes on, around one command | `try { } catch { }` inside that PowerShell command | not run |
| `catch` for a condition that can be tested first (missing file, window, element) | A probe and an `if` | not run |
| `catch` per error kind | One command cannot read the class of a UI error. Test `${loop.error}` with `contains`, or report it | not run |
| `try` elsewhere, around UI steps | No handler outside a loop: the first failed step ends the run. A loop of one pass changes that: `while` (`maxIterations` `2`, `onError` `continue`) with the steps, `finally` with the handling, and a flag or `break` to leave; report it as not run, and `needs redesign` when the handling cannot be placed so | not run |
| `finally` | Inside a loop: `finally`. Outside: the steps after the block, which do not run when a step failed; report that | not run |
| The bot's `exceptions` | `business`: test for the case and mark the item. `system`: let the step fail; `retry` where V has one | not run |

## Step fields

| Field | Effect | Status |
|---|---|---|
| `id`, `intent` | Start and text of the step description. Where an agreed change makes `intent` wrong, describe the agreed form | verified |
| `note` | Read it: the developer's warning or reason. No step | not run |
| `trace` | See document.md | verified |
| `agreed` | See document.md | not run |
| `continueOnError` | No such step setting. Where a failure can be seen first, a probe and `if`; a command: `try`/`catch` inside it or `okExitCodes`; in a loop, `onError` `continue` ends the pass, which is not the same as going on with the next step. Without a way, report it | not run |
| `timeoutMs` | `timeoutMs` of the step: browser actions, `http.*`, `shell.run`, `window.wait`. A check loop: `maxIterations` = timeout / 500 ms. The browser's own wait for an element is a worker setting of 15 s: add `timeoutMs` when V waits longer | not run |
| `delayBeforeMs`, `delayAfterMs` | Left out: wait by checking (the next step's element or window). A `delay` only where nothing can be checked, under 2 s, with the reason in the description | verified |
| `sensitive` | No `storeAs` on the step, value only from a group secret or computed inside the parameter that needs it, never logged. A terminal command is logged with its values filled in, except `${env:...}`; `fill` returns the field's content as output. A secret shorter than four characters is not masked | verified |
| `impl.action` | The key into actions.md. With `proposed` `true` or an unknown name, build from `intent` | not run |
| `impl.args` | Parameters of the NeeliRPA step; ids (`file`, `app`, `connection`, `credential`) are looked up in their sections | verified |
| `impl.result` | `storeAs` of the same name (letters, digits, `_`). A step gives one value; a row or table is not held in a variable | verified |
| `impl.target` | `describe`, `role`, `label`, `keys` and the source selector give the NeeliRPA locator. Browser: `role` + `name`, `label`, `css` by the stable attribute. Desktop: window title and keys first, a pixel `offset` last. Selectors are not copied as written; an unclear element is checked on the live application or asked | verified |
| `uipath` (or another tool's block) | Read for details (input method, outputs, selector). Nothing depends on it | not run |

## Flows

| Part | NeeliRPA | Status |
|---|---|---|
| `entry` flow | The script; other flows are written where they are called. A flow no call reaches is reported | verified |
| `type` `sequence` | Steps in order | verified |
| `type` `flowchart` (`nodes`, `transitions`) | Turn it into `if` and `while`: follow the transitions from the start; a cycle is a `while`. A graph with jumps that do not nest: one step loop holding `if ${node.value}` `equals` `<id>` per node, the last step of each setting the next node; only when all nodes use one runtime, otherwise a segment loop with a `when` per node | not run |
| `type` `stateMachine` (`states`, `transitions`) | A step loop, or a segment loop when states differ in runtime, that carries the state name in a stored value: per state `entry`, the trigger and condition of each transition, its `steps`, then `exit`; `final` ends the loop. A trigger that waits for an event is a check loop | not run |
| `type` `code` | As `code` steps | not run |
| `inputs`, `outputs`, `variables` | No declarations. A variable is a `storeAs` name; values stored in a pass are cleared at the next one, so a counter or total that lasts over passes is kept in a file or computed afterwards. A default value is a step or a `param` | not run |
| `note` | Read it; no step | not run |

## Values

| Form | NeeliRPA | Status |
|---|---|---|
| Literal | Written as a text: every parameter value is a string. In a JSON body of `http.post`, numbers may stand unquoted | verified |
| `{ "ref": ... }` | `${<name>.<field>}` in the same segment, `${param.<name>.<field>}` from an earlier one or from `params`. A command output is `${x.value}`, an API reply field `${x.<field>}`. `row.<column>` is `/cell`, or `${next.<column>}` after `/row/next` | verified |
| `{ "expr": ... }` | See formulas.md. With `intent` only, build from it and confirm the exact rule | verified |

A reference that is not set stays in a parameter as literal text, except in `if` and `when`, where it fails.

## Conditions

Both sides are texts; `gt`, `gte`, `lt`, `lte` compare numbers written with `.` and no thousands separator, and fail on
anything else, an empty text included. Turn such a value into that form first. Text comparison is exact, letter
case included, unless `ignoreCase` is `true`; take `true` when the source language or the call ignores case.
`left` and `right` cannot read `${env:...}` or `${secret:...}`.

| Operator | NeeliRPA | Status |
|---|---|---|
| `equals` | `equals` | verified |
| `notEquals` | `notEquals` | verified |
| `contains` | `contains` | verified |
| `notContains` | No such operator: `contains` with the branches swapped (`if` contains, the other steps under `else`) | verified |
| `startsWith` | `startsWith` | not run |
| `endsWith` | `endsWith` | not run |
| `greaterThan` | `gt` | verified |
| `greaterOrEqual` | `gte` | not run |
| `lessThan` | `lt` | not run |
| `lessOrEqual` | `lte` | verified |
| `isEmpty` | `isEmpty`, which also holds for blanks only. Where the source counts blanks as text, compare `equals` with an empty `right` | not run |
| `isNotEmpty` | `notEmpty` (not true for blanks only) | verified |
| `exists` | By `what`: `file` or `folder`: desktop `file.exists`, or a command `[IO.File]::Exists` / `[IO.Directory]::Exists`; `window`: `window.exists`; `element`: browser `exists` (`waitMs`). The probe stores a value and `if` compares it. Verified: the command form for a file | verified |
| `notExists` | The same probe compared with `false`, or the branches swapped. Verified: the command form for a folder | verified |

| Form | NeeliRPA | Status |
|---|---|---|
| `all` | `left`, `op`, `right`, `left2`, `op2`, `right2` ... with `match` `all`; at most 9 | not run |
| `any` | The same with `match` `any` | verified |
| `all` and `any` mixed, or more than 9 | Nested `if` blocks, or one command that prints `true`/`false` | not run |
| `expr` | A command that evaluates it and prints `true` or `false`, then `if` `equals` `true`; formulas.md | not run |
| `intent` only | Ask what exactly counts, unless the words are exact | not run |
| `sourceText` | For checking the neutral form; nothing is built from it alone | not run |

A segment `when` takes the same keys and reads `${param...}` only.
