# Employee Onboarding: V to Power Platform

Created: 2026-12-31 | Last updated: 2026-12-31

Source: [employee-onboarding.v.json](../../v-to-neelirpa/employee-onboarding/employee-onboarding.v.json), today's
behaviour. Facts about Power Platform: [power-platform-study.md](../../../docs/v-design/power-platform-study.md)
("study"). Nothing here has been run in Power Platform.

PAD = Power Automate for desktop.

## 1. Shape

**One desktop flow, `EmployeeOnboarding`, started by hand in PAD. No cloud flow.**

| Subflow | From V flow | Content |
|---|---|---|
| Main | Main | Log, end Edge, read the employees, loop, folder check, folders, calls |
| OnboardEmployee | OnboardEmployee | Open the page, fill the form, read the message, close the page |
| AppendChecklist | AppendChecklist | Add one row to the report |

- **Why a desktop flow:** every step touches the PC: Edge with a local page, local folders, local workbooks. V has no
  trigger, mail, approval or queue, so nothing needs a cloud flow.
- **Why no cloud flow around it:** the PC has Windows Home, and a cloud flow cannot start a desktop flow there (study 5).
- **Why subflows:** each V sub-flow is called from one place and shares the variables. Subflows see all variables
  of the flow, so inputs such as `in_Name` are not needed; `empName` is used directly.
- **Classic expressions, Power Fx off.** The Robin text below does not fit a Power Fx flow.

| Other shape | Why not |
|---|---|
| **Runner-up:** the same desktop flow, started by a small cloud flow | Right when a time or an event starts the bot. Needs Windows Pro or Enterprise, a registered machine and Premium. The desktop flow stays as it is |
| Three desktop flows with Run desktop flow | Each V sub-flow has one caller; three flows to publish for no gain |
| Cloud flow with OneDrive and Excel Online (Business) for folders and report | The web form still needs the PC, and the report is a range, not a table |

## 2. Steps

| State | Meaning |
|---|---|
| direct | A ready action does it, with what is on the PC today |
| needs setup | A ready action does it, after something in section 4 is prepared |
| needs redesign | No action does it |
| cannot be tested here | Can be built, but not run on this PC |

The component is the desktop flow for every row. The Robin text is in section 3 under the same step id.

