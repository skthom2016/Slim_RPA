# Expense Approval: V to NeeliRPA

Created: 2026-12-31 | Last updated: 2026-12-31

Source: `demo/uipath-to-v/expense-approval/expense-approval.v.json`. It holds today's behaviour of the bot;
none of its eight questions is answered. The formulas are in [formulas.md](../formulas.md) (F and the
section number below). Code references are relative to `tracto/`.

The script differs from this mapping in two places: report rows are added with `POST /append`, and mail is
sent with `POST /mail/send` of `integration-service`. They replace the ways shown below.

## 1. Plan

**One terminal segment with one step loop.**

| Part | Content |
|---|---|
| Before the loop | Log the start; read the ids in the report; check the claims and find their last row |
| `while`, `onError` `stop` | One claim per pass. `row` = pass number + 1; `break` when `${row.value}` `gt` `${last.value}` |
| After the loop | Log the end |

- **Why a step loop:** reading, deciding, mailing and writing can all be done by `shell.run` and `http.post`. No
  screen or browser is involved.
- **Why `onError` `stop`:** in the source the first error ends the run, and claims already in the report
  stay there. Going on with the next claim would be an agreed change.

| Rejected | Reason |
|---|---|
| Segment loop | It exists for work that needs several runtimes. Each segment is a run of its own and costs about a second (`docs/loop-design.md`, "Two kinds of loop"), with nothing gained here |
| One child job per claim | `/process/start` needs a status column in the claims workbook and writes to it (`sheet-service/README.md`). Finished claims are known from the report, not from the claims |
| `/row/next` for the rows | Also needs a status column. sheet-service cannot add one: it refuses to write to the header row (`sheet-service/internal/sheet/xlsx.go:116`) |
| The whole bot in one PowerShell command | Fewest steps and fastest, but no V step can be found again in the script, and a command holds about 11,000 characters |

A step loop stays inside its one segment. Values from before the loop stay readable in it, and values stored in a
pass are removed at the start of the next (`shared/flow/ControlFlow.cs:382`), which replaces the resets in
main-20 to main-22. Only `storeAs` outputs cross to another segment, as `${param.<name>.<field>}`; this
script has no other segment.

**Duration.** A claim takes 5 to 7 PowerShell steps of 0.6 to 0.9 s each. A terminal run is stopped after one
hour (`TerminalHostOptions.cs:22`, `RunTimeoutMs`), so one run handles roughly 600 claims that are not in the
report yet. Skipped claims cost one PowerShell step for their log line.

## 2. Steps

"covered" means that the step has no step of its own in the script, and another one does its work. All steps are in
the terminal runtime.

