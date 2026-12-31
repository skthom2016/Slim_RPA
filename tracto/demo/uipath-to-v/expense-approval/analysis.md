# ExpenseApproval: analysis of the UiPath bot

Created: 2026-12-31 | Last updated: 2026-12-31

Source: `source/`, package ExpenseApproval 1.0.10. Statements marked **(inferred)** rest on how UiPath and .NET normally behave, not on something written in the files.

## 1. What the bot does

The bot reads expense claims from an Excel workbook and handles them one by one. Claims whose id is already in the report are skipped. A claim of 1000 or less is approved at once. A claim above 1000 and up to 5000 takes the manager route, and a larger one the director route.

On both routes the bot mails an approval request, then looks up the decision in a second workbook straight away. When the claim is approved or rejected, the bot mails the employee and adds a row to the report. When there is no decision, it only writes a log line, and the claim is tried again on the next run.

| Workflow | Role | Called by |
|---|---|---|
| `Main.xaml` | Entry point. Reads, routes, decides | Orchestrator or Studio |
| `SendMail.xaml` | Sends one mail through Gmail | M35, M50 |
| `AppendReport.xaml` | Adds one row to the report | M52 |

## 2. Project settings

| Setting | Value | File |
|---|---|---|
| Name, version | `ExpenseApproval`, 1.0.10 | `project.json`, nuspec |
| Entry workflow | `Main.xaml`, the only entry point, no inputs or outputs | `project.json`, `entry-points.json`, `operate.json` |
| Output type | `Process` | `project.json` |
| Expression language | `VisualBasic` | `project.json` |
| Target framework | `Windows`; `net8.0-windows7.0` in the nuspec | `project.json`, nuspec |
| Studio, schema, robot | 26.0.190.0, 4.0, 26.10.0 | `project.json` |
| `isAttended` | true | `project.json`, `operate.json` |
| `requiresUserInteraction` | false: a background process | `project.json`, `operate.json` |
| `supportsPersistence`, `isPausable` | false, false: not long-running | `project.json` |
| `readyForPiP`, `startsInPiP`, `pipType` | false, false, `ChildSession` | `project.json` |
| `executionType`, `workflowSerialization` | `Workflow`, `NewtonsoftJson` | `project.json` |
| `autoDispose`, `netFrameworkLazyLoading`, `mustRestoreAllDependencies` | false, false, true | `project.json` |
| `excludedLoggedData` | `Private:*`, `*password*` | `project.json` |
| `projectProfile` | `Developement` in `project.json`, `Development` in `operate.json` | both |
| `modernBehavior` | not present | `project.json` |

**Dependencies** (same in `project.json`, `operate.json` and the nuspec):

| Package | Version | Used for |
|---|---|---|
| `UiPath.Excel.Activities` | 3.4.1 | Read Range, Append Range |
| `UiPath.GSuite.Activities` | `[3.8.0-preview]`, exactly this preview version | Sending mail |
| `UiPath.System.Activities.Runtime` | 25.12.2 | Log Message, Invoke Workflow File, Add Data Row |

**Connection binding** (`bindings_v2.json`): one resource of type `Connection`, connector `uipath-google-gmail`, `UseConnectionService` True, for activity `SendEmailConnections_1` ("Send Mail - Gmail connection"). Its key is a placeholder id. The binding does not name the file, the connection's own name or the account.

**`.settings`**: `Debug` and `Release` hold identical files, one per activity package. They are project-wide defaults. Those that touch activities of this bot:

| Setting | Value |
|---|---|
| `LogMessage.Level` | `Info`: the level of all four log messages, since none writes its own (inferred) |
| `InvokeWorkflowFile.Timeout`, `LogEntry`, `LogExit` | `0`, `No`, `No` |
| `GenericGSuite.RequestTimeoutSeconds`, `RetryTimeoutSeconds`, `ContinueOnError` | `0`, `0`, `False` |

The other values are for activities the bot does not use, including one file for the Microsoft 365 package, which is not a dependency. `Design` holds only `ShowModernActivities`: `UseGlobalSetting`.

`package-descriptor.json` lists where the bindings, entry points and `operate.json` are. `project.uiproj` repeats name, type, description and main file.

## 3. How to read the activity lists

- An activity is an XAML element that stands where a workflow runs something: the root of a workflow, a child of a Sequence, the content of `If.Then` or `If.Else`, or the body of a loop. Containers count.
- Not activities: property elements (`If.Then`, `Assign.To`, `ReadRange.Range` and similar), `ActivityAction` and its delegate argument, arguments, variables, `Literal`, imports, assembly references and view state.
- `M`, `S` and `A` numbers are activities of `Main`, `SendMail` and `AppendReport`, in document order.
- Values are given as written, with XML escapes resolved. Text in square brackets is a VB.NET expression. Text without brackets is a literal.
- A property that is not listed is not written in the file, so the package default applies.
- Left out because they only concern the designer: `VirtualizedContainerService.HintSize` on every activity and the `IsExpanded` view state on A1.
- No activity, argument or variable has an annotation. No activity sets `ContinueOnError`, a timeout or a delay.
- `System.Activities` is the .NET workflow library, not a UiPath package. The files give one shared XML namespace for the UiPath System and Excel activities, so the split between those two packages is **(inferred)** from the activity names.

## 4. Main.xaml

**Arguments:** none.

**Variables:** all scoped to M1. None has a default. The loop adds `row` (`DataRow`), visible inside M8.