| V step | Subflow | Action (group) | Detail | State |
|---|---|---|---|---|
| main-2 | Main | Set variable (Variables) | Input `RootFolder` in place of the current folder, plus a backslash | needs setup |
| main-3 | Main | Write text to file (File) | See "Log" below | direct |
| main-4 | Main | If process, Terminate process (System) | `msedge`; on error: continue. Ends every Edge window of the PC | direct |
| main-5 | Main | Launch Excel, Set active Excel worksheet, Read from Excel worksheet, Close Excel (Excel) | Read-only, all values, plain text, first line has the column names | direct |
| main-6 | Main | For each (Loops) | Over the rows of `empDT`, in sheet order | direct |
| main-8 | Main | Trim text (Text) | Column `Employee Name`, both ends | direct |
| main-9 | Main | Trim text (Text) | Column `Employee ID` | direct |
| main-10 | Main | Trim text (Text) | Column `Department` | direct |
| main-11 | Main | Replace text, Change text case (Text), Set variable | Space to dot, lower case, `@`, input `EmailDomain` | needs setup |
| main-12 | Main | Set variable (Variables) | `PasswordPrefix + empId`; both variables sensitive | needs setup |
| main-13 | Main | Write text to file (File) | Before the folder check, as in V | direct |
| main-14 | Main | If folder exists (Folder), Else | "Doesn't exist" | direct |
| main-16 | Main | Create folder (Folder) | First creates `Data\Onboarded` when it is missing: the parent folder must exist | direct |
| main-17 | Main | Create folder (Folder) | `Documents` | direct |
| main-18 | Main | Create folder (Folder) | `Payroll` | direct |
| main-19 | Main | Replace text (Text), Run subflow (Flow control) | Makes the `file:///` address, then calls OnboardEmployee | direct |
| main-20 | Main | Set variable (Variables) | Only the status is new. The other six values are variables already; AppendChecklist reads them by column name | direct |
| main-21 | Main | Run subflow (Flow control) | AppendChecklist | direct |
| main-22 | Main | Write text to file (File) | | direct |
| main-24 | Main | Write text to file (File) | In the Else part | direct |
| main-25 | Main | Write text to file (File) | After the loop | direct |
| onboard-2 | OnboardEmployee | Launch new Microsoft Edge (Browser automation) | New instance, browser extension, wait 60 s for the page | needs setup |
| onboard-3 | OnboardEmployee | Wait for web page content, Populate text field on web page | Replace text, emulated typing. Skipped when the name is empty | needs setup |
| onboard-4 | OnboardEmployee | Populate text field on web page | As above, for the id | needs setup |
| onboard-5 | OnboardEmployee | Set drop-down list value on web page | Select options by name, no regular expression | needs setup |
| onboard-6 | OnboardEmployee | Populate text field on web page | | needs setup |
| onboard-7 | OnboardEmployee | Populate text field on web page | Text is the sensitive variable `empPassword` | needs setup |
| onboard-8 | OnboardEmployee | Set check box state on web page | Checked. Sets the box; the click of V would clear a ticked one | needs setup |
| onboard-9 | OnboardEmployee | Set check box state on web page | Checked | needs setup |
| onboard-10 | OnboardEmployee | Press button on web page | | needs setup |
| onboard-11 | OnboardEmployee | Get details of element on web page | Attribute Own Text; repeated for up to 30 s while it is empty | needs setup |
| onboard-12 | OnboardEmployee | Write text to file (File) | | direct |
| onboard-13 | OnboardEmployee | None of its own | `confirmationText` is visible in Main | direct |
| onboard-14 | OnboardEmployee | Close web browser (Browser automation) | Closes this window only | direct |
| append-2 | AppendChecklist | Launch Excel, Set active Excel worksheet, Get first free column/row from Excel worksheet, Read from Excel worksheet (Excel) | Reads the header row only, so earlier passwords are not loaded | direct |
| append-3 | AppendChecklist | None of its own | Cells are written directly; no table in between | direct |
| append-4 | AppendChecklist | Loop (Loops), Switch, Case (Conditionals) | For each column the value of that name, or empty | direct |
| append-5 | AppendChecklist | Write to Excel worksheet, Close Excel (Excel) | In the first free row; save on close | direct |

| State | Steps |
|---|---|
| direct | 25 |
| needs setup | 13 |
| needs redesign | 0 |
| cannot be tested here | 0 |
| All | 38 |

### Design points

| Point | Choice | Reason |
|---|---|---|
| Log | A text file, `Reports\onboarding-log.txt`, added to on each run, without a time | **Log message** is premium, holds 128 characters and shows only in the portal. The lines of main-22 and onboard-12 are longer. Microsoft: AR/logging |
| Typing | Emulated, not physical keys | The page has no key handling. Emulated typing needs no focus and does not depend on the keyboard layout. V uses real keys |
| Waits of V (200 to 1500 ms, limit 30 s) | One wait for the button, up to 30 s; no fixed pauses | The page is local and does not change while it is filled |
| Password | `empPassword`, `PasswordPrefix` and `CellValue` are marked as sensitive | A copy into another variable is not sensitive by itself, so each one is marked. Values are kept out of the run history only with an organisation premium account (Microsoft: DF/manage-variables) |
| `PasswordPrefix + empId` | An expression, not text with `%PasswordPrefix%%empId%` | `%%` inside a text stands for one percent sign |
| Report cells | Written one by one | Order and names follow the header, as in append-4 |
| Excel | The report is opened and closed per employee | As in V; a finished employee is saved before the next one starts |
| Errors | No handling, except at main-4 | As in V: any other error stops the run |

## 3. Robin text

