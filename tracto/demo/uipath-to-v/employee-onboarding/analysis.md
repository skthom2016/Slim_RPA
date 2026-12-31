# EmployeeOnboarding: analysis of the UiPath bot

Created: 2026-12-31 | Last updated: 2026-12-31

Source: `EmployeeOnboarding.1.0.3.nupkg`, unpacked in `source/`. Paths below are relative to
`source/content/`. Statements marked **(inferred)** follow from general knowledge of UiPath, .NET or
browsers. Nothing in the files states them, and the bot was not run.

## What the bot does

The bot reads new employees from an Excel workbook, one row each. For each one it makes a company
email address and a temporary password. If the employee has no folder yet, it creates three folders,
opens a local HR page in Microsoft Edge, fills in and submits the form, reads the page's message and
closes the page. It then appends a row to a report workbook. An employee whose folder already exists
is skipped.

| Workflow | Role | Activities |
|---|---|---|
| `Main.xaml` | Entry point. Reads, loops, decides, creates folders, calls the other two | 25 |
| `OnboardEmployee.xaml` | Fills in the HR page for one employee and returns its message | 14 |
| `AppendChecklist.xaml` | Appends one row to the report | 5 |

All three are sequences. There is no flowchart, state machine, Try Catch, Retry Scope or coded workflow.

## Project settings

### Identity and run settings

| Setting | Value | File |
|---|---|---|
| Name, package id, title | `EmployeeOnboarding` | `project.json`, nuspec |
| Version | `1.0.3` | `project.json`, nuspec |
| Description | "UI-based employee onboarding: fills a local HR portal in Edge, creates IT folders, generates credentials, writes onboarding report" | `project.json`, `project.uiproj`, nuspec |
| Entry workflow | `Main.xaml`, the only entry point, type `process`, no inputs or outputs | `project.json`, `entry-points.json`, `operate.json` |
| Expression language | `VisualBasic` | `project.json` |
| Target framework | `Windows`; `net8.0-windows7.0` in the nuspec | `project.json`, `operate.json`, nuspec |
| Studio version, schema version | `26.0.190.0`, `4.0` | `project.json` |
| Robot version | `26.0.204` | `project.json`, `operate.json` |
| Output type | `Process` | `project.json` |
| Attended | `isAttended: true` | `project.json`, `operate.json` |
| Needs user interaction | `requiresUserInteraction: false`, which declares a background process | `project.json`, `operate.json` |
| Long-running, pausable | `supportsPersistence: false`, `isPausable: false` | `project.json` |
| Picture in picture | `readyForPiP: false`, `startsInPiP: false`, `pipType: ChildSession` | `project.json` |
| Values kept out of logs | `excludedLoggedData`: `Private:*`, `*password*` | `project.json` |
| Other run options | `executionType: Workflow`, `workflowSerialization: NewtonsoftJson`, `autoDispose: false`, `netFrameworkLazyLoading: false`, `mustRestoreAllDependencies: true` | `project.json` |

The background setting does not agree with the workflow. The browser steps use real mouse and keyboard
input, which needs an interactive desktop **(inferred)**.

### Packages

| Package | Version | Used for |
|---|---|---|
| `UiPath.Excel.Activities` | `3.4.1` | Read Range, Append Range |
| `UiPath.System.Activities.Runtime` | `25.12.2` | Log, folders, process, data row, invoke |
| `UiPath.UIAutomation.Activities.Runtime` | `[24.10.7]` (exactly this version) | Browser steps |

### Orchestrator and Object Repository

- `bindings_v2.json` has an empty `resources` list. The workflows use no asset, queue, connection or bucket.
- `.objects/` holds only `.type` (`Library`) and `.metadata`. It defines no application, screen or element.
- `package-descriptor.json` only points to the three files `bindings_v2.json`, `entry-points.json` and `operate.json`.

### Activity defaults in `.settings`

`Debug` and `Release` are identical. `Design` holds only Studio editing options. The file names are
hashes; the setting names inside show which package they belong to. A default applies where an activity
does not set the property itself **(inferred)**.

| File | Setting | Value | Matters here because |
|---|---|---|---|
| `settings-1a5b880a.json` (classic UI) | `Generic.DelayBeforeMS` | `200` | Applies to every UI step except the three clicks |
| | `Generic.DelayAfterMS` | `300` | No UI step sets a delay after |
| | `Generic.TimeoutMS` | `30000` | Same as the value on every target |
| | `Generic.WaitForReady` | `INTERACTIVE` | Same as the value on every target |
| | `Generic.AlterIfDisabled` | `False` | No step sets it |
| | `KeyboardEvents.SimulateType`, `KeyboardEvents.SendWindowMessages` | `False`, `False` | Typing uses hardware events |
| | `KeyboardEvents.ClickBeforeTyping`, `KeyboardEvents.EmptyField` | `False`, `False` | Every Type Into sets `EmptyField` to `True` itself |
| | `MouseEvents.SimulateClick`, `MouseEvents.SendWindowMessages` | `False`, `False` | Clicks use hardware events |
| | `Browser.BrowserType` | `IE` | Overridden by `Edge` on Open Browser |
| | `Browser.NewSession`, `Browser.Private`, `Browser.Hidden` | `False` | Ordinary visible Edge window with the user's profile |
| | `Browser.CommunicationMethod`, `Browser.UserDataFolderMode` | `Native`, `Automatic` | How UiPath talks to Edge |
| | `Browser.OpenBrowserTimeoutSeconds` | `60` | Limit for opening the browser |
| | `Browser.EnableOpenBrowserRetry_Edge` | `False` | No second try |
| `settings-9e9290da.json` (System) | `InvokeWorkflowFile.Timeout` | `0` | Not set on either invoke |
| | `InvokeWorkflowFile.LogEntry`, `InvokeWorkflowFile.LogExit` | `No`, `No` | Sub-flow arguments, including the password, are not logged on entry |
| | `LogMessage.Level` | `Info` | No Log Message sets a level |
| `settings-afad0842.json` (Excel) | Excel window settings | | Not used. The Excel steps work on the file directly |
| `settings-a1b2dac1.json` (modern UI) | Delays, timeouts, verification | | Not used. The project has no modern UI activity |
| `settings-5190454b.json`, `settings-590bb27b.json` | Computer Vision, OCR | | Not used. All API keys are empty |