| Name | Type | Holds |
|---|---|---|
| `FullPath` | String | Project root with a trailing `/` |
| `expDT` | DataTable | Claims |
| `repDT` | DataTable | Report rows as they were at the start of the run |
| `decDT` | DataTable | Decisions |
| `claimAlready` | Boolean | Claim is already in the report |
| `claimId` | String | Claim id |
| `empName` | String | Employee name |
| `empEmail` | String | Employee address |
| `mgrEmail` | String | Approver address |
| `amount` | Double | Amount |
| `category` | String | Category |
| `costCenter` | String | Cost centre |
| `status` | String | Status of the claim |
| `decisionBy` | String | `Policy`, `Manager` or `Director` |
| `reason` | String | Text for the mail and the report |
| `needsMgr` | Boolean | An approval is needed, from a manager or a director |
| `decisionVal` | String | Decision found |
| `resultsDict` | Dictionary(String, String) | Report row |

**Structure**

```text
M1 Sequence: Main - Expense Approval (conditional routing + Gmail)
  M2 Assign: Assign - project root path
  M3 LogMessage: Log Message - start
  M4 ReadRange: Read Range - Expenses.xlsx
  M5 If: If report exists - read already processed claims
    M6 ReadRange: Read Range - already processed claims [Then branch]
    M7 Assign: Assign - empty processed table [Else branch]
  M8 ForEach: For Each expense claim
    M9 Sequence: Process claim [loop body]
      M10 Assign: Assign - claim ID
      M11 Assign: Assign - claim already processed?
      M12 If: If claim NOT already processed (no duplicate mails)
        M13 Sequence: Then - route, request and notify [Then branch]
          M14 Assign: Assign - employee name
          M15 Assign: Assign - employee email
          M16 Assign: Assign - manager email
          M17 Assign: Assign - amount
          M18 Assign: Assign - category
          M19 Assign: Assign - cost center by category
          M20 Assign: Assign - init status
          M21 Assign: Assign - init decisionBy
          M22 Assign: Assign - init needsMgr
          M23 Assign: Assign - reason
          M24 If: If amount <= 1000 (auto-approve)
            M25 Assign: Assign - auto approve [Then branch]
            M26 If: Else If amount <= 5000 (manager) [Else branch]
              M27 Sequence: Manager approval route [Then branch]
                M28 Assign: Assign - manager routing
                M29 Assign: Assign - needs manager
              M30 Sequence: Director review route [Else branch]
                M31 Assign: Assign - director routing
                M32 Assign: Assign - needs director
          M33 If: If manager/director approval needed
            M34 Sequence: Request approval and read decision [Then branch]
              M35 InvokeWorkflowFile: SendMail (approval request) - Invoke Workflow File
              M36 ReadRange: Read Range - Decisions.xlsx
              M37 Assign: Assign - lookup decision
              M38 If: If decision APPROVED
                M39 Sequence: Approve [Then branch]
                  M40 Assign: Assign - approved status
                  M41 Assign: Assign - approval reason
                M42 If: Else If decision REJECTED [Else branch]
                  M43 Sequence: Reject [Then branch]
                    M44 Assign: Assign - rejected status
                    M45 Assign: Assign - rejection reason
                  M46 Sequence: Await decision [Else branch]
                    M47 Assign: Assign - pending status
          M48 If: If final decision reached (notify employee)
            M49 Sequence: Notify employee and update report [Then branch]
              M50 InvokeWorkflowFile: SendMail (decision notification) - Invoke Workflow File
              M51 Assign: Assign - build report row
              M52 InvokeWorkflowFile: AppendReport - Invoke Workflow File
          M53 LogMessage: Log Message - claim processed
        M54 Sequence: Else - already processed [Else branch]
          M55 LogMessage: Log Message - claim already processed
  M56 LogMessage: Log Message - finish
```

M24 has a nested If in its Else branch (M26), and M38 likewise (M42). M5, M12, M24, M26, M38 and M42 have an Else branch. M33 and M48 have none.

**Activities**

**M1. Main - Expense Approval (conditional routing + Gmail)**

- `Sequence`, System.Activities. IdRef `Sequence_1`. Root.

**M2. Assign - project root path**

- `Assign`, System.Activities. IdRef `Assign_0`. Inside M1.
- To (`OutArgument` `String`): `[FullPath]`
- Value (`InArgument` `String`): `[Directory.GetCurrentDirectory()+"/"]` Meaning: The current working directory followed by `/`. All file paths start from it.

**M3. Log Message - start**

- `LogMessage`, UiPath.System.Activities. IdRef `LogMessage_1`. Inside M1.
- Message: `["ExpenseApproval started. Reading claims..."]` Meaning: Fixed text: the run has started.

**M4. Read Range - Expenses.xlsx**

- `ReadRange`, UiPath.Excel.Activities. IdRef `ReadRange_1`. Inside M1.
- AddHeaders: `True`
- DataTable: `[expDT]`
- SheetName: `Sheet1`
- WorkbookPath: `[FullPath+"Data/Expenses.xlsx"]` Meaning: `Data/Expenses.xlsx` under the project root.
- Range (`InArgument` `String`): `""` (a `Literal` element) Meaning: Empty text: the whole used range of the sheet (inferred).
- Explicitly empty (`{x:Null}`): Password, WorkbookPathResource.

**M5. If report exists - read already processed claims**

- `If`, System.Activities. IdRef `If_0`. Inside M1.
- Condition: `[File.Exists(FullPath+"Reports/ExpenseReport.xlsx")]` Meaning: The report workbook exists.

**M6. Read Range - already processed claims**

- `ReadRange`, UiPath.Excel.Activities. IdRef `ReadRange_2`. Inside M5, Then branch.
- AddHeaders: `True`
- DataTable: `[repDT]`
- SheetName: `Sheet1`
- WorkbookPath: `[FullPath+"Reports/ExpenseReport.xlsx"]` Meaning: `Reports/ExpenseReport.xlsx` under the project root. No Range is written, so the default applies (inferred: the whole sheet).
- Explicitly empty (`{x:Null}`): Password, WorkbookPathResource.

**M7. Assign - empty processed table**

