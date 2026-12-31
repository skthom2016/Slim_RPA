# Employee Onboarding: V to NeeliRPA

Created: 2026-12-31 | Last updated: 2026-12-31

Source: `demo/uipath-to-v/employee-onboarding/employee-onboarding.v.json`. It holds today's behaviour of the
bot; none of its twelve questions is answered. The formulas are in [formulas.md](../formulas.md) (F and the
section number below). Code references are relative to `tracto/`.

The script differs from this mapping in two places: report rows are added with `POST /append`, and mail is
sent with `POST /mail/send` of `integration-service`. They replace the ways shown below.

## 1. Plan

**Five segments; a segment loop over segments 2 to 4.**

| No. | Segment | Runtime | Runs | Content |
|---|---|---|---|---|
| 1 | Start | terminal | once | Log the start; check the employees and find their last row (`last`); address of the portal page (`portal`) |
| 2 | Next employee | terminal | every pass | `row`; `state` = `none`; when the row exists: name, id, department, log line, folder check and folders (`state` = `new` or `exists`), email |
| 3 | HR portal form | browser | `when` `${param.state.value}` `equals` `new` | Open the page, fill, submit, read the message |
| 4 | Report | terminal | `when` `${param.state.value}` `equals` `new` | Log the message, add the report row, log the end of this employee |
| 5 | End | terminal | once | Log the end |

```json
"loops": [ { "name": "employees", "from": 2, "to": 4, "onError": "stop",
  "breakWhen": { "left": "${param.state.value}", "op": "equals", "right": "none" },
  "item": "${param.empName.value} (${param.empId.value})" } ]
```

- **Why a segment loop:** each employee needs a folder on disk (terminal) and then a web form (browser), in this order. A
  step loop stays in one runtime: the browser has no action for folders, and the terminal none for pages.
- **Why `onError` `stop`:** in the source any error except the one in main-4 ends the run.
- **Cost per employee:** three segment runs. The browser opens and closes for each employee, which the source
  does with its page too. A visible browser stays open 2 s after its last step
  (`BrowserHostOptions.cs`, `PauseAfterRunMs`); `"mode": "headless"` avoids that. A skipped employee costs
  segment 2 only.

| Rejected | Reason |
|---|---|
| Three segments without a segment loop: all folders, then a browser step loop, then all report rows | Fastest, because the browser opens once. But the folder marks an employee as done. If the browser stops at the second employee, all later ones have a folder and would be skipped for ever |
| One child job per employee | `/process/start` needs a status column in the employee workbook and writes to it. Nothing here asks for a run of its own per employee |
| A browser-only script | No action creates a folder |

**What crosses segments.** Outputs of a step with `storeAs`, as `${param.<name>.<field>}`, forward only. The
Orchestrator keeps them in clear text, so the temporary password is never an output: segments 3 and 4
each put it together from the group variable and the id. Values stored in a pass are removed before the next
(`orchestrator-go/internal/handlers/segment_loops.go:313-316`). An open page does not cross.

## 2. Steps

"covered" means that the step has no step of its own in the script, and another one does its work. The number after
the runtime is the segment.

