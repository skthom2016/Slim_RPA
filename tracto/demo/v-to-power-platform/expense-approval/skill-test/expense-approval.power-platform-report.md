# Power Platform report: Expense Approval

Created: 2027-01-01 | Last updated: 2027-01-01

| | |
|---|---|
| V document | `expense-approval.v.json`, V 0.1 |
| Solution | ExpenseApproval 1.0.0.1, folder `expense-approval-solution` |
| Flows | Expense Approval, cloud flow, started by hand with a button |
| Checks | 0 errors, 0 warnings of `check-solution.js`; 48 steps built, 0 not built, 0 left out |
| Environment | Not pushed |
| Runs | Not run |

## Result

The solution files hold one cloud flow that does what the V document describes today, with the five blocking questions left open.
It cannot be used yet: no setting has a value, no connection exists, and nothing was imported or run.

## Components chosen

| Part of the bot | Component | Reason |
|---|---|---|
| All of it | One cloud flow | No step needs a screen, a program or a file on a PC |
| Claims, decisions, report | Excel Online (Business) on Excel tables | Workbooks are in SharePoint, tables are allowed |
| Is there a report | SharePoint, file metadata by path | Only status 404 counts as "no report"; any other error ends the run |
| Approval request and decision mail | Office 365 Outlook | Chosen by the developer in place of Gmail |
| Approval | Mail and decisions workbook, as today | An approval action would change the process; it needs an agreed answer |
| Flow SendMail, called twice | The mail action, in place, twice | One action; a child flow would add connections set by hand |
| Flow AppendReport | One Add a row action | It adds one row by column name |

## Before it is used

| What | Where | Details |
|---|---|---|
| Licence | Environment | Excel Online (Business), SharePoint and Outlook are standard connectors: no Premium needed for this flow |
| Connections | Solution | Expense Approval Excel, Expense Approval SharePoint, Expense Approval Outlook |
| `SiteUrl` | Environment variable, no value | Address of the site |
| `ExcelDrive` | Environment variable, no value | Library id, copied from the code view of an Excel action |
| `LibraryFolder` | Environment variable, no value | The same library as in its address |
| `RootFolder` | Environment variable, no value | Folder that holds `Data` and `Reports` |
| `MailRedirect` | Environment variable, no value | Test mailbox; the word `off` sends to the real receivers. Without a value the flow stops first |
| `Data/Expenses.xlsx` | SharePoint | Table `tblClaims` with the seven columns of V |
| `Data/Decisions.xlsx` | SharePoint | Table `tblDecisions`: Claim ID, Decision, Reason |
| `Reports/ExpenseReport.xlsx` | SharePoint | Table `tblReport` with the seven columns, formatted as text, closed during a run |
| Rows added by people | Claims, decisions | Inside the table, no blank rows |

## Steps