- `Assign`, System.Activities. IdRef `Assign_23`. Inside M5, Else branch.
- To (`OutArgument` `DataTable`): `[repDT]`
- Value (`InArgument` `DataTable`): `[New DataTable()]` Meaning: A new table with no columns and no rows, so no claim counts as processed.

**M8. For Each expense claim**

- `ForEach` of `DataRow`, System.Activities. IdRef `ForEach_1`. Inside M1.
- Values: `[expDT.AsEnumerable().Cast(Of DataRow)()]` Meaning: Every row of the claims table, in sheet order, typed as `DataRow`. The current row is `row`.

**M9. Process claim**

- `Sequence`, System.Activities. IdRef `Sequence_2`. Inside M8, loop body.

**M10. Assign - claim ID**

- `Assign`, System.Activities. IdRef `Assign_1`. Inside M9.
- To (`OutArgument` `String`): `[claimId]`
- Value (`InArgument` `String`): `[row("Claim ID").ToString.Trim]` Meaning: The `Claim ID` cell as text, without surrounding spaces.

**M11. Assign - claim already processed?**

- `Assign`, System.Activities. IdRef `Assign_1b`. Inside M9.
- To (`OutArgument` `Boolean`): `[claimAlready]`
- Value (`InArgument` `Boolean`): `[repDT.AsEnumerable().Any(Function(r) r("Claim ID").ToString.Trim = claimId)]` Meaning: True when any report row has a trimmed `Claim ID` equal to this claim id.

**M12. If claim NOT already processed (no duplicate mails)**

- `If`, System.Activities. IdRef `If_7`. Inside M9.
- Condition: `[Not claimAlready]` Meaning: The claim is not in the report yet.

**M13. Then - route, request and notify**

- `Sequence`, System.Activities. IdRef `Sequence_3`. Inside M12, Then branch.

**M14. Assign - employee name**

- `Assign`, System.Activities. IdRef `Assign_2`. Inside M13.
- To (`OutArgument` `String`): `[empName]`
- Value (`InArgument` `String`): `[row("Employee Name").ToString.Trim]` Meaning: The `Employee Name` cell, trimmed.

**M15. Assign - employee email**

- `Assign`, System.Activities. IdRef `Assign_3`. Inside M13.
- To (`OutArgument` `String`): `[empEmail]`
- Value (`InArgument` `String`): `[row("Employee Email").ToString.Trim]` Meaning: The `Employee Email` cell, trimmed.

**M16. Assign - manager email**

- `Assign`, System.Activities. IdRef `Assign_4`. Inside M13.
- To (`OutArgument` `String`): `[mgrEmail]`
- Value (`InArgument` `String`): `[row("Manager Email").ToString.Trim]` Meaning: The `Manager Email` cell, trimmed.

**M17. Assign - amount**

- `Assign`, System.Activities. IdRef `Assign_5`. Inside M13.
- To (`OutArgument` `Double`): `[amount]`
- Value (`InArgument` `Double`): `[CDbl(row("Amount").ToString)]` Meaning: The `Amount` cell as text, converted to a decimal number. Not trimmed first. The conversion follows the regional settings of the machine.

**M18. Assign - category**

- `Assign`, System.Activities. IdRef `Assign_6`. Inside M13.
- To (`OutArgument` `String`): `[category]`
- Value (`InArgument` `String`): `[row("Category").ToString.Trim]` Meaning: The `Category` cell, trimmed.

**M19. Assign - cost center by category**

- `Assign`, System.Activities. IdRef `Assign_7`. Inside M13.
- To (`OutArgument` `String`): `[costCenter]`
- Value (`InArgument` `String`): `[If(category="Travel","CC-100",If(category="Meals","CC-200",If(category="Equipment","CC-300","CC-000")))]` Meaning: Travel gives CC-100, Meals gives CC-200, Equipment gives CC-300, anything else gives CC-000.

**M20. Assign - init status**

- `Assign`, System.Activities. IdRef `Assign_8`. Inside M13.
- To (`OutArgument` `String`): `[status]`
- Value (`InArgument` `String`): `Pending` Meaning: The literal text `Pending`.

**M21. Assign - init decisionBy**

- `Assign`, System.Activities. IdRef `Assign_9`. Inside M13.
- To (`OutArgument` `String`): `[decisionBy]`
- Value (`InArgument` `String`): `Policy` Meaning: The literal text `Policy`.

**M22. Assign - init needsMgr**

- `Assign`, System.Activities. IdRef `Assign_10`. Inside M13.
- To (`OutArgument` `Boolean`): `[needsMgr]`
- Value (`InArgument` `Boolean`): `[False]` Meaning: No approval is needed so far.

**M23. Assign - reason**

- `Assign`, System.Activities. IdRef `Assign_11`. Inside M13.
- To (`OutArgument` `String`): `[reason]`
- Value (`InArgument` `String`): `["Category: " + category + " | Cost center: " + costCenter]` Meaning: Text such as `Category: Meals | Cost center: CC-200`.

**M24. If amount <= 1000 (auto-approve)**

- `If`, System.Activities. IdRef `If_1`. Inside M13.
- Condition: `[amount <= 1000]` Meaning: The amount is 1000 or less.

**M25. Assign - auto approve**

- `Assign`, System.Activities. IdRef `Assign_12`. Inside M24, Then branch.
- To (`OutArgument` `String`): `[status]`
- Value (`InArgument` `String`): `Approved` Meaning: The literal text `Approved`.

**M26. Else If amount <= 5000 (manager)**

- `If`, System.Activities. IdRef `If_2`. Inside M24, Else branch.
- Condition: `[amount <= 5000]` Meaning: The amount is 5000 or less. Only reached above 1000.

**M27. Manager approval route**

