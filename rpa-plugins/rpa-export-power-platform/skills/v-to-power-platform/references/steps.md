# Step kinds, errors, values and conditions

Created: 2026-12-31 | Last updated: 2026-12-31

Cloud flow and desktop flow side by side. Exact JSON is in [cloud-flow.md](cloud-flow.md), exact Robin text in
[desktop-flow.md](desktop-flow.md). Marks are as in [document.md](document.md): `verified` ran in Power Platform, `not run` did not.

Names in `code` are the action `type` of a cloud flow or the Robin statement of a desktop flow.

## Step kinds

| Kind | Cloud flow | Desktop flow | Traps | Mark |
|---|---|---|---|---|
| `action` | The actions of [actions.md](actions.md) | The same | Without `impl`: build from `intent`; ask when it does not say how | not run |
| `sequence` | `Scope`, when errors or order matter; else the steps in place | The steps in place, or a region | A scope costs a level of the 8 | scope verified |
| `if` | `If` with `actions` and `else`. Each `elseIf` is an `If` in the `else` of the one before | `IF`, `ELSE IF`, `ELSE`, `END` | Cloud: each `elseIf` costs a level; from the third on use `Switch`, or one Compose that works out the case first. Desktop: `ELSE IF` cannot hold an action condition such as "if file exists": put an `IF` inside `ELSE` | not run |
| `switch` | `Switch`, 25 cases at most, fixed texts or whole numbers as case values | `SWITCH`, `CASE = value`, `DEFAULT` | Several values in one case: cloud, one case per value or an `If` with `or`; desktop, `IF` with `OR`. Letter case: bring both sides to lower case when the source ignores it. Computed case values: `If` | not run |
| `forEach` | `Foreach` with `operationOptions` `Sequential` | `LOOP FOREACH item IN list` | Cloud: without *Sequential* or a set repetition the order is not sure as soon as concurrency is on; variables changed inside need one at a time. More items than the limit: child flow per batch, or desktop. See "Loops" | not run |
| `while` | `Until` with the **opposite** condition and both limits set. It checks after the pass: put an `If` with the condition around the steps when `checkAfter` is not `true` | `LOOP WHILE (a) = (b)`; `checkAfter` `true`: `LOOP WHILE (True) = (True)` with `EXIT LOOP` as last step | Cloud: reaching the limit does not fail the run (check it afterwards). Desktop: no limit, so add a counter | not run |
| `break` | None. `Foreach`: a variable `stop`, tested by an `If` around the steps of a pass; the remaining passes run empty. Or cut the list first (`Query`, `take`). Or `Until` over an index, which ends at once | `EXIT LOOP` | Cloud: a flag needs one pass at a time | not run |
| `continue` | None. The rest of the pass goes into an `If` with the opposite condition | `NEXT LOOP` | Nested conditions cost levels: work out one flag first | not run |
| `parallel` | Actions with the same `runAfter` run side by side; the next action has all branches in its `runAfter` | One after another. Up to six other desktop flows can be started at once, without their outputs | Two branches must not write the same variable, workbook or file. A branch that watches for a popup: a check at the places where it can appear, or the pop-up setting of the browser action. `condition` on a branch: an `If` in it | not run |
| `try` | A `Scope` for the steps, a second one after it with `runAfter` `Failed`, `TimedOut` | `BLOCK name`, `ON BLOCK ERROR`, `END`, steps, `END`; for one action `ON ERROR` after it | See "Errors" | cloud verified |
| `retry` | One connector or HTTP action: its `retryPolicy`, `count` = V's `count` - 1. Several actions or an `until`: `Until` with a `Scope`, a counter, a flag and `Wait` | One action: `ON ERROR REPEAT n TIMES WAIT s`, n = V's `count` - 1. Several: `LOOP` 1 to `count` with a `BLOCK`, `EXIT LOOP` after success, `WAIT` | V counts attempts, Power Platform counts repeats. The policy of a cloud action repeats only for 408, 429, 5xx and lost connections. Default is a policy, not "none": set `none` on what sends, submits or adds. All attempts used up has to fail like the source | not run |
| `call` | Steps in place in a `Scope`; or `Workflow` (child flow, `{{flow:<key>}}`) with a response. A desktop flow: `RunUIFlow_V2` | `CALL subflow` | `args`: fields of the call, or variables set before `CALL`. `results`: outputs, or variables read after it. A subflow sees all variables, so equal names in two V flows need a prefix. A flow name that is worked out at run time: `Switch` over the known names. Recursion is not possible: a loop over a list of open work | not run |
| `manual` | Approval, or a mail with options, and wait; long work: end the run and start a second flow by a trigger | **Display message** in an attended run (`Display.ShowMessageDialog.ShowMessage`) | See "A person decides" in [components.md](components.md). Ask who, how long, what then `by`, `options`, `timeoutMs` and `onTimeout`, where given, are the approver role, the answers, the time limit and the path after it. | not run |
| `throw` | `Terminate` with `runStatus` `Failed`, code and message. Not allowed inside a loop: see "Errors" | `FlowControl.ThrowCustomError` with code and message | `errorKind` is the start of the code (`BusinessError`, `SystemError`). A caught `throw`: in the cloud set a flag and message instead | cloud verified |
| `code` | Rewrite as expressions; what does not fit goes to a desktop flow | `Scripting.RunDotNetScript` for C# and VB.NET, `Scripting.RunPowershellScript`, `Scripting.RunPythonScript`, `Scripting.RunVBScript`, `Scripting.RunJavascript` | Objects of the source tool do not exist. Read the code first and say what it does; what its `intent` does not explain is asked about. Values: "Text from data" in [formulas.md](formulas.md) | not run |
| `opaque` | From `intent` and `sourceText` when the purpose is clear, reported as `rebuilt from intent` | The same | Not clear: ask; without an answer `needs redesign` with its `reason` | not run |