To be pasted per subflow, without the comment lines if the designer refuses them. If one action is refused, the whole
paste fails: then paste smaller blocks.

| Mark | Source of the form |
|---|---|
| K | Public list of PAD actions, tested by its author by pasting into PAD 2.74: https://github.com/JoeG592/pad-robin-action-kb (CC BY 4.0). Not from Microsoft |
| E | Public solution export: https://github.com/AgniusBartninkas/power-automate-desktop-framework |
| N | Not confirmed |

Microsoft documents the actions and their settings, but publishes no page with their Robin form. No line below is from
Microsoft. The statements `SET`, `IF`, `ELSE`, `SWITCH`, `CASE`, `LOOP`, `CALL`, `EXIT LOOP`, `WAIT` and `ON ERROR` are E.
A mark at the end of a comment covers the lines under it; the values filled in are untested.

### Main

```
# main-2 (E)
SET FullPath TO $'''%RootFolder%\\'''
SET LogFile TO $'''%FullPath%Reports\\onboarding-log.txt'''
SET ReportFile TO $'''%FullPath%Reports\\OnboardingReport.xlsx'''
# main-3 (K)
File.WriteText File: LogFile TextToWrite: $'''EmployeeOnboarding started. Reading employee list...''' AppendNewLine: True IfFileExists: File.IfFileExists.Append Encoding: File.FileEncoding.UTF8
# main-4 (K; empty ON ERROR block: E)
IF (System.IfProcess.ProcessIsRunning ProcessName: $'''msedge''') THEN
    System.TerminateProcess.TerminateProcessByName ProcessName: $'''msedge'''
    ON ERROR

    END
    WAIT (System.WaitForProcess.ProcessToStop ProcessName: $'''msedge''') FOR 10
    ON ERROR

    END
END
# main-5 (K)
Excel.LaunchExcel.LaunchAndOpen Path: $'''%FullPath%Data\\Employees.xlsx''' Visible: True ReadOnly: True LoadAddInsAndMacros: False Instance=> EmployeesExcel
Excel.SetActiveWorksheet.ActivateWorksheetByName Instance: EmployeesExcel Name: $'''Sheet1'''
Excel.ReadFromExcel.ReadAllCells Instance: EmployeesExcel GetCellContentsMode: Excel.GetCellContentsMode.PlainText FirstLineIsHeader: True RangeValue=> empDT
Excel.CloseExcel.Close Instance: EmployeesExcel
# main-6 (E)
LOOP FOREACH CurrentRow IN empDT
    # main-8 (K)
    Text.Trim Text: CurrentRow['Employee Name'] TrimOption: Text.TrimOption.Both TrimmedText=> empName
    # main-9 (K)
    Text.Trim Text: CurrentRow['Employee ID'] TrimOption: Text.TrimOption.Both TrimmedText=> empId
    # main-10 (K)
    Text.Trim Text: CurrentRow['Department'] TrimOption: Text.TrimOption.Both TrimmedText=> dept
    # main-11 (K)
    Text.Replace.ReplaceText Text: empName TextToFind: $''' ''' IgnoreCase: False ReplaceWith: $'''.''' ActivateEscapeSequences: False ComparisonType: Text.TextComparisonType.Ordinal Result=> DottedName
    Text.ChangeCase Text: DottedName NewCase: Text.CaseOption.LowerCase Result=> LowerName
    SET empEmail TO $'''%LowerName%@%EmailDomain%'''
    # main-12 (E)
    SET empPassword TO PasswordPrefix + empId
    # main-13 (K)
    File.WriteText File: LogFile TextToWrite: $'''Onboarding: %empName% (%empId%) - %dept%''' AppendNewLine: True IfFileExists: File.IfFileExists.Append Encoding: File.FileEncoding.UTF8
    # main-14 (K)
    Text.Replace.ReplaceText Text: empName TextToFind: $''' ''' IgnoreCase: False ReplaceWith: $'''_''' ActivateEscapeSequences: False ComparisonType: Text.TextComparisonType.Ordinal Result=> FolderPart
    SET EmployeeFolder TO $'''%FullPath%Data\\Onboarded\\%empId%_%FolderPart%'''
    IF (Folder.IfFolderExists.DoesNotExist Path: EmployeeFolder) THEN
        # main-16 (K)
        IF (Folder.IfFolderExists.DoesNotExist Path: $'''%FullPath%Data\\Onboarded''') THEN
            Folder.Create FolderPath: $'''%FullPath%Data''' FolderName: $'''Onboarded''' Folder=> OnboardedFolder
        END
        Folder.Create FolderPath: $'''%FullPath%Data\\Onboarded''' FolderName: $'''%empId%_%FolderPart%''' Folder=> NewEmployeeFolder
        # main-17 (K)
        Folder.Create FolderPath: EmployeeFolder FolderName: $'''Documents''' Folder=> DocumentsFolder
        # main-18 (K)
        Folder.Create FolderPath: EmployeeFolder FolderName: $'''Payroll''' Folder=> PayrollFolder
        # main-19 (K)
        Text.Replace.ReplaceText Text: FullPath TextToFind: $'''\\''' IgnoreCase: False ReplaceWith: $'''/''' ActivateEscapeSequences: False ComparisonType: Text.TextComparisonType.Ordinal Result=> UrlPath
        SET PortalUrl TO $'''file:///%UrlPath%portal/HRPortal.html'''
        CALL OnboardEmployee
        # main-20 (E)
        SET ReportStatus TO $'''Onboarded'''
        # main-21 (E)
        CALL AppendChecklist
        # main-22 (K)
        File.WriteText File: LogFile TextToWrite: $'''Onboarded %empName% - portal says: %confirmationText%''' AppendNewLine: True IfFileExists: File.IfFileExists.Append Encoding: File.FileEncoding.UTF8
    ELSE
        # main-24 (K)
        File.WriteText File: LogFile TextToWrite: $'''%empName% (%empId%) is already onboarded - skipping.''' AppendNewLine: True IfFileExists: File.IfFileExists.Append Encoding: File.FileEncoding.UTF8
    END
END
# main-25 (K)
File.WriteText File: LogFile TextToWrite: $'''EmployeeOnboarding finished. Report: %ReportFile%''' AppendNewLine: True IfFileExists: File.IfFileExists.Append Encoding: File.FileEncoding.UTF8
```