| V step | Intent | Status | Built as | Ran |
|---|---|---|---|---|
| main-2 | Fix the folder from which the claims, the decisions and the report are found. | mapped | main: `FullPath` | not run |
| main-3 | Let whoever follows the run log see that the approval run has begun. | mapped | main: `Log_start` | not run |
| main-4 | Get all expense claims that employees have submitted. | mapped | main: `Read_claims` | not run |
| main-5 | Find out which claims were settled in earlier runs, allowing for a first run without a report. | mapped | main: `Look_for_report`, `If_report_exists` | not run |
| main-6 | Load the report as the memory of claims that must not be handled again. | mapped | main: `Read_report`, `Report_rows` | not run |
| main-7 | Without a report, treat every claim as new. | mapped | main: `Report_rows` | not run |
| main-8 | Decide the claims one after the other, in the order of the workbook. | mapped | main: `For_each_claim` | not run |
| main-10 | Identify the claim, so that it can be matched with the report and the decisions. | mapped | main: `Claim_id` | not run |
| main-11 | Find out whether the claim was already settled in an earlier run. | mapped | main: `Report_ids`, `Claim_already` | not run |
| main-12 | Handle only claims that are not in the report, so that nobody is mailed twice about a settled claim. | mapped | main: `If_claim_is_new` | not run |
| main-14 | Take the claimant's name for the approval request, the report and the log. | mapped | main: `Employee_name` | not run |
| main-15 | Take the address to which the final decision is sent. | mapped | main: `Employee_email` | not run |
| main-16 | Take the address of the approver, used on the manager and the director route. | mapped | main: `Manager_email` | not run |
| main-17 | Take the claimed amount as a number, because it decides the approval route. | mapped | main: `Amount` | not run |
| main-18 | Take the kind of expense, which decides the cost centre. | mapped | main: `Category` | not run |
| main-19 | Determine which cost centre bears the expense. | mapped | main: `Cost_center` | not run |
| main-20 | Regard the claim as undecided until a rule or an approver settles it. | mapped | main: `Status` | not run |
| main-21 | Name company policy as the decision maker unless the amount calls for a person. | mapped | main: `Decision_by` | not run |
| main-22 | Assume that no person has to approve, and clear the answer of the claim before. | mapped | main: `Needs_approval` | not run |
| main-23 | Prepare the explanation given for an automatically approved claim; a decision by a person replaces it. | mapped | main: `Reason` | not run |
| main-24 | Choose who decides the claim by its amount: up to 1000 policy approves it at once, up to 5000 the manager decides, above 5000 the director. | mapped | main: `Decision_by`, `Needs_approval` | not run |
| main-25 | Approve a small claim without asking anyone. | mapped | main: `Status` | not run |
| main-28 | Name the manager as the one who decides the claim. | mapped | main: `Decision_by` | not run |
| main-29 | Require the manager's approval before the claim is settled. | mapped | main: `Needs_approval` | not run |
| main-31 | Name the director as the one who decides a claim above 5000. | mapped | main: `Decision_by` | not run |
| main-32 | Require the director's approval before the claim is settled. | mapped | main: `Needs_approval` | not run |
| main-33 | For a claim that a manager or director must decide, ask the approver and see whether a decision is there. | mapped | main: `If_needs_approval` | not run |
| main-35 | Ask the approver by mail to decide the claim, giving the claim id, employee, amount and category. | mapped | main: `Amount_text`, `Request_text`, `Send_approval_request` | not run |
| main-36 | Get the decisions that approvers have entered so far, without waiting for an answer to the request. | mapped | main: `Read_decisions` | not run |
| main-37 | Find what the approver decided for this claim, if anything. | mapped | main: `Decision_rows`, `Decision_value` | not run |
| main-38 | Settle the claim as the approver decided, or keep it pending when there is no usable decision. | mapped | main: `Status` | not run |
| main-40 | Settle the claim as approved, as the approver decided. | mapped | main: `Status` | not run |
| main-41 | Tell the employee and the report who approved the claim. | mapped | main: `Reason` | not run |
| main-44 | Settle the claim as rejected, as the approver decided. | mapped | main: `Status` | not run |
| main-45 | Tell the employee and the report who rejected the claim. | mapped | main: `Reason` | not run |
| main-47 | Leave the claim open for a later run and show whose approval is missing. | mapped | main: `Status` | not run |
| main-48 | Close the claim only when it is approved or rejected. A pending claim is neither mailed to the employee nor reported, so the next run takes it again. | mapped | main: `If_final` | not run |
| main-50 | Tell the employee by mail whether the claim was approved or rejected, and why. | mapped | main: `Amount_text`, `Decision_text`, `Send_decision` | not run |
| main-51 | Gather what the report has to show about the settled claim. | mapped | main: `Amount_text`, `Add_report_row` | not run |
| main-52 | Record the final decision in the report, which also keeps the claim from being handled again. | mapped | main: `Add_report_row` | not run |
| main-53 | Leave a line in the run log with the outcome of the claim. For a pending claim this is the only record. | mapped | main: `Log_claim` | not run |
| main-55 | Show in the run log that the claim was skipped because it is already in the report. | mapped | main: `Log_skipped` | not run |
| main-56 | Show in the run log that all claims were handled and where the report is. | mapped | main: `Log_finish` | not run |
| sendmail-2 | Deliver one message, an approval request or a decision, to one recipient from the bot's Gmail account. | mapped | main: `Send_approval_request`, `Send_decision` | not run |
| appendreport-2 | Learn which columns the report has and in which order, so that the new row fits it. | mapped | main: `Add_report_row` | not run |
| appendreport-3 | Prepare an empty row set shaped like the report, so that existing rows are not written again. | mapped | main: `Add_report_row` | not run |
| appendreport-4 | Put each value of the decision under the report column of the same name. | mapped | main: `Add_report_row` | not run |
| appendreport-5 | Add the settled claim below the rows already in the report. | mapped | main: `Add_report_row` | not run |

