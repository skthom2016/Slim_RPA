# UiPath study: what a UiPath bot contains

Created: 2026-12-30 | Last updated: 2026-12-31

Status: study from UiPath's public documentation, corrected from two real packages written with Studio 26.0 (`tracto/demo/uipath-to-v/`). Section 12 lists what those packages confirmed and what is still open.

This document lists everything a UiPath bot can contain, so that the V format (`v-design.md`) can record it. Each section ends with **V records**: what the importer writes into V for that part.

## 1. What is exported

| Item | What it is |
|---|---|
| Project folder | The source, as Studio keeps it: `project.json`, `.xaml` workflow files, and supporting folders |
| `.nupkg` package | The published form. A zip file holding the project files under `content/`, compiled files under `lib/`, and a `.nuspec` file with the package id, version, authors, description and release notes |
| Library package | A `.nupkg` of reusable workflows that other projects use as activities |

A package unzips with any zip tool. The importer works the same from a project folder or an unzipped package.

Files and folders found in a project:

| Path | Content |
|---|---|
| `project.json` | Project definition (section 2) |
| `Main.xaml` and other `.xaml` | Workflows (sections 3 to 7) |
| `entry-points.json` | The workflows that can be started, with their arguments |
| `bindings_v2.json` | Resources outside the package that the bot refers to, such as an Integration Service connection, each with the activity that uses it |
| `operate.json`, `package-descriptor.json` | Written into the package when it is published: run settings, and where the other JSON files are |
| `project.uiproj` | A short project file; repeats the name and main workflow |
| `*.cs` | Coded workflows and code source files (newer Studio versions) |
| `Framework/` | Workflows of the REFramework template (section 9) |
| `Data/Config.xlsx` | REFramework settings workbook (section 9) |
| `.objects/` | Object Repository: applications, screens and UI elements with their selectors. The folder can exist with nothing in it |
| `.screenshots/` | Images Studio captured for activities. Informative only |
| `.settings/` | Project-wide activity defaults (section 11). Needed: they decide input methods and delays where an activity sets none |
| `.local/`, `.project/`, `.publish/`, `.tmh/` | Local cache, design data, earlier published packages, test data. Not needed. `.publish/` can sit inside a package and hold older packages |
| `.entities/` | Data Service entity definitions |
| `Tests/` or test case `.xaml` | Test cases (Test Suite) |
| Other files | Templates, input workbooks, scripts the bot uses |

**V records:** the package id, version and description; the list of workflow files; the list of other files the bot ships with; the outside resources named in the bindings.

Files may start with a byte order mark. A reader must accept both.

## 2. `project.json`

| Field | Meaning |
|---|---|
| `name`, `description`, `projectVersion` | Identity of the bot |
| `main` | The entry workflow, usually `Main.xaml` |
| `entryPoints` | Workflows that can be started, each with its input and output arguments |
| `dependencies` | Activity packages and versions the bot needs (section 8) |
| `studioVersion`, `schemaVersion` | The Studio version it was written with |
| `expressionLanguage` | `VisualBasic` or `CSharp`: the language of every expression in the project |
| `targetFramework` | `Legacy` (.NET Framework 4.6.1), `Windows` (.NET 6+, Windows only) or `Portable` (cross-platform) |
| `runtimeOptions` | `isAttended`, `requiresUserInteraction` (false declares a background process; the workflows can still need a desktop, so check the activities), `supportsPersistence` (long-running workflows), `isPausable`, `executionType`, `readyForPiP`, `startsInPiP`, `pipType`, `autoDispose`, `robotVersion`, `workflowSerialization`, `mustRestoreAllDependencies`, `excludedLoggedData` (name patterns whose values stay out of the logs) |
| `designOptions` | `projectProfile`, `outputType` (`Process`, `Library`, `Tests`), `modernBehavior` (modern or classic UI activities; can be absent), `processOptions`, `libraryOptions`, `fileInfoCollection` (test case files) |

**V records:** identity, entry workflow, expression language, framework, attended or unattended, foreground or background, long-running or not, the dependency list.

## 3. Workflow types

A `.xaml` file holds one workflow. Its root is one of:

| Type | Shape | Used for |
|---|---|---|
| **Sequence** | Activities one after another | Linear steps |
| **Flowchart** | Nodes joined by arrows: Flow Decision, Flow Switch, activities; arrows can go backwards | Branching logic and loops drawn as arrows |
| **State Machine** | States with entry and exit actions, and transitions with conditions | Process skeletons; the REFramework is one |
| **Global Exception Handler** | One per project; runs on any unhandled error and decides Continue, Ignore, Retry or Abort | Project-wide error handling |
| **Coded workflow** (`.cs`) | C# code calling activity services | Logic easier written as code |
| **Test case** | Given, When, Then sections with verification activities | Automated tests of workflows |

Workflows call each other with **Invoke Workflow File**, passing arguments.

**V records:** one flow per workflow with its type. A flowchart or state machine is recorded with its nodes or states and their transitions; it is not flattened by the importer.

## 4. Arguments and variables

| Item | Details |
|---|---|
| **Arguments** | Per workflow. Direction `In`, `Out` or `In/Out`; a .NET type; an optional default. Arguments of the entry workflow are the bot's inputs and outputs, set from Orchestrator or a trigger |
| **Variables** | Scoped to a container activity (a Sequence, a Flowchart, the body of a loop). A .NET type and an optional default |
| **Common types** | `String`, `Int32`, `Double`, `Boolean`, `DateTime`, `TimeSpan`, `String[]`, `List<T>`, `Dictionary<K,V>`, `DataTable`, `DataRow`, `GenericValue`, `SecureString`, `NetworkCredential`, `QueueItem`, `MailMessage`, `UiElement`, `Browser`, `Object` |
| **Global constants and variables** | Project-wide values (newer Studio versions) |

**V records:** each argument and variable with name, direction or scope, type and default.

## 5. Expressions

How a value is written in the `.xaml`:

| Written as | Means |
|---|---|
| `Text="[in_Name]"` | An expression, inside square brackets |
| `SheetName="Sheet1"` | Plain text |
| `Element="{x:Null}"` | Set to nothing |
| `<InArgument x:TypeArguments="x:String">[...]</InArgument>` | The same, as a child element instead of an attribute |
| `<Literal ... />` | A fixed value |

Every activity property can hold an expression in the project's language (VB.NET by default, or C#). Expressions use the .NET library: string methods, date arithmetic, `DataTable.Select`, LINQ, `Convert`, regular expressions, `Environment`, `Path`, `File`.

Examples:

```
"Invoice " + in_Number + " posted on " + Now.ToString("dd.MM.yyyy")
dt_Invoices.Select("[Status]='Open'").Length > 0
CInt(row("Amount")) > 1000 AndAlso row("Currency").ToString = "EUR"
```

**V records:** each expression as written, its language, and what it computes in plain words.

## 6. Control flow and error handling

| Activity | Meaning |
|---|---|
| **If**, **Else If** | Decision on a condition |
| **Switch**, **Flow Switch** | Branch by a value |
| **Flow Decision** | Decision node in a flowchart |
| **While**, **Do While** | Loop on a condition |
| **For Each** | Loop over a collection |
| **For Each Row in Data Table** | Loop over table rows |
| **For Each File in Folder**, **For Each Excel Row**, **For Each Email** | Loops over a source (modern activities) |
| **Parallel**, **Parallel For Each** | Branches run interleaved |
| **Pick**, **Pick Branch** | Wait for the first of several events |
| **Break**, **Continue** | Leave or skip a loop pass |
| **Try Catch** | `Try`, `Catch` blocks by exception type, `Finally` |
| **Throw**, **Rethrow** | Raise an error. `BusinessRuleException` marks a business error; any other is a system error |
| **Retry Scope** | Repeat a block until a condition holds, with a count and an interval |
| **Terminate Workflow** | End with an error |
| **Delay** | Fixed wait |
| **Invoke Workflow File** | Call another workflow with arguments |
| **Invoke Code**, **Invoke Method**, **Invoke Process** | Run VB.NET or C# code, a .NET method, or another published process |

Every activity can have a `DisplayName` and an annotation (a note the developer wrote). UiPath's own
activities add `ContinueOnError`, `DelayBefore`, `DelayAfter` and a timeout where they apply; the .NET
ones (Assign, If, Sequence, For Each) do not. A property is written only when it was set; otherwise
the project default holds. On classic UI activities the timeout is `TimeoutMS` on the inner target,
and delays are in milliseconds.

