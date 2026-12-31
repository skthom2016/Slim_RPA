# V actions in cloud and desktop flows

Created: 2026-12-31 | Last updated: 2026-12-31

One row for every action name of V. Which side a step belongs to is decided first, with [components.md](components.md). Exact JSON is in
[cloud-flow.md](cloud-flow.md), exact Robin text in [desktop-flow.md](desktop-flow.md), values and expressions in [formulas.md](formulas.md).

**How to read the tables**

- Cloud: `connector`: `operationId`, or the `type` of a built-in action. Connector ids are written without `shared_`: `office365` is
  `shared_office365`. The other choices for the same system are in [document.md](document.md).
- Desktop: the Robin action name. Names in brackets are the names in PAD.
- "Desktop only" means that a cloud flow calls the desktop flow for it (`RunUIFlow_V2`).
- **Marks:** `verified` ran in Power Platform and the result was checked. `not run` did not.

**Where the names come from.** Operation ids are from the connector pages of Microsoft, for example
[Office 365 Outlook](https://learn.microsoft.com/en-us/connectors/office365/). Microsoft does not document Robin. The Robin names are from a
[public list](https://github.com/JoeG592/pad-robin-action-kb) (CC BY 4.0), made with PAD 2.74, and are not all tried here. "Check the
name" means: put the action into a flow in PAD, copy it, paste it as text, and use what is there. Never guess a name.

**The id in `args`** (`file`, `app`, `connection`, `credential`) points to a section of V. Read the entry there: it says where the file is,
which program it is and how it signs in.

## Programs: `app`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `app.open` | Desktop only | `System.RunApplication.RunApplication`, `...RunApplicationAndWaitToLoad`, `...RunApplicationAndWaitToComplete`. A browser: see `web.open`. A workbook: `Excel.LaunchExcel.LaunchAndOpen`. Outlook: `Outlook.Launch` | Wait for the window with `ui.waitFor`, not with a fixed delay. Source attaches to an open program: `IF (System.IfProcess.ProcessIsRunning ...)`, then focus its window. No `app.open` is needed for a program that a connector replaces | not run |
| `app.close` | Desktop only | `UIAutomation.CloseWindow.Close`, `...CloseByTitleClass`; `Excel.CloseExcel.Close` or `.CloseAndSave`; `WebAutomation.CloseWebBrowser`; `Outlook.Close` | A program can ask to save: answer that window. Close also on the error path | not run |
| `app.activate` | Desktop only | `UIAutomation.FocusWindow.Focus`, `...FocusByTitleClass` | Leave it out before actions that name a UI element: they find the window themselves. Needed before keys | not run |
| `app.kill` | Desktop only | `System.TerminateProcess.TerminateProcessByName` | Ends **every** process of that name on the PC, also the one a person works in. Name it in the report. Process name without `.exe` | not run |

## Screen: `ui`

All `ui` actions are desktop only. A target on a web page uses the `WebAutomation` form, a target in a window the `UIAutomation` form. The
target becomes a UI element: how is in [ui-elements.md](ui-elements.md). When the screen shows data that a connector can give, offer the connector.

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `ui.click` | Desktop only | Web `WebAutomation.Click.Click`, `WebAutomation.PressButton.PressButton`; window `UIAutomation.Click.Click`, `UIAutomation.PressButton.PressButton` | Press button for real buttons: it needs no mouse. Read `intent`: a click that ticks a box is `ui.check`. A page that opens a message box: the forms of the web action that close it. Double or right click: `ClickType` | not run |
| `ui.type` | Desktop only | `WebAutomation.PopulateTextField.PopulateTextField`; `UIAutomation.PopulateTextField.PopulateTextField` | `clear` `false`: `Mode` append instead of `Replace` (check the name of the value). A password: the variable is sensitive, never text in the flow. Field that reacts to keys only: `EmulateTyping`, or `ui.key` | not run |
| `ui.key` | Desktop only | `MouseAndKeyboard.SendKeys.FocusAndSendKeys`, `...FocusAndSendKeysByTitleClass` | Keys go to the window in front. Special keys are written `{Return}`, `{Tab}`, `{Control}({S})`: turn the key codes of the source into these. A `{` in data is read as a key | not run |
| `ui.readText` | Desktop only | `WebAutomation.GetDetailsOfElement` with `AttributeName` `Own Text`; `UIAutomation.GetElementDetails.GetElementDetails` | The value of an input field is another attribute than its text. Trim the result when the source does | not run |
| `ui.select` | Desktop only | `WebAutomation.SetDropDownListValue.SetDropDownListValueByName`; `UIAutomation.SetDropDownListValueInWindow.SetDropDownListValueByName` | A list made of page parts, not a real drop-down: click to open, click the entry | not run |
| `ui.check` | Desktop only | `WebAutomation.SetCheckboxState.SetCheckboxState`; `UIAutomation.SetCheckboxState.SetCheckboxState` | Sets the state and does not toggle. `checked` missing in V: ask or read `intent` | not run |
| `ui.waitFor` | Desktop only | `WAIT (WebAutomation.WaitForWebPageContent.WebPageToContainElement ...)`, `...WebPageToNotContainElement`; `WAIT (UIAutomation.WaitForWindowContent.WindowToContainElement ...)`, `...WindowToNotContainElement`; a window: `WAIT (UIAutomation.WaitForWindow.ToOpen ...)`, `.ToClose` | `present` and `gone` have an action. `attribute`: a loop that reads it, with `WAIT 1` and a counter. Set the time limit of V: without one the wait never ends A panel that is in the page but empty until submit: read it in a loop with `WAIT 1` and at most 30 tries | not run |
| `ui.exists` | Desktop only | `IF (WebAutomation.IfWebPageContains...)`; `IF (UIAutomation.IfWindowContains.WindowContainsElement ...)`; window `IF (UIAutomation.IfWindow.IsOpen ...)` | Looks once and does not wait. When the source waits a few seconds: `WAIT` with a time limit and `ON ERROR`, which sets the flag | not run |
| `ui.extractTable` | Desktop only | `WebAutomation.ExtractData.ExtractHtmlTable`, `.ExtractTable`; `UIAutomation.ExtractDataFromTable.ExtractDataFromTable` | Several pages: check the row count against the page. Column names can differ from the source: list the ones used later. Offer download or export of the program when it has one | not run |

## Browser: `web`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `web.open` | Desktop only | `WebAutomation.LaunchEdge.LaunchEdge`, `WebAutomation.LaunchChrome.LaunchChrome`; an open page: `WebAutomation.LaunchEdge.AttachToEdgeByUrl` | The browser named in V. Needs the PAD extension in that browser. The variable `Browser` is used by all later web actions A local page (`file:///`): the extension needs **Allow access to file URLs**; a space in the address is `%%20` in a text | not run |
| `web.navigate` | Desktop only | `WebAutomation.GoToWebPage.GoToWebPage` | A value inside the address needs encoding: see [formulas.md](formulas.md) | not run |
| `web.close` | Desktop only | `WebAutomation.CloseWebBrowser` | Also on the error path. Attached to a person's browser: do not close it unless the source does Test first whether it closes its own window or only the tab, with another window open, when V or a change depends on it | not run |
| `web.download` | `Http` `GET`, or `webcontents`: `InvokeHttp`, then a file action, when the address needs no signed-in page | `Web.DownloadFromWeb.DownloadToFile`, `.DownloadToFolder` for a direct address. A link on a page: `WebAutomation.Click.Click`, then wait for the file | The web download does not carry the sign-in of the browser. After a click: `WAIT (File.WaitForFile.Created ...)` for the final name, and take the newest file only when names are not known. Browser asks where to save: change its setting, name it in the report | not run |
| `web.upload` | The API or connector of the system, when it has one | No action of its own. Click the upload field, then type the path into the window *Open* with `UIAutomation.PopulateTextField.PopulateTextField` and press *Open* | The window belongs to the browser and has the language of Windows: its elements are captured. A page that takes only dropped files: ask | not run |

## SAP: `sap`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `sap.logon` | The connection of `saperp` | SAP Logon is started (Launch SAP, check the name), then the forms of `SAP.SapLogin` (Log in to SAP) | Scripting must be allowed on the server and in SAP GUI. The password comes from a credential or sensitive input. A second logon asks a question in its own window. At the end `SAP.EndTransaction`, `SAP.CloseSapConnection` | not run |
| `sap.callTransaction` | `saperp`: `CallRfcJson`, when a function module does the whole work of the transaction; reading a table: `ReadTableVersion3` | `SAP.StartTransaction` | The connector does not run a transaction: it is another way to the same result, and the SAP team names the function module. Gateway and Premium needed | not run |
| `sap.readStatusbar` | The return table of the function module | `SAP.GetSapElementDetail` with the element id of the status bar, usually `wnd[0]/sbar` (check it with the SAP GUI recorder) | Read it after every step that saves. Texts change with the language: compare message type or number when the source gives it | not run |

## Files and folders: `file`, `folder`

Where the file is decides the column. `onedriveforbusiness` and `sharepointonline` for libraries, `filesystem` (with gateway) for a share or PC.

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `file.read` | `onedriveforbusiness`, `sharepointonline`, `filesystem`: `GetFileContentByPath` | `File.ReadTextFromFile.ReadText`; CSV: `File.ReadFromCSVFile.ReadCSV`; PDF: `Pdf.ExtractTextFromPDF.ExtractText` | Cloud: text files can arrive as base64: `base64ToString`. There is no CSV action in the cloud. Name the encoding; the source's default is often UTF-8. CSV: separator and header row are set, not guessed | not run |
| `file.write` | New file: `CreateFile`. Existing: `UpdateFile` with its id. Add to the end: `filesystem`: `AppendFile`; SharePoint and OneDrive: read, join, `UpdateFile` | `File.WriteText` with `IfFileExists` `Overwrite` or `Append`; CSV: `File.WriteToCSVFile.WriteCSV` | Append or overwrite: see `intent`; ask when V does not say. `AppendNewLine` `True` adds a line end the source may not write. Reading, joining and writing loses a change made in between | desktop verified for text |
| `file.copy` | `sharepointonline`: `CopyFileAsync`; `onedriveforbusiness`: `CopyDriveFileByPath`; `filesystem`: `CopyFile` | `File.Copy` | Desktop: `Destination` is a folder; a new name needs `File.RenameFiles.Rename` after it. `IfFileExists` is only `DoNothing` or `Overwrite`: "do nothing" gives **no error**, while many sources fail: test with `IF (File.IfFile.Exists ...)` | not run |
| `file.move` | `sharepointonline`: `MoveFileAsync`; `onedriveforbusiness`: `MoveFileByPath`; `filesystem`: copy, then `DeleteFile` | `File.Move`; new name in the same folder: `File.RenameFiles.Rename` | As `file.copy`. In SharePoint the item keeps its versions; between sites its id changes | not run |
| `file.delete` | `DeleteFile` of the connector, with the file's id | `File.Delete` | Test that it exists when the source ignores a missing file. SharePoint keeps it in the recycle bin, a PC does not | not run |
| `file.exists` | `GetFileMetadataByPath` and an `If` on its status, with `runAfter` for `Failed` too. SharePoint without an error: `GetFileItems` with a filter on the name, and the length of the result | `IF (File.IfFile.Exists File: ...) THEN`, `.DoesNotExist` | Cloud: a missing file is a failed action (404); the later steps need the right `runAfter`, or the run counts as failed. Desktop: does not wait. Waiting for a file: `WAIT (File.WaitForFile.Created ...)` Only 404 means missing (`cloud-flow.md`) | not run |
| `folder.list` | `sharepointonline`: `GetFileItems` (filter, subfolders) or `ListFolder`; `onedriveforbusiness`: `ListFolderV2`, or `FindFilesByPath` for a pattern; `filesystem`: `ListFolder` | `Folder.GetFiles`; folders: `Folder.GetSubfolders` | Order is not the same as in the source: sort when the work depends on it. Cloud: pages; set paging. Folders are in the list too: filter on `IsFolder`. Desktop: `FileFilter` `*.xlsx;*.xls`, `IncludeSubfolders` | not run |
| `folder.create` | `sharepointonline`: `CreateNewFolder` with the whole path. `onedriveforbusiness` has no such action: `CreateFile` with the path (check that it makes the folder) | `Folder.Create` with `FolderPath` and `FolderName` | Desktop: the parent folder has to exist: one action per level. Test first with `IF (Folder.IfFolderExists...)` | not run |

## Workbooks: `excel`

A cloud flow works on an **Excel table** in SharePoint or OneDrive, not on a range. Without a table: the developer makes one (Ctrl+T, once), or the
desktop flow does the work. A desktop flow opens the workbook once, does all its reading and writing, saves and closes.

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `excel.readRange` | `excelonlinebusiness`: `GetItems` (List rows present in a table) | `Excel.LaunchExcel.LaunchAndOpen`, `Excel.SetActiveWorksheet.ActivateWorksheetByName`, `Excel.ReadFromExcel.ReadAllCells` or `.ReadCells`; `FirstLineIsHeader` from `headers` | Cloud: 256 rows unless paging is on; dates arrive as serial numbers unless `dateTimeFormat` is `ISO 8601`; every value is text; blank rows are included. Desktop: `TypedValues` gives numbers and dates, `FormattedTextValues` what is shown, `PlainText` raw text. Drop blank rows only when the source does Cloud: blank rows at the end of a table are rows too and can fail a later step; filter them out | not run |
| `excel.writeRange` | Rows of a table: `AddRowV2` or `PatchItem` per row. A range: Microsoft Graph by an HTTP action | `Excel.WriteToExcel.WriteCell` with a table or list as `Value` writes the whole block from that cell | Writes no header row: write the names first when `headers` is `true`. Prefer the desktop side for many rows. Old rows below stay unless cleared, as in most sources | not run |
| `excel.appendRange` | `excelonlinebusiness`: `AddRowV2` per row | `Excel.GetFirstFreeColumnRow`, then `Excel.WriteToExcel.WriteCell` at that row; or `Excel.AppendCells` (four forms) | The first free row counts formatted cells as used. Column with gaps: `Excel.GetFirstFreeRowOnColumn`. Cloud: column names exactly as in the table; one row at a time Values placed by the report's column names: `LOOP` over the header cells, `SWITCH` on the name, `WriteCell` with the column number | not run |
| `excel.readCell` | `excelonlinebusiness`: `GetItem` by the key of the row. A cell by its address: Microsoft Graph, or the desktop side | `Excel.ReadFromExcel.ReadCell` | Desktop takes column and row apart: `B5` is column `B`, row `5` | not run |
| `excel.writeCell` | `excelonlinebusiness`: `PatchItem` (Update a row) with key column and key value | `Excel.WriteToExcel.WriteCell`, then `Excel.SaveExcel.Save` | Cloud: the key column must have one match only; the first match is changed, others are not, and its letter case counts. No key column: the developer adds one, or desktop. Desktop: row of the sheet = row in the table + 2 when row 1 is the header and the data starts in `A1` | not run |
| `excel.runMacro` | Desktop only | `Excel.RunMacro`; workbook opened with `LoadAddInsAndMacros` `True` | Macro settings of Excel must allow it. A message box in the macro stops the run. Read the macro: its work can often be done by actions | not run |

A workbook open by a person, or by an earlier run that failed, opens read-only and is not saved. Close Excel on the error path too.
Test on a copy, never on the customer's workbook.

## Tables, text, variables: `table`, `text`, `var`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `table.filter` | `Query` (Filter array); rows straight from a connector: its `$filter` | `Variables.FilterDataTable`; or a loop with `IF` and `Variables.AddRowToDataTable.AppendRowToDataTable` | Conditions as in [steps.md](steps.md). `MatchCase` as in the source. `$filter` of Excel takes one column. No row left is an empty list, not an error | cloud verified |
| `table.addRow` | `AppendToArrayVariable` with an object; a list made from another list: `Select` | `Variables.AddRowToDataTable.AppendRowToDataTable` | Values in the order of the columns on the desktop, by name in the cloud. Cloud: loop one at a time | not run |
| `table.copyStructure` | `InitializeVariable` with `[]`: the columns come with the rows | `Variables.CreateNewDatatable` with the column names; or copy the table and `Variables.ClearDataTable` | Desktop: name the columns from V's `files` or from the code that fills it | not run |
| `text.format` | `Compose` with `formatNumber`, `formatDateTime`, `concat` | `Text.FromNumber`; `Text.ConvertDateTimeToText.FromCustomDateTime`; joined text in `SET` | Set `culture`: the cloud uses `en-US` unless told, the desktop that of the PC. `Text.FromNumber` puts thousands separators in unless `UseThousandsSeparator` is `False`. Formats: [formulas.md](formulas.md) | not run |
| `var.set` | `InitializeVariable` once at the top, then `SetVariable`; `IncrementVariable`, `AppendToStringVariable`. A value set once: `Compose` | `SET name TO value` | Cloud: `SetVariable` cannot use the variable itself in its value: `Compose` first. In a loop: one pass at a time | desktop verified; cloud `Compose` verified |

## Mail: `email`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `email.send` | `office365`: `SendEmailV2`; from a shared mailbox `SharedMailboxSendEmailV2`; `saveAsDraft`: `DraftEmail`. `gmail`: `SendEmailV2`. `smtp`: `SendEmailV3` | `Outlook.SendEmailThroughOutlook.SendEmail` (`IsDraft`, `IsBodyHtml`); `Email.SendEmail.AuthenticateAndSend` for SMTP | Several addresses are joined with `;`. The cloud body is HTML: encode data and turn line ends into `<br>` when `html` is not `true`. Attachments in the cloud are name and content, read before. `retryPolicy` `none`. Test address first, never the customer's receivers | not run |
| `email.read` | `office365`: `GetEmailsV3`; `gmail`: `SearchEmails`; `outlook`: `GetEmailsV2`. Mail that **starts** the bot: a trigger, `OnNewEmailV3` | `Outlook.RetrieveEmailMessages.RetrieveEmails`; `Email.RetrieveEmails.Retrieve` for IMAP | Set `top` from `max`: the default is 10. `unreadOnly` is `fetchOnlyUnread`: write it as `true` or `false` in every case. Reading does not mark as read: `MarkAsRead_V3`, `MoveV2`. Order: newest first. Desktop `MarkAsRead` as in the source | not run |
| `email.saveAttachments` | `includeAttachments` or `GetAttachment_V2`, then the file action of the store | `Outlook.RetrieveEmailMessages.RetrieveEmailsAndSaveAttachments`; `Email.RetrieveEmails.RetrieveAndSaveAttachments` | Pictures in the signature are attachments too: filter on `isInline`, name or type. Equal names can overwrite each other: put a number or the time in front | not run |

## Web services, database, commands: `http`, `db`, `command`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `http.call` | A connector of the system; else `Http` (Premium), then `ParseJson` | `Web.InvokeWebService.InvokeWebService`, `...Post` and other forms; then `Variables.ConvertJsonToCustomObject` | Cloud: a status of 400 and more fails the action. Desktop: `FailOnErrorStatus` is off by default: set it or test the status; set `Accept` and `ContentType`, which are XML by default. Keys are secrets: secure inputs. `retryPolicy` `none` when the call creates something | not run |
| `db.query` | `sql`: `GetItems_V2`, `PostItem_V2`, `PatchItem_V2`, `DeleteItem_V2`; a written query: `ExecutePassThroughNativeQuery_V2`; `ExecuteProcedure_V2` | `Database.Connect.Connect` once, `Database.ExecuteSqlStatement.Execute`, `Database.Close` | Values never go into the SQL text by joining: parameters in the cloud; on the desktop check and escape them, see [formulas.md](formulas.md). Through a gateway a written query does not work: procedure `ExecuteProcedure`. The connection string holds a password: sensitive input | not run |
| `command.run` | Desktop only | `Scripting.RunDOSCommand.RunDOSCommand` (output, error text, exit code); `Scripting.RunPowershellScript.RunScript`; a program: `System.RunApplication.RunApplicationAndWaitToComplete` | Neither fails by itself when the command fails: test the exit code or `ScriptError`. Data goes in by a file or a quoted value, see "Text from data" in [formulas.md](formulas.md). `%` in the command is doubled | not run |

## Queues, settings, credentials: `queue`, `asset`, `credential`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `queue.add` | `commondataserviceforapps`: `CreateRecord` in the table of work queue items | `WorkQueues.EnqueueWorkQueueItem.WithUniqueId`, `.WithoutUniqueId` | `reference` is the unique id: a second item with it is refused, handle that error. `values` go in as JSON text. `dueDate` is `ExpiryDate`, `deferDate` is `DelayUntil`. The queue is made by the developer in the portal | not run |
| `queue.next` | `commondataserviceforapps`: `PerformBoundAction` with `Dequeue` | `LOOP WHILE (WorkQueues.ProcessWorkQueueItem.ProcessWorkQueueItem ...)`: gives the next item until none is left | The desktop action is a loop: the source's loop around "get next" becomes this one. A list that fits in one run may be better off as a plain loop | not run |
| `queue.setStatus` | `commondataserviceforapps`: `UpdateOnlyRecord` on the item | `WorkQueues.UpdateWorkQueueItem.UpdateWithProcessingNotes`: `Processed`, `BusinessException`, `ITException`, `GenericException`; again later: `WorkQueues.RequeueWorkQueueItem.RequeueWithProcessingNotes` | `successful` is `Processed`; `failed` with `errorKind` business is `BusinessException`, else `ITException`. Automatic retries are a setting of the queue. `reason` is the processing note | not run |
| `asset.get` | Environment variable, `@parameters('<key>')` | Input of the desktop flow, filled by the cloud flow or by its default | See "Settings" in [components.md](components.md). An asset that the bot also **writes** is not an environment variable: a SharePoint list or Dataverse row | not run |
| `credential.get` | Connection of the connector. Else a secret environment variable: `commondataserviceforapps`: `PerformUnboundAction` with `RetrieveEnvironmentVariableSecretValue`; or `keyvault`: `GetSecret` | Get credential (check the name), or an input marked as sensitive | First ask whether a connection or a signed-in program makes it needless. Secure inputs and outputs on every action that carries it. User name and password are two values | not run |

## Run: `run`

V names no log place and a cloud flow starts the desktop flow: a text output. It is lost when the run fails; say so.

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `run.log` | The run history shows every action. A text that a person looks for: `Compose` with a clear name. A log that must stay: a row in a list or file | `File.WriteText` with `Append` and the time in front; `Logging.LogMessage` (Premium, 128 characters, seen in the portal only) | The history is kept 28 days. No personal data or secret in a log. Leave a log line out only with a line in the report | cloud `Compose` verified; desktop file verified |
| `run.delay` | `Wait` (Delay) | `WAIT 2` in seconds | `ms` of V is divided by 1,000. A delay that waits for a screen or file becomes `ui.waitFor` or a wait for the file. A cloud delay is not exact to the second | not run |
| `run.screenshot` | None: a cloud flow has no screen | `Workstation.TakeScreenshot.TakeScreenshotAndSaveToFile`; a page: `WebAutomation.TakeScreenshot.TakeScreenshotSaveToFile` | Can show personal data: ask where it may be kept | not run |
| `run.checkStop` | None: a run is cancelled in the portal. A bot that must stop between two items: a flag in a list, read in the loop | `IF (FlowControl.IfSafeStop ShouldStop: True) THEN`, clean up, `EXIT` | Put it at the start of each pass | not run |

## Pictures and text recognition: `image`, `ocr`

| Action | Cloud flow | Desktop flow | Prefer, traps | Mark |
|---|---|---|---|---|
| `image.click` | Desktop only | Move mouse to image, with a click (check the name) | A UI element first. A picture depends on resolution, zoom and theme, and is taken on the PC that runs the flow: it is a step for the developer in PAD | not run |
| `image.exists` | Desktop only | If image, Wait for image (check the name) | As `image.click`. Needs a visible screen | not run |
| `ocr.readText` | AI Builder, Recognize text in image or document (check the name); needs credits | `OCR.ExtractTextWithOCR.ExtractTextFromScreenWithWindowsOcr`, `...FromForegroundWindow...`, `...FromFile...` | Try `ui.readText` or the PDF text first. Clean and check the result: `0` and `O`, `1` and `l`. The language pack of Windows is needed | not run |

## Actions not in this list

An action marked `proposed`, or a name without a row here:

1. Read its `intent`, `args`, `result` and the block of the source tool. They say what goes in and what comes out.
2. Look for the same work: first a row above with the same result, then the connector's page, then the groups of PAD.
3. Found and the name is confirmed: build it, and write the action, what it became and `not run` in the report.
4. Found but the name is not confirmed: write "check the name" in the report; the developer copies the action from PAD or the cloud designer.
5. Nothing found: offer the ways of "No ready action" in [components.md](components.md).
6. The meaning is not clear: ask. Without an answer the step is `needs redesign`.

Never drop the step, and never build it as something that only looks similar.

## Arguments that change the work

| Argument | Rule |
|---|---|
| `result` | Its name stays the name of the variable where the target allows it. Cloud: the output of the action, no variable needed |
| `path` with a variable part | Build it once, before its first use. Relative paths of the source have no meaning here: make an input or environment variable for the folder |
| An argument in the block of the source tool | Read it: timeouts, "continue on error", "delay after" change the behaviour. "Continue on error" is `ON ERROR` on the desktop, `runAfter` with `Failed` in the cloud |
| An argument that has no counterpart | Name it in the report with its effect |
| A default that is not in V | Look in `defaults`; else use the target's default and name it when it changes the work |