- `Sequence`, System.Activities. IdRef `Sequence_4`. Inside M26, Then branch.

**M28. Assign - manager routing**

- `Assign`, System.Activities. IdRef `Assign_13`. Inside M27.
- To (`OutArgument` `String`): `[decisionBy]`
- Value (`InArgument` `String`): `Manager` Meaning: The literal text `Manager`.

**M29. Assign - needs manager**

- `Assign`, System.Activities. IdRef `Assign_14`. Inside M27.
- To (`OutArgument` `Boolean`): `[needsMgr]`
- Value (`InArgument` `Boolean`): `[True]` Meaning: Approval is needed.

**M30. Director review route**

- `Sequence`, System.Activities. IdRef `Sequence_5`. Inside M26, Else branch.

**M31. Assign - director routing**

- `Assign`, System.Activities. IdRef `Assign_15`. Inside M30.
- To (`OutArgument` `String`): `[decisionBy]`
- Value (`InArgument` `String`): `Director` Meaning: The literal text `Director`.

**M32. Assign - needs director**

- `Assign`, System.Activities. IdRef `Assign_16`. Inside M30.
- To (`OutArgument` `Boolean`): `[needsMgr]`
- Value (`InArgument` `Boolean`): `[True]` Meaning: Approval is needed.

**M33. If manager/director approval needed**

- `If`, System.Activities. IdRef `If_3`. Inside M13.
- Condition: `[needsMgr]` Meaning: The claim was sent down the manager or director route.

**M34. Request approval and read decision**

- `Sequence`, System.Activities. IdRef `Sequence_6`. Inside M33, Then branch.

**M35. SendMail (approval request) - Invoke Workflow File**

- `InvokeWorkflowFile`, UiPath.System.Activities. IdRef `InvokeWorkflowFile_2`. Inside M34.
- UnSafe: `False`
- WorkflowFileName: `SendMail.xaml`
- in_To (`InArgument` `String`): `[mgrEmail]` Meaning: The manager address of the claim, for both routes.
- in_Subject (`InArgument` `String`): `["Approval request: " + decisionBy + " - Claim " + claimId + " (" + amount.ToString("N2") + ")"]` Meaning: For example `Approval request: Manager - Claim EXP2002 (3,500.00)`. `N2` gives thousands separators and two decimals in the regional format.
- in_Body (`InArgument` `String`): `["Approval needed for claim " + claimId + " - " + empName + " - Amount: " + amount.ToString("N2") + " - Category: " + category + "."]` Meaning: One sentence with claim id, employee name, amount and category.
- Explicitly empty (`{x:Null}`): ArgumentsVariable.

**M36. Read Range - Decisions.xlsx**

- `ReadRange`, UiPath.Excel.Activities. IdRef `ReadRange_3`. Inside M34.
- AddHeaders: `True`
- DataTable: `[decDT]`
- SheetName: `Sheet1`
- WorkbookPath: `[FullPath+"Data/Decisions.xlsx"]` Meaning: `Data/Decisions.xlsx` under the project root.
- Range (`InArgument` `String`): `""` (a `Literal` element) Meaning: Empty text: the whole used range of the sheet (inferred).
- Explicitly empty (`{x:Null}`): Password, WorkbookPathResource.

**M37. Assign - lookup decision**

- `Assign`, System.Activities. IdRef `Assign_17`. Inside M34.
- To (`OutArgument` `String`): `[decisionVal]`
- Value (`InArgument` `String`): `[If(decDT.AsEnumerable().Any(Function(r) r("Claim ID").ToString.Trim = claimId), decDT.AsEnumerable().First(Function(r) r("Claim ID").ToString.Trim = claimId)("Decision").ToString.Trim.ToUpper, "NO_DECISION")]` Meaning: If a decision row has this claim id: the `Decision` cell of the first such row, trimmed and in capitals. Otherwise `NO_DECISION`.

**M38. If decision APPROVED**

- `If`, System.Activities. IdRef `If_4`. Inside M34.
- Condition: `[decisionVal = "APPROVED"]` Meaning: The decision is exactly `APPROVED` after trimming and capitals.

**M39. Approve**

- `Sequence`, System.Activities. IdRef `Sequence_7`. Inside M38, Then branch.

**M40. Assign - approved status**

- `Assign`, System.Activities. IdRef `Assign_18`. Inside M39.
- To (`OutArgument` `String`): `[status]`
- Value (`InArgument` `String`): `Approved` Meaning: The literal text `Approved`.

**M41. Assign - approval reason**

- `Assign`, System.Activities. IdRef `Assign_19`. Inside M39.
- To (`OutArgument` `String`): `[reason]`
- Value (`InArgument` `String`): `[decisionBy + " approved the claim"]` Meaning: `Manager approved the claim` or `Director approved the claim`. Replaces the category text.

**M42. Else If decision REJECTED**

- `If`, System.Activities. IdRef `If_5`. Inside M38, Else branch.
- Condition: `[decisionVal = "REJECTED"]` Meaning: The decision is exactly `REJECTED`.

**M43. Reject**

- `Sequence`, System.Activities. IdRef `Sequence_8`. Inside M42, Then branch.

**M44. Assign - rejected status**

- `Assign`, System.Activities. IdRef `Assign_20`. Inside M43.
- To (`OutArgument` `String`): `[status]`
- Value (`InArgument` `String`): `Rejected` Meaning: The literal text `Rejected`.

**M45. Assign - rejection reason**

- `Assign`, System.Activities. IdRef `Assign_21`. Inside M43.
- To (`OutArgument` `String`): `[reason]`
- Value (`InArgument` `String`): `[decisionBy + " rejected the claim"]` Meaning: `Manager rejected the claim` or `Director rejected the claim`.

**M46. Await decision**

- `Sequence`, System.Activities. IdRef `Sequence_9`. Inside M42, Else branch.