## Reading the workflow lists

- **Inside** gives the number of the parent activity.
- "Built in" means the default XAML namespace `http://schemas.microsoft.com/netfx/2009/xaml/activities` (Windows Workflow Foundation, `System.Activities`).
- `ui` means the namespace `http://schemas.uipath.com/workflow/activities`. Several packages share it, so the `.xaml` does not say which package an activity comes from. The packages given here come from general knowledge **(inferred)** and agree with the assemblies each file references.
- Square brackets around a value mark a VB.NET expression. A value without them is literal text.
- `{x:Null}` means the property is present but empty.
- Expressions are shown as they read after XML unescaping (`&quot;` as `"`, `&lt;` as `<`).
- Left out, because they concern only the designer: `sap:VirtualizedContainerService.HintSize`, and the view state entries `IsExpanded` and `IsAnnotationDocked`. The namespace and assembly import lists are left out too; they contain no custom library.

## Workflow: Main.xaml

**Arguments:** none.

**Variables:** all belong to activity 1 (`Sequence_1`), so all keep their value between employees. None has a default or an annotation.

| Variable | Type | Holds |
|---|---|---|
| `FullPath` | String (`x:String`) | Project folder, ending in `/` |
| `empDT` | DataTable (`sd:DataTable`) | The employee sheet |
| `empName` | String | Employee name |
| `empId` | String | Employee id |
| `dept` | String | Department |
| `empEmail` | String | Generated email address |
| `empPassword` | String | Generated temporary password. Sensitive |
| `confirmationText` | String | Message from the HR page |
| `resultsDict` | `scg:Dictionary(x:String, x:String)` | Report row, column name to value. Contains the password |

The loop also has the item `row`, a DataRow, declared by the loop and visible only inside it.

**Activities**

| No. | Inside | Type | Package | DisplayName | IdRef |
|---|---|---|---|---|---|
| 1 | root | `Sequence` | Built in | Main - Employee Onboarding (UI-based, local HR portal) | `Sequence_1` |
| 2 | 1 | `Assign` | Built in | Assign - project root path | `Assign_1` |
| 3 | 1 | `ui:LogMessage` | System | Log Message - start | `LogMessage_1` |
| 4 | 1 | `ui:KillProcess` | System | Kill Process - close any running Edge | `KillProcess_1` |
| 5 | 1 | `ui:ReadRange` | Excel | Read Range - Employees.xlsx | `ReadRange_1` |
| 6 | 1 | `ForEach` | Built in | For Each employee | `ForEach_1` |
| 7 | 6 | `Sequence` | Built in | Onboard employee | `Sequence_2` |
| 8 | 7 | `Assign` | Built in | Assign - employee details | `Assign_2` |
| 9 | 7 | `Assign` | Built in | Assign - employee id | `Assign_4` |
| 10 | 7 | `Assign` | Built in | Assign - department | `Assign_5` |
| 11 | 7 | `Assign` | Built in | Assign - company email | `Assign_6` |
| 12 | 7 | `Assign` | Built in | Assign - temp password | `Assign_7` |
| 13 | 7 | `ui:LogMessage` | System | Log Message - onboarding employee | `LogMessage_2` |
| 14 | 7 | `If` | Built in | If employee not already onboarded | `If_1` |
| 15 | 14, Then | `Sequence` | Built in | Then - onboard new employee | `Sequence_3` |
| 16 | 15 | `ui:CreateDirectory` | System | Create Folder - employee home | `CreateDirectory_1` |
| 17 | 15 | `ui:CreateDirectory` | System | Create Folder - Documents | `CreateDirectory_2` |
| 18 | 15 | `ui:CreateDirectory` | System | Create Folder - Payroll | `CreateDirectory_3` |
| 19 | 15 | `ui:InvokeWorkflowFile` | System | OnboardEmployee - Invoke Workflow File (fill HR portal) | `InvokeWorkflowFile_1` |
| 20 | 15 | `Assign` | Built in | Assign - build report row dictionary | `Assign_8` |
| 21 | 15 | `ui:InvokeWorkflowFile` | System | AppendChecklist - Invoke Workflow File | `InvokeWorkflowFile_2` |
| 22 | 15 | `ui:LogMessage` | System | Log Message - onboarding done | `LogMessage_3` |
| 23 | 14, Else | `Sequence` | Built in | Else - already onboarded | `Sequence_4` |
| 24 | 23 | `ui:LogMessage` | System | Log Message - skip already onboarded | `LogMessage_5` |
| 25 | 1 | `ui:LogMessage` | System | Log Message - finish | `LogMessage_4` |

No activity in this file has an annotation.

**Properties and expressions**