| V step | Intent | NeeliRPA | Runtime | Note |
|---|---|---|---|---|
| **Main** | | | | |
| main-2 | Folder of all files | Job parameter `root` | all | F2. Covered; full path |
| main-3 | Log the start | `shell.run` | terminal 1 | `gap` G2 |
| main-4 | End every Edge | covered: every browser segment starts a browser of its own | browser 3 | See "Edge" below |
| main-5 | Read the employees | `shell.run`: `/batch`, check, last row, `storeAs` `last` | terminal 1 | F7, F8. Cells are read per pass with `/cell` |
| main-6 | For each employee | `loops`, and `shell.run` (`cmd`, `set /a`), `if` in segment 2 | terminal 2 | F8 |
| main-8 | Name | `http.post` `/cell`, `storeAs` `empName` | terminal 2 | F3 |
| main-9 | Id | `http.post` `/cell`, `storeAs` `empId` | terminal 2 | F3 |
| main-10 | Department | `http.post` `/cell`, `storeAs` `dept` | terminal 2 | F3 |
| main-11 | Company email | `shell.run`, `storeAs` `empEmail` | terminal 2 | F9 |
| main-12 | Temporary password | covered by onboard-7 and append-5 | browser 3, terminal 4 | F9. Never an output |
| main-13 | Log who is looked at | `shell.run` | terminal 2 | F10. Before the folder check, as in the source |
| main-14 | Only without a folder | `shell.run`, `storeAs` `state`; `when` on segments 3 and 4 | terminal 2 | Conditions below |
| main-16 | Employee folder | covered by main-14, same command | terminal 2 | F9 |
| main-17 | Subfolder Documents | covered by main-14, same command | terminal 2 | F9 |
| main-18 | Subfolder Payroll | covered by main-14, same command | terminal 2 | F9 |
| main-19 | Register in the portal | Segment 3; the address is `shell.run`, `storeAs` `portal`, in segment 1 | terminal 1, browser 3 | F9. No sub-flow in NeeliRPA; used once |
| main-20 | Values of the report row | covered by append-5 | terminal 4 | F11 |
| main-21 | Add to the report | covered by append-5 | terminal 4 | Used once |
| main-22 | Log the finished employee | `shell.run` | terminal 4 | F10 |
| main-24 | Log a skipped employee | `if` `${state.value}` `equals` `exists`, `shell.run` | terminal 2 | F10 |
| main-25 | Log the end | `shell.run` | terminal 5 | F10 |
| **OnboardEmployee** | | | | |
| onboard-2 | Open the form | `navigate` `${param.portal.value}` | browser 3 | See "File address" below |
| onboard-3 | Type the name | `fill`, `css` `#empName` | browser 3 | `gap` G3 for an empty value |
| onboard-4 | Type the id | `fill`, `css` `#empId` | browser 3 | `gap` G3 |
| onboard-5 | Choose the department | `select`, `css` `#dept` | browser 3 | Matches the option's value or its visible text. `gap` G3 |
| onboard-6 | Type the email | `fill`, `css` `#empEmail` | browser 3 | |
| onboard-7 | Type the password | `fill`, `css` `#empPassword`, **without `storeAs`** | browser 3 | See "Password" below |
| onboard-8 | Tick Laptop | `check`, `label` `Laptop` | browser 3 | Sets the box; the source clicks it, which would clear a ticked one |
| onboard-9 | Tick Access Card | `check`, `label` `Access Card` | browser 3 | As above |
| onboard-10 | Submit | `click`, `role` `button`, `name` `Submit Onboarding` | browser 3 | |
| onboard-11 | Read the message | `wait`, then `getText`, `css` `#confirmPanel`, `storeAs` `confirm` | browser 3 | The panel is hidden until the submit |
| onboard-12 | Log the message | `shell.run` | terminal 4 | F10. A browser segment has no way to log a text |
| onboard-13 | Hand the message back | covered by the output `confirm` | browser 3 | Read as `${param.confirm.value}` |
| onboard-14 | Close the page | covered: the browser closes at the end of the segment | browser 3 | Also after an error |
| **AppendChecklist** | | | | |
| append-2 | Columns of the report | covered by append-5 | terminal 4 | Values are written by column name |
| append-3 | Empty table like the report | covered by append-5 | terminal 4 | F11 |
| append-4 | Values under their columns | covered by append-5 | terminal 4 | F11 |
| append-5 | Add the row | `http.post` `/append` | terminal 4 | `gap` G1 |

The V document has no step without an id and no `elseIf`.

### Conditions

| V step | Left | Operator | Right | Boundary |
|---|---|---|---|---|
| main-14 | Folder `Data/Onboarded/<id>_<name>` | not `[IO.Directory]::Exists` | | Only a folder counts, not a file of that name. Windows ignores letter case in the name |
| main-14, for the rest of the pass | `${param.state.value}` | `equals` | `new` | The state is stored before the folders are used, so it stays `new` for the whole pass although the folder now exists |
| End of the loop (main-6) | `${param.state.value}` | `equals` | `none` | Set when the row number is `gt` the last row. A sheet with only headers ends in pass 1 |

### Edge

The runtime starts a separate browser with an empty profile for each segment. It does not attach to an open Edge,
which is what the ending of Edge guards against (question q12). So main-4 is not needed, and leaving
it out does not close the windows of a person working there.

- To use Edge itself, set `BROWSER_CHANNEL` to `msedge` on the worker. A script cannot choose it; the default is
  the Chromium that comes with the runtime (`BrowserHostOptions.cs`, `Channel`).