**M47. Assign - pending status**

- `Assign`, System.Activities. IdRef `Assign_24`. Inside M46.
- To (`OutArgument` `String`): `[status]`
- Value (`InArgument` `String`): `["Pending " + decisionBy + " approval"]` Meaning: `Pending Manager approval` or `Pending Director approval`.

**M48. If final decision reached (notify employee)**

- `If`, System.Activities. IdRef `If_6`. Inside M13.
- Condition: `[status = "Approved" OrElse status = "Rejected"]` Meaning: The status is final: approved or rejected.

**M49. Notify employee and update report**

- `Sequence`, System.Activities. IdRef `Sequence_11`. Inside M48, Then branch.

**M50. SendMail (decision notification) - Invoke Workflow File**

- `InvokeWorkflowFile`, UiPath.System.Activities. IdRef `InvokeWorkflowFile_2`. Inside M49.
- UnSafe: `False`
- WorkflowFileName: `SendMail.xaml`
- in_To (`InArgument` `String`): `[empEmail]` Meaning: The employee address of the claim.
- in_Subject (`InArgument` `String`): `["Claim " + claimId + " - " + status]` Meaning: For example `Claim EXP2001 - Approved`.
- in_Body (`InArgument` `String`): `["Your expense claim " + claimId + " (" + amount.ToString("N2") + ") status: " + status + ". Reason: " + reason]` Meaning: One sentence with claim id, amount, status and reason.
- Explicitly empty (`{x:Null}`): ArgumentsVariable.

**M51. Assign - build report row**

- `Assign`, System.Activities. IdRef `Assign_23`. Inside M49.
- To (`OutArgument` `Dictionary(String, String)`): `[resultsDict]`
- Value (`InArgument` `Dictionary(String, String)`): `[New Dictionary(Of String, String) From { {"Claim ID", claimId}, {"Employee Name", empName}, {"Amount", amount.ToString("N2")}, {"Category", category}, {"Status", status}, {"Decision By", decisionBy}, {"Reason", reason} }]` Meaning: A dictionary from report column name to text, with seven entries.

**M52. AppendReport - Invoke Workflow File**

- `InvokeWorkflowFile`, UiPath.System.Activities. IdRef `InvokeWorkflowFile_3`. Inside M49.
- UnSafe: `False`
- WorkflowFileName: `AppendReport.xaml`
- in_ExtractedResultsDict (`InArgument` `Dictionary(String, String)`): `[resultsDict]` Meaning: The report row.
- in_ExcelFilePath (`InArgument` `String`): `[FullPath+"Reports/ExpenseReport.xlsx"]` Meaning: The report workbook.
- in_SheetName (`InArgument` `String`): `Sheet1` Meaning: The literal text `Sheet1`.
- Explicitly empty (`{x:Null}`): ArgumentsVariable.

**M53. Log Message - claim processed**

- `LogMessage`, UiPath.System.Activities. IdRef `LogMessage_2`. Inside M13.
- Message: `["Claim " + claimId + " [" + empName + "] Status: " + status + " | By: " + decisionBy]` Meaning: Claim id, employee name, status and decision maker. Written for every claim that was not skipped, including pending ones.

**M54. Else - already processed**

- `Sequence`, System.Activities. IdRef `Sequence_10`. Inside M12, Else branch.

**M55. Log Message - claim already processed**

- `LogMessage`, UiPath.System.Activities. IdRef `LogMessage_3`. Inside M54.
- Message: `["Claim " + claimId + " already processed earlier - mails NOT resent."]` Meaning: The claim was skipped and no mail was sent.

**M56. Log Message - finish**

- `LogMessage`, UiPath.System.Activities. IdRef `LogMessage_4`. Inside M1.
- Message: `["ExpenseApproval finished. Report: " + FullPath + "Reports/ExpenseReport.xlsx"]` Meaning: The run has finished, with the path of the report.

## 5. SendMail.xaml

**Arguments**

| Name | Direction | Type | Default | Annotation |
|---|---|---|---|---|
| `in_To` | In | String | none | none |
| `in_Subject` | In | String | none | none |
| `in_Body` | In | String | none | none |

**Variables:** none.

**Structure**

```text
S1 Sequence: SendMail - send email via Gmail connection
  S2 SendEmailConnections: Send Mail - Gmail connection
```

**Activities**

**S1. SendMail - send email via Gmail connection**

- `Sequence`, System.Activities. IdRef `Sequence_1`. Root.

**S2. Send Mail - Gmail connection**

- `SendEmailConnections`, UiPath.GSuite.Activities. IdRef `SendEmailConnections_1`. Inside S1.
- Body: `[in_Body]` Meaning: The text passed in.
- ConnectionId: `00000000-0000-0000-0000-000000000001` Meaning: Placeholder for the id of the Gmail connection. The same value is in `bindings_v2.json`.
- SaveAsDraft: `False` Meaning: The mail is sent, not saved as a draft.
- Subject: `[in_Subject]` Meaning: The text passed in.
- To: `[New String(){in_To}]` Meaning: A list with one address, the one passed in.
- UseConnectionService: `True` Meaning: The account comes from an Integration Service connection.

No Cc, Bcc, attachment, sender or body format is written.

## 6. AppendReport.xaml

**Arguments**

| Name | Direction | Type | Default | Annotation |
|---|---|---|---|---|
| `in_ExtractedResultsDict` | In | Dictionary(String, String) | none | none |
| `in_ExcelFilePath` | In | String | none | none |
| `in_SheetName` | In | String | none | none |

**Variables**, scoped to A1, no defaults: `dataTable` (DataTable, the report as read) and `DataToAppend` (DataTable, the one new row).

**Structure**

