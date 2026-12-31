# From an error to its correction

Created: 2026-12-31 | Last updated: 2026-12-31

Commands are those of `scripts/power-platform.js` and `scripts/build-solution.js`. `<folder>` is `<bot-id>-solution`.

| Mark | Meaning |
|---|---|
| `verified` | The error was met in Power Platform, and the cause and correction were seen to be right |
| `not run` | From the page linked in the row or below the table, or drawn from how the scripts work; not met |

## The loop

1. **Read the error.** `result <folder> <key>` gives code, message, the failed action and its V steps. For an import, `push`
   prints the text of `pac`. Read the first error; later ones often follow from it.
2. **Is it one that only the developer can solve?** See the next section. Then stop and ask; do not run again.
3. **Find the cause.** Open the action in `flows/` and the V step it builds. Compare the values in the log with what V says.
   Say the cause in one sentence. Without a cause, look for more facts first: do not change something to see what happens.
4. **Change one thing**, in `solution.json` or `flows/`. Never in `src/`, which is written again by every build.
5. **Build** with the next version: `build-solution.js <folder> --version 1.0.0.<n+1>`.
6. **Check:** `check-solution.js`. A correction may not remove a V step or skip an error to make the run pass.
7. **Put the test data back** to its first state. A failed run may have written half of it.
8. **Push**, and read what `push` says about other flows: they have to be unchanged.
9. **Run and read the result.**
10. **Compare with V:** outputs, rows, files, mails, and what a second run does.
11. **Write it down** in the report: version, error, cause, change, result.

**A run that ends as "Succeeded" with a wrong result is a failure.** It goes through the same loop, with the difference
between the expected and the real result as the error. Look then for: a handled error that hides a failure, a
condition the wrong way round, a loop that never ran, only the first 256 rows read, a date or number read in
another culture, and lists counted from 0 or 1.

### When to stop and ask

- After **five corrections** for one flow without the expected result.
- When the **same error comes twice** after a correction: the cause was not the right one.
- When `push` says that something that was there before has changed. Push nothing more.
- When the correction would change what the bot does, or needs a value V does not have.
- When a run has sent, booked or deleted something it should not have.

Then say: what was tried, what each run showed, the most likely cause, and what is needed. Offer choices.

### Repeating without a change

Only when the cause lies outside and passes by itself: a timeout or a lost connection, "too many requests" (429), a
server error (5xx), a workbook that is locked for some minutes. Wait, put the data back, and repeat once. Never
repeat a run that sends or submits before it is known how far it came.

## Only the developer can solve these

Not retried. Say what is needed and where, and wait for "continue".

| Error | What it is | What the developer does | Mark |
|---|---|---|---|
| `power-platform.js` says the sign-in is missing or has expired; `AADSTS...` | The sign-in of `pac` | Signs in in the browser that `signin --environment <url>` opens. When `AADSTS` comes again, the organisation's rules block it: its administrator | not run |
| `InvalidConnection`, `ConnectionAuthorizationFailed`, `ConnectionNotFound`, `Unauthorized`, 401 | A connection is missing, expired, or its password changed | Portal > Connections > **Fix connection**, or makes a new one and selects it in the connection reference | not run |
| `ConnectionNotConfigured`, or the flow is off after the import | A connection reference has no connection, or one the importer may not use | Solution > Connection references > selects a connection, then turns the flow on | not run |
| Consent is asked for, or was withdrawn by an administrator | The organisation has to allow the application | Gives consent, or asks the administrator | not run |
| `Forbidden`, 403, missing privilege | The account may not open the site, mailbox or table, or its role in the environment is too small | Asks the owner of the resource or the administrator | not run |
| Flow is suspended; "disabled by your organization"; connectors may not be used together | A data policy (DLP) of the organisation | Asks the administrator. Do not work around it: another connector is a new choice, to be agreed | not run |
| `DirectApiAuthorizationRequired`, or a premium connector or action is refused | Licence | Gets the licence, or chooses a way without premium | not run |
| `FlowRunQuotaExceeded` | Daily number of actions of the licence is used up | Waits a day or gets a larger licence. Fewer actions per row is a correction in the flow | not run |
| `NoListenerConnected`, `ConnectionNotEstablished`, `MachineNotFound`, `UIFlowAgentNotAvailable` | The PC is off, offline or no longer registered | Starts the PC, opens the machine-runtime application and checks the registration | not run |
| `NoCandidateMachine` | No machine was free until the queue time ran out | Frees or adds a machine | not run |
| `AttendedUserSessionNotActive`, `AttendedUserNotLoggedIn` | Attended run, but nobody is signed in, or the screen is locked | Signs in with the user of the connection and leaves the screen unlocked | not run |
| `SessionExistsForTheUserWhenUnattended` | Unattended run, but that user is signed in | Signs out | not run |
| `WindowsIdentityIncorrect`, `SessionCreationInvalidCredentials` | The Windows login in the desktop flow connection is wrong | Corrects the connection | not run |
| A cloud flow cannot start a desktop flow on this PC | Windows Home cannot be registered as a machine | Uses another PC, or starts the desktop flow by hand | not run |