- **1 Sequence.** Holds the variables above. No other property.
- **2 Assign.** To (String): `[FullPath]`. Value (String): `[Directory.GetCurrentDirectory()+"/"]`. The folder the bot runs in, with a slash added.
- **3 LogMessage.** Message: `["EmployeeOnboarding started. Reading employee list..."]`. Fixed text. No `Level`, so `Info`.
- **4 KillProcess.** `ProcessName`: `msedge` (literal). `ContinueOnError`: `True`. Ends running Edge processes. An error here does not stop the bot.
- **5 ReadRange.**
  - `WorkbookPath`: `[FullPath+"Data/Employees.xlsx"]`. The employee workbook in the project folder.
  - `SheetName`: `Sheet1` (literal).
  - `Range`: a String `Literal` with an empty value. The whole used range.
  - `AddHeaders`: `True`. The first row gives the column names.
  - `DataTable` (output): `[empDT]`.
- **6 ForEach.** Item type `sd:DataRow`, item name `row`. `Values`: `[empDT.AsEnumerable().Cast(Of DataRow)()]`. Every row of the employee table, top to bottom.
- **7 Sequence.** The loop body. No other property.
- **8 Assign.** To (String): `[empName]`. Value (String): `[row("Employee Name").ToString.Trim]`. The row's name without spaces at the ends.
- **9 Assign.** To (String): `[empId]`. Value (String): `[row("Employee ID").ToString.Trim]`. The row's id without spaces at the ends.
- **10 Assign.** To (String): `[dept]`. Value (String): `[row("Department").ToString.Trim]`. The row's department without spaces at the ends.
- **11 Assign.** To (String): `[empEmail]`. Value (String): `[empName.Replace(" ", ".").ToLower + "@globalcorp.com"]`. The name with each space turned into a dot, in small letters, then the company domain. "Rahul Verma" gives `rahul.verma@globalcorp.com`.
- **12 Assign.** To (String): `[empPassword]`. Value (String): `["Wel@" + empId]`. The fixed text `Wel@` and the employee id.
- **13 LogMessage.** Message: `["Onboarding: " + empName + " (" + empId + ") - " + dept]`. Name, id and department. It is logged before the check, so also for an employee who is then skipped.
- **14 If.** Condition: `[Not Directory.Exists(FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_"))]`. True when the folder `Data/Onboarded/<id>_<name with underscores>` does not exist.
- **15 Sequence.** The Then branch. No other property.
- **16 CreateDirectory.** `Path`: `[FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_")]`. The employee's folder, the same path as in the condition. `ContinueOnError`: `{x:Null}`. `Output`: `{x:Null}`.
- **17 CreateDirectory.** `Path`: `[FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_")+"/Documents"]`. Its `Documents` subfolder. `ContinueOnError`: `{x:Null}`. `Output`: `{x:Null}`.
- **18 CreateDirectory.** `Path`: `[FullPath+"Data/Onboarded/"+empId+"_"+empName.Replace(" ","_")+"/Payroll"]`. Its `Payroll` subfolder. `ContinueOnError`: `{x:Null}`. `Output`: `{x:Null}`.
- **19 InvokeWorkflowFile.** `WorkflowFileName`: `OnboardEmployee.xaml` (literal). `UnSafe`: `False`, so it runs in the same process **(inferred)**. `ArgumentsVariable`: `{x:Null}`. Arguments, all String:

  | Argument | Direction | Value | Meaning |
  |---|---|---|---|
  | `in_Name` | In | `[empName]` | Name |
  | `in_EmployeeId` | In | `[empId]` | Id |
  | `in_Department` | In | `[dept]` | Department |
  | `in_Email` | In | `[empEmail]` | Generated email address |
  | `in_Password` | In | `[empPassword]` | Generated password |
  | `in_PortalUrl` | In | `["file:///" + FullPath.Replace("\","/") + "portal/HRPortal.html"]` | The page as a file URL, with backslashes turned into slashes |
  | `out_Confirmation` | Out | `[confirmationText]` | The page's message, stored in `confirmationText` |

- **20 Assign.** To (`scg:Dictionary(x:String, x:String)`): `[resultsDict]`. Value (same type): `[New Dictionary(Of String, String) From { {"Employee Name", empName}, {"Employee ID", empId}, {"Department", dept}, {"Company Email", empEmail}, {"Temp Password", empPassword}, {"Portal Confirmation", confirmationText}, {"Status", "Onboarded"} }]`. The report row by column name. `Status` is always the text `Onboarded`.
- **21 InvokeWorkflowFile.** `WorkflowFileName`: `AppendChecklist.xaml` (literal). `UnSafe`: `False`. `ArgumentsVariable`: `{x:Null}`. Arguments:

  | Argument | Direction | Type | Value | Meaning |
  |---|---|---|---|---|
  | `in_ExtractedResultsDict` | In | `scg:Dictionary(x:String, x:String)` | `[resultsDict]` | The report row |
  | `in_ExcelFilePath` | In | `x:String` | `[FullPath+"Reports/OnboardingReport.xlsx"]` | The report workbook |
  | `in_SheetName` | In | `x:String` | `Sheet1` (literal) | The report sheet |

- **22 LogMessage.** Message: `["Onboarded " + empName + " - portal says: " + confirmationText]`. Name and page message.
- **23 Sequence.** The Else branch. No other property.
- **24 LogMessage.** Message: `[empName + " (" + empId + ") is already onboarded - skipping."]`. Name and id.
- **25 LogMessage.** Message: `["EmployeeOnboarding finished. Report: " + FullPath + "Reports/OnboardingReport.xlsx"]`. Runs once, after the loop.

## Workflow: OnboardEmployee.xaml

**Arguments:** none has a default.