| V step | Intent | NeeliRPA | Note |
|---|---|---|---|
| **Main** | | | |
| main-2 | Folder of all files | Job parameter `root` | F2. Covered; full path |
| main-3 | Log the start | `shell.run` | F10; `gap` G3 |
| main-4 | Read all claims | `shell.run`: `/batch`, check, last row, `storeAs` `last` | F7, F8. Cells are read per pass with `/cell` |
| main-5 | Does the report exist? | `if`/`else` inside the command of main-6: `[IO.File]::Exists` | Same call as in the source. sheet-service and the worker must see the same disk |
| main-6 | Load the report | `shell.run`: `/batch`, `storeAs` `settled` | F7. Once, before the loop |
| main-7 | No report: every claim is new | covered by main-6: prints `\|` | F1 |
| main-8 | For each claim | `while` ... `endwhile`, `shell.run` (`cmd`, `set /a`), `break` | F8 |
| main-10 | Claim id | `http.post` `/cell`, `storeAs` `claimId` | F3 |
| main-11 | Is it in the report? | covered by the condition of main-12 | F7 |
| main-12 | Only claims not in the report | `if` ... `else` ... `endif` | Conditions below |
| main-14 | Employee name | `http.post` `/cell`, `storeAs` `empName` | F3 |
| main-15 | Employee address | `http.post` `/cell`, `storeAs` `empEmail` | F3 |
| main-16 | Approver address | `http.post` `/cell`, `storeAs` `mgrEmail` | F3 |
| main-17 | Amount as a number | `http.post` `/cell`, then `shell.run` `storeAs` `amount`, `shell.run` `storeAs` `amountText` | F4, F5. An empty or wrong amount fails the step and ends the run, as in the source |
| main-18 | Category | `http.post` `/cell`, `storeAs` `category` | F3 |
| main-19 | Cost centre | covered by main-23 | F6 |
| main-20 | Status Pending | covered by main-25, main-40, main-44, main-47 | Every branch sets a status |
| main-21 | Decided by Policy | `shell.run` (`cmd`, `echo Policy`), `storeAs` `decisionBy` | |
| main-22 | No person needed | covered by main-33 | F4 |
| main-23 | Reason of an automatic approval | `shell.run`, `storeAs` `reason` | F6 |
| main-24 | Route by amount | `if` ... `elseif` ... `else` ... `endif` | Conditions below |
| main-25 | Approve a small claim | `shell.run` (`cmd`, `echo Approved`), `storeAs` `status` | |
| (no id) `elseIf` of main-24 | Above 1000 and up to 5000: manager | `elseif` | Conditions below |
| main-28 | Decided by the manager | `shell.run` (`cmd`, `echo Manager`), `storeAs` `decisionBy` | |
| main-29 | Manager's approval needed | covered by main-33 | F4 |
| main-31 | Decided by the director | `shell.run` (`cmd`, `echo Director`), `storeAs` `decisionBy` | |
| main-32 | Director's approval needed | covered by main-33 | F4 |
| main-33 | Ask the approver when needed | `if` ... `endif` | Conditions below |
| main-35 | Ask the approver by mail | `shell.run`, the mail step of sendmail-2 | F9. `gap` G1 |
| main-36 | Read the decisions | covered by main-37: `/batch` in its command | After the mail, as in the source |
| main-37 | Find the decision | `shell.run`, `storeAs` `decisionVal` | F7 |
| main-38 | Act on the decision | `if` ... `elseif` ... `else` ... `endif` | Conditions below |
| main-40 | Approved | `shell.run` (`cmd`, `echo Approved`), `storeAs` `status` | |
| main-41 | Reason: who approved | `shell.run` (`cmd`), `storeAs` `reason` | F9 |
| (no id) `elseIf` of main-38 | The approver said no | `elseif` | Conditions below |
| main-44 | Rejected | `shell.run` (`cmd`, `echo Rejected`), `storeAs` `status` | |
| main-45 | Reason: who rejected | `shell.run` (`cmd`), `storeAs` `reason` | F9 |
| main-47 | Still pending | `shell.run` (`cmd`), `storeAs` `status` | F9 |
| main-48 | Close only a final claim | `if` ... `endif` | Conditions below |
| main-50 | Mail the employee | `shell.run`, the mail step of sendmail-2 | F9. `gap` G1 |
| main-51 | Values of the report row | covered by appendreport-5 | F11 |
| main-52 | Add the claim to the report | covered by appendreport-5 | No sub-flow in NeeliRPA; used once |
| main-53 | Log the outcome | `shell.run` | F10; `gap` G3 |
| main-55 | Log a skipped claim | `shell.run` | F10; `gap` G3 |
| main-56 | Log the end | `shell.run` | F10; `gap` G3 |
| **SendMail** | | | |
| sendmail-2 | Send one message | `shell.run` with SMTP; written twice, for main-35 and main-50 | `gap` G1. The mail step below |
| **AppendReport** | | | |
| appendreport-2 | Columns of the report | covered by appendreport-5 | Values are written by column name |
| appendreport-3 | Empty table like the report | covered by appendreport-5 | F11 |
| appendreport-4 | Values under their columns | covered by appendreport-5 | F11 |
| appendreport-5 | Add the row | `http.post` `/append` | `gap` G2 |

### Conditions

| V step | Left | Operator | Right | Boundary |
|---|---|---|---|---|
| main-5 | The report file | exists | | A missing report is not an error |
| main-12 | `${settled.value}` | `contains`, with its two branches swapped: found = main-55, `else` = the claim | `\|${claimId.value}\|` | Letter case counts. There is no `notContains`; swapping the branches avoids it |
| main-24 | `${amount.value}` | `lte` | `1000` | Exactly 1000 is approved; 1000.01 is not. Zero and negative amounts are approved |
| `elseIf` of main-24 | `${amount.value}` | `lte` | `5000` | Exactly 5000 goes to the manager; 5000.01 to the director |
| main-33 | `${decisionBy.value}` | `notEquals` | `Policy` | Same as `needsMgr` |
| main-38 | `${decisionVal.value}` | `equals` | `APPROVED` | Letter case counts; the value is already in capitals and trimmed |
| `elseIf` of main-38 | `${decisionVal.value}` | `equals` | `REJECTED` | Everything else, empty and `NO_DECISION` included, is pending |
| main-48 | `${status.value}` twice, `match` `any` | `equals` | `Approved`, `Rejected` | `Pending ...` does not match |