**Identifying an activity.** Each has an `IdRef` such as `Assign_23`. It repeats between files and can
repeat inside one file, and a `DisplayName` can repeat or be missing. File plus position in the tree
is the only safe identity.

**Table rows** are also looped with a plain For Each over `table.AsEnumerable()` or `table.Select(...)`,
with item type `DataRow`.

**V records:** each block with its kind, condition and children; `ContinueOnError`, timeouts and delays where they differ from the default; display names and annotations, which carry the developer's intent.

## 7. Working on applications

### 7.1 Two generations of UI activities

| | Classic | Modern |
|---|---|---|
| Container | Open Application, Open Browser, Attach Window, Attach Browser | **Use Application/Browser** |
| Actions | Click, Type Into, Get Text, Send Hotkey, Select Item, Check, Element Exists, Find Element, Wait Element Vanish, Get Attribute, Extract Structured Data, Close Application, Kill Process | Click, Type Into, Get Text, Keyboard Shortcuts, Select Item, Check/Uncheck, Check App State, Hover, Highlight, Take Screenshot, Extract Table Data, Get Attribute, Go To URL, Navigate Browser |
| Targeting | One selector | Target with a strict selector, a fuzzy selector, an image, and optional anchors; a validation order between them |
| Reuse | Selector repeated in each activity | **Object Repository**: applications, screens and elements defined once in `.objects/` and referenced by activities |

`designOptions.modernBehavior` in `project.json` says which generation a project uses. A project can mix both, and the field can be absent, so the generation is read from the activities themselves.

Open Browser can stand alone with an empty body, followed by activities with full selectors. The element name in the `.xaml` can differ from the name in Studio: classic Get Text is `GetValue`, and `GetFullText` is Get Full Text.

### 7.2 Selectors

A selector is an XML fragment naming an element by its attributes, from the window down:

```xml
<wnd app='notepad.exe' cls='Notepad' title='Untitled - Notepad' />
<wnd cls='Edit' />
```

```xml
<html app='chrome.exe' title='Orders' />
<webctrl tag='INPUT' id='orderNo' />
```

- Tag types: `wnd` (window), `ctrl` (control), `html` and `webctrl` (web), `uia` (UI Automation), `java`, `sap` (SAP GUI), `rdp` and `citrix`.
- Full selectors start at the top window; partial selectors sit inside a container.
- Wildcards `*` and `?`, variables in attributes (dynamic selectors), `idx` (position), and fuzzy and regular-expression matching.
- Anchors name a nearby element (a label next to a field) to find the target.

### 7.3 Input and output methods

| Kind | Methods |
|---|---|
| Input | **Hardware Events** (real mouse and keys, needs focus), **Simulate** and **Window Messages** (work in the background), **Chromium API** (browsers) |
| Reading text | **Full text**, **Native**, **OCR** |

Hardware Events is not written on a classic activity: it applies when neither Simulate nor Window Messages is set there or in the project defaults.

### 7.4 Automation without selectors

| Feature | Meaning |
|---|---|
| Image activities | Click Image, Find Image, Image Exists, Wait Image Vanish |
| OCR activities | Click OCR Text, Get OCR Text, with an OCR engine (Tesseract, UiPath Screen OCR, Microsoft, Google) |
| Computer Vision | CV Screen Scope with CV Click, CV Type Into, CV Get Text; finds elements with a neural network |
| Citrix and RDP | Native selectors when the UiPath Remote Runtime is installed on the server; images and OCR otherwise |

### 7.5 SAP

SAP GUI is automated through SAP GUI Scripting, with `sap` selectors. Dedicated activities: SAP Logon, SAP Login, Call Transaction, Click Toolbar Button, Read Statusbar, Select Menu Item, Table Cell Scope, Expand Tree.

**V records:** each application and screen; each element with its source selector, its Object Repository name if any, its anchors, and a description in plain words; the action done on it; the input method; whether it relies on an image, OCR or Computer Vision.

## 8. Activity packages