| Argument | Direction | Type | Annotation |
|---|---|---|---|
| `in_Name` | In | `InArgument(x:String)` | Employee full name. |
| `in_EmployeeId` | In | `InArgument(x:String)` | none |
| `in_Department` | In | `InArgument(x:String)` | none |
| `in_Email` | In | `InArgument(x:String)` | Generated company email. |
| `in_Password` | In | `InArgument(x:String)` | Generated temporary password. |
| `in_PortalUrl` | In | `InArgument(x:String)` | file:/// URL of the local HR portal page. |
| `out_Confirmation` | Out | `OutArgument(x:String)` | Confirmation message shown by the portal after submit. |

**Variables:** `confirmationText`, String (`x:String`), belongs to activity 1, no default. It is separate from the variable of the same name in `Main.xaml`.

**Activities**

| No. | Inside | Type | Package | DisplayName | IdRef |
|---|---|---|---|---|---|
| 1 | root | `Sequence` | Built in | OnboardEmployee - fill HR portal in Edge | `Sequence_1` |
| 2 | 1 | `ui:OpenBrowser` | UIAutomation | Open Browser - HR Onboarding Portal | `OpenBrowser_1` |
| 3 | 1 | `ui:TypeInto` | UIAutomation | Type Into - Employee Full Name | `TypeInto_1` |
| 4 | 1 | `ui:TypeInto` | UIAutomation | Type Into - Employee ID | `TypeInto_2` |
| 5 | 1 | `ui:SelectItem` | UIAutomation | Select Item - Department | `SelectItem_1` |
| 6 | 1 | `ui:TypeInto` | UIAutomation | Type Into - Company Email | `TypeInto_3` |
| 7 | 1 | `ui:TypeInto` | UIAutomation | Type Into - Temporary Password | `TypeInto_4` |
| 8 | 1 | `ui:Click` | UIAutomation | Click - Laptop checkbox | `Click_1` |
| 9 | 1 | `ui:Click` | UIAutomation | Click - Access Card checkbox | `Click_2` |
| 10 | 1 | `ui:Click` | UIAutomation | Click - Submit Onboarding button | `Click_3` |
| 11 | 1 | `ui:GetFullText` | UIAutomation | Get Text - portal confirmation | `GetText_1` |
| 12 | 1 | `ui:LogMessage` | System | Log Message - portal confirmation | `LogMessage_1` |
| 13 | 1 | `Assign` | Built in | Assign - return confirmation | `Assign_1` |
| 14 | 1 | `ui:CloseApplication` | UIAutomation | Close Application - HR portal (auto-close browser) | `CloseApplication_1` |

**Properties and expressions**

Every target (activities 3 to 11 and 14) has `TimeoutMS` `30000`, `WaitForReady` `INTERACTIVE`,
`ClippingRegion` `{x:Null}` and `Element` `{x:Null}`. Only the selector differs.

- **1 Sequence.** Annotation: "Opens the local HR Onboarding Portal in Edge and fills the onboarding form via UI automation." Holds the variable above.
- **2 OpenBrowser.** `BrowserType`: `Edge`. `Url`: `[in_PortalUrl]`, the page address passed in. `UiBrowser` (output): `{x:Null}`, so the browser is not kept in a variable. It has no body: the later steps sit after it, not inside it, and find the window by their own selector.
- **3 TypeInto.** `Text`: `[in_Name]`, the name. `EmptyField`: `True`, clears the field first. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='empName' tag='INPUT' />`
- **4 TypeInto.** `Text`: `[in_EmployeeId]`, the id. `EmptyField`: `True`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='empId' tag='INPUT' />`
- **5 SelectItem.** `Item`: `[in_Department]`, the department to choose. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='dept' tag='SELECT' />`
- **6 TypeInto.** `Text`: `[in_Email]`, the email address. `EmptyField`: `True`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='empEmail' tag='INPUT' />`
- **7 TypeInto.** `Text`: `[in_Password]`, the password. `EmptyField`: `True`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='empPassword' tag='INPUT' />`
- **8 Click.** `DelayBefore`: `1500`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='chkLaptop' tag='INPUT' />`
- **9 Click.** `DelayBefore`: `1500`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='chkCard' tag='INPUT' />`
- **10 Click.** `DelayBefore`: `1000`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='btnSubmit' tag='BUTTON' />`
- **11 GetFullText.** `Text` (output, `x:String`): `[confirmationText]`. Selector: `<html app='msedge.exe' title='HR Onboarding Portal' /><webctrl id='confirmPanel' tag='DIV' />`
- **12 LogMessage.** Message: `["Portal confirmation: " + confirmationText]`. The page's message. No `Level`, so `Info`.
- **13 Assign.** To (`x:String`): `[out_Confirmation]`. Value (`x:String`): `[confirmationText]`. Returns the message to `Main.xaml`.
- **14 CloseApplication.** Selector: `<html app='msedge.exe' title='HR Onboarding Portal' />`. Closes the page found by its title.

## Workflow: AppendChecklist.xaml

**Arguments:** none has a default or an annotation.

| Argument | Direction | Type |
|---|---|---|
| `in_ExtractedResultsDict` | In | `InArgument(scg:Dictionary(x:String, x:String))` |
| `in_ExcelFilePath` | In | `InArgument(x:String)` |
| `in_SheetName` | In | `InArgument(x:String)` |

**Variables:** both belong to activity 1 and have no default.

| Variable | Type | Holds |
|---|---|---|
| `dataTable` | `sd:DataTable` | The report as it is now. Only its columns are used |
| `DataToAppend` | `sd:DataTable` | A table with the same columns and one new row |

**Activities**