### OnboardEmployee

The action forms are K. The element after `Control:` written as text is **N** for all lines except the form itself:
see section 5.

```
# onboard-2 (K)
WebAutomation.LaunchEdge.LaunchEdge Url: PortalUrl WindowState: WebAutomation.BrowserWindowState.Normal ClearCache: False ClearCookies: False WaitForPageToLoadTimeout: 60 Timeout: 60 BrowserInstance=> Browser
# onboard-3 (K, element N)
WAIT (WebAutomation.WaitForWebPageContent.WebPageToContainElement BrowserInstance: Browser Control: $'''button[id="btnSubmit"]''') FOR 30
IF IsNotEmpty(empName) THEN
    WebAutomation.PopulateTextField.PopulateTextField BrowserInstance: Browser Control: $'''input[id="empName"]''' Text: empName Mode: WebAutomation.PopulateTextMode.Replace EmulateTyping: True UnfocusAfterPopulate: False WaitForPageToLoadTimeout: 60
END
# onboard-4 (K, element N)
IF IsNotEmpty(empId) THEN
    WebAutomation.PopulateTextField.PopulateTextField BrowserInstance: Browser Control: $'''input[id="empId"]''' Text: empId Mode: WebAutomation.PopulateTextMode.Replace EmulateTyping: True UnfocusAfterPopulate: False WaitForPageToLoadTimeout: 60
END
# onboard-5 (K, element N)
WebAutomation.SetDropDownListValue.SetDropDownListValueByName BrowserInstance: Browser Control: $'''select[id="dept"]''' OptionNames: dept UseRegularExpression: False WaitForPageToLoadTimeout: 60
# onboard-6 (K, element N)
WebAutomation.PopulateTextField.PopulateTextField BrowserInstance: Browser Control: $'''input[id="empEmail"]''' Text: empEmail Mode: WebAutomation.PopulateTextMode.Replace EmulateTyping: True UnfocusAfterPopulate: False WaitForPageToLoadTimeout: 60
# onboard-7 (K, element N)
WebAutomation.PopulateTextField.PopulateTextField BrowserInstance: Browser Control: $'''input[id="empPassword"]''' Text: empPassword Mode: WebAutomation.PopulateTextMode.Replace EmulateTyping: True UnfocusAfterPopulate: False WaitForPageToLoadTimeout: 60
# onboard-8 (K, element N)
WebAutomation.SetCheckboxState.SetCheckboxState BrowserInstance: Browser Control: $'''input[id="chkLaptop"]''' State: WebAutomation.CheckboxState.Checked WaitForPageToLoadTimeout: 60
# onboard-9 (K, element N)
WebAutomation.SetCheckboxState.SetCheckboxState BrowserInstance: Browser Control: $'''input[id="chkCard"]''' State: WebAutomation.CheckboxState.Checked WaitForPageToLoadTimeout: 60
# onboard-10 (K, element N)
WebAutomation.PressButton.PressButton BrowserInstance: Browser Control: $'''button[id="btnSubmit"]''' WaitForPageToLoadTimeout: 60
# onboard-11 (K, element N)
SET confirmationText TO $''''''
LOOP TryNo FROM 1 TO 30 STEP 1
    WebAutomation.GetDetailsOfElement BrowserInstance: Browser Control: $'''div[id="confirmPanel"]''' AttributeName: $'''Own Text''' AttributeValue=> confirmationText
    IF IsNotEmpty(confirmationText) THEN
        EXIT LOOP
    END
    WAIT 1
END
# onboard-12 (K)
File.WriteText File: LogFile TextToWrite: $'''Portal confirmation: %confirmationText%''' AppendNewLine: True IfFileExists: File.IfFileExists.Append Encoding: File.FileEncoding.UTF8
# onboard-13: no action; confirmationText is read in Main
# onboard-14 (K)
WebAutomation.CloseWebBrowser BrowserInstance: Browser
```