```text
A1 Sequence: AppendReport - append expense decision to report
  A2 ReadRange: Read Range - get report columns
  A3 Assign: Assign - initialize data to append
  A4 AddDataRow: Add New Row with expense decision values
  A5 AppendRange: Append Range - report
```

**Activities**

**A1. AppendReport - append expense decision to report**

- `Sequence`, System.Activities. IdRef `Sequence_2`. Root.

**A2. Read Range - get report columns**

- `ReadRange`, UiPath.Excel.Activities. IdRef `ReadRange_3`. Inside A1.
- AddHeaders: `True`
- DataTable: `[dataTable]`
- SheetName: `[in_SheetName]` Meaning: The sheet name passed in.
- WorkbookPath: `[in_ExcelFilePath]` Meaning: The workbook path passed in.
- Range (`InArgument` `String`): `""` (a `Literal` element) Meaning: Empty text: the whole used range of the sheet (inferred).
- Explicitly empty (`{x:Null}`): Password, WorkbookPathResource.

**A3. Assign - initialize data to append**

- `Assign`, System.Activities. IdRef `Assign_1`. Inside A1.
- To (`OutArgument` `DataTable`): `[DataToAppend]`
- Value (`InArgument` `DataTable`): `[dataTable.Clone]` Meaning: An empty table with the same columns as the report.

**A4. Add New Row with expense decision values**

- `AddDataRow`, UiPath.System.Activities. IdRef `AddDataRow_2`. Inside A1.
- ArrayRow: `[dataTable.Columns.Cast(Of DataColumn)().[Select](Function(col) If(in_ExtractedResultsDict.ContainsKey(col.ColumnName), in_ExtractedResultsDict(col.ColumnName), String.Empty)).ToArray()]` Meaning: One value per report column, in column order: the dictionary entry with that column name, or empty text when there is none. `[Select]` is the VB way to write the LINQ method `Select`.
- DataTable: `[DataToAppend]`
- Explicitly empty (`{x:Null}`): DataRow.

**A5. Append Range - report**

- `AppendRange`, UiPath.Excel.Activities. IdRef `AppendRange_2`. Inside A1.
- DataTable: `[DataToAppend]`
- SheetName: `[in_SheetName]` Meaning: The sheet name passed in.
- WorkbookPath: `[in_ExcelFilePath]` Meaning: The workbook path passed in.
- Explicitly empty (`{x:Null}`): Password, WorkbookPathResource.

## 7. Data flow

| Value | Comes from | Goes to |
|---|---|---|
| `FullPath` | M2 | Paths in M4, M5, M6, M36, M52; log M56 |
| `expDT` | M4 | Loop M8 |
| `repDT` | M6 or M7, once per run | Skip check M11 |
| `claimId` | M10 | M11, M35, M37, M50, M51, M53, M55 |
| `claimAlready` | M11 | M12 |
| `empName` | M14 | M35, M51, M53 |
| `empEmail` | M15 | M50 |
| `mgrEmail` | M16 | M35 |
| `amount` | M17 | M24, M26, M35, M50, M51 |
| `category` | M18 | M19, M23, M35, M51 |
| `costCenter` | M19 | M23 only |
| `status` | M20, then M25, M40, M44 or M47 | M48, M50, M51, M53 |
| `decisionBy` | M21, then M28 or M31 | M35, M41, M45, M47, M51, M53 |
| `needsMgr` | M22, then M29 or M32 | M33 |
| `reason` | M23, then M41 or M45 | M50, M51 |
| `decDT` | M36, read again for each routed claim | M37 |
| `decisionVal` | M37 | M38, M42 |
| `resultsDict` | M51 | M52 |

**Sub-flow calls.** All arguments go in. Neither sub-flow returns a value.

| Call | Argument | Value |
|---|---|---|
| M35 to `SendMail` | `in_To`, `in_Subject`, `in_Body` | `mgrEmail`, request subject, request text |
| M50 to `SendMail` | `in_To`, `in_Subject`, `in_Body` | `empEmail`, decision subject, decision text |
| M52 to `AppendReport` | `in_ExtractedResultsDict`, `in_ExcelFilePath`, `in_SheetName` | `resultsDict`, report path, `Sheet1` |

Inside `AppendReport`: A2 fills `dataTable`; A3 and A4 read its columns; A4 adds the row to `DataToAppend`; A5 writes it to the workbook.

## 8. What the bot needs from outside

### Files

Paths are relative to the working directory. All sheets are named `Sheet1`, with headers in row 1.

| File | Use | Columns the bot uses | Columns it does not use |
|---|---|---|---|
| `Data/Expenses.xlsx` | Read | `Claim ID`, `Employee Name`, `Employee Email`, `Manager Email`, `Amount`, `Category` | `Description` |
| `Data/Decisions.xlsx` | Read, only when a claim is routed | `Claim ID`, `Decision` | `Reason` |
| `Reports/ExpenseReport.xlsx` | Read at the start if it exists; read and appended for each final decision | Read: `Claim ID` and the header row. Written: `Claim ID`, `Employee Name`, `Amount`, `Category`, `Status`, `Decision By`, `Reason` | none |

### Contents as shipped

| Claim | Amount in `Expenses.xlsx` | Category | In `Decisions.xlsx` | In the report |
|---|---|---|---|---|
| EXP2001 | 850 (text cell) | Meals | no | Approved, Policy |
| EXP2002 | 3500 (text cell) | Travel | APPROVED | Approved, Manager |
| EXP2003 | 7500 (text cell) | Equipment | APPROVED | Approved, Director |
| EXP2004 | 2700 (number cell) | Travel | no | Pending Manager approval |
| EXP2005 | 4500 (number cell) | Travel | no | Pending Manager approval |
| EXP2006 | 12000 (number cell) | Equipment | no | no |
| EXP2006, second row | 12000 (number cell) | Travel | no | no |

