# Writing a desktop flow: `flows/<key>.robin`

Created: 2026-12-31 | Last updated: 2026-12-31

What to use for a V step is in [actions.md](actions.md) and [steps.md](steps.md). This file gives the exact text of Robin, the script language of
Power Automate for desktop. UI elements are in [ui-elements.md](ui-elements.md).

| Mark | Meaning |
|---|---|
| `verified` | Ran in Power Platform |
| `seen in an export` | The action with these parameters stands in a public export of a desktop flow |
| `not run` | Form from the [action list by Joe Green](https://github.com/JoeG592/pad-robin-action-kb) ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)), whose lines were pasted into designer 2.74 without an error. Values changed |

**Also `verified`** (one test flow, attended run): the lines below for deduplicating and sorting a list, custom objects and JSON, data table rows, columns and cells, `LOOP WHILE`, `ELSE IF`, `CASE >`, trim, case, replace, subtext, crop, regex, pad, number conversion and rounding, dates, CSV read and write, folder, copy, rename, zip, `GetPathPart`, `File.IfFile.Exists`, PowerShell and DOS scripts, a named error with `REPEAT`.

**Do not invent an action or a parameter.** When it is not here, look in that list. When it is not there either, say so and let the
developer add the action once in the designer, select it, copy it and paste the text here. Forms differ between versions.

## Contents

[The file](#the-file) · [Values](#values) · [Conditions and loops](#conditions-and-loops) · [Subflows](#subflows-and-other-flows) · [Errors](#errors) ·
[Variables, lists, tables](#variables-lists-tables) · [Text and date](#text-and-date) · [Files and folders](#files-and-folders) · [CSV](#csv) ·
[Excel](#excel) · [Browser](#browser) · [Windows applications](#windows-applications) · [Keyboard and mouse](#keyboard-and-mouse) ·
[Programs and scripts](#programs-and-scripts) · [HTTP](#http) · [Mail](#mail) · [Database](#database) · [PDF](#pdf) ·
[OCR and images](#ocr-and-images) · [Messages and input](#messages-and-input) · [SAP](#sap) · [Settings and log](#settings-and-log)

## The file

- Only statements. **No header**: `build-solution.js` writes the lines with `@@`, `IMPORT`, `@SENSITIVE`, `@INPUT` and `@OUTPUT` from `solution.json`.
- Inputs and outputs are used as ordinary variables with the names from `solution.json`. Set each output on every path.
- The main part comes first, all `FUNCTION` blocks after it.
- One statement per line. Indent with 4 spaces. UTF-8; the builder sets the line ends.
- `# main-2, main-3: text` or `# added: text` stands directly above the actions it covers and holds until the next one.
- `# text` is a comment, `/# text over several lines #/` too. `**REGION name` and `**ENDREGION` fold a part in the designer.
- `DISABLE` before an action switches it off.
- The tokens `{{flow:<key>}}` and `{{env:<key>}}` become the id of a desktop flow and the schema name of an environment variable.

## Values

`verified`: `SET`, number, text with a variable, path with `\\`. The rest `not run`.

```robin
SET Count TO 2
SET Price TO 19.5
SET IsReady TO True
SET Empty TO $''''''
SET Greeting TO $'''Row %Count% of %Total%'''
SET Path TO $'''C:\\Work\\In\\%FileName%'''
SET Share TO $'''\\\\server\\share\\In'''
SET Name TO $'''Order \'A\' for 10%%'''
SET Sum TO Price * Count + 1
SET FullName TO FirstName + LastName
SET Last TO Items[Items.Count - 1]
SET FirstThree TO Items[:3]
SET Cell TO Row['Amount']
SET InText TO $'''Amount: %Row['Amount']%, double: %Price * 2%'''
```

| Rule | Right | Wrong |
|---|---|---|
| Text stands in `$'''...'''` | `$'''Open'''` | `"Open"` |
| `%...%` **only inside a text** | `SET B TO A + 1` | `SET B TO %A + 1%` |
| Apostrophe in a text is `\'`, not inside `%...%` | `$'''Joe\'s'''` | `$'''Joe's'''` |
| Every backslash is doubled | `$'''C:\\Temp\\'''` | `$'''C:\Temp\'''` |
| A percent sign is `%%` | `$'''10%%'''` | `$'''10%'''` |
| Two variables side by side are joined with `+` | `A + B` | `$'''%A%%B%'''` |
| Fixed choices are written in full | `File.IfFileExists.Overwrite` | `Overwrite` |
| Outputs are written with `=>` | `Result=> Total` | `Total = ...` |

A wrong text makes the designer drop the **whole** script without a message. Names of variables: letters, digits and `_`, starting with a letter,
none of the words of the language ([list](https://learn.microsoft.com/en-us/power-automate/desktop-flows/reserved-keywords)). Lists and rows count from 0.

`+` adds two numbers and joins texts: a number read as text must go through `Text.ToNumber` first.

## Conditions and loops

`seen in an export`, except `ELSE IF`, `CASE >` and `LOOP WHILE` over a value: `not run`.

```robin
IF Amount > 1000 THEN
    SET Decision TO $'''needs approval'''
ELSE IF Amount = 0 THEN
    SET Decision TO $'''no amount'''
ELSE
    SET Decision TO $'''approved'''
END
IF (Status = $'''Open''') AND (Amount >= 10) THEN
    SET Take TO True
END
IF IsEmpty(Name) THEN
    SET Name TO $'''unknown'''
END
IF Contains(Subject, $'''invoice''', True) THEN
    SET IsInvoice TO True
END
SWITCH Department
    CASE = $'''Finance'''
        SET Folder TO $'''C:\\Work\\Finance'''
    CASE = $'''Sales'''
        SET Folder TO $'''C:\\Work\\Sales'''
    DEFAULT
        SET Folder TO $'''C:\\Work\\Other'''
END
LOOP Index FROM 0 TO Rows.RowsCount - 1 STEP 1
    SET CurrentRow TO Rows[Index]
END
LOOP FOREACH CurrentFile IN Files
    IF CurrentFile.Extension <> $'''.csv''' THEN
        NEXT LOOP
    END
    IF Found = True THEN
        EXIT LOOP
    END
END
LOOP WHILE (Attempt) < (5)
    SET Attempt TO Attempt + 1
END
WAIT 2
```

- Comparisons: `=`, `<>`, `>`, `<`, `>=`, `<=`. Joined with `AND`, `OR`, turned round with `NOT(...)`; put each comparison in brackets.
- Tests: `IsEmpty(a)`, `IsNotEmpty(a)`, `Contains(a, b, ignoreCase)`, `NotContains`, `StartsWith`, `EndsWith`; the third value `True` ignores letter case.
- `SWITCH` compares only (`CASE = `, `CASE > `). For "contains" use `IF`.
- A test that is an **action** stands alone in the brackets and not in `ELSE IF`:
  `IF (File.IfFile.Exists File: Path) THEN`, `WAIT (File.WaitForFile.Created File: Path) FOR 60`.
- `GOTO 'Exit'` jumps to `LABEL 'Exit'` in the same subflow. Use it only where blocks do not fit.
- `EXIT Code: 0` ends the flow, `EXIT Code: 1 ErrorMessage: $'''Text'''` ends it as failed (the second form `not run`).

## Subflows and other flows

`seen in an export`.

```robin
CALL ReadOrders
CALL WriteResult
FUNCTION ReadOrders GLOBAL
    IF IsEmpty(RootFolder) THEN
        EXIT FUNCTION
    END
    SET Rows TO $'''10'''
END FUNCTION
FUNCTION WriteResult GLOBAL
    SET Result TO $'''%Rows% orders'''
END FUNCTION
```

A subflow has no parameters: all variables belong to the whole flow. Set them before `CALL`, read them after it, and give two subflows
that must not disturb each other different names. `EXIT FUNCTION` leaves a subflow; it is not allowed in the main part.

Another desktop flow. Each input is `@Name:`, each output `@Name=>`. Instances of Excel and browser can be passed between desktop flows.

```robin
External.RunFlow FlowId: '{{flow:reader}}' WaitToComplete: True @RootFolder: RootFolder @Result=> ReaderResult
```

## Errors

**Default:** an action that fails ends the flow as failed. That is right when V has no handling.

**One action** `seen in an export`. The lines stand directly after the action: first the repeats, then the handling, one `END` for all.

```robin
WebAutomation.GoToWebPage.GoToWebPageCloseDialog BrowserInstance: Browser Url: Url WaitForPageToLoadTimeout: 60
ON ERROR REPEAT 3 TIMES WAIT 3
ON ERROR
    SET Failed TO True
END
```

- With `REPEAT` alone the flow fails after the last repeat: leave out the second `ON ERROR` part but keep `END`.
- An empty `ON ERROR` ... `END` ignores the error and goes on.
- A named error stands before the general one, with one `END` for all: `ON ERROR FileNotFoundError`, its lines, `ON ERROR`, its lines, `END`. After `WAIT (...) FOR n`: `ON ERROR TimeoutError`.
- **Not allowed** after actions that cannot fail, such as `Text.Trim`, `Text.ChangeCase`, `DateTime.Add`, `Variables.CreateNewList`, `SET`: a run started
  from the cloud refuses the whole flow. Put a block around them instead.

**Several actions** `seen in an export`, except `ERROR => ... Reset:` and the throw: `not run`. The first `END` closes the handling, the second the block.

```robin
SET Failed TO False
BLOCK ReadFile
ON BLOCK ERROR all
    SET Failed TO True
END
    File.ReadTextFromFile.ReadText File: Path Encoding: File.TextFileEncoding.UTF8 Content=> Content
    Text.ToNumber Text: Content Number=> Amount
END
IF Failed = True THEN
    ERROR => LastError Reset: True
    SET Result TO $'''ERROR: %LastError%'''
    CALL CleanUp
    FlowControl.ThrowCustomError CustomErrorCode: $'''SystemError''' CustomErrorMessage: $'''%Result%'''
END
```

- After the handling the flow goes on **after** the block. `all` also takes logic errors, such as a missing column.
- The handling may hold `SET`, `CALL`, `GOTO` and a throw only. Do everything else after the block, in the `IF` with the flag, or in a subflow.
- `ERROR => LastError` reads the last error of the flow, with the properties `.Message` and `.Location` (not checked); `Reset: True` clears it so that it is not read twice.
- **After a handled error the flow counts as succeeded.** Throw again when the source ends as failed.
- Clean-up on both paths (`finally`): a subflow `CleanUp`, called after the block and before the throw.

In a loop:

```robin
LOOP FOREACH CurrentRow IN Rows
    SET RowFailed TO False
    BLOCK OneRow
    ON BLOCK ERROR all
        SET RowFailed TO True
    END
        CALL HandleRow
    END
    IF RowFailed = True THEN
        SET FailedCount TO FailedCount + 1
    END
END
```

## Variables, lists, tables

`seen in an export`

```robin
Variables.CreateNewList List=> Names
Variables.AddItemToList Item: $'''Anna''' List: Names
Variables.RemoveItemFromList.RemoveItemFromListByIndex ItemIndex: 0 List: Names
Variables.MergeLists FirstList: Names SecondList: MoreNames OutputList=> AllNames
Variables.IncreaseVariable Value: Count IncrementValue: 1
Variables.ConvertJsonToCustomObject Json: JsonText CustomObject=> Order
Variables.ConvertCustomObjectToJson CustomObject: Order Json=> JsonText
Variables.CreateNewDatatable InputTable: { ^['Number', 'Amount'], [$'''A1''', 10], [$'''A2''', 20] } DataTable=> Table
Variables.DeleteEmptyRowsFromDataTable DataTable: Table
```

`not run`

```robin
SET Codes TO [$'''A''', $'''B''']
SET Order TO { 'Number': $'''A1''', 'Amount': 10 }
SET Settings TO {{ }}
SET Settings['Folder'] TO $'''C:\\Work'''
SET Number TO Order['Number']
Variables.AddRowToDataTable.AppendRowToDataTable DataTable: Table RowToAdd: [$'''A3''', 30]
Variables.ModifyDataTableItem DataTable: Table ColumnNameOrIndex: $'''Amount''' RowIndex: 0 Value: 15
Variables.AddColumnToDataTable.AppendColumnToDataTable DataTable: Table ColumnName: $'''Status'''
Variables.DeleteRowFromDataTable DataTable: Table RowIndex: 0
Variables.RetrieveDataTableColumnIntoList DataTable: Table ColumnNameOrIndex: $'''Number''' ColumnAsList=> Numbers
Variables.SortDataTable.SortWithColumnName DataTable: Table ColumnName: $'''Amount''' Order: Variables.SortDirection.Ascending
Variables.SortList.SortList List: Codes
Variables.RemoveDuplicateItemsFromList List: Codes IgnoreCase: True
Variables.FindOrReplaceInDataTable.FindItemInDataTableByColumnIndex DataTable: Table ColumnNameOrIndex: $'''Number''' ValueToFind: $'''A2''' AllMatches: False MatchCase: False MatchEntireCellContents: True DataTableMatches=> Matches
Variables.TruncateNumber.RoundNumber Number: Amount DecimalPlaces: 2 Result=> Rounded
```

- `{{ }}` with a space is an empty object. It is not a token of the builder.
- `Table.RowsCount`, `Table.Columns`, `Table[0]['Amount']`, `List.Count`. A single cell is `CurrentRow['Amount']`.
- `FilterDataTable` and `JoinDataTable` take a table of conditions whose layout is not described: copy once from the designer, or filter in a loop.

## Text and date

`seen in an export`

```robin
Text.ToNumber Text: AmountText Number=> Amount
Text.AppendLine Text: LogText LineToAppend: $'''done''' Result=> LogText
Text.SplitText.SplitWithDelimiter Text: Line CustomDelimiter: $''';''' IsRegEx: False Result=> Parts
Text.ParseText.RegexParseForFirstOccurrence Text: Subject TextToFind: $'''[A-Z]{2}-\\d+''' StartingPosition: 0 IgnoreCase: False Match=> OrderNumber
Text.ConvertDateTimeToText.FromCustomDateTime DateTime: Today CustomFormat: $'''yyyy-MM-dd''' Result=> TodayText
Text.ConvertTextToDateTime.ToDateTimeCustomFormat Text: DateText CustomFormat: $'''dd.MM.yyyy''' DateTime=> OrderDate
DateTime.GetCurrentDateTime.Local DateTimeFormat: DateTime.DateTimeFormat.DateAndTime CurrentDateTime=> Today
DateTime.Subtract FromDate: Today SubstractDate: OrderDate TimeUnit: DateTime.DifferenceTimeUnit.Days TimeDifference=> Days
```

`not run`

```robin
Text.Trim Text: Name TrimOption: Text.TrimOption.Both TrimmedText=> Name
Text.ChangeCase Text: Name NewCase: Text.CaseOption.LowerCase Result=> NameLower
Text.Replace.ReplaceText Text: Line TextToFind: $''',''' IgnoreCase: False ReplaceWith: $'''.''' ActivateEscapeSequences: False ComparisonType: Text.TextComparisonType.Ordinal Result=> Line
Text.Replace.ReplaceTextWithRegex Text: Line TextToFind: $'''\\s+''' ReplaceWith: $''' ''' ActivateEscapeSequences: False IgnoreCase: False Result=> Line
Text.SplitText.Split Text: Content StandardDelimiter: Text.StandardDelimiter.NewLine DelimiterTimes: 1 Result=> Lines
Text.JoinText.JoinWithCustomDelimiter List: Names CustomDelimiter: $'''; ''' Result=> NamesText
Text.GetSubtext.GetSubtext Text: Name CharacterPosition: 0 NumberOfChars: 5 Subtext=> ShortName
Text.CropText.CropTextBetweenFlags Text: Content FromFlag: $'''Total:''' ToFlag: $'''EUR''' IgnoreCase: False CroppedText=> Total IsFlagFound=> IsFound
Text.FromNumber Number: Amount DecimalPlaces: 2 UseThousandsSeparator: False FormattedNumber=> AmountText
Text.Pad Text: Number PadPosition: Text.PadPosition.Left PaddingText: $'''0''' TotalLength: 6 PaddedText=> Number
DateTime.Add DateTime: Today TimeToAdd: -7 TimeUnit: DateTime.TimeUnit.Days ResultedDate=> WeekAgo
```

- `Text.ToNumber` and `Text.FromNumber` follow the culture of Windows on the machine. See "Numbers and culture" in [formulas.md](formulas.md).
- `SubstractDate` is spelled like this. `Match` is empty when nothing is found.

## Files and folders

Times of a file from **Get files**: `.LastModified`, `.CreationTime` (not run, check the name).

`verified`

```robin
File.WriteText File: $'''C:\\Work\\result.txt''' TextToWrite: $'''Result: %Result%''' AppendNewLine: True IfFileExists: File.IfFileExists.Overwrite Encoding: File.FileEncoding.UTF8
File.ReadTextFromFile.ReadText File: $'''C:\\Work\\result.txt''' Encoding: File.TextFileEncoding.UTF8 Content=> Content
```

`seen in an export`

```robin
IF (File.IfFile.DoesNotExist File: Path) THEN
    SET Result TO $'''no file'''
END
IF (Folder.IfFolderExists.DoesNotExist Path: OutFolder) THEN
    SET NeedsFolder TO True
END
```

`not run`

```robin
IF (File.IfFile.Exists File: Path) THEN
    SET Result TO $'''file found'''
END
WAIT (File.WaitForFile.Created File: Path) FOR 60
File.Copy Files: Path Destination: OutFolder IfFileExists: File.IfExists.Overwrite CopiedFiles=> CopiedFiles
File.Move Files: Path Destination: OutFolder IfFileExists: File.IfExists.DoNothing MovedFiles=> MovedFiles
File.RenameFiles.Rename Files: Path NewName: $'''orders_done''' KeepExtension: True IfFileExists: File.IfExists.DoNothing RenamedFiles=> RenamedFiles
File.Delete Files: Path
File.GetPathPart File: Path RootPath=> Root Directory=> Directory FileName=> FileName FileNameWithoutExtension=> BaseName Extension=> Extension
Folder.Create FolderPath: $'''C:\\Work''' FolderName: $'''Out''' Folder=> OutFolder
Folder.GetFiles Folder: InFolder FileFilter: $'''*.xlsx''' IncludeSubfolders: False FailOnAccessDenied: True SortBy1: Folder.SortBy.NoSort SortDescending1: False SortBy2: Folder.SortBy.NoSort SortDescending2: False SortBy3: Folder.SortBy.NoSort SortDescending3: False Files=> Files
Folder.GetSpecialFolder SpecialFolder: Folder.SpecialFolder.DesktopDirectory SpecialFolderPath=> Desktop
Compression.ZipFiles ArchivePath: $'''C:\\Work\\out.zip''' FilesOrFoldersToZip: OutFolder CompressionLevel: Compression.CompressionLevel.BestBalanceOfSpeedAndCompression ZipFile=> ZipFile
Compression.UnzipFiles ArchivePath: ZipFile DestinationFolder: OutFolder
```

- A file object has `.FullName`, `.Name`, `.NameWithoutExtension`, `.Extension` (with the dot), `.Directory`.
- `File.WriteText` with `IfFileExists: File.IfFileExists.Append` adds to the file. Copy and move use another list, `File.IfExists`, with `Overwrite` and `DoNothing` only.

## CSV

The known encoding names are `UTF8` and `Unicode`. For a file in the system encoding (ANSI), choose it once in the designer
and copy the action here.

`seen in an export`

```robin
File.WriteToCSVFile.WriteCSV VariableToWrite: Table CSVFile: $'''C:\\Work\\orders.csv''' CsvFileEncoding: File.CSVEncoding.UTF8 IncludeColumnNames: True IfFileExists: File.IfFileExists.Overwrite ColumnsSeparator: File.CSVColumnsSeparator.Comma
```

`not run`

```robin
File.ReadFromCSVFile.ReadCSV CSVFile: $'''C:\\Work\\orders.csv''' Encoding: File.CSVEncoding.UTF8 TrimFields: True FirstLineContainsColumnNames: True ColumnsSeparator: File.CSVColumnsSeparator.Comma CSVTable=> Table
```

Separators: `Comma`, `Semicolon`, `Tab`, `SystemDefault`. `SystemDefault` depends on the machine: name the separator.

## Excel

`seen in an export`

```robin
Excel.SetActiveWorksheet.ActivateWorksheetByName Instance: Workbook Name: $'''Orders'''
Excel.CloseExcel.Close Instance: Workbook
```

`not run`

```robin
Excel.LaunchExcel.LaunchAndOpen Path: WorkbookPath Visible: False ReadOnly: False UseMachineLocale: False LoadAddInsAndMacros: False Instance=> Workbook
Excel.LaunchExcel.Launch Visible: True LoadAddInsAndMacros: False UseMachineLocale: False Instance=> NewWorkbook
Excel.Attach DocumentName: $'''C:\\Work\\orders.xlsx''' Instance=> Workbook
Excel.ReadFromExcel.ReadAllCells Instance: Workbook GetCellContentsMode: Excel.GetCellContentsMode.TypedValues FirstLineIsHeader: True RangeValue=> Rows
Excel.ReadFromExcel.ReadCells Instance: Workbook StartColumn: $'''A''' StartRow: 1 EndColumn: $'''F''' EndRow: FirstFreeRow - 1 GetCellContentsMode: Excel.GetCellContentsMode.PlainText FirstLineIsHeader: True RangeValue=> Rows
Excel.ReadFromExcel.ReadCell Instance: Workbook StartColumn: $'''B''' StartRow: 2 GetCellContentsMode: Excel.GetCellContentsMode.PlainText CellValue=> CellValue
Excel.WriteToExcel.WriteCell Instance: Workbook Value: $'''Done''' Column: $'''F''' Row: RowNumber
Excel.GetFirstFreeColumnRow Instance: Workbook FirstFreeColumn=> FirstFreeColumn FirstFreeRow=> FirstFreeRow
Excel.GetFirstFreeRowOnColumn Instance: Workbook Column: $'''A''' FirstFreeRowOnColumn=> FirstFreeRowA
Excel.AddWorksheet Instance: Workbook Name: $'''Log''' WorksheetPosition: Excel.WorksheetPosition.Last
Excel.DeleteRow Instance: Workbook Index: RowNumber
Excel.RunMacro Instance: Workbook Macro: $'''MakeReport'''
Excel.SaveExcel.Save Instance: Workbook
Excel.SaveExcel.SaveAs Instance: Workbook XmlMapName: $'''''' DocumentFormat: Excel.ExcelFormat.FromExtension DocumentPath: $'''C:\\Work\\orders_new.xlsx'''
Excel.CloseExcel.CloseAndSave Instance: Workbook
```

- Exports up to version 2.72 open a workbook without `UseMachineLocale`.
- `Column` and `StartColumn` also take a number counted from 1 (`not run`), for columns found by their name.
- Excel counts rows and columns from **1**, a table from **0**. With headers, `Rows[0]` is row 2 of the sheet: row = index + 2.
- `ReadAllCells` reads the used range, which does not always begin in A1. Then the row number is another one: read with `ReadCells` from a fixed start.
- `GetCellContentsMode`: `TypedValues` keeps numbers and dates, `PlainText` gives texts, `FormattedTextValues` what the cell shows. Older exports have
  `ReadAsText: False` instead.
- `CloseExcel.Close` does not save. Close Excel on the error path too, otherwise the workbook stays locked for the next run.
- An absent column in `CurrentRow['Name']` is an error. Header names must fit exactly, with their blanks.

## Browser

The browser needs its Power Automate extension, installed by the developer. Elements: [ui-elements.md](ui-elements.md).

`seen in an export`

```robin
WebAutomation.LaunchChrome.LaunchChrome Url: $'''https://example.com''' WindowState: WebAutomation.BrowserWindowState.Maximized ClearCache: False ClearCookies: False WaitForPageToLoadTimeout: 60 Timeout: 60 PiPUserDataFolderMode: WebAutomation.PiPUserDataFolderModeEnum.AutomaticProfile TargetDesktop: $'''{\"DisplayName\":\"Local computer\",\"Route\":{\"ServerType\":\"Local\",\"ServerAddress\":\"\"},\"DesktopType\":\"local\"}''' BrowserInstance=> Browser
WebAutomation.ExecuteJavascript BrowserInstance: Browser Javascript: $'''function ExecuteScript() { return document.title; }''' Result=> PageTitle
WebAutomation.CloseWebBrowser BrowserInstance: Browser
```

`not run`

```robin
WebAutomation.LaunchEdge.LaunchEdge Url: $'''https://example.com''' WindowState: WebAutomation.BrowserWindowState.Maximized ClearCache: False ClearCookies: False WaitForPageToLoadTimeout: 60 Timeout: 60 PiPUserDataFolderMode: WebAutomation.PiPUserDataFolderModeEnum.AutomaticProfile TargetDesktop: $'''{\"DisplayName\":\"Local computer\",\"Route\":{\"ServerType\":\"Local\",\"ServerAddress\":\"\"},\"DesktopType\":\"local\"}''' BrowserInstance=> Browser
WebAutomation.LaunchEdge.AttachToEdgeByTitle TabTitle: $'''Orders''' MatchMode: WebAutomation.MatchMode.Partial CommunicationMode: WebAutomation.BrowserCommunicationMethod.Extension AttachTimeout: 5 TargetDesktop: $'''{\"DisplayName\":\"Local computer\",\"Route\":{\"ServerType\":\"Local\",\"ServerAddress\":\"\"},\"DesktopType\":\"local\"}''' BrowserInstance=> Browser
WebAutomation.GoToWebPage.GoToWebPage BrowserInstance: Browser Url: $'''https://example.com/orders''' WaitForPageToLoadTimeout: 60
WebAutomation.PopulateTextField.PopulateTextField BrowserInstance: Browser Control: appmask['Web page Orders']['Input Number'] Text: OrderNumber Mode: WebAutomation.PopulateTextMode.Replace EmulateTyping: True UnfocusAfterPopulate: True WaitForPageToLoadTimeout: 60
WebAutomation.PressButton.PressButton BrowserInstance: Browser Control: appmask['Web page Orders']['Button Save'] WaitForPageToLoadTimeout: 60
WebAutomation.Click.Click BrowserInstance: Browser Control: appmask['Web page Orders']['Link Details'] ClickType: WebAutomation.ClickType.LeftClick MouseClick: False WaitForPageToLoadTimeout: 60 MousePositionRelativeToElement: WebAutomation.RectangleEdgePoint.MiddleCenter OffsetX: 0 OffsetY: 0
WebAutomation.SetDropDownListValue.SetDropDownListValueByName BrowserInstance: Browser Control: appmask['Web page Orders']['Select Country'] OptionNames: $'''Germany''' UseRegularExpression: False WaitForPageToLoadTimeout: 60
WebAutomation.SetCheckboxState.SetCheckboxState BrowserInstance: Browser Control: appmask['Web page Orders']['Checkbox Agree'] State: WebAutomation.CheckboxState.Checked WaitForPageToLoadTimeout: 60
WebAutomation.SelectRadioButton.SelectRadioButton BrowserInstance: Browser Control: appmask['Web page Orders']['Radio Express'] WaitForPageToLoadTimeout: 60
WebAutomation.GetDetailsOfElement BrowserInstance: Browser Control: appmask['Web page Orders']['Text Total'] AttributeName: $'''Own Text''' AttributeValue=> TotalText
WebAutomation.GetDetailsOfWebPage BrowserInstance: Browser DetailsType: WebAutomation.DetailsType.Title Details=> PageTitle
WAIT (WebAutomation.WaitForWebPageContent.WebPageToContainElement BrowserInstance: Browser Control: appmask['Web page Orders']['Button Save']) FOR 30
ON ERROR TimeoutError
    SET PageFailed TO True
END
IF (WebAutomation.IfWebPageContains.WebPageContainsText BrowserInstance: Browser Text: $'''Saved''') THEN
    SET IsSaved TO True
END
WebAutomation.ClickDownloadLink BrowserInstance: Browser Control: appmask['Web page Orders']['Link Export'] DestinationFolder: OutFolder DownloadedFile=> ExportFile
WebAutomation.TakeScreenshot.TakeScreenshotSaveToFile BrowserInstance: Browser File: $'''C:\\Work\\error.png''' FileFormat: WebAutomation.FileFormat.Png
```

- `IF (...Contains...)` looks once and does not wait: put a `WAIT` before it when the page still loads.
- The action name ends with `CloseDialog` or `PressDialogButton` when a pop-up has to be answered (the second also needs `DialogButton:`).
- `EmulateTyping: True` types character by character. A field that checks each key may need `PopulateTextFieldUsePhysicalKeyboard`, without `EmulateTyping`.
- **Extract data from web page** needs `ExtractionParameters`, which the designer makes: copy once from the designer. A simple table can be read with
  `ExecuteJavascript` that returns `JSON.stringify(...)`, then `ConvertJsonToCustomObject`.

## Windows applications

`seen in an export`

```robin
UIAutomation.CloseWindow.CloseByTitleClass Title: $'''*Orders*''' Class: $'''*'''
WAIT (UIAutomation.WaitForWindow.ToOpenByTitleClass Title: $'''*Orders*''' Class: $'''*''' FocusWindow: True) FOR 30
ON ERROR TimeoutError
    SET WindowFailed TO True
END
```

`not run`

```robin
IF (UIAutomation.IfWindow.IsOpenByTitleClass Title: $'''*Orders*''' Class: $'''*''' InstantCheck: False) THEN
    SET IsOpen TO True
END
UIAutomation.FocusWindow.FocusByTitleClass Title: $'''*Orders*''' Class: $'''*'''
UIAutomation.SetWindowState.SetStateByTitleClass Title: $'''*Orders*''' Class: $'''*''' State: UIAutomation.WindowState.Maximized
UIAutomation.PopulateTextField.PopulateTextField TextField: appmask['Window Orders']['Edit Number'] Text: OrderNumber Mode: UIAutomation.PopulateTextMode.Replace ClickType: UIAutomation.PopulateMouseClickType.SingleClick
UIAutomation.PressButton.PressButton Button: appmask['Window Orders']['Button Save'] Simulate: False
UIAutomation.Click.Click Element: appmask['Window Orders']['Row First'] ClickType: UIAutomation.ClickType.DoubleClick MousePositionRelativeToElement: UIAutomation.RectangleEdgePoint.MiddleCenter OffsetX: 0 OffsetY: 0
UIAutomation.SelectMenuOption.SelectMenuOption Control: appmask['Window Orders']['Menu Export']
UIAutomation.SelectTab.SelectTab Tab: appmask['Window Orders']['Tab Details']
UIAutomation.SelectRadioButton.SelectRadioButton RadioButton: appmask['Window Orders']['Radio Express']
UIAutomation.SetCheckboxState.SetCheckboxState Checkbox: appmask['Window Orders']['Checkbox Urgent'] CheckboxState: UIAutomation.CheckboxState.Checked
UIAutomation.SetDropDownListValueInWindow.SetDropDownListValueByName DropDownList: appmask['Window Orders']['Combo Country'] OptionsNames: $'''Germany''' UseRegularExpressions: False
UIAutomation.GetElementDetails.GetElementDetails Element: appmask['Window Orders']['Text Total'] AttributeName: $'''Own Text''' BringToFront: True AttributeValue=> TotalText
WAIT (UIAutomation.WaitForWindowContent.WindowToContainElement Element: appmask['Window Orders']['Button Save']) FOR 30
IF (UIAutomation.IfWindowContains.WindowContainsElement Element: appmask['Window Orders']['Text Error'] InstantCheck: True) THEN
    SET HasError TO True
END
UIAutomation.CloseWindow.Close Window: appmask['Window Orders']
```

- `Title` and `Class` take `*` and `?`. Exports up to version 2.72 have `IfWindow` without `InstantCheck`. Actions by title and class need no UI element.
- Many actions also exist with the ending `WithTimeout` and the parameter `Timeout: 60`.
- `Simulate: True` presses without mouse and focus. Try it when the window must stay in the background.
- Text box actions of the browser and of windows have different parameter names (`Control` and `TextField`, `OptionNames` and `OptionsNames`).

## Keyboard and mouse

`not run`. Only where no element, menu or shortcut through UI elements exists: the keys go to whatever has the focus.

```robin
MouseAndKeyboard.SendKeys.FocusAndSendKeysByTitleClass Title: $'''*Orders*''' Class: $'''*''' TextToSend: $'''{Control}({S})''' DelayBetweenKeystrokes: 10 SendTextAsHardwareKeys: False
MouseAndKeyboard.SendKeys.FocusAndSendKeysByControl Control: appmask['Window Orders']['Edit Number'] TextToSend: OrderNumber DelayBetweenKeystrokes: 10 SendTextAsHardwareKeys: False
MouseAndKeyboard.SendKeys.FocusAndSendKeys TextToSend: $'''{Tab}{Down:2}{Return}''' DelayBetweenKeystrokes: 10 SendTextAsHardwareKeys: False
MouseAndKeyboard.SendMouseClick.ClickAt RelativeTo: MouseAndKeyboard.PositionRelativeTo.ActiveWindow X: 200 Y: 150 ClickType: MouseAndKeyboard.MouseClickType.LeftClick MillisecondsDelay: 0 MovementStyle: MouseAndKeyboard.MovementStyle.Instant
```

Keys stand in braces: `{Tab}`, `{Return}`, `{F4}`, `{Down:2}` twice; held keys with brackets: `{Control}({A})`, `{Alt}({F4})`, `{Shift}({Tab})`
([keys](https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference/mouseandkeyboard)). A value from data that holds `{` or `}` would
be read as a key: use a text field action for values.

## Programs and scripts

`seen in an export`

```robin
System.RunApplication.RunApplication ApplicationPath: $'''C:\\Program Files\\Orders\\orders.exe''' CommandLineArguments: $'''/start''' WindowStyle: System.ProcessWindowStyle.Normal ProcessId=> AppProcessId
System.GetEnvironmentVariable.GetEnvironmentVariable Name: $'''USERNAME''' Value=> WindowsUser
IF (System.IfProcess.ProcessWithNameIsRunning ProcessName: $'''orders''' ProcessUser: WindowsUser) THEN
    System.TerminateProcess.TerminateProcessByNameWithUserName ProcessUser: WindowsUser ProcessName: $'''orders'''
END
```

`not run`

```robin
System.RunApplication.RunApplicationAndWaitToComplete ApplicationPath: $'''C:\\Tools\\convert.exe''' CommandLineArguments: $'''\"%Path%\"''' WorkingDirectory: $'''C:\\Work''' WindowStyle: System.ProcessWindowStyle.Hidden Timeout: 300 ProcessId=> ToolProcessId ExitCode=> ToolExitCode
WAIT (System.WaitForProcess.ProcessToStop ProcessName: $'''orders''') FOR 30
Scripting.RunPowershellScript.RunScriptAndFailOnTimeout Script: $'''$ErrorActionPreference = \'Stop\'
Get-ChildItem -LiteralPath \'C:\\Work\' | Measure-Object | ForEach-Object Count''' Timeout: 60 ScriptOutput=> ScriptOutput ScriptError=> ScriptError
Scripting.RunDOSCommand.RunDOSCommandAndFailOnTimeout DOSCommandOrApplication: $'''dir /b C:\\Work''' WorkingDirectory: $'''C:\\Work''' Timeout: 60 StandardOutput=> CommandOutput StandardError=> CommandError ExitCode=> ExitCode
Scripting.RunPythonScript.RunPythonScriptCPython PythonPath: $'''C:\\Python312\\python.exe''' PythonCode: $'''print(2 + 3)''' ScriptOutput=> PythonOutput ScriptError=> PythonError
Scripting.RunPythonScript.RunPythonScript34 PythonCode: $'''print(2 + 3)''' ScriptOutput=> PythonOutput ScriptError=> PythonError
```

- A script text may go over several lines. In it `'` is `\'`, `\` is `\\` and a real `%` is `%%`.
- A script that writes an error does not fail the flow: test `ScriptError` or `ExitCode` after it.
- The output ends with a line break: `Text.Trim` before comparing.
- **Text from data is never put into the script text.** Write it to a file, or read it from an environment variable of the process; see "Text from data" in
  [formulas.md](formulas.md).
- `RunPythonScript34` uses the Python 3.4 that comes with the application, `CPython` an installed one (newer versions of the application only).
- Exports of older versions have `Scripting.RunPowershellScript.RunPowershellScript` instead of `RunScript`.

## HTTP

`not run`

```robin
Web.InvokeWebService.InvokeWebService Url: $'''%ServiceUrl%/orders''' Method: Web.Method.Get Accept: $'''application/json''' ContentType: $'''application/json''' CustomHeaders: $'''X-Client: orders''' ConnectionTimeout: 30 FollowRedirection: True ClearCookies: False FailOnErrorStatus: True EncodeRequestBody: False UserAgent: $'''Mozilla/5.0''' Encoding: Web.Encoding.AutoDetect AcceptUntrustedCertificates: False TrimRequestBody: True ResponseHeaders=> ResponseHeaders Response=> Response StatusCode=> StatusCode
Web.InvokeWebService.InvokeWebServicePost Url: $'''%ServiceUrl%/orders''' Accept: $'''application/json''' ContentType: $'''application/json''' RequestBody: JsonText ConnectionTimeout: 30 FollowRedirection: True ClearCookies: False FailOnErrorStatus: True EncodeRequestBody: False UserAgent: $'''Mozilla/5.0''' Encoding: Web.Encoding.AutoDetect AcceptUntrustedCertificates: False TrimRequestBody: True ResponseHeaders=> ResponseHeaders Response=> Response StatusCode=> StatusCode
Web.DownloadFromWeb.DownloadToFile Url: FileUrl FilePath: $'''C:\\Work\\file.pdf''' ConnectionTimeout: 60 FollowRedirection: True ClearCookies: False UserAgent: $'''Mozilla/5.0''' Encoding: Web.Encoding.AutoDetect AcceptUntrustedCertificates: False DownloadedFile=> DownloadedFile
```

- `EncodeRequestBody: False` for JSON; with `True` the body is encoded like a form.
- `FailOnErrorStatus: True` makes a status from 400 on an error. With `False` test `StatusCode`.
- `CustomHeaders` holds one `Name: value` per line. A token in it is a sensitive variable.
- Make the JSON with a custom object and `ConvertCustomObjectToJson`, not by joining texts.

## Mail

Outlook on the PC, with its account. `seen in an export`

```robin
Outlook.Launch Instance=> OutlookApp
Outlook.SendEmailThroughOutlook.SendEmail Instance: OutlookApp Account: MailAccount SendTo: Recipient CC: $'''''' Subject: $'''Orders %TodayText%''' Body: $'''<p>Finished.</p>''' IsBodyHtml: True IsDraft: False Attachments: ReportPath
```

`not run`

```robin
Outlook.RetrieveEmailMessages.RetrieveEmailsAndSaveAttachments Instance: OutlookApp Account: MailAccount MailFolder: $'''Inbox''' EmailsToRetrieve: Outlook.RetrieveMessagesMode.Unread MarkAsRead: False ReadBodyAsHtml: False SubjectContains: $'''Invoice''' SaveAttachmentsInto: InFolder Messages=> Mails
LOOP FOREACH CurrentMail IN Mails
    SET Subject TO CurrentMail.Subject
    SET Sender TO CurrentMail['From']
    Outlook.ProcessEmailMessages.MoveEmails Instance: OutlookApp Account: MailAccount EmailsToProcess: CurrentMail MailFolder: $'''Inbox\\Done'''
END
Outlook.Close Instance: OutlookApp
```

SMTP, without Outlook. `seen in an export`

```robin
Email.SendEmail.AuthenticateAndSend SMTPServer: SmtpServer Port: 587 EnableSSL: True Username: MailUser Password: MailPassword AcceptUntrustedCertificates: False SendFrom: MailUser SenderDisplayName: $'''Orders''' SendTo: Recipient CC: $'''''' Subject: $'''Orders''' Body: $'''<p>Finished.</p>''' IsBodyHtml: True Attachments: ReportPath
```

- The account of Outlook is its display name in Outlook, usually the address. Works with classic Outlook, not with the new one.
- Leave out `Attachments` when there are none. Several files are a list.
- `MailPassword` is a sensitive input. Many mail servers refuse a user name and password: ask first.
- Values in an HTML body: replace `&`, `<` and `>`. `Outlook.Close` closes the Outlook of the developer too: only when the flow opened it.

## Database

`seen in an export`

```robin
Database.ExecuteSqlStatement.ConnectAndExecute ConnectionString: $'''Provider=MSOLEDBSQL;Server=dbserver;Database=Orders;Trusted_Connection=yes;''' Statement: $'''SELECT Number, Amount FROM Orders WHERE Status = \'Open\'''' Timeout: 30 Result=> Rows
```

`not run`

```robin
Database.Connect.Connect ConnectionString: ConnectionString Connection=> Connection
Database.ExecuteSqlStatement.Execute Connection: Connection Statement: Statement Timeout: 30 Result=> Rows
Database.Close Connection: Connection
```

The connection string is of OLE DB; the driver must be on the machine. The action has no parameters: a number is checked with `Text.ToNumber`,
and in a text every `'` is doubled before it goes into the statement.

## PDF

`not run`. Works on PDFs that hold text; a scan needs OCR.

```robin
Pdf.ExtractTextFromPDF.ExtractText PDFFile: PdfPath DetectLayout: True ExtractedText=> PdfText
Pdf.ExtractTextFromPDF.ExtractTextFromPageRange PDFFile: PdfPath FromPageNumber: 1 ToPageNumber: 2 DetectLayout: True ExtractedText=> PdfText
Pdf.ExtractTablesFromPDF.ExtractTables PDFFile: PdfPath MultiPageTables: True SetFirstRowAsHeader: True ExtractedPDFTables=> PdfTables
Pdf.ExtractPages PDFFile: PdfPath PageSelection: $'''1-3''' ExtractedPDFPath: $'''C:\\Work\\part.pdf''' IfFileExists: Pdf.IfFileExists.Overwrite ExtractedPDFFile=> PartPdf
Pdf.MergeFiles PDFFiles: Files MergedPDFPath: $'''C:\\Work\\all.pdf''' IfFileExists: Pdf.IfFileExists.Overwrite MergedPDF=> AllPdf
```

`PdfTables` is a list; the table itself is `PdfTables[0].DataTable`.

## OCR and images

`not run`

```robin
OCR.ExtractTextWithOCR.ExtractTextFromFileWithWindowsOcr WindowsOcrLanguage: OCR.WindowsOcrLanguage.English ImageFile: ImagePath ImageWidthMultiplier: 2 ImageHeightMultiplier: 2 OcrText=> OcrText
OCR.ExtractTextWithOCR.ExtractTextFromForegroundWindowWithWindowsOcr WindowsOcrLanguage: OCR.WindowsOcrLanguage.English ImageWidthMultiplier: 2 ImageHeightMultiplier: 2 OcrText=> OcrText
WAIT (OCR.WaitForTextOnScreen.TextOnScreenToAppearWithWindowsOcr TextToFind: $'''Saved''' IsRegex: False WindowsOcrLanguage: OCR.WindowsOcrLanguage.English SearchForTextOn: OCR.SearchTarget.ForegroundWindow ImageWidthMultiplier: 1 ImageHeightMultiplier: 1 TextLocationX=> TextX TextLocationY=> TextY) FOR 30
```

- The language must be installed in Windows. OCR makes mistakes: check the result (sum, format, length) before using it.
- Actions that search for a **picture** on the screen need images captured in the designer: the developer adds them there.

Screenshot, `seen in an export`:

```robin
Workstation.TakeScreenshot.TakeScreenshotOfPrimaryScreenAndSaveToFile File: $'''C:\\Work\\error.png''' ImageFormat: System.ImageFormat.Png
```

## Messages and input

`not run`. Only in attended runs: in an unattended run nobody answers.

```robin
Display.ShowMessageDialog.ShowMessage Title: $'''Orders''' Message: $'''Send %Count% orders?''' Icon: Display.Icon.Question Buttons: Display.Buttons.YesNo DefaultButton: Display.DefaultButton.Button2 IsTopMost: True ButtonPressed=> Answer
IF Answer = $'''Yes''' THEN
    CALL SendOrders
END
Display.InputDialog Title: $'''Orders''' Message: $'''Number of the order''' DefaultValue: $'''''' InputType: Display.InputType.SingleLine IsTopMost: True UserInput=> OrderNumber ButtonPressed=> InputButton
Display.SelectFromListDialog.SelectFromList Title: $'''Orders''' Message: $'''Department''' List: Departments IsTopMost: True AllowEmpty: False SelectedItem=> Department SelectedIndex=> DepartmentIndex ButtonPressed=> ListButton
```

`Display.ShowMessageDialog.ShowMessageWithTimeout` with `Timeout: 60` closes by itself.

## SAP

`not run`. Needs SAP GUI with scripting switched on. `ElementId` is the id of SAP GUI scripting; V has it when the source used it.

```robin
SAP.AttachToRunning.AttachToRunningSapByActiveSession SapInstance=> Sap
SAP.StartTransaction SapInstance: Sap TransactionCode: $'''VA03'''
SAP.PopulateTextField SapInstance: Sap ElementId: $'''wnd[0]/usr/ctxtVBAK-VBELN''' TextValue: OrderNumber PopulateTextFieldMode: SAP.PopulateTextFieldMode.Replace
SAP.ClickSapGuiElement.BasicElementSelected SapInstance: Sap ElementId: $'''wnd[0]/tbar[0]/btn[0]'''
SAP.GetSapElementDetail SapInstance: Sap ElementId: $'''wnd[0]/sbar''' AttributeName: $'''Own Text''' AttributeValue=> SapMessage
SAP.EndTransaction SapInstance: Sap
```

## Settings and log

- **Settings** are inputs of the flow. For **Retrieve environment variable** no form is known: copy it once from the designer, with
  `{{env:<key>}}` where the schema name stands; the builder then writes the dependency.
- **Passwords:** a sensitive input, or **Get credential**: copy it once from the designer. No fixed text.
- **Log:** `File.WriteText` with `Append` to a file whose folder is an input. `Logging.LogMessage` writes to the portal and needs a premium licence.
- **Result:** the flow gives its result in an output, and a caller reads that. The log on the PC is only for looking up errors.

## Before building

1. Every `IF`, `LOOP`, `SWITCH`, `BLOCK`, `ON ERROR`, `ON BLOCK ERROR` has its `END`, every `FUNCTION` its `END FUNCTION`.
2. No `%` outside a text; every `'` and `\` in a text is escaped.
3. Every `appmask[...]` stands with the same names in `flows/<key>.elements.json`.
4. Every variable has a value on every path before it is read; every output is set.
5. Excel, browser and programs that the flow opens are closed on the error path too.
6. No password, address of a person or path of one PC in the text.