### AppendChecklist

```
# append-2 (K)
Excel.LaunchExcel.LaunchAndOpen Path: ReportFile Visible: True ReadOnly: False LoadAddInsAndMacros: False Instance=> ReportExcel
Excel.SetActiveWorksheet.ActivateWorksheetByName Instance: ReportExcel Name: $'''Sheet1'''
Excel.GetFirstFreeColumnRow Instance: ReportExcel FirstFreeColumn=> FirstFreeColumn FirstFreeRow=> FirstFreeRow
Excel.ReadFromExcel.ReadCells Instance: ReportExcel StartColumn: 1 StartRow: 1 EndColumn: FirstFreeColumn - 1 EndRow: 1 GetCellContentsMode: Excel.GetCellContentsMode.PlainText FirstLineIsHeader: False RangeValue=> HeaderTable
# append-3: no action; the cells are written directly
# append-4 (E)
LOOP ColumnNo FROM 1 TO FirstFreeColumn - 1 STEP 1
    SET ColumnName TO HeaderTable[0][ColumnNo - 1]
    SET CellValue TO $''''''
    SWITCH ColumnName
        CASE = $'''Employee Name'''
            SET CellValue TO empName
        CASE = $'''Employee ID'''
            SET CellValue TO empId
        CASE = $'''Department'''
            SET CellValue TO dept
        CASE = $'''Company Email'''
            SET CellValue TO empEmail
        CASE = $'''Temp Password'''
            SET CellValue TO empPassword
        CASE = $'''Portal Confirmation'''
            SET CellValue TO confirmationText
        CASE = $'''Status'''
            SET CellValue TO ReportStatus
    END
    # append-5 (K)
    IF IsNotEmpty(CellValue) THEN
        Excel.WriteToExcel.WriteCell Instance: ReportExcel Value: CellValue Column: ColumnNo Row: FirstFreeRow
    END
END
Excel.CloseExcel.CloseAndSave Instance: ReportExcel
```