`dependencies` in `project.json` names the packages a bot uses. A name can end in `.Runtime`; a version in square brackets, `[24.10.7]`,
means exactly that version.

An activity's package cannot be read from its XML namespace: System, Excel and UI Automation activities
share `http://schemas.uipath.com/workflow/activities`. The importer needs a table of activity names.

The common packages:

| Package | Covers |
|---|---|
| `UiPath.System.Activities` | Control flow, files and folders, text, dates, collections, data tables, dialogs, Orchestrator assets and queues, logging, invoke |
| `UiPath.UIAutomation.Activities` | Everything in section 7 |
| `UiPath.Excel.Activities` | **Excel Application Scope** and **Use Excel File** (drive Excel), and **Workbook** activities (read and write `.xlsx` without Excel): Read Range, Write Range, Read Cell, Write Cell, Append Range, filter, sort, pivot, macros |
| `UiPath.Mail.Activities` | SMTP, IMAP, POP3, Outlook desktop, Exchange: send, get, move, save attachments |
| `UiPath.MicrosoftOffice365.Activities` | Outlook 365, OneDrive, SharePoint, Excel Online through Microsoft Graph |
| `UiPath.GSuite.Activities` | Gmail, Google Drive, Sheets, Docs, Calendar |
| `UiPath.WebAPI.Activities` | HTTP Request, SOAP, Deserialize JSON, Deserialize XML |
| `UiPath.Database.Activities` | Connect, Execute Query, Execute Non Query, Bulk Insert |
| `UiPath.PDF.Activities` | Read PDF Text, Read PDF With OCR, Extract PDF Page Range, Join PDF Files |
| `UiPath.Word.Activities` | Read, replace and append text, export to PDF |
| `UiPath.Presentations.Activities` | PowerPoint slides |
| `UiPath.Credentials.Activities` | Windows Credential Manager |
| `UiPath.Cryptography.Activities` | Encrypt, decrypt, hash text and files |
| `UiPath.FTP.Activities` | FTP and SFTP file transfer |
| `UiPath.Terminal.Activities` | Mainframe terminals (3270, 5250, VT) |
| `UiPath.Persistence.Activities` | Long-running workflows: Create Form Task, Wait for Task and Resume (Action Center) |
| `UiPath.IntelligentOCR.Activities`, `UiPath.DocumentUnderstanding.*` | Document Understanding: digitise, classify, extract, validate |
| `UiPath.MLServices.Activities` | Call machine-learning skills from AI Center |
| `UiPath.Testing.Activities` | Verify activities for test cases |
| `UiPath.IntegrationService.Activities` and connector packages | Salesforce, ServiceNow, Slack, SAP BAPI, Workday and other connectors |
| Custom and Marketplace packages | Any organisation's own activities |

File and data activities seen in most bots: Read Text File, Write Text File, Append Line, Copy File, Move File, Delete, Create Folder, Path Exists, Read CSV, Write CSV, Build Data Table, Add Data Row, Filter Data Table, Sort Data Table, Join Data Tables, Lookup Data Table, Output Data Table, Assign, Multiple Assign, Message Box, Input Dialog.

**V records:** the dependency list with versions; for each activity, the package it comes from.

## 9. REFramework

The Robotic Enterprise Framework is the template most production bots are built on. A bot built on it has this shape:

| State | Workflows | Does |
|---|---|---|
| **Init** | `InitAllSettings.xaml`, `InitAllApplications.xaml`, `KillAllProcesses.xaml` | Read the settings, close leftover applications, open and log in to the applications |
| **Get Transaction Data** | `GetTransactionData.xaml` | Take the next item of work: a queue item, a table row, a file |
| **Process Transaction** | `Process.xaml`, `SetTransactionStatus.xaml`, `RetryCurrentTransaction.xaml`, `TakeScreenshot.xaml` | Do the work for one item; set its status to Successful, Business Exception or System Exception; retry on a system exception |
| **End Process** | `CloseAllApplications.xaml`, `KillAllProcesses.xaml` | Close everything |

`Data/Config.xlsx` holds three sheets:

| Sheet | Holds |
|---|---|
| `Settings` | Values of the process: URLs, folder paths, the queue name, names of credential assets |
| `Constants` | Framework values: `MaxRetryNumber`, log messages, retry settings |
| `Assets` | Names of Orchestrator assets to read at start |