### Loops

- **Read once, before the loop.** A connector call in a loop costs time and requests. Not when V reads after a step that can change the data.
- **Filter before the loop** instead of an `if` as the only content of the loop: `Query` (cloud), **Filter data table** (desktop).
  Give the filter the ids of both steps.
- **Collecting values** in a cloud loop with `AppendToArrayVariable` needs one pass at a time. When each item only gives a new item,
  `Select` does it without a loop.
- **The index:** cloud, `Until` with a counter, or `range(0, length(list))` as the list. Desktop, `LOOP i FROM 0 TO List.Count - 1 STEP 1`.
- A list that changes during the loop (files moved, mail moved) is read completely before the loop.
- `in` that is a folder: actions `folder.list`. A mailbox: `email.read`. A table: its rows. A dictionary: cloud has no list of keys; ask for the
  keys or keep the data as a list of name and value.

### Flowcharts, state machines and code flows

| Part | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `nodes`, `transitions` of a flowchart | Turn it into `If`, `Switch` and `Until`. A cycle is an `Until` | The same with `IF`, `LOOP`. Jumps that do not nest: `LABEL` and `GOTO` | not run |
| `states`, `transitions` of a state machine | `Until` the state is the final one, with a variable `state` and a `Switch` with a case per state: `entry`, trigger, condition, steps of the transition, `exit`, next state | `LOOP WHILE` and `SWITCH` in the same way | not run |
| A state that waits days for an event | Not in one run: keep the state in a list, one flow per event | Not possible | not run |
| `type` `code` | As `code` steps | As `code` steps | not run |
| `variables` | `InitializeVariable` at the top of the flow, never inside a loop, scope or condition; type and start value there | `SET` before first use, also on paths that skip it | desktop verified |
| `inputs`, `outputs` | Trigger inputs, response | `inputs`, `outputs` in `solution.json` | desktop output verified |
| `note` | Read it: a warning or reason of the developer. Not built | The same | not run |

A cloud variable changed in a loop is not set back at the next pass: set it to its start value as the first step of the pass
when the source declares it inside the loop. The same holds for a desktop variable.

## Errors

| V shape | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| No `try` in V: the first error ends the run | The default: later actions are skipped and the run is failed | The default: the run stops | verified |
| `try` with `catch` | `Scope` *Try*; `Scope` *Catch* with `runAfter` *Try* `Failed`, `TimedOut` | `BLOCK` with `ON BLOCK ERROR`; the handling stands in the error part, or sets a flag read after the block | cloud verified |
| Read the error | `Query` over `result('Try')` where `status` is `Failed`; its `error.message`. It lists the scope's own actions, not those deeper inside | **Get last error** (`ERROR => LastError`; check the form); then `LastError.Message`, `.Location` | cloud verified |
| `catch` per `errorKind` | `If` in *Catch* on a flag or code the flow set itself | Named errors after `ON ERROR` for one action; for a block a flag set by the flow | not run |
| `finally` | A `Scope` with `runAfter` *Try* and *Catch* on all four states: `Succeeded`, `Failed`, `Skipped`, `TimedOut`. At its end end the run as failed when it has to be | None. The clean-up is a subflow, called at the end of the block's normal path and of its error path | not run |
| `throw` again inside `catch` | `Terminate` after the handling | `FlowControl.ThrowCustomError` | cloud verified |
| A failed item is marked and the next one runs | `Scope` per pass, an action after it on `Failed`, `TimedOut` that marks the item. Without it the loop itself counts as failed at the end | `BLOCK` inside the loop, handling that marks the item, then `NEXT LOOP` | not run |
| The first failed item ends the run | In a loop `Terminate` is not allowed: variable `stopped`, tested by an `If` at the start of each pass; `Terminate` after the loop | The default JSON: "The first failed item ends the run" in `cloud-flow.md` | not run |
| Error that can be seen first (missing file, window, element) | Test and `If` | Test and `IF` | not run |