Amounts in the report are text such as `3,500.00`. All addresses in the claims workbook are the same example address.

A run on the shipped files skips the first five claims, sends two approval requests for EXP2006, mails no employee and adds no report row.

### Connections and applications

- One Integration Service connection for Gmail (connector `uipath-google-gmail`), set up outside the package.
- Access to the Gmail service.
- No screen automation. The Excel activities take a workbook path and stand in no Excel scope, so Excel itself is not needed **(inferred)**.
- No Orchestrator assets, queues or credentials. No trigger is described in the package.

### Values fixed in the workflows

Limits 1000 and 5000, the three category to cost centre pairs and `CC-000`, the file paths, the sheet name, the mail texts and the connection id. None is a setting or an argument.

## 9. Behaviour worth knowing

### Routes

| Case | Decision by | Approval mail | Employee mail | Report row | Final `reason` |
|---|---|---|---|---|---|
| Already in the report | not set | no | no | no | not set |
| 1000 or less | Policy | no | yes | yes, Approved | Category and cost centre |
| Above 1000, up to 5000, approved | Manager | yes | yes | yes, Approved | `Manager approved the claim` |
| Above 1000, up to 5000, rejected | Manager | yes | yes | yes, Rejected | `Manager rejected the claim` |
| Above 5000, approved or rejected | Director | yes | yes | yes | The same texts with `Director` |
| Above 1000, no usable decision | Manager or Director | yes | no | no | Category and cost centre, used nowhere |

- Exactly 1000 is auto-approved. Exactly 5000 goes to the manager. Zero and negative amounts are auto-approved.
- The director route uses the `Manager Email` column. There is no director address.
- The cost centre reaches the employee and the report only for auto-approved claims, inside `reason`. For the others the text is replaced.

### Pending decisions

- The bot does not wait. It reads the decision right after sending the request.
- The request is sent even when the decision is already in the workbook.
- A pending claim is not in the report, so every run sends the request again until a decision is found.
- A decision other than `APPROVED` or `REJECTED`, such as `Approve`, an empty cell or a typing error, counts as pending. Case and surrounding spaces do not matter.
- With several decision rows for a claim, the first one counts.

### Running again

- The skip rule looks at the claim id only, not at the status in the report. EXP2004 and EXP2005 are in the shipped report as pending, so they are skipped for good, even if a decision is added. The current workflow cannot write such a row; an earlier version probably did **(inferred)**.
- The report is read once, before the loop. Two rows with the same new claim id are both handled in one run. If EXP2006 gets a decision, two mails to the employee and two report rows follow.
- The employee mail goes out before the report row is written. If writing fails, for example because the workbook is open, the claim is not recorded and the mail is sent again on the next run **(inferred)**.
- Claim ids are compared after trimming and with case taken into account **(inferred: VB default comparison)**. The same comparison applies to categories, so `travel` gives `CC-000`.

### Files and paths

- The working directory decides where all files are. In Studio that is the project folder. On a robot it is normally the folder of the installed package, so the report would sit there and a new package version would start with the report it ships with **(inferred)**.
- A missing `Expenses.xlsx`, or a missing `Decisions.xlsx` with a routed claim, ends the run **(inferred)**.
- A missing report is handled in M5 to M7, but `AppendReport` still reads the report to learn its columns. No activity creates the workbook or its headers. Either A2 fails, or it returns no columns and no usable row can be written **(inferred)**. The report must exist with its header row for the bot to work.
- `AppendReport` follows the columns of the report. An extra column gets empty text. A renamed column gets empty text and its value is lost without an error.

### Bad data

- An amount that is empty or not a number makes M17 fail and ends the run **(inferred)**. A blank row inside the claims range does the same.
- The number format depends on the regional settings of the machine, for reading amounts stored as text and for writing `N2` amounts.
- A missing input column ends the run at the activity that reads it **(inferred)**.
- An empty or wrong address is not checked before sending.

### Errors

There is no Try Catch, Retry Scope, Throw or global exception handler. The first error in a claim ends the whole run, and later claims are not handled. Claims finished before it stay in the report.

### Log messages

M3 start, M53 per handled claim, M55 per skipped claim, M56 finish.

## 10. Where the descriptions differ from the workflows

| Statement | Where | Workflow |
|---|---|---|
| "Microsoft 365 mail communication" | `project.json`, `project.uiproj`, nuspec, `readme.md` title and text | Mail goes through Gmail (S2) |
| The employee is mailed for Approved, Rejected and Pending, and all are written to the report | `readme.md`, `ProcessOverview.md` step 4 and pipeline | Pending claims get neither (M48) |
| "logs every decision", "1 row / claim" | `ProcessOverview.md` | Only final decisions |
| Already processed claims are never mailed again; no duplicate mails or rows | `ProcessOverview.md` | True only for claims in the report. Approvers are mailed again for pending claims, and a claim id listed twice is handled twice |
| The connection id is in both Send Mail activities in `Main.xaml` | `readme.md` | There is one send activity, in `SendMail.xaml`. `Main` calls that workflow twice |
| The approver's Reason is part of the decision | `ProcessOverview.md` step 3 | The column is not used. The reason is a fixed text |
| Three sample claims, 850, 3500 and 7500 | `readme.md` | Seven rows, six claim ids |
| Decisions come from the manager; check the Outlook inbox | `readme.md` | One decision is for the director route; the sender is Gmail |
| 1000 – 5000 goes to the manager | both documents | Exactly 1000 is auto-approved, as the row above it in the documents says |
| Component list | `ProcessOverview.md` | `SendMail.xaml` is missing from it |
| "Else If amount <= 5000", "Else If decision REJECTED" | Display names M26, M42 | Ordinary If activities nested in an Else branch |
| "Await decision" | Display name M46 | Nothing waits. It only sets a status |
| `needsMgr`, "needs director" | Variable name, display name M32 | One flag serves both routes |