## Not built

Nothing.

## Left out

Nothing.

## Differences in behaviour

- Mail goes through Outlook, not Gmail, as HTML with the same words. While `MailRedirect` holds a mailbox, all mail goes there.
- Amounts are always read and written as en-US, not by the settings of a PC.
- A blank row anywhere in the claims table, also at its end, ends the run.
- A renamed column in the report may make adding the row fail, after the mail was sent. The source writes empty text there.
- A missing Decision column gives a pending claim. In the source it ends the run.
- When it cannot be found out whether the report exists, the run ends. Two runs never work at the same time.
- A row just added can take up to 30 seconds to be readable. A run started at once after another can mail a claim again.
- Above 5,000 report rows on a trial or Microsoft 365 licence, older claims are not seen and are mailed again.

## Runs and corrections

Not run. Expected with the sample files, traced by hand:

| Claims | First run | Second run |
|---|---|---|
| EXP2001 to EXP2005 | Skipped, in the report | Skipped |
| EXP2006, Equipment, 12,000.00 | Request (Director) to the Manager Email address; no decision; pending; no mail to the employee, no report row | The same, request sent again |
| EXP2006, Travel, 12,000.00 | The same | The same |

## Not run and not verified

Everything: the import, turning on, the three connections, the Excel actions with a path built in the flow, the two mails, the status of a missing
report, the error path of a claim.

## Sample files

| File | Used for | Seen | Differences from V |
|---|---|---|---|
| Expenses.xlsx | Claims | Yes | Holds a table `tblClaims`; columns as in V |
| Decisions.xlsx | Decisions | Yes | Holds a table `tblDecisions`; columns as in V |
| ExpenseReport.xlsx | Report | Yes | Holds a table `tblReport`; columns as in V |

## Questions

### Open

| Question | Blocks | Built as | Who can answer |
|---|---|---|---|
| q1: Should a claim that is still waiting for a decision be mailed to the employee and written to the report? | yes | Pending claims are neither mailed nor reported | Process owner |
| q2: Who receives the approval request for a claim above 5000: the address in the Manager Email column, or a separate director address? | yes | The Manager Email address, on both routes | Process owner |
| q3: Should the approver be asked again on every run while a claim has no decision, and be asked at all when the decision is already in the workbook? | yes | Asked on every run, always before the decision is looked up | Process owner |
| q4: When the same claim id is listed twice in one workbook, is it one claim or two? | yes | Two claims in the same run; both skipped once the id is in the report | Process owner |
| q5: Should claims that stand in the report as pending be handled again once a decision exists? | yes | Not handled again: any id in the report is skipped | Process owner |
| q6: How is the bot started, and how often? A pending claim is only looked at again when the bot runs again. | no | Button, pressed by a person | Process owner |
| q7: In which folder do the claims, the decisions and the report live when the bot runs in production? | no | SharePoint; site, library and folder are settings without a value | Process owner |
| q8: Which Gmail connection and mail account does the bot send from in production? | no | Outlook (Office 365) in place of Gmail; the mailbox of the connection sends | Process owner |

### Answered

| Question | Answer | Written into |
|---|---|---|
| Build with the blocking questions open? | Build what the bot does today | This report |
| Where are the workbooks? | SharePoint, site not chosen | Settings |
| May they use Excel tables? | Yes | Flow |
| Which mail system? | Outlook (Office 365), test mailbox not named | Connection, `MailRedirect` |
| Time zone and culture? | India, en-US | Culture in the flow; no step uses a time |
| Who starts it? | A person, with a button | Trigger |

## Gaps in the V document

Number of claims and report rows, mail as plain text or HTML, and whether two runs may overlap are not in V.