- A retry that covers several actions, or a stop after several failures in a row, needs a counter and a flag in a
  `Do until`; how the status of a call without an answer looks is not run.
- A wait for a window or element for which V gives no time: the ui timeout of `defaults`, else ask.
- **After a handled error the run counts as succeeded.** When the source ends as failed, end with `Terminate` or `ThrowCustomError`.
- **`runAfter` replaces the normal order.** An action after *Catch* that must also run without an error needs *Catch* `Succeeded` **and** `Skipped`.
- **Repeats of an action that may have worked:** a lost answer does not mean that the mail was not sent. Set `retryPolicy` `none` there, as the source sends once.
- **Clean up** what stays open after an error in a desktop flow: Excel, a program, a browser. An Excel left open blocks the workbook
  for the next run. When V has no handling for it, add it as `added:` and say so.
- `ON ERROR` is allowed only after actions that can raise an error. A cloud start refuses a flow that has it elsewhere
  ([community](https://github.com/JoeG592/pad-robin-action-kb)).

## Step fields

| Field | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `id`, `intent` | Start and text of the `description` | Comment above the action | not run |
| `continueOnError` | The next action has `runAfter` `Succeeded`, `Failed`, `TimedOut`. A `result` that is then missing needs a default | `ON ERROR` and on the next line `END`, directly after the action | not run |
| `timeoutMs` | `limit.timeout` as `PT..S` for actions that answer later; a plain call ends at 120 s | The timeout of the action, in seconds; `WAIT (...) FOR n`. Round up | not run |
| `delayBeforeMs`, `delayAfterMs` | Leave out, except between calls that a system limits: `Wait`, 1 second at least | Leave out: wait for the element, window or file. `WAIT n` only where nothing can be seen | not run |
| `sensitive` | Secure inputs and outputs, see [document.md](document.md) | `sensitiveVariables` | not run |
| `agreed`, `trace` | See [document.md](document.md) | The same | not run |
| `impl.action` | The key into [actions.md](actions.md) | The same | not run |
| `impl.args` | Parameters of the action; `file`, `app`, `connection` and `credential` are looked up in their sections | The same | not run |
| `impl.result` | `outputs('<action>')` or `body('<action>')`; a variable only when it changes later or several paths set it | The variable after `=>`; a produced variable replaces one of the same name | not run |
| `impl.target` | None | A UI element made from `describe`, `role`, `label` and the attributes in the source's selector, or a selector as text for a web page; `keys` as a second way | not run |
| `uipath` or another tool's block | Read for details. Nothing is copied from it as written | The same | not run |

## Values

| Form | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| Fixed text | As written. A text that starts with `@` is written `@@`, and `@{` inside a text `@@{` | `$'''text'''` with `\'` for an apostrophe, `\\` for a backslash, `%%` for a percent sign | verified, without the special signs |
| Fixed number, boolean | JSON number, `true` | `1000`, `True` | verified |
| `null` | `null`; `@null` in an expression | `$''''''` (empty text) | not run |
| `{ "ref": "amount" }` | `outputs('Amount')`, `variables('amount')`, `triggerBody()?['amount']`, `items('For_each')` | `amount`; inside a text `%amount%` | verified for outputs and desktop variables |
| `{ "ref": "row.Amount" }` | `items('For_each')?['Amount']` | `CurrentRow['Amount']` | not run |
| `{ "expr": ... }` | [formulas.md](formulas.md) | [formulas.md](formulas.md) | verified for `if`, `greater`, `int` |
| `expr` with `intent` only | Build from the intent; ask when it does not say the exact rule | The same | not run |
| A list of values | JSON array | `[1, 2]`, or **Create new list** | not run |

`?['name']` gives `null` for a missing field instead of an error. A missing column in a desktop table is an error.

Names of variables in a desktop flow: letters, digits and `_`, not starting with a digit, no word of the language (`From`, `To`, `End`, `Error`, `Set` ...;
[list](https://learn.microsoft.com/en-us/power-automate/desktop-flows/reserved-keywords)). Keep V's name otherwise. A property with such a
name is read as `Mail['From']`.

## Conditions

Cloud: the function, usable in an expression and as `{ "<name>": ["@left", "@right"] }` in an `If`. Desktop: the bare form in `IF ... THEN`.

| Operator | Cloud flow | Desktop flow | Traps | Mark |
|---|---|---|---|---|
| `equals` | `equals(a, b)` | `a = b` | Text `'5'` and number `5` are not equal in the cloud: bring both to one type. Letter case counts in the cloud; for the desktop make sure with a test. Ignoring case: lower case on both sides | cloud verified |
| `notEquals` | `not(equals(a, b))` | `a <> b` | As `equals` | not run |
| `contains` | `contains(a, b)` | `Contains(a, b, False)` | Cloud: letter case counts; fails on `null`. Ignoring case: `toLower` on both sides, `True` as third value on the desktop | not run |
| `notContains` | `not(contains(a, b))` | `NotContains(a, b, False)` | As `contains` | not run |
| `startsWith` | `startsWith(a, b)` | `StartsWith(a, b, False)` | Cloud ignores letter case. Exact: `equals(take(a, length(b)), b)` | not run |
| `endsWith` | `endsWith(a, b)` | `EndsWith(a, b, False)` | Cloud ignores letter case. Exact: formulas.md, "Text" | not run |
| `greaterThan` | `greater(a, b)` | `a > b` | Compare numbers, not texts: `'9'` is greater than `'10'`. Convert first | cloud verified |
| `greaterOrEqual` | `greaterOrEquals(a, b)` | `a >= b` | As above | not run |
| `lessThan` | `less(a, b)` | `a < b` | As above | not run |
| `lessOrEqual` | `lessOrEquals(a, b)` | `a <= b` | As above | not run |
| `isEmpty` | `empty(coalesce(a, ''))` | `IsEmpty(a)` | Blanks: add `trim` when the source counts blanks as empty. A number is never empty | not run |
| `isNotEmpty` | `not(empty(coalesce(a, '')))` | `IsNotEmpty(a)` | As above | not run |
| `exists` | By `what`, see below | By `what`, see below | | not run |
| `notExists` | The same with the opposite test | The same with the opposite form | | not run |

| `what` | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `file` | SharePoint `GetFileItems` or OneDrive `FindFilesByPath` and `length(...)` greater than 0. A read of one file by path fails when it is missing: then the error path is the answer | `IF (File.IfFile.Exists File: path) THEN`, `File.IfFile.DoesNotExist` | not run |
| `folder` | SharePoint `GetFolderMetadataByPath` with its error path | `IF (Folder.IfFolderExists.Exists Path: path) THEN`, `.DoesNotExist` | not run |
| `element` | None | Browser `IF (WebAutomation.IfWebPageContains.WebPageContainsElement ...) THEN`; window `IF (UIAutomation.IfWindowContains.WindowContainsElement ...) THEN`. They look at once: wait first when the source waits | not run |
| `window` | None | `IF (UIAutomation.IfWindow.IsOpen ...) THEN`, `.IsNotOpen`, or by title and class | not run |

| Form | Cloud flow | Desktop flow | Mark |
|---|---|---|---|
| `all` | `and(a, b, ...)`, or `"and": [ ... ]` in an `If` | `(a) AND (b)` | not run |
| `any` | `or(a, b, ...)`, or `"or": [ ... ]` | `(a) OR (b)` | not run |
| `all` and `any` mixed | Nest them | Brackets | not run |
| `expr` | The expression, true or false | A bare expression, or a flag worked out by actions before | verified for `greater` |
| `intent` | Ask what exactly counts, unless the words are exact | The same | not run |
| `sourceText` | Used to check the neutral form | The same | not run |

Do not rely on the second part of `and` / `or` being skipped when the first one decides: guard a value that may be missing with
`?` and `coalesce`, or test it in an `If` of its own.

An action condition (file, window, process, page) cannot be joined with `AND` in a desktop flow: set a flag in its `IF` and test the flag.