| No. | Inside | Type | Package | DisplayName | IdRef |
|---|---|---|---|---|---|
| 1 | root | `Sequence` | Built in | AppendChecklist - append onboarding row to report | `Sequence_2` |
| 2 | 1 | `ui:ReadRange` | Excel | Read Range - get report columns | `ReadRange_3` |
| 3 | 1 | `Assign` | Built in | Assign - initialize data to append | `Assign_1` |
| 4 | 1 | `ui:AddDataRow` | System | Add New Row with onboarding values | `AddDataRow_2` |
| 5 | 1 | `ui:AppendRange` | Excel | Append Range - report | `AppendRange_2` |

No activity in this file has an annotation.

**Properties and expressions**

- **1 Sequence.** Holds the variables above. No other property.
- **2 ReadRange.** `WorkbookPath`: `[in_ExcelFilePath]`. `SheetName`: `[in_SheetName]`. `Range`: a String `Literal` (`x:String`) with an empty value, the whole used range. `AddHeaders`: `True`. `DataTable` (output): `[dataTable]`. `Password`: `{x:Null}`. `WorkbookPathResource`: `{x:Null}`.
- **3 Assign.** To (`sd:DataTable`): `[DataToAppend]`. Value (`sd:DataTable`): `[dataTable.Clone]`. A copy with the report's columns and no rows.
- **4 AddDataRow.** `DataTable`: `[DataToAppend]`. `DataRow`: `{x:Null}`. `ArrayRow`: `[dataTable.Columns.Cast(Of DataColumn)().[Select](Function(col) If(in_ExtractedResultsDict.ContainsKey(col.ColumnName), in_ExtractedResultsDict(col.ColumnName), String.Empty)).ToArray()]`. For each report column in order, the value of the same name from the dictionary, or empty text if there is none.
- **5 AppendRange.** `WorkbookPath`: `[in_ExcelFilePath]`. `SheetName`: `[in_SheetName]`. `DataTable`: `[DataToAppend]`. `Password`: `{x:Null}`. `WorkbookPathResource`: `{x:Null}`. Adds the row below the existing data and saves the file.

## Browser actions

Every selector starts with `<html app='msedge.exe' title='HR Onboarding Portal' />`. The page's
`<title>` is exactly `HR Onboarding Portal`. The table gives the second part only. Numbers refer to
`OnboardEmployee.xaml`. All selectors are matched; none is missing from the page.

| No. | Action | Selector, second part | Element in `portal/HRPortal.html` | Input method in effect | Delay before / after (ms) |
|---|---|---|---|---|---|
| 2 | Open page | none | The page itself | Edge, through the UiPath extension | not on the activity |
| 3 | Type name | `<webctrl id='empName' tag='INPUT' />` | `input`, type `text`, label "Employee Full Name" | Hardware events | 200 / 300 |
| 4 | Type id | `<webctrl id='empId' tag='INPUT' />` | `input`, type `text`, label "Employee ID" | Hardware events | 200 / 300 |
| 5 | Choose department | `<webctrl id='dept' tag='SELECT' />` | `select`, label "Department" | No input method property on the activity | 200 / 300 |
| 6 | Type email | `<webctrl id='empEmail' tag='INPUT' />` | `input`, type `text`, label "Company Email" | Hardware events | 200 / 300 |
| 7 | Type password | `<webctrl id='empPassword' tag='INPUT' />` | `input`, type `password`, label "Temporary Password" | Hardware events | 200 / 300 |
| 8 | Click | `<webctrl id='chkLaptop' tag='INPUT' />` | `input`, type `checkbox`, label "Laptop" | Hardware events | 1500 / 300 |
| 9 | Click | `<webctrl id='chkCard' tag='INPUT' />` | `input`, type `checkbox`, label "Access Card" | Hardware events | 1500 / 300 |
| 10 | Click | `<webctrl id='btnSubmit' tag='BUTTON' />` | `button`, type `submit`, text "Submit Onboarding" | Hardware events | 1000 / 300 |
| 11 | Read text | `<webctrl id='confirmPanel' tag='DIV' />` | `div`, no label, hidden until submit | Reads full text, no input | 200 / 300 |
| 14 | Close page | none, window only | The page itself | None | 200 / 300 |

- Timeout is 30,000 ms and wait-for-ready is `INTERACTIVE` for activities 3 to 11 and 14. Open Browser has neither; the project setting gives it 60 seconds.
- The delays 1500 and 1000 are on the activities. The 200 and 300, and hardware events, come from `.settings` **(inferred)** to apply because the activities do not set them.
- The labels of the four text fields and the department are plain `label` elements without a `for` attribute, so the page does not link them to their fields. The checkbox labels enclose their checkboxes and are linked. A tool that finds fields by label must use the ids for the text fields and the department.

### Values the page accepts

- **Department:** `Finance`, `IT`, `HR`, `Operations`, `Sales`. The first option, "-- Select department --", has an empty value.
- **Name, id, email, password:** any text. The page checks no format, length or required mark in the HTML.
- **Checkboxes:** both start unticked.

### What the page does on submit

The form calls `submitForm()`. It trims the name and the email.

1. If name, email or department is empty, it shows the red text `ERROR: Please fill Employee Name, Department and Company Email.` and stops. An empty id or password is not reported.
2. Otherwise it notes the ticked equipment and resets the form.
3. It shows the green text `SUCCESS: Onboarding request submitted for <name> (<id>) - <department> - <email> - equipment: <Laptop, Access Card or none>.`

It always returns `false`, so the browser does not leave the page. Nothing is sent or stored. The
script reads the password but does not use it. The message appears at once, in the same script call.

## Data flow