- If Edge must be ended all the same: `Stop-Process -Name msedge -Force -ErrorAction SilentlyContinue` in segment 1.
  With a process name that does not run, the command ended with exit code 0.

### File address

What the code says about `file:///`; whether the page opens is tested separately.

- Nothing refuses it. A `url` that is written out must be an absolute address of any kind
  (`browser-runtime/src/TractoRuntime.Browser.Host/StepTranslator.cs:224-226`); one with `${...}` is not checked. The
  validator of the skill accepts any `scheme://`.
- `navigate` passes the address to the browser unchanged (`TractoRuntime.Browser/Actions/ActionExecutor.cs:168`).
- A check of allowed origins exists in the library (`Network/OriginPolicyEnforcer.cs`), but the host does
  not use it.
- The browser is started with only `Headless` and `Channel`, without any launch argument
  (`Context/PlaywrightBrowserFactory.cs:17-23`).

### Password

- The prefix goes into a group variable that points to a secret, `TEMP_PASSWORD_PREFIX`. `fill` gets
  `${env:GP<number>_TEMP_PASSWORD_PREFIX}${param.empId.value}`.
- As a secret it is replaced by dots in logs and errors. Values under four characters are not
  masked (`RunSecrets.cs:160`); this prefix has exactly four.
- `fill` does not log its value but gives back what the field holds (`ActionExecutor.cs:398`), so `storeAs` on
  that step would make the password an output.
- Terminal commands are logged with their values filled in (`TerminalRunEngine.cs:280`), and so is their output.
  The password therefore goes into the `http.post` body of append-5, of which only the address is logged.
- No step may store rows of the report: they hold earlier passwords, and the step would fail with
  `CREDENTIAL_IN_OUTPUT`.
- The report itself still holds the password in clear text, as in the source (question q4).

## 3. Gaps

| No. | Gap | Way around it | Story |
|---|---|---|---|
| G1 | No call named "add a row" | **Works today for `.xlsx`:** `POST /update` with the row number after the last one; evidence in the [expense mapping](../expense-approval/mapping.md), G2. The command that finds the last row must print only the number | VN5, but VN4 does not have to wait for it |
| G2 | No log action, and none at all in a browser segment | `shell.run` prints the line. Every segment of every pass is a run with its own log, so the limit of 20 passes does not matter here | No story |
| G3 | `fill` and `select` refuse an empty value. It is found only when the step runs (`BrowserRunEngine.cs:316`, `StepTranslator.cs:231`, `:235`), and the run ends in the state `Unknown` instead of `Failed` | `if` `${param.empName.value}` `notEmpty` around the step. The page opens fresh, so a skipped field is empty | No story. Needed for the source's behaviour with an empty name or id |
| G4 | Sheet text can end a here-string and run as a command | The check in segment 1 (F8) | VN8 |
| G5 | The wait for an element is a setting of the worker, 15 s (`LOCATOR_WAIT_MS`), where the source waits 30 s | `wait` and `exists` with a time of their own; the page is local, so 15 s is enough | None needed |

Nothing here needs a redesign.

## 4. What the script needs and V does not say

| Need | State in V |
|---|---|
| `root`: the folder with `Data`, `Reports` and `portal` | Open question q10 |
| Group number for `TEMP_PASSWORD_PREFIX` | Belongs to NeeliRPA. The prefix itself stands in a formula of V in clear text |
| Address of sheet-service (`sheetService`) | Belongs to NeeliRPA |
| Visible or headless browser, and which one | V says Edge and a visible window; NeeliRPA needs neither for this page |
| Where the portal page lies | V disagrees with itself: `files` and the formula say the working directory, `applications` says `{project}` |
| Which open questions stop the work | None of the twelve has `blocks`, so the rule "ask what is open and blocks" would ask nothing |
| What happens with an empty department | Said to be unknown (q7). Here the field is left alone; the page refuses the form when its first choice is empty, which V does not say |

The terminal worker, the browser worker and sheet-service must run on the same PC, because all of them use the
files under `root`. The report and the employee workbook must be closed in Excel.

An employee whose run stops after the folder was made is skipped by the next run, as in the source (question
q3). The page's answer is stored and not checked, as in the source (question q1).