`lte` compares decimals (`ControlFlow.cs:559`), so 1000 is not affected by rounding.

### The mail step

```powershell
$to = @'
${mgrEmail.value}
'@
$m = New-Object Net.Mail.MailMessage
$m.From = ${env:GP<number>_MAIL_FROM}
$m.To.Add($to)
$m.Subject = @'
Approval request: ${decisionBy.value} - Claim ${claimId.value} (${amountText.value})
'@
$m.Body = @'
Approval needed for claim ${claimId.value} - ${empName.value} - Amount: ${amountText.value} - Category: ${category.value}.
'@
$m.SubjectEncoding = $m.BodyEncoding = [Text.Encoding]::UTF8
$c = New-Object Net.Mail.SmtpClient ${env:GP<number>_SMTP_HOST}, ([int]${env:GP<number>_SMTP_PORT})
if (${env:GP<number>_SMTP_USER}) { $c.EnableSsl = $true; $c.Credentials = New-Object Net.NetworkCredential ${env:GP<number>_SMTP_USER}, ${env:GP<number>_SMTP_PASSWORD} }
try { $c.Send($m) } catch { throw $_.Exception.GetBaseException().Message } finally { $m.Dispose(); $c.Dispose() }
'sent'
```

Run in Windows PowerShell 5.1 with made-up values:

| Case | Result |
|---|---|
| Message written to a folder instead of a server | `sent`; receiver, subject and a body with `ë` were right in the file |
| Nothing listens on the port | Exit code 1, `No connection could be made because the target machine actively refused it`. Without `GetBaseException` the error says only `Failure sending mail.` |
| Empty address, or `no address` | Exit code 1, so the run ends |

Sending through a real server with a login has not been run. `SmtpClient` starts TLS on an open connection
(port 587); it cannot use port 465.

## 3. Gaps

| No. | Gap | Way around it | Story |
|---|---|---|---|
| G1 | No mail action | The mail step above. A Gmail account needs an app password for SMTP; the connection of the source cannot be used | D1, VN3 |
| G2 | No call named "add a row" | **Works today for `.xlsx`:** `POST /update` with the row number after the last one. A command reads the last row (F8) and `http.post` writes the values. `/append` stays the better answer: one call, and no other writer can take the row in between | VN5, but VN3 does not have to wait for it |
| G3 | No log action. The text of a step's `description` is not filled in, and from pass 21 on only one line per pass is logged | A PowerShell step that prints the line and adds it to a log file | No story. A log action would have to come in all three runtimes |
| G4 | A terminal step gives back one value, not several | One step per value | No story. Reading a JSON object from the output into fields, as `http.post` does with a reply, would let one step give the amount and its text |
| G5 | Sheet text can end a here-string and run as a command | The check before the loop (F8) | VN8: the terminal skill calls the here-string safe for any text |
| G6 | A cell is read as displayed | Check the number format of the Amount column | No story |

Nothing here needs a redesign.

**Evidence for G2.** `Write` in `xlsx.go:88-128` checks only that the row lies below the header. A temporary Go test
on made-up workbooks wrote row 7 below a last row 6, and row 2 of a sheet with only headers; both were read
back. An unknown column gave an error and wrote nothing. The code for Google Sheets and SharePoint has the
same check only (`gsheet.go:118`, `graph.go:220`); neither was run.

**Simpler than SMTP in PowerShell:** nothing found. `http.post` to a mail service would need no command, but the
step has no parameter for headers and so no way to sign in (`shared/http/HttpStep.cs:103-104`).

## 4. What the script needs and V does not say

| Need | State in V |
|---|---|
| `root`: the folder with `Data` and `Reports` | Open question q7 |
| `culture`: how amounts are read and written | A requirement and an observation say that it matters; no question asks which. `3,500.00` in an intent fits `en-US` |
| Mail server, port, sender address, login | q8 asks for the account only |
| Group number for `MAIL_FROM`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` | Belongs to NeeliRPA, not to V |
| Address of sheet-service (`sheetService`) and a log file (`logFile`) | Belongs to NeeliRPA |
| Which open questions stop the work | None of the eight has `blocks`, so the rule "ask what is open and blocks" would ask nothing, not even q7 and q8 |
| Number format of the Amount column | V says "partly text and partly number cells", not how they are displayed |

All three workbooks must be closed in Excel while the script runs. A failed write is reported as `502`, not
as the `409` that `sheet-service/README.md` names: nothing in the service returns the error behind
`409` (`sheet.go:20`, `api.go:331-334`).

The mail to the employee goes out before the report row is written, as in the source. If the row cannot be
written, the next run sends the mail again.