| Value | Made in | Goes to |
|---|---|---|
| Project folder `FullPath` | `Main` 2 | Employee workbook path, folder paths, page URL, report path, final log |
| Name `empName` | `Main` 8, column `Employee Name` | Email, folder name, logs 13, 22 and 24, `in_Name`, report `Employee Name` |
| Id `empId` | `Main` 9, column `Employee ID` | Password, folder name, logs 13 and 24, `in_EmployeeId`, report `Employee ID` |
| Department `dept` | `Main` 10, column `Department` | Log 13, `in_Department`, report `Department` |
| Email `empEmail` | `Main` 11, from the name | `in_Email`, report `Company Email`. It is also part of the page message |
| Password `empPassword` | `Main` 12, from the id | See below |
| Page message | `OnboardEmployee` 11 | Log 12, `out_Confirmation`, then `confirmationText` in `Main`, log 22, report `Portal Confirmation` |
| Status | Fixed text in `Main` 20 | Report `Status` |

`OnboardEmployee` returns one value, `out_Confirmation`. `AppendChecklist` returns nothing.

### The temporary password

It is made in one place, `Main` 12 (`Assign_7`): `Wel@` followed by the employee id. Anyone who knows
the id knows the password. The id is in the folder name, the logs and the page message.

| Where | How |
|---|---|
| `Main` 12, variable `empPassword` | Plain String, not a SecureString |
| `Main` 19 to argument `in_Password` | Plain String |
| `OnboardEmployee` 7 | Typed into `empPassword` with an ordinary Type Into. The field hides the characters on screen |
| `Main` 20, variable `resultsDict`, key `Temp Password` | Plain text |
| `Main` 21 to argument `in_ExtractedResultsDict` | Plain text |
| `AppendChecklist` 4, table `DataToAppend` | Plain text |
| `AppendChecklist` 5, report column `Temp Password` | **Stored in clear in `Reports/OnboardingReport.xlsx`** and kept there |

- No Log Message contains it, and the page does not show it in its message.
- `dataTable` also holds the passwords of earlier employees, because the whole report is read.
- `excludedLoggedData` lists `*password*`. That fits the names `empPassword` and `in_Password`. The names `resultsDict`, `in_ExtractedResultsDict`, `DataToAppend` and `dataTable` do not match. Whether their contents could appear in a verbose log is not shown by the files.

## What the bot needs from outside

### Files and folders

All are under the current folder at run time.

| Path | Use | In the package |
|---|---|---|
| `Data/Employees.xlsx`, `Sheet1` | Read once at the start | Yes |
| `Data/Onboarded/<id>_<name>/`, with `Documents` and `Payroll` | Created per employee; its existence is the "done" mark | No. The folder `Data/Onboarded` is not in the package |
| `portal/HRPortal.html` | The HR page | Yes |
| `Reports/OnboardingReport.xlsx`, `Sheet1` | Read and appended to per employee | Yes. It must exist with its headers |

### Workbook contents

**`Data/Employees.xlsx`** has one sheet, `Sheet1`, range A1:C2. All three columns are read.

| Employee Name | Employee ID | Department |
|---|---|---|
| Rahul Verma | EMP1002 | IT |

**`Reports/OnboardingReport.xlsx`** has one sheet, `Sheet1`, with these columns in order: `Employee Name`,
`Employee ID`, `Department`, `Company Email`, `Temp Password`, `Portal Confirmation`, `Status`. They
match the seven dictionary keys exactly. Only the column names are used by the bot. The file holds two
identical data rows for Rahul Verma, EMP1002, including the password. The sheet's recorded range is
A1:G2, although it holds three rows.

### Machine

- Microsoft Edge, with the UiPath browser extension enabled and allowed to open file URLs (`readme.md`).
- An interactive, unlocked desktop, because clicks and typing use hardware events **(inferred)**.
- All Edge windows can be lost: the bot ends `msedge` at the start.
- Write access to `Data/` and `Reports/`. The report must not be open in Excel **(inferred)**.
- Microsoft Excel is not needed. The read and append activities take a file path and sit in no Excel scope **(inferred)**.
- No internet, sign-in, Orchestrator asset, queue or mail connection.

## Behaviour worth knowing

### Repeat runs

- An employee counts as done when the folder `<id>_<name>` exists. The report and the page are not consulted.
- The same row twice in the input is handled once; the second is skipped.
- A changed name or id gives a new folder name, so the employee is onboarded again.
- The two identical report rows show that the folder check and the report can disagree.
- The paths depend on the current folder. If the robot runs a published package from its own package folder, a new version starts without `Data/Onboarded` and with the shipped report, so everyone is onboarded again **(inferred)**.

### Order of effects for one employee

1. Three folders are created.
2. Edge opens, the form is filled in and submitted, the message is read, the page is closed.
3. The report row is appended.

Edge is ended once, before the loop, not once per employee. The page is opened and closed for each employee.

### Failure halfway

- There is no Try Catch or retry. An error in any activity except Kill Process stops the whole run, and later employees are not handled **(inferred)**.
- The folder is created first. If a later step fails, the next run finds the folder and skips the employee. That employee then has no report row, and possibly no submission. Someone must delete the folder to repeat the work.
- If only the append fails, the form has been submitted but the report has no row.
- After a failure in the browser steps the page stays open. The next run ends Edge.

### Bad data