## 4. Set up before the first run

| No. | What | Who |
|---|---|---|
| 1 | The empty flow `EmployeeOnboarding` in the test solution: desktop flow, Power Fx off, with one Set variable action; subflows `OnboardEmployee` and `AppendChecklist` | Developer |
| 2 | Input variables, type text: `RootFolder`, `EmailDomain`, `PasswordPrefix`. The last one is sensitive and has no default value | Developer or prepared files |
| 3 | Mark `empPassword` and `CellValue` as sensitive in the Variables pane. The list of sensitive variables is not part of the pasted text | Developer |
| 4 | The Power Automate extension in Edge (PAD: Tools, Browser extensions), in the Edge profile that opens by default | Developer |
| 5 | In `edge://extensions`, details of that extension: "Allow access to file URLs" on | Developer |
| 6 | The nine elements of section 5, only if text selectors do not work | Developer |
| 7 | `node check.js reset sample` or `edges`: makes the test folder and prints its path for `RootFolder` | Session |
| 8 | Before each run: save the work in Edge, because main-4 closes all its windows. Close both workbooks. Leave mouse and keyboard alone | Developer |

Values for the test: `EmailDomain` is `example.com`. For daily use it is `globalcorp.com`, the domain in V (rule r2).
`PasswordPrefix` is the fixed prefix in main-12 of V, typed at the start of the run. A default value would be readable in
the flow definition.

`RootFolder` has no backslash at the end, no space and no `#` or `%` (it becomes part of a web address), and is not in a
folder synced by OneDrive.

Seen on the PC, read-only: Excel is installed (`EXCEL.EXE`, version 16.0, 64-bit). PAD is the Microsoft Store
version, 1.0.2182.0 as package number. Neither of the two extension ids that Microsoft links for Edge was found in the five Edge
profiles. Edge was running.

## 5. Screen elements

All elements are on one page, and each has an `id`. The labels are not tied to the text fields, so the `id` is used.

| Name in the flow | Selector | Step |
|---|---|---|
| Employee Full Name | `input[id="empName"]` | onboard-3 |
| Employee ID | `input[id="empId"]` | onboard-4 |
| Department | `select[id="dept"]` | onboard-5 |
| Company Email | `input[id="empEmail"]` | onboard-6 |
| Temporary Password | `input[id="empPassword"]` | onboard-7 |
| Laptop | `input[id="chkLaptop"]` | onboard-8 |
| Access Card | `input[id="chkCard"]` | onboard-9 |
| Submit Onboarding | `button[id="btnSubmit"]` | onboard-3, onboard-10 |
| Message | `div[id="confirmPanel"]` | onboard-11 |

1. **First try: the selector as text**, as in section 3. It needs no capture. The public list pastes
   `Control: $'''body'''` without an error for reading an element and for checking the page, and lists it as the example
   for the type web element. Whether it also works for the fields, the buttons and at run time is **not confirmed**.
2. **Otherwise: captured elements.** In PAD open UI elements, Add UI element, and capture the nine on the open page with
   Ctrl and click. The message panel is hidden until the form is submitted, so submit once by hand first. Put them under
   one screen named `HR Onboarding Portal`, rename them as in the table, and edit each selector so that only the tag
   and the `id` remain. The Robin form is then `Control: appmask['HR Onboarding Portal']['Employee ID']`.
3. **If neither works:** Run JavaScript function on web page fills the form by `id`. The page checks nothing while
   typing. The password would then stand in the text of the script action, so this is the last choice.

## 6. What Power Platform needs and V does not say