## 11. Counts

| Activity | Main | SendMail | AppendReport | Total |
|---|---|---|---|---|
| Assign | 26 | 0 | 1 | 27 |
| Sequence | 11 | 1 | 1 | 13 |
| If | 8 | 0 | 0 | 8 |
| LogMessage | 4 | 0 | 0 | 4 |
| ReadRange | 3 | 0 | 1 | 4 |
| InvokeWorkflowFile | 3 | 0 | 0 | 3 |
| ForEach | 1 | 0 | 0 | 1 |
| SendEmailConnections | 0 | 1 | 0 | 1 |
| AddDataRow | 0 | 0 | 1 | 1 |
| AppendRange | 0 | 0 | 1 | 1 |
| **Total** | **56** | **2** | **5** | **63** |

Activities without a DisplayName: 0. Three counts agree in every file: activities found by position in the tree, elements with a `DisplayName`, and elements with an `IdRef` attribute.

## 12. Where V as designed does not fit

| # | Gap in `v-design.md` | Evidence |
|---|---|---|
| 1 | The operators have no "less than or equal". `lessThan` alone moves the boundary | M24, M26 |
| 2 | A flow has no place for its own arguments. `inputs` and `outputs` belong to the bot | `SendMail` and `AppendReport` have three each |
| 3 | The scope of a variable is not tied to a flow | Variables belong to M1 and A1 |
| 4 | Nothing says which flow is the entry flow | `main` in `project.json` |
| 5 | Only `call` has a `result`. An `action` has no field for the variable it fills | M4, M6, M36, A2 fill a table |
| 6 | An `expr` is shown only as a condition. Action arguments, `call` arguments, loop sources and `var.set` values also need it, and must stay distinct from literal text | M19, M37, M51, M8, A4; literals M20, M52 |
| 7 | `trace` holds file and activity name only. An IdRef is not a safe replacement: `Assign_23` is on M7 and M51, `InvokeWorkflowFile_2` on M35 and M50. File plus position in the tree is unique. Display names are unique here, but nothing in UiPath enforces that | M7, M51, M35, M50 |
| 8 | No action for appending rows to a workbook, nor for copying a table's structure | A5, A3 |
| 9 | No connection as a kind of `credentials`. The package gives a connector and an id, not a connection name, so a name must be made up from the purpose | S2, `bindings_v2.json` |
| 10 | `files` has no defined fields. This bot needs the path, role, sheet, columns used and header row. The report is input, output and memory of past runs at once | M5, M6, A2, A5 |
| 11 | No place for the base folder of relative paths | M2 |
| 12 | Plain Sequences: it is not stated whether the importer keeps them as `sequence` steps or drops them. Dropped ones would appear as untraced activities | 13 Sequences |
| 13 | It is not stated whether an If nested in an Else becomes `elseIf`. If it does, the inner If still needs its own `trace` | M26, M42 |
| 14 | Action names are described as `group.verb`, but the `run` group lists `log`, `delay` and others without a group | M3 |

Fits without change: `if`, `forEach` and `call` as step kinds, `excel.readRange`, `email.send`, `table.addRow`, `var.set`, `run`, `dependencies` and `logging`.

## 13. Where the UiPath study is wrong or incomplete

| Section | Point | Evidence |
|---|---|---|
| 1 | Files not listed: `entry-points.json`, `bindings_v2.json`, `operate.json`, `package-descriptor.json`, `project.uiproj` | `source/content/` |
| 1, 11 | Section 1 calls `.settings/` mostly not needed, while section 11 uses it for defaults. It has `Debug`, `Release` and `Design` folders with one file per activity package, and can hold files for packages the project does not use | `.settings/` |
| 2 | Fields not listed: `excludedLoggedData`, `workflowSerialization`, `mustRestoreAllDependencies`, `pipType`, `robotVersion`, `netFrameworkLazyLoading`, `processOptions`, top-level `arguments` | `project.json` |
| 2, 7.1 | `modernBehavior` can be missing, so it cannot be relied on to tell the generation of activities | `project.json` |
| 5 | How expressions are written is not described: `[...]` is an expression, plain text is a literal, `{x:Null}` is explicitly empty, and `Literal` elements also occur. A value may be an attribute or a child element | M4, M20, M36 |
| 6 | It says every activity has `ContinueOnError`, `Timeout`, `DelayBefore` and `DelayAfter`. Assign, If, Sequence and the .NET ForEach do not have them **(inferred)**, and no activity here writes any | All 63 |
| 6 | A loop over table rows can be the .NET `ForEach` over `DataRow` with an expression, not For Each Row in Data Table | M8 |
| 8 | `UiPath.System.Activities.Runtime` is not listed. It takes the place of `UiPath.System.Activities` here | `project.json` |
| 8 | A version can be an exact pin in brackets, also of a preview | `[3.8.0-preview]` |
| 8 | The package of an activity cannot be read from its XML namespace: Excel and System activities share `http://schemas.uipath.com/workflow/activities`. The reader needs a table of activity names | M3, M4 |
| 10 | Integration Service connections are missing from the list. The package holds a reference to them, and the connection itself stays outside | S2, `bindings_v2.json` |
| new | `IdRef` is not unique within a file | M7 and M51, M35 and M50 |

Confirmed by this project: one workflow per file with a Sequence root, argument naming and directions, variables scoped to a container, `runtimeOptions` and `expressionLanguage`, Invoke Workflow File with arguments, and workbook activities that take a path.

## 14. Not known from the files

- The name and account of the Gmail connection, and how the bot is started.
- Whether the mail body is sent as plain text or HTML. No format is written.
- What Read Range in Excel package 3.4.1 does when the workbook is missing.
- The working directory of the robot that runs the bot.