| Case | Result |
|---|---|
| The page answers `ERROR: ...` | Not noticed. The bot never checks the text. The row says `Onboarded`, with the error under `Portal Confirmation` |
| Name empty | Email `@globalcorp.com`, folder `<id>_`, page answers `ERROR`, report says `Onboarded` |
| Id empty | Password `Wel@`, folder `_<name>`. The page accepts it |
| Department not in the page's list | Select Item fails and the run stops, with the folder already made **(inferred)** |
| Department empty | Not known. If Select Item does not fail, the page answers `ERROR` |
| Department in other letter case | Not known |
| Two employees with the same name | Same email address, different folders |
| Two employees with the same id | Same password, different folders |
| Several spaces inside a name | Several dots in the email, several underscores in the folder name |
| Characters not allowed in a folder name, or `/` in the name or id | Create Folder fails or makes nested folders **(inferred)** |
| A completely empty row inside the used range | If Read Range returns it, it is treated as an employee without name and id |
| An input column missing or renamed | The run stops at the first row that reads it **(inferred)** |
| No data rows | The loop does nothing. Only the start and finish messages are logged |
| A report column missing | That value is dropped without a message |
| An extra report column | It gets empty text |
| Report file missing | Read Range fails after the form was submitted **(inferred)** |

### Other points

- A click on a checkbox changes its state; it does not set it. This works because the page is freshly opened with both boxes unticked.
- Both checkboxes are always ticked. Equipment does not come from the input.
- The final log appears even when every employee was skipped, and gives no counts.
- Skipping is logged at `Info`, like all other messages.

## Descriptions that differ from the workflows

| Where | It says | The workflows do |
|---|---|---|
| `ProcessOverview.md`, step 4 | The robot "verifies the submission was accepted" | The text is read, logged and stored. It is not checked |
| `ProcessOverview.md`, whole file | No mention of skipping employees already onboarded; "Every onboarding is appended"; "Fully offline and repeatable" | Existing employees are skipped, so a second run with the same rows does nothing |
| `ProcessOverview.md`, "How to run" | Close Edge before running again | `Main` 4 ends Edge itself. `readme.md` says so correctly |
| `ProcessOverview.md`, "Option B" | Runs `EmployeeOnboarding.1.0.4.nupkg` | This package is 1.0.3 |
| `readme.md`, Troubleshooting | The `onbForm.reset()` correction came in v1.0.4 | The page in this 1.0.3 package already has it |
| `readme.md`, Troubleshooting | With no data rows, a warning in the style of "No invoice PDFs found" | No such message exists, and no message uses the warning level |
| `ProcessOverview.md`, `readme.md` | Runs from `D:\EmployeeOnboardingDemo`; setup "already done on this machine" | The path is taken from the current folder. The setup belongs to each machine |
| `ProcessOverview.md`, "How to run" | "headless publish + run" | Edge opens visibly and needs a desktop |
| `readme.md`, Prerequisites | Packages `System.Activities`, `UIAutomation.Activities` | The project names their `.Runtime` packages |
| `Main` 8, "Assign - employee details" | Employee details | Sets only the name |
| `project.json` | `requiresUserInteraction: false` | The bot works on a visible browser with hardware events |

## Counts

### What is counted

An activity is an element inside the workflow root that meets all of these:

1. It is in the built-in activities namespace or the `ui` namespace.
2. Its element name has no dot. A name with a dot, such as `If.Then` or `Assign.To`, is a property of its parent.
3. It is not one of the helper elements `Variable`, `InArgument`, `OutArgument`, `InOutArgument`, `ActivityAction`, `DelegateInArgument`, `DelegateOutArgument`, `Literal`, `AssemblyReference` or `ui:Target`.

The root `Activity` element, `x:Members`, import lists and view state are not counted. The two
`Literal` elements hold the empty range of the two Read Range activities; they are values, not steps.

A script applied this rule to the three files. The total equals the number of elements that carry a
`WorkflowViewState.IdRef` attribute, which the rule does not use: 25, 14 and 5.

### Result

| Activity type | `Main` | `OnboardEmployee` | `AppendChecklist` | Total |
|---|---|---|---|---|
| `Sequence` | 4 | 1 | 1 | 6 |
| `Assign` | 7 | 1 | 1 | 9 |
| `If` | 1 | | | 1 |
| `ForEach` | 1 | | | 1 |
| `ui:LogMessage` | 5 | 1 | | 6 |
| `ui:KillProcess` | 1 | | | 1 |
| `ui:CreateDirectory` | 3 | | | 3 |
| `ui:InvokeWorkflowFile` | 2 | | | 2 |
| `ui:ReadRange` | 1 | | 1 | 2 |
| `ui:AddDataRow` | | | 1 | 1 |
| `ui:AppendRange` | | | 1 | 1 |
| `ui:OpenBrowser` | | 1 | | 1 |
| `ui:TypeInto` | | 4 | | 4 |
| `ui:SelectItem` | | 1 | | 1 |
| `ui:Click` | | 3 | | 3 |
| `ui:GetFullText` | | 1 | | 1 |
| `ui:CloseApplication` | | 1 | | 1 |
| **Total** | **25** | **14** | **5** | **44** |

All 44 have a DisplayName. Not counted, but present: 12 variables, 10 arguments of the two called
workflows, 10 targets.

## Where V does not fit this bot