All of these are loaded into one `Dictionary<String, Object>` called `Config`, read everywhere as `Config("name").ToString`.

The business logic of such a bot is in `Process.xaml` and what it invokes. The rest is the framework.

**V records:** that the bot is built on the REFramework; the settings, constants and asset names of `Config.xlsx`; what a transaction item is and where it comes from; the retry count; which workflows hold business logic and which are framework.

## 10. Orchestrator: what lives outside the package

A bot depends on things that are configured in Orchestrator and are **not in the exported package**. They must be collected separately.

| Item | What it is |
|---|---|
| **Assets** | Named values read with **Get Asset**: Text, Bool, Integer. **Get Credential** reads a Credential asset (user name and a `SecureString` password). A value can be global or per robot |
| **Queues** | Lists of work items. **Add Queue Item** adds one with `SpecificContent` (fields), a `Reference`, priority, deadline and postpone date. **Get Transaction Item** takes the next. **Set Transaction Status** closes it as Successful or Failed (Business or Application exception). The queue has settings: maximum retries, unique reference, auto retry |
| **Triggers** | Time triggers (cron, time zone, calendar of non-working days), queue triggers (start when items arrive), event and API triggers |
| **Process** | The package version published to a folder, with its default input arguments, priority and runtime type |
| **Robots and machines** | Which machines and accounts run the process; attended or unattended; the screen resolution of the session |
| **Storage buckets** | File storage reached with storage activities |
| **Credential stores** | Where Credential assets are kept: the Orchestrator database, CyberArk, Azure Key Vault, HashiCorp Vault |
| **Integration Service connections** | Signed-in accounts for connectors such as Gmail, Microsoft 365 and Salesforce. The package holds the connector name and a connection id; the account stays outside |
| **Folders, roles** | Who may see and run what |
| **Logs** | Robot execution logs, with the log level and custom log fields |
| **Action Center** | Human tasks a long-running workflow waits for |

Other sources of credentials inside a bot: **Get Secure Credential** (Windows Credential Manager), **Get Password**, a password typed with **Type Secure Text**, and, in poor practice, plain text in a variable or in `Config.xlsx`.

**V records:** every asset name and type the bot reads; every queue name with its item fields and settings; how the bot is started and with what arguments; the credentials by name and purpose, never their values; the robot type and session needs.

## 11. Logging and settings of a run

| Item | Details |
|---|---|
| **Log Message** | Levels Trace, Info, Warn, Error, Fatal |
| **Add Log Fields**, **Remove Log Fields** | Custom fields on every log line |
| **Take Screenshot** | On error, in the REFramework |
| **Activity project settings** | Project-wide defaults for timeouts, delays and input methods (`.settings/`). One folder each for `Debug`, `Release` and `Design`, one file per activity package. Classic values are in milliseconds, modern ones in seconds. Files can exist for features the bot does not use |
| **Should Stop**, **Check Stop Signal** | The bot checks for a stop request from Orchestrator between transactions |

**V records:** log messages that mark business steps; project-wide default timeouts and delays.

## 12. Confirmed and open

| Point | State |
|---|---|
| Package layout: workflows and data files under `content/`, compiled files under `lib/` | Confirmed |
| Arguments, variables, VB.NET expressions, annotations | Confirmed |
| Invoke Workflow File with arguments in both directions | Confirmed |
| Classic browser activities and their selectors | Confirmed |
| Workbook activities (Read Range, Append Range) | Confirmed |
| Integration Service connection through `bindings_v2.json` | Confirmed with Gmail |
| How modern targets and Object Repository references are written in the `.xaml` | Open: neither package has them |
| How flowchart nodes and state machine transitions are written in the `.xaml` | Open: neither package has them |
| Try Catch, Retry Scope, C# expressions | Open: neither package has them |
| Desktop and SAP selectors | Open: neither package has them |
| REFramework: whether `Config.xlsx` is in the package | Open. Data workbooks in other folders are included |
| What Orchestrator information a bot's owner can export: assets, queue definitions, triggers | Open |
| Packages from older Studio versions | Open: both were written with Studio 26.0 |