| Need | State in V |
|---|---|
| Where the files are | "Current folder" (question q10). A desktop flow has no such folder, so it is an input |
| That a missing parent folder is created too | `folder.create` does not say it; in the source `Data/Onboarded` need not exist |
| That empty text may be typed | Not said. PAD marks the text as required, so the step is skipped; the page opens empty |
| That the log is read by someone, and where | Only the texts. It decides between a file and Log message |
| Which name of Edge profile is used | Not said. It decides where the extension must be |
| That report values are text | Not said. Excel turns an id such as `1002` into a number |
| That the prefix of the password is a secret | Stands in clear text in the formula of main-12 |
| Whether Excel may be used on the PC | V has `excel.readRange` and `excel.appendRange`, which in the source need no Excel program; the PAD actions do |
| What closes Excel and Edge after an error | V has no error handling. After an error in AppendChecklist the report stays open in Excel, and the next run opens it read-only or fails |

## 7. Questions for the developer

Open in V and marked as blocking. A flow built now follows today's behaviour:

| V question | Built as |
|---|---|
| q1: portal answers with an error | Message is stored, status stays `Onboarded` |
| q2: is the local page the real target | The local page |
| q3: employee stopped halfway | Skipped by the next run |
| q4: password in clear text in the report | Written, as today |
| q7: empty values, unknown department | Used without a check; an unknown department stops the run |
| q8: two employees with the same name | Both get the same address |

For Power Platform:

1. May the flow close every Edge window at the start (also V question q12)? A portal session open in Edge is closed
   as well. The flow opens a window of its own, so main-4 may not be needed here.
2. Is it accepted that the password prefix is typed at the start of each run?
3. Is a log file next to the report enough, or must the log be in the portal (Premium, 128 characters per line)?
4. Will the bot later start by itself? Then it needs a PC with Windows Pro or Enterprise and a Premium licence.
5. May an Excel window appear during the run, or must it be hidden?

## 8. Not confirmed

| No. | Point | How to find out | If it fails |
|---|---|---|---|
| 1 | Launch new Microsoft Edge accepts a `file:///` address, and the extension works on it. No Microsoft page about PAD says so | Run onboard-2 and onboard-3 alone | Browser interaction method WebDriver, or serve the folder `portal` on `http://localhost` and change the line `SET PortalUrl` |
| 2 | A selector written as text works at run time | As above | Section 5, way 2 |
| 3 | Excel keeps a value that starts with `@` as text: `@globalcorp.com` or `@example.com` for an employee without a name (row EMP3007) | Set `edges` | Write it with an apostrophe in front |
| 4 | Get first free column/row gives row 4 for the sample report, whose recorded range ends at row 2 | Set `sample` | Get first free row on column, column A |
| 5 | Own Text keeps two spaces inside a name | Set `edges`, EMP3005 | Both forms are accepted by the comparison |
| 6 | An empty cell is read as empty text in plain text mode | Set `edges`, EMP3007 and the row without an id | Test with IsEmpty before Trim text |
| 7 | Edge opens a new window without a "restore pages" message after main-4 | First run | Leave out main-4, or end Edge normally |
| 8 | The installed PAD version knows "plain text" as a way to read cells (new in 2.58). Its version number could not be read from the package | Help, About in PAD | `ReadAsText: True` in place of `GetCellContentsMode` |
| 9 | Pasted text keeps comments and is accepted at all by the designer | First paste | Enter the actions by hand from section 2 |
| 10 | Selecting a department that is not offered fails with an error | A test of its own | Compare `dept` with the five names first |
| 11 | Unpublished flow runs from the designer ask for inputs without a default value | First run | Run from the console, where the input dialog is documented |

Sources: https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/webautomation ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/excel ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/folder ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/system ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/text ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/logging ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/manage-variables ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/variable-data-types ,
https://learn.microsoft.com/en-us/power-automate/desktop-flows/install-browser-extensions . Extension setting for file addresses, described for
another tool's Edge extension: https://docs.uipath.com/studio/standalone/latest/user-guide/enable-access-to-file-urls-and-inprivate-mode