Sources: [cloud flow error codes](https://learn.microsoft.com/en-us/power-automate/error-reference),
[desktop flow error codes](https://learn.microsoft.com/en-us/troubleshoot/power-platform/power-automate/desktop-flows/troubleshoot-errors-running-attended-or-unattended-desktop-flows),
[data policies and triggers](https://learn.microsoft.com/en-us/troubleshoot/power-platform/power-automate/flow-run-issues/triggers-troubleshoot)

## At pack and import

| Error or sign | Cause | Correction | Mark |
|---|---|---|---|
| `pac` prints "Error: ..." but its exit code is 0 | The start program of `pac` hides the exit code | `power-platform.js` starts the real program and reads the text as well. In own commands, look for "Error:" | verified |
| `pac` is not found in Git Bash | It is a `.cmd` file | Use `power-platform.js`, or PowerShell | verified |
| "The packed zip was not imported" | The zip holds a flow or component that is not in `solution.json`, or `src/` is older than `solution.json` | Build again. When it stays, correct `solution.json`; never add a foreign id to it | not run |
| "was not made by this conversion" | A solution, flow, connection reference or variable with this name or id is there already | Another `uniqueName` or key. The existing one is left alone | not run |
| "Something changed since prepare" | Someone else worked in the environment, or an import touched more than it should | Tell the developer what changed. `prepare` again only when it is explained | not run |
| "Import failed due to missing dependencies" | The solution refers to something that is neither in it nor in the environment | Add it to `solution.json`, or remove the reference ([source](https://learn.microsoft.com/en-us/troubleshoot/power-platform/dataverse/working-with-solutions/missing-dependency-on-solution-import)) | not run |
| A changed flow is still the old one after the import | Existing flows are replaced only with `--force-overwrite` | `push` sets it. Check that the version was raised and the build ran after the change | not run |
| An output of a desktop flow is missing | It has to be in the script header and in the metadata | Declare it in `outputs` of `solution.json`, not in the `.robin` file; the build writes both | not run |
| A flow the developer created is not found by `adopt` | It was saved, but not published; or the name differs | Publish it in the designer. Compare the name letter by letter | verified (not published) |
| Desktop flow is there but cannot be opened or run | One of its binary files is missing | Build again and compare `requiredBinaries` with the folders in `src/desktopflowbinaries` | not run |

## When a cloud flow is turned on

| Error or sign | Cause | Correction | Mark |
|---|---|---|---|
| Flow is off (`Draft`) after the first import | A connection reference has no connection | Developer, see above. An update keeps the state, so a flow that was off stays off ([source](https://learn.microsoft.com/en-us/power-automate/import-flow-solution)) | not run |
| `InvalidTemplate` | Mistake in an expression: brackets, quotes, unknown action name, wrong number of arguments. Names use `_` for spaces | Correct the expression; compare the name in `outputs('...')` with the key of the action | not run |
| `InvalidTemplate`, parameter is not declared | A parameter is used that the definition does not have | Environment variable: add it to `environmentVariables`. `$connections`, `$authentication`: the build adds them; build again | not run |
| `DuplicateActionName` | Two actions have the same name, also in different scopes | Rename one, and every expression that reads it | not run |
| `MissingRequiredProperty`, `FlowCheckerError` | A required field is empty, or an environment variable has no value | Fill the field; ask for the value | not run |
| `WorkflowRunActionInputsInvalidProperty` | `authentication` stands in the inputs of an action | Remove it; Power Automate adds it | not run |
| `InvokerConnectionOverrideFailed` | The connection is set to be that of the caller | Connection references get `"runtimeSource": "embedded"` from the build; build again | not run |
| Child flow cannot be called | It is off, not in a solution, or has no response action | Turn on the child before the parent; end it with a response | not run |
| Flow runs at once after the import | A schedule without a start time starts when the flow is turned on | Set `startTime` when that is not wanted | verified |

Sources: [cloud flow error codes](https://learn.microsoft.com/en-us/power-automate/error-reference),
[error list of Microsoft's plugin](https://github.com/microsoft/power-platform-skills/blob/main/plugins/power-automate/references/error-troubleshooting.md)

## While a cloud flow runs

| Error or sign | Cause | Correction | Mark |
|---|---|---|---|
| Only "An action failed" and no action name | The table of runs does not hold the error of an action | Let the flow report it: a scope around the steps, `result()` of it filtered on `Failed`, name and message to `Terminate`. Until then the developer reads the run history | verified |
| No run is shown | A run appears about 5 minutes after it ends; or the trigger did not start | `result ... --wait 300`. Then check that the flow is on, and the trigger with its conditions | verified (the delay) |
| `ExpressionEvaluationFailed` | A value is empty or of another type than expected | Look at the real value. Use `?['field']`, `coalesce`, `empty`; do not hide a value that V requires | not run |
| `ContentConversionFailed` | Text where a number, date or list is expected | Convert with the culture of the data, see [formulas.md](formulas.md) | not run |
| `ActionFailed` | A frame around the real error of a service or child flow | Read the output of the failed action | not run |
| `BadRequest`, 400 | A field has the wrong name, type or length, or a sign that is not allowed | Compare the inputs of the action with the page of the connector | not run |
| `NotFound`, 404 | File, folder, table, list or column is not there, or is written differently | Check path and name with the developer. In Excel the data has to be a **table** | not run |
| Workbook is locked | Excel Online keeps a file up to 6 minutes, or someone has it open | Close it, wait and repeat once; one pass at a time in the loop | not run |
| Rows are missing, 256 at most | Paging is off | Switch on paging with a limit above the expected number | not run |
| Too many requests, 429 | Limit of the connector | One pass at a time, fewer calls, a retry policy with growing waits | not run |
| `ActionTimedOut`, `OperationTimedOut` | The service is slow, or a person did not answer | Longer timeout, or a branch for "timed out" | not run |
| `WorkflowRunActionRepetitionQuotaExceeded` | Too many passes of a loop | Filter first; `Select` and `Query` in place of a loop; batches | not run |
| Mail or row comes twice | A retry after a lost answer, or two copies of the flow are on | Retry policy `none` on what sends or adds; look for the second copy | not run |
| Run "Succeeded", but a step failed | The error branch handled it, so the run counts as good | End the error branch with `Terminate`, when the source bot ends as failed | not run |
| `Terminate` is refused | It stands inside a loop | Set a flag in the loop, and `Terminate` after it | not run |

Sources: [cloud flow error codes](https://learn.microsoft.com/en-us/power-automate/error-reference),
[Excel Online (Business)](https://learn.microsoft.com/en-us/connectors/excelonlinebusiness/)

## While a desktop flow runs

| Error or sign | Cause | Correction | Mark |
|---|---|---|---|
| No run folder after `run` | The dialog was not confirmed; another desktop flow is running, and then the call does nothing; the application is not signed in, or with another account | Ask the developer what the screen shows ([source](https://learn.microsoft.com/en-us/power-automate/desktop-flows/run-desktop-flows-url-shortcuts)) | not run |
| The application shows an advertisement in place of the list of flows | The account has no premium licence for this environment | None needed: the run address works, and **Edit** in the portal opens the designer | verified |
| A local run is not in the environment (`flowsession`) | It was not sent there from an account without a premium licence | `result` reads the log on the PC | verified |
| The flow asks for an input in a dialog | The input was not given to `run` | Give it with `--input`; a sensitive one is typed by the developer | not run |
| `File.FileNotFoundError` | The path is wrong, or an earlier step did not make the file | Compare the path in the log with V. Test with **If file exists** where V expects that it may be missing | verified |
| Folder does not exist, access is denied | Path of another PC, a network drive that is not connected, missing rights | Path as an input or environment variable; rights: the developer | not run |
| "failed to get window" | The window is not open, has another title, or belongs to a program that runs as administrator | Wait for the window; loosen the title in the selector; run both programs with the same rights | not run |
| "failed to get UI element", `UIAutomation.ActionFailedError` | The element is not on the screen, or its selector changed | Wait for the element. Capture it again in the designer; remove changing parts such as numbers from the selector ([source](https://learn.microsoft.com/en-us/troubleshoot/power-platform/power-automate/desktop-flows/ui-automation/failed-get-ui-element)) | not run |
| "Element with selector '...' not found", `WebAutomation.ElementNotFoundError` | The page has not finished loading, the element is in another tab or frame, or its selector changes | Wait for page content. Selector on fixed parts: `^=`, `:contains("...")` ([source](https://learn.microsoft.com/en-us/troubleshoot/power-platform/power-automate/desktop-flows/browser-automation/web-automation-action-fails-runtime)) | not run |
| The browser cannot be controlled | The browser extension is missing or turned off, or the browser still runs in the background | Developer installs the extension; close the browser completely | not run |
| Excel cannot be started, or the workbook is read-only | Excel is not installed; a run that failed left Excel open; the file is in a synced folder | Close Excel in the clean-up part of the flow; work on a local copy | not run |
| Outlook action fails | The actions need the classic Outlook | Connector, or the **Email** actions | not run |
| Index is out of range, or the wrong row is read | Lists count from 0 (from 1 with Power Fx) | Correct the index; check the number of rows first | not run |
| Variable does not exist | It is set only in a branch that did not run | Set it at the start of the flow | not run |
| Script action succeeds, but nothing happened | The error of a script does not stop the flow | Read its error output and exit code, and throw an error from them | not run |
| Text with `%` is wrong | `%` starts an expression | Write `%%` | not run |
| `UnsupportedRpaScriptSchemaVersion`, or an action is not known | The flow is newer than the application | Developer updates Power Automate Desktop | not run |
| The run goes on after an error and ends well | `ON ERROR` or an error block handled it | `result` lists such actions. End with an error when the source does | not run |
| Clicks go to the wrong place | Someone used the PC, or the screen has another size | Repeat with nobody at the PC; elements in place of positions | not run |

Flows from this skill keep no picture of the screen after an error. A flow without that flag does: it can show private data, so do not copy it
into the report or the repository.

`result` finds the V steps from the comment above the action. When the same action stands several times in a
subflow and the number does not decide, it lists all candidates; compare the values in the log.

## When the import way fails

1. `manual <folder>` lists the flows the developer creates, each with one simple action, **saved and published**.
2. `adopt <folder> <key>` finds each one by its exact name and takes over its id. Then build and push again.
3. When the filled flow is still refused, the developer pastes the text of `flows/<key>.robin` into the designer. One
   action the designer does not know cancels the whole paste: paste smaller blocks to find it. UI elements do not
   come with the text; the developer captures them.