| Point in `v-design.md` | Evidence in this bot |
|---|---|
| **A sensitive value made by the bot has no place.** `credentials` holds references only, and `variables` has no mark for sensitive values. | `empPassword` is computed, typed, passed on and stored. It needs a mark on variables, arguments, dictionary keys and report columns |
| **The rule against secrets could reject a correct document.** A value that looks like a secret is an error. | The expression `"Wel@" + empId` must be recorded, or the bot cannot be rebuilt |
| **Sub-flows have no arguments or variables of their own.** `inputs` and `outputs` belong to the bot, and a flow has only `id`, `type` and content. | Two called flows have 10 arguments. `confirmationText` exists in two flows with separate scopes |
| **`call` has one `result`.** | `out_Confirmation` must be mapped by name to `confirmationText`. A flow with several outputs needs a map |
| **No operator for "does not exist".** There is `exists`, but no `notExists` and no `not`, and nothing says whether it tests a file, a folder or an element. | `Main` 14: `Not Directory.Exists(...)` |
| **An expression is defined for conditions only.** The examples show plain text and `${...}` as arguments. | Almost every argument here is an expression. `"Sheet1"` as text and `in_SheetName` as an expression must be told apart |
| **Actions are missing.** Without a name, a well-understood step becomes `opaque`. | Kill Process (`app.close` closes one window and is needed for `CloseApplication`), Append Range, and copying a table's columns (`Clone`) |
| **Defaults of the project have no place.** `settings` is for values the bot reads. A step cannot say whether its delay is its own or a default. | Delays 200 and 300, hardware events and the 60-second browser limit come from `.settings` |
| **`ui.click` and `ui.check` differ in effect.** | `OnboardEmployee` 8 and 9 click the checkboxes. The intent is "tick"; the implementation is "change the state" |
| **Wait-for-ready has no field.** | `WaitForReady="INTERACTIVE"` on ten targets |
| **`run` holds one value per question.** | Declared: no user interaction. Needed: a desktop. Both should be kept |
| **Needs of the machine have no place.** `dependencies` is for packages and connectors. | Edge, its extension, "Allow access to file URLs", closed Edge windows |
| **`files` has no role or name pattern.** | Input, output, shipped page, and folders made per employee, which also mark the work as done |
| **`trace` names file and activity only.** DisplayNames are unique here by chance and can be empty in other bots. | `IdRef` is unique inside each file and should be kept. It repeats between files: `Assign_1` is in all three |
| **An argument has no note.** `note` belongs to a step. | Five arguments of `OnboardEmployee` have annotations |
| **Values kept out of logs have no place.** | `excludedLoggedData` |

These parts fit as designed: nested `sequence`, `if` and `forEach`; `web.open`, `ui.type`, `ui.select`,
`ui.readText`, `folder.create`, `excel.readRange`, `table.addRow`, `log` and `var.set`; `target` with
`describe` and a UiPath selector; `delayBeforeMs`, `delayAfterMs`, `timeoutMs` and `continueOnError`.

## Corrections to the UiPath study

| Section | The study says | This project shows |
|---|---|---|
| 1 | Lists the project's files | Missing from the list: `entry-points.json`, `operate.json`, `bindings_v2.json`, `package-descriptor.json`, `project.uiproj` |
| 1 | `.objects/` holds applications, screens and elements | It can exist with only `.type` and `.metadata`. Its presence does not mean the bot uses the Object Repository |
| 1 | `.settings/` is mostly not needed | It decides the input method, delays and log level where an activity does not set them. Section 11 of the study says this correctly |
| 2, 7.1 | `designOptions.modernBehavior` says which generation of UI activities is used | The field is absent. The generation must be read from the activities; here all are classic |
| 2 | Lists the fields of `project.json` | Not listed: `runtimeOptions.excludedLoggedData`, `pipType`, `robotVersion`, `workflowSerialization`, `mustRestoreAllDependencies`; top-level `arguments`, `projectId`; `designOptions.processOptions` |
| 2 | `requiresUserInteraction` false means a background process | That is what is declared. The workflow can still need a desktop, so it must be checked against the activities |
| 6 | "Every activity" has `ContinueOnError`, `Timeout`, `DelayBefore` and `DelayAfter` | Properties appear only when set. The timeout is on the inner `ui:Target` as `TimeoutMS`, and `DelayBefore` is on the activity, in milliseconds. The built-in activities show none of them |
| 6 | For Each Row in Data Table loops over rows | Rows can also be looped with a plain `ForEach` over `empDT.AsEnumerable()` with item type `DataRow` |
| 7.1 | Classic steps sit in a container such as Open Browser | Open Browser can stand alone with no body, followed by steps with full selectors |
| 7.1, 8 | Lists of activities | Missing: Close Application, Kill Process |
| 7.1 | Get Text | The element name is `ui:GetFullText`, while its IdRef is `GetText_1`. The DisplayName or IdRef does not give the type |
| 7.3 | Lists input methods | Hardware events are written nowhere on the activity: they apply when `SimulateType`, `SimulateClick` and `SendWindowMessages` are absent and the project default is `False` |
| 8 | Packages `UiPath.System.Activities`, `UiPath.UIAutomation.Activities` | The names can end in `.Runtime`. A version in brackets, `[24.10.7]`, means exactly that version |
| 8 | For each activity, record its package | The `.xaml` does not give it. System, Excel and UI Automation activities share one namespace. A lookup table is needed |
| 11 | Project defaults are in `.settings/` | Confirmed. There is one folder each for `Debug`, `Release` and `Design`, and one file per package with a hashed name. Classic values are in milliseconds, modern values in seconds. Files exist for features the bot does not use |

Confirmed by this project: the package is a zip with `content/` and a nuspec; arguments are in
`x:Members`, variables on their container; VB.NET expressions; selectors made of `html` and `webctrl`;
annotations on activities and arguments. The compiled files under `lib/` are not in this package.

Section 12 of the study stays open: this bot has no modern target, no Object Repository reference, no
flowchart, no state machine and no Orchestrator item.

A reader also has to handle a byte order mark: the nuspec, the `.settings` files and
`.objects/.metadata` start with one, `project.json` and the workflows do not.

## Not established from the files

- How Select Item treats an empty department or other letter case.
- Whether Kill Process affects only the current user's Edge processes.
- The delay between typed keys. No activity or classic setting gives it.
- The current folder at run time when the package is started by a robot.
- Whether Append Range writes after the last used row or after the report's outdated recorded range.
- The delays of Open Browser. The activity sets none, and the files do not show whether the general defaults apply to it.
