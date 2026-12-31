# Expense Approval: V to Power Platform

Created: 2026-12-31 | Last updated: 2026-12-31

Source: `tracto/demo/v-to-neelirpa/expense-approval/expense-approval.v.json`, version 1.0.10 of the bot. The
mapping describes today's behaviour. Five blocking questions of V are open (section 6); an answer can change the
steps named there. Test data and expected results: [expected.md](expected.md). Nothing here has been run in
Power Platform.

## 1. Shape

**One cloud flow, started by hand, with standard connectors only.**

| Part | Content |
|---|---|
| Trigger | **Manually trigger a flow**. V names no trigger |
| Before the loop | Variables; log the start; read the claims; look for the report; read the ids in it |
| **Apply to each**, one claim at a time | A stop check, then one scope with all steps of the claim |
| After the loop | **Terminate** as failed when a claim failed; otherwise log the end |

Reasons:

- No step needs a screen, a browser or a local program (`run.needsDesktop` is false). The work is workbooks, mail and
  decisions.
- The test PC has Windows Home, so a cloud flow cannot start a desktop flow on it. With one cloud flow no PC is needed.
- One flow uses one of the 750 runs a month for each run of the bot. The sub-flows SendMail and AppendReport
  become actions in place, not child flows.

**Runner-up: one desktop flow, run by hand in Power Automate for desktop.** It reads ranges, so the workbooks need no
Excel tables, and it writes without the delays of Excel Online. It was not chosen because it needs Excel and a
signed-in person on the PC, and on Windows Home no schedule from the cloud can be added later (q6). It is the way
to go if the test account has no OneDrive for Business or SharePoint.

| Also rejected | Reason |
|---|---|
| Cloud flow plus desktop flow | Not possible with Windows Home, and nothing needs the PC |
| **Approvals** instead of mail and the decisions workbook | Changes the process: V does not wait for an answer. It would be an agreed change (q3) |
| Dataverse or a SharePoint list instead of the workbooks | People enter decisions in the workbook; also an agreed change |
| Office Scripts for ranges without a table | Both **Run script** actions are deprecated |

## 2. Differences in the platform that shape the flow

| No. | Fact | Effect on the flow |
|---|---|---|
| P1 | Excel Online row actions need an Excel table | Each workbook gets a table: `tblClaims`, `tblDecisions`, `tblReport` |
| P2 | **List rows present in a table** returns 256 rows unless **Pagination** is on; with the developer plan at most 5,000 | Pagination on, threshold 5000, in all three reads. Without it, claims beyond report row 256 would be handled and mailed again, without an error |
| P3 | **Terminate** cannot stand inside Apply to each | In V the first error ends the run. The variable `stopped` does this: section 4 |
| P4 | A written row can take 30 seconds to be seen | The report is read once, before the loop, as in V. It is never read after a write in the same run |
| P5 | Retries can repeat a mail (504) or a row (timeout) | **Retry policy: None** on both mail actions and on **Add a row into a table** |
| P6 | Mail bodies are HTML | `&`, `<` and `>` of the values are escaped. Several spaces are shown as one |
| P7 | Excel may turn the text `1,000.00` into a number when a row is added (**not confirmed**) | All columns of the report are formatted as text. If that is not enough, see section 7 |
| P8 | Variables are made at the top level only | `status`, `decisionBy`, `reason`, `needsMgr`, `reportedIds`, `stopped`, `stoppedAt` are initialised before the loop and set in it |

Sources: [Excel Online (Business)](https://learn.microsoft.com/en-us/connectors/excelonlinebusiness/),
[Office 365 Outlook](https://learn.microsoft.com/en-us/connectors/office365/),
[Gmail](https://learn.microsoft.com/en-us/connectors/gmail/),
[OneDrive for Business](https://learn.microsoft.com/en-us/connectors/onedriveforbusiness/),
[limits](https://learn.microsoft.com/en-us/power-automate/limits-and-config),
[Terminate](https://learn.microsoft.com/en-us/azure/logic-apps/logic-apps-workflow-actions-triggers),
[expression functions](https://learn.microsoft.com/en-us/azure/logic-apps/expression-functions-reference).

## 3. Steps

Everything is in the cloud flow. State:

| State | Meaning |
|---|---|
| direct | A built-in action or expression does it |
| needs setup | A connection, table, folder or environment variable has to exist first |
| needs redesign | Cannot be built as V describes it |
| cannot be tested here | Can be built, but not run in the test environment |

"covered" means that the step has no action of its own and the named one does its work. `cell('X')` stands for
`trim(string(items('For_each_claim')?['X']))`. "Excel" is the connector Excel Online (Business), "Mail" is Office 365
Outlook or Gmail (D4). `E1` and so on point to the expressions below the table.

| V step | Intent | Component, action | Expression or setting | State |
|---|---|---|---|---|
| **Main** | | | | |
| main-2 | Folder of all files | Environment variable `ExpenseRoot`, read in the paths of the Excel and OneDrive actions | `concat(<ExpenseRoot>, '/Data/Expenses.xlsx')` | needs setup |
| main-3 | Log the start | **Compose**, read in the run history | Fixed text | direct |
| main-4 | Read all claims | Excel: **List rows present in a table**, `tblClaims` | Pagination on | needs setup |
| main-5 | Does the report exist? | OneDrive for Business: **Find files in folder by path**, then **Condition** | Pattern `^ExpenseReport\.xlsx$` in `<ExpenseRoot>/Reports`; `greater(length(body('Find_report')), 0)` | needs setup |
| main-6 | Load the report | Excel: **List rows present in a table**, `tblReport`; **Select**; **Set variable** `reportedIds` | Pagination on. Select, text mode: `trim(string(item()?['Claim ID']))` | needs setup |
| main-7 | No report: every claim is new | **Set variable** `reportedIds` | `json('[]')` | direct |
| main-8 | For each claim, in order | **Apply to each** `For_each_claim`, concurrency 1 | `outputs('Read_claims')?['body/value']`; stop check of section 4 | direct |
| main-10 | Claim id | **Compose** `Claim_id` | `cell('Claim ID')` | direct |
| main-11 | Is it in the report? | **Compose** `Claim_already` | `contains(variables('reportedIds'), outputs('Claim_id'))` | direct |
| main-12 | Only claims not in the report | **Condition** | `Claim_already` is equal to `false` | direct |
| main-14 | Employee name | **Compose** `Emp_name` | `cell('Employee Name')` | direct |
| main-15 | Employee address | **Compose** `Emp_email` | `cell('Employee Email')` | direct |
| main-16 | Approver address | **Compose** `Mgr_email` | `cell('Manager Email')` | direct |
| main-17 | Amount as a number | **Compose** `Amount` and `Amount_text` | E1. An empty or wrong amount fails, as in V | direct |
| main-18 | Category | **Compose** `Category` | `cell('Category')` | direct |
| main-19 | Cost centre | **Compose** `Cost_center` | E2 | direct |
| main-20 | Status Pending | **Set variable** `status` | `Pending` | direct |
| main-21 | Decided by Policy | **Set variable** `decisionBy` | `Policy` | direct |
| main-22 | No person needed | **Set variable** `needsMgr` | `false` | direct |
| main-23 | Reason of an automatic approval | **Set variable** `reason` | `concat('Category: ', outputs('Category'), ' \| Cost center: ', outputs('Cost_center'))` | direct |
| main-24 | Route by amount | **Condition**; its `elseIf` is a second **Condition** in the No branch | `lessOrEquals(outputs('Amount'), 1000)`, then `lessOrEquals(outputs('Amount'), 5000)` | direct |
| main-25 | Approve a small claim | **Set variable** `status` | `Approved` | direct |
| main-28 | Decided by the manager | **Set variable** `decisionBy` | `Manager` | direct |
| main-29 | Manager's approval needed | **Set variable** `needsMgr` | `true` | direct |
| main-31 | Decided by the director | **Set variable** `decisionBy` | `Director` | direct |
| main-32 | Director's approval needed | **Set variable** `needsMgr` | `true` | direct |
| main-33 | Ask the approver when needed | **Condition** | `needsMgr` is equal to `true` | direct |
| main-35 | Ask the approver by mail | Mail: the send action of sendmail-2, first copy | To: E3 with `Mgr_email`. Subject and body: E4 | needs setup |
| main-36 | Read the decisions | Excel: **List rows present in a table**, `tblDecisions`, inside the loop after the mail | Pagination on | needs setup |
| main-37 | Find the decision | **Filter array** `Find_decision`, then **Compose** `Decision_value` | E5 | direct |
| main-38 | Act on the decision | **Condition**; its `elseIf` is a second **Condition** in the No branch | `Decision_value` is equal to `APPROVED`, then `REJECTED` | direct |
| main-40 | Approved | **Set variable** `status` | `Approved` | direct |
| main-41 | Reason: who approved | **Set variable** `reason` | `concat(variables('decisionBy'), ' approved the claim')` | direct |
| main-44 | Rejected | **Set variable** `status` | `Rejected` | direct |
| main-45 | Reason: who rejected | **Set variable** `reason` | `concat(variables('decisionBy'), ' rejected the claim')` | direct |
| main-47 | Still pending | **Set variable** `status` | `concat('Pending ', variables('decisionBy'), ' approval')` | direct |
| main-48 | Close only a final claim | **Condition**, two rows joined by Or | `status` is equal to `Approved`; `status` is equal to `Rejected` | direct |
| main-50 | Mail the employee | Mail: the send action of sendmail-2, second copy | To: E3 with `Emp_email`. Subject and body: E4 | needs setup |
| main-51 | Values of the report row | **Compose** `Report_row` | E6 | direct |
| main-52 | Add the claim to the report | covered by appendreport-5 | Used once, so no child flow | direct |
| main-53 | Log the outcome | **Compose**, read in the run history | `concat('Claim ', outputs('Claim_id'), ' [', outputs('Emp_name'), '] Status: ', variables('status'), ' \| By: ', variables('decisionBy'))` | direct |
| main-55 | Log a skipped claim | **Compose**, read in the run history | `concat('Claim ', outputs('Claim_id'), ' already processed earlier - mails NOT resent.')` | direct |
| main-56 | Log the end | **Compose**, read in the run history | `concat('ExpenseApproval finished. Report: ', <ExpenseRoot>, '/Reports/ExpenseReport.xlsx')` | direct |
| **SendMail** | | | | |
| sendmail-2 | Send one message | Office 365 Outlook: **Send an email (V2)**, or Gmail: **Send email (V2)**. Built twice: main-35 and main-50 | Retry policy None | needs setup |
| **AppendReport** | | | | |
| appendreport-2 | Columns of the report | covered by appendreport-5: the connector reads the table's columns | No second read (P4) | direct |
| appendreport-3 | Empty table like the report | covered by appendreport-5: only the new row is sent | | direct |
| appendreport-4 | Values under their columns | covered by appendreport-5: values go by column name | | direct |
| appendreport-5 | Add the row | Excel: **Add a row into a table**, `tblReport` | Row: `outputs('Report_row')`. Retry policy None | needs setup |

**Count:** 48 steps: 39 direct, 9 needs setup, 0 needs redesign, 0 cannot be tested here.

### Expressions

| No. | For | Expression |
|---|---|---|
| E1 | Amount | `float(string(items('For_each_claim')?['Amount']), 'en-US')`; text: `formatNumber(outputs('Amount'), 'N2', 'en-US')` |
| E2 | Cost centre | `if(equals(outputs('Category'), 'Travel'), 'CC-100', if(equals(outputs('Category'), 'Meals'), 'CC-200', if(equals(outputs('Category'), 'Equipment'), 'CC-300', 'CC-000')))` |
| E3 | Receiver | `if(equals(<MailRedirect>, 'off'), <address>, replace(<MailRedirect>, '@', concat('+', first(split(<address>, '@')), '@')))` |
| E4 | Request, subject | `concat('Approval request: ', variables('decisionBy'), ' - Claim ', outputs('Claim_id'), ' (', outputs('Amount_text'), ')')` |
| E4 | Request, body | `concat('Approval needed for claim ', outputs('Claim_id'), ' - ', outputs('Emp_name'), ' - Amount: ', outputs('Amount_text'), ' - Category: ', outputs('Category'), '.')`, escaped |
| E4 | Decision, subject | `concat('Claim ', outputs('Claim_id'), ' - ', variables('status'))` |
| E4 | Decision, body | `concat('Your expense claim ', outputs('Claim_id'), ' (', outputs('Amount_text'), ') status: ', variables('status'), '. Reason: ', variables('reason'))`, escaped |
| E4 | Escaped | `replace(replace(replace(<text>, '&', '&amp;'), '<', '&lt;'), '>', '&gt;')` |
| E5 | Decision row | Filter array, from `outputs('Read_decisions')?['body/value']`: `equals(trim(string(item()?['Claim ID'])), outputs('Claim_id'))` |
| E5 | Decision | `if(empty(body('Find_decision')), 'NO_DECISION', toUpper(trim(string(first(body('Find_decision'))?['Decision']))))` |
| E6 | Report row | An object with `Claim ID`, `Employee Name`, `Amount` (`Amount_text`), `Category`, `Status`, `Decision By` and `Reason` |

- `string()` turns an empty cell into empty text, and gives text whether the connector returns a number or a text.
- `contains()` on a list is documented as case-sensitive, which the report check needs (`exp3001` is not `EXP3001`).
- E3 keeps test mail inside the test mailbox. With `MailRedirect` = `bot.test@<tenant>`, a mail for
  `manager.a@example.com` goes to `bot.test+manager.a@<tenant>`, so the intended receiver can still be checked. An
  empty `MailRedirect` gives an empty receiver and the action fails: nothing goes out by mistake. In production the
  value is `off`.

## 4. Error handling

V has no error handling: the first error ends the run, and rows already written stay. In the flow:

1. The first action of each pass is a **Condition**: `stopped` is equal to `false`. The No branch is empty.
2. All steps of the claim are in the scope `Scope_claim`.
3. After the scope, with **Run after** "has failed" and "has timed out" only: **Set variable** `stopped` = `true` and
   `stoppedAt` = the claim id.
4. After the loop: **Condition** on `stopped`. Yes: **Terminate**, status Failed, message with the claim id. No: main-56.

This works whether or not a loop goes on after a failed pass, which was **not confirmed**. The deepest place, the
`elseIf` of main-38, is on level 7 of the 8 allowed. Failures before the loop end the run by themselves.

## 5. What must be set up

| No. | What | By |
|---|---|---|
| S1 | Test account with OneDrive for Business or SharePoint. A personal Microsoft account does not work with these connectors | Developer |
| S2 | Test folder with `Data` and `Reports`, filled from `data/sample` or `data/edges` | Developer, or the session if it is given a way to upload |
| S3 | Connections: Excel Online (Business), OneDrive for Business, and Office 365 Outlook or Gmail | Developer signs in |
| S4 | A test mailbox that accepts plus addresses. Exchange Online does by default | Developer checks with one mail |
| S5 | Environment variables `ExpenseRoot` and `MailRedirect`, plain text; and the location and document library of the Excel actions if they are not picked in the designer | In the solution |
| S6 | Own solution with own publisher, connection references for S3 | In the solution |
| S7 | For production: an Excel table in each real workbook, with the table names of P1 | Owner of the workbooks |

All connectors are standard class. The flow itself uses no premium connector and no Dataverse action. A consumer
`@gmail.com` account is allowed together with Excel, OneDrive, Control, Variables and Data operations.

**Size.** A claim takes about 40 actions at most. The developer plan allows about 10,000 requests in 24 hours, so about 250
new claims a day. The Excel connector allows 100 calls a minute; a claim makes two at most.

## 6. Questions

### Open in V and blocking

V marks these with `blocks`. Under the rules of the epic nothing is built while they are open.

| Question | Steps | Built as today | If the answer differs |
|---|---|---|---|
| q1. Mail and report a pending claim too? | main-48 | No | The condition main-48 goes. A reported claim is skipped later, so q5 has to be answered with it |
| q2. Who is asked above 5000? | main-35 | The address in Manager Email | A director address: an environment variable |
| q3. Ask again on every run, and when a decision is already there? | main-35 | Yes, before the decision is read | The decision is read first. "Ask once" needs a record of requests, or Approvals |
| q4. Same id twice in one workbook: one claim or two? | main-8, main-11 | Two | One: add each finished id to `reportedIds` |
| q5. Handle claims again that stand in the report as pending? | main-11 | No | Leave pending rows out of `reportedIds`, and change the row with **Update a row** instead of adding one |

### Open in V, not blocking

| Question | Needed for |
|---|---|
| q6. How is the bot started, and how often? | The trigger: by hand, or **Recurrence** |
| q7. Where are the workbooks in production? | `ExpenseRoot`, and whether they can move to OneDrive or SharePoint at all |
| q8. Which mail account sends in production? | The mail connection |

### Only for Power Platform

| No. | Question | Suggestion |
|---|---|---|
| D3 | Test folder in OneDrive or SharePoint? With SharePoint, main-5 uses an action of the SharePoint connector | OneDrive for Business |
| D4 | Test mailbox: Outlook or Gmail? | Outlook, in the tenant of the environment |
| K1 | May the workbooks be changed into Excel tables? People who add rows must add them inside the table | Yes |
| K2 | Is the environment a managed or an unmanaged developer environment? Unmanaged ones are marked for deletion from 15 January 2027 | Check before building |
| K3 | Is the run history enough as log? It is kept about 28 to 30 days. For a pending claim it is the only record | Yes for the test |
| K4 | Must the amount in the report stay text, or may it be a number? | Text, as V says |
| K5 | May two runs overlap? Then claims are mailed and reported twice | No. A trigger concurrency of 1 prevents it, but cannot be taken off again without a new trigger |

## 7. What V does not say

| Need | State in V |
|---|---|
| Table or range in a workbook | V names sheet and columns only |
| Where a file lives (PC, share, OneDrive, SharePoint) | Path and `workingDirectory` only; q7 asks for the folder, not the kind of place |
| Expected number of claims and report rows | Missing. It decides paging and the limit of 5,000 |
| Regional setting of the amounts | An observation and a requirement mention it; no question asks for it. `en-US` is taken from `3,500.00` in an `intent` |
| Mail body: plain text or HTML | An observation says that it is not set |
| Whether the first error must end the run | An observation says that it does; no rule says that it should |
| Whether runs may overlap | Missing |
| How long the log is needed | Missing |

## 8. Not confirmed

| Point | How to find out |
|---|---|
| Does **Add a row into a table** keep `1,000.00` as text in a column formatted as text? | First run with `edges`; `check.js` marks a number cell. If not: put an apostrophe in front of the value, and check that it is not shown. If that fails too, K4 decides |
| Is `equals()` case-sensitive? Community pages say yes, Microsoft's page was not seen to say so | EXP3011 with `travel` must give CC-000. Otherwise use `contains(createArray('Travel'), outputs('Category'))`, documented as case-sensitive |
| Does `first()` of an empty list inside `if()` cause an error when there is no decision? | EXP3009. If so, use a **Condition** instead |
| Does **Find files in folder by path** return an empty list, or an error, when nothing is found? | One run without a report |
| Does a numeric cell come back as number or text? | Does not matter for E1; look at the first run |
| Can `lessOrEquals()` compare a decimal number with a whole one? The page lists both types, not the mix | EXP3003 to EXP3006 |
| How does **Add a row into a table** treat a column that the report lacks? In V the value is lost without an error | Not in the data |
| Rounding of a 5 in the third decimal by `formatNumber()` | Not in the data |
| Keys of the row and file parameters in a flow written by hand | Export of a small flow with the same actions |
| Is an empty or wrong address refused by the mail action? | Not in the data; V does not define it |
