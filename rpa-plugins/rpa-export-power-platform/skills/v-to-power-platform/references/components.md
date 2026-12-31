# Choosing the component

Created: 2026-12-31 | Last updated: 2026-12-31

Which part of Power Platform does each piece of work, how many flows there are, and what to offer when nothing fits.
The action for each step is in [actions.md](actions.md), step kinds are in [steps.md](steps.md).

**Marks:** `verified` means it ran in Power Platform and the result was checked. `not run` means it did not. Report what is
`not run` as such. Everything on this page is `not run` unless a line says otherwise.

PAD = Power Automate for desktop, the program that writes and runs desktop flows.

## 1. Give every step a side

Judge the work, not the source tool: a source step that drives Excel on a screen can be a connector action.

| The step | Side |
|---|---|
| Needs a window, a browser page, a mouse, a keyboard, a picture or text on the screen | Desktop flow |
| Runs a program, a script, a macro, or ends a process | Desktop flow |
| Reads or writes a file on a PC or a share | Desktop flow. The File System connector with a gateway only when nothing else needs a PC |
| Reads or writes a file in SharePoint or OneDrive | Cloud flow |
| Mail, Teams, a list, a database or an API with a connector | Cloud flow |
| Waits for a person, for hours or days | Cloud flow |
| Starts by an event or a time | Cloud flow |
| Condition, loop, variable, text or number work | The flow that holds the steps around it |
| Regular expressions, code, sums over many rows | Desktop flow (Text group, .NET or PowerShell script), or rewrite with cloud functions |

Then look at the steps together:

- A mail, web call or workbook step between desktop steps may stay in the desktop flow when moving it would cut one
  loop into two flows. Desktop flows have their own mail, HTTP and Excel actions.
- A file step between cloud steps may move to SharePoint or OneDrive when the developer agrees. Ask once, for all files.
- `run.needsDesktop` `false` in V says that no screen is needed. It does not say that no PC is needed: files, scripts and
  programs can still be there.

## 2. Shape of the solution

Go down the list and stop at the first line that fits.

| Case | Shape | Reason |
|---|---|---|
| No step needs a PC | One cloud flow | No machine to keep running |
| Desktop steps, and the PC has Windows Home, or there is no Premium licence | One desktop flow, started by hand | The cloud cannot start it. Trigger, approval and queue parts of V go into the report as `needs redesign`, or into a separate cloud flow that does not call the desktop flow |
| Started by a person, all work on one PC, no long wait | One desktop flow with subflows | One place to test; browser, Excel and tables stay open between steps |
| Started by time only, all work on one PC | One small cloud flow with a schedule that starts one desktop flow | A desktop flow's own schedule is a preview feature |
| Started by mail or file, or a person decides in between, or cloud and PC work are mixed | One cloud flow and one desktop flow | Only cloud flows have these triggers and can wait for days |
| Many items that each need their own retry, or several PCs | A flow that fills a work queue, and one that works on it | One failed item does not stop the others |
| Several triggers with different work | One cloud flow per trigger, the shared part as a child flow | A flow has one trigger |

Write the reason next to the choice, and name the next best shape when it was close.

### Cloud flow and desktop flow together

- The cloud flow holds trigger, mail, approval and final report. The desktop flow holds what needs the PC.
- Call the desktop flow **once with all items**, not once per item: every call waits for the machine and signs in.
  Call per item only when an item needs its own retry or machine.
- Return a result and a message as outputs. The cloud flow decides what follows from them.
- Values cross as text, number, boolean, list, table or object, 2 MB at most. A window, browser or Excel instance does not cross.
- Pass **every** input on each call. A run started from the cloud does not use the defaults
  ([community](https://github.com/JoeG592/pad-robin-action-kb)).
- Work before a long wait and after it are two calls of the desktop flow, or two desktop flows. Nothing stays open between them.

### When to split further

| Reason | Split |
|---|---|
| A cloud flow comes near 400 actions, or needs more than 8 levels | Move a part into a child cloud flow (`Workflow`), which returns with a response |
| A V flow is called from several places in a cloud flow | Child cloud flow. Called once, or only one or two actions: write them in place, in a `Scope` |
| A V flow is called in a desktop flow | Subflow of the same desktop flow; it sees all variables |
| The work after a `manual` step can be days later | A second flow, or an approval in the first |
| Attended and unattended work | Separate desktop flows |

A child cloud flow that uses connectors needs them set to the flow's own connections (**Run only users**), otherwise the
parent cannot call it ([Microsoft](https://learn.microsoft.com/en-us/power-automate/create-child-flows)).

## 3. Limits that decide a design

Compare them with `run.volume` in V. When V is silent, ask for the usual and the largest number of items.

| Cloud flow | Limit |
|---|---|
| Actions, nesting, cases of a switch, variables | 500, 8 levels, 25, 250 |
| One expression; name; description | 8,192, 80 and 256 characters |
| Items of one loop | 5,000 on the low profile, 100,000 on others |
| Items read by paging | 5,000 on the low profile |
| Loop on a condition | 60 passes or 1 hour unless set; 5,000 passes at most. Always set both limits |
| Length of a run | 30 days, waiting included |
| One call of a system | 120 seconds, unless the connector answers later by itself |
| Actions run in 24 hours | 10,000 on the low profile. Every action counts, retries and pages too |

The low profile covers the free and Microsoft 365 plans, trials and the developer plan
([limits](https://learn.microsoft.com/en-us/power-automate/limits-and-config)).

**Count the actions:** items × actions per item × runs per day. Above the limit, replace a loop by **Select** and **Filter
array**, which work on a whole list as one action, or move the loop into a desktop flow, where actions are not counted.

| Connector | Limit |
|---|---|
| Excel Online (Business) | Needs an Excel **table** in a file in SharePoint or OneDrive. 256 rows without paging. 25 MB. One filter per column, one column to sort by. Changes the first match only. A written row can take 30 seconds to appear. A file can stay locked for 6 minutes. 100 calls a minute |
| Office 365 Outlook | **Get emails** returns 10 by default, 1,000 at most, and filters by sender or subject look at the first 250 of the folder. Use the search query for older mail |
| Gmail with an `@gmail.com` account | Only an approved list of other services in the same flow. Approvals and Desktop flows are not on it: such a flow stays off |
| File System | Gateway needed. 30 MB, 20 MB for a new file |
| SharePoint | 100 MB per file; a name with a dot as a dynamic list name fails |
| SQL Server | 110 seconds per query. **Execute a SQL query (V2)** does not work through a gateway: use a stored procedure |
| Desktop flows | 70 starts a minute for each connection |

Sources: [Excel](https://learn.microsoft.com/en-us/connectors/excelonlinebusiness/),
[Outlook](https://learn.microsoft.com/en-us/connectors/office365/), [Gmail](https://learn.microsoft.com/en-us/connectors/gmail/),
[File System](https://learn.microsoft.com/en-us/connectors/filesystem/), [SQL](https://learn.microsoft.com/en-us/connectors/sql/).

| Desktop flow | Limit |
|---|---|
| Windows Home | Cannot be registered as a machine: no cloud flow can start a flow on it. Running by hand or by its run link works (`verified`) |
| Runs at the same time | One per Windows session |
| Attended run | The user is signed in and the screen is not locked; nobody works on the PC meanwhile |
| Unattended run | Needs its own licence, all users signed out, a set screen size |
| Excel, Word and Outlook actions | The program is installed. Outlook actions need classic Outlook |
| Browser actions | The Power Automate extension in the browser, or WebDriver |
| Programs run as administrator | PAD has to run as administrator too |
| Files in folders synced by OneDrive or SharePoint | Can fail to open: work on a local copy |
| Rows | Read a sheet into a table at once; do not read thousands of cells one by one |

## 4. Order of preference for one piece of work

| Work | First | Second | Third |
|---|---|---|---|
| Send or read mail | Outlook or Gmail connector | The same step in the desktop flow: Outlook group | Email group (IMAP, SMTP) |
| Workbook in SharePoint or OneDrive, data in a table | Excel Online (Business) | Desktop Excel actions on a local copy | |
| Workbook on a PC, a range, macros, formats | Desktop Excel actions | A script | |
| API | Connector for the system | Custom connector, or HTTP action | **Invoke web service** in the desktop flow |
| Web page without an API | Browser actions | JavaScript on the page | Pictures and keys |
| Windows program | Actions made for the program | UI elements | Keys, then pictures and OCR |
| SAP | SAP ERP connector, when a function module does the work | SAP actions | UI elements |
| Files on a PC | File and Folder actions | File System connector | PowerShell |
| Script of the source | Write it as actions when it is short | PowerShell or .NET script action | Program or command |
| PDF with text | PDF actions | AI Builder | |
| Scanned or changing documents | AI Builder | OCR actions, text only | A person reads it |
| Database | SQL Server connector in a cloud flow, Database actions in a desktop flow | | |
| List of work with retries | Work queue | SharePoint list or Dataverse table with a status column | Status column in the workbook |
| A person decides | Approval | Mail with options | Question on the screen of an attended run |

Microsoft's own order inside a desktop flow is: connector actions, actions made for the application, UI and browser
automation, then pictures, OCR, mouse and keyboard.

Preview features are chosen only when the developer agrees. Do not choose what is deprecated: Office Scripts from a flow
(**Run script**), versions of an action marked deprecated on the connector page.

## 5. No ready action

Offer the ways that exist, the recommended one first, each with what it costs. The developer chooses.

| Way | Fits when | Needs |
|---|---|---|
| Another connector | The system has one under another name or by another maker | A connection; often a premium licence |
| HTTP action in a cloud flow | The system has a web API and the sign-in is simple | Premium licence |
| Custom connector | The API is used in several flows, or signs in with OAuth or a key | Premium licence, and somebody who makes it from the API's description |
| **Send an HTTP request to SharePoint**, or HTTP with Microsoft Entra ID for Microsoft Graph | A Microsoft 365 function without an action, such as a range of a workbook | A connection; for the second, consent of an administrator |
| Script in a desktop flow (PowerShell, .NET, a program) | A calculation, a file format, regular expressions, a tool with a command line | A PC |
| UI or browser actions | Only a screen exists | A PC, and somebody who captures the elements |
| Approval | A decision that no rule describes | Dataverse in the environment |
| Manual step | Rare work, or work that needs a signature or a physical thing | A person who is told and answers |
| Changed process | The source's way is a workaround for its tool, such as copying through a sheet | An answer from the customer, written into V as `agreed` |

A step is `needs redesign` only when none of these fits or the developer does not want any. Do not invent an action
or an operation name. When a name is not in these references or on the connector's page, write "check the name" and look it up.

## 6. Connecting to systems

| System | Way | Who does what |
|---|---|---|
| Microsoft 365 (Outlook, SharePoint, OneDrive, Excel, Teams) | Connection reference to the connector | Developer signs in once |
| Gmail | Connection reference `shared_gmail`. With `@gmail.com` see the limit above | Developer signs in |
| Other mail | Desktop flow, Email group: server, port, user, password | Password by a credential or a typed input |
| API with a key | Custom connector that keeps the key; or HTTP action with a secret environment variable | Developer enters the key, never the skill |
| API with OAuth | Custom connector | Developer registers the application |
| Database reachable from the cloud | SQL Server or the database's own connector | Developer enters the sign-in |
| Database or files inside the company | The connector with an on-premises data gateway, or a desktop flow on a PC inside | Administrator installs the gateway |
| FTP, SFTP | SFTP - SSH connector, or FTP actions of a desktop flow | Developer enters the sign-in |
| Web page with sign-in | A browser profile that is signed in already; else a credential typed into the page | Developer signs in to the profile. A one-time code is typed by a person: attended run |
| Windows program with sign-in | Windows sign-in of the program; else a credential | |
| SAP GUI | SAP actions; scripting allowed on server and client | SAP team |
| Remote desktop, Citrix | The Power Automate agent on the remote side; without it, pictures and keys | Administrator |

A connection is made by the developer in the portal. The solution holds a connection reference only: no login is in the files.

### Secrets

| Way | Needs |
|---|---|
| Connection of a connector | Nothing more. First choice |
| Secret environment variable | Azure Key Vault in the same tenant |
| Credential (**Get credential** in PAD) | Premium, a registered machine, Key Vault or CyberArk |
| Sensitive input typed at the start of an attended run | Nothing. No default value: it would be readable in the flow |
| Program or browser that is already signed in | Nothing |

A sensitive value in a cloud flow also needs **Secure inputs** and **Secure outputs** on every action that carries it.
A plain environment variable, a default value and a script text are not places for a password.

### Settings

| Side | Way |
|---|---|
| Cloud flow | Environment variable, `@parameters('<key>')` |
| Desktop flow called by a cloud flow | Input of the desktop flow; the cloud flow passes its environment variable |
| Desktop flow started by hand | Input with a default value. The action **Retrieve environment variable** exists, but needs an entry in the flow's dependencies: use it only when [desktop-flow.md](desktop-flow.md) says how |

## 7. Triggers and schedules

| V trigger | Power Platform |
|---|---|
| `schedule` | Cloud flow with **Recurrence**; set the time zone by name, days and hours (`verified`: the trigger; not run: time zone, days, hours). It may run at once when it is turned on without a start time |
| `manual` | Cloud: **Manually trigger a flow**. Desktop: run in PAD or by its run link (`verified`: the run link) |
| `mail` | **When a new email arrives (V3)** (Outlook) or **When a new email arrives** (Gmail). Filter in the trigger, not after it |
| `file` | SharePoint or OneDrive **When a file is created**. File System trigger with a gateway; it does not look into subfolders. A folder on a PC without a gateway: a schedule and **Get files in folder** |
| `queue` | A schedule that starts the flow that empties the queue (no interval given: ask; else every 5 minutes, named in the report). A trigger on a new work queue item is a Dataverse row trigger and not described by Microsoft for this use: try it before relying on it |
| `api` | **When an HTTP request is received**. Premium. Its address holds a key: treat it as a secret |

- Two runs at the same time work on the same files. Set the trigger's concurrency to 1 when the bot reads and writes
  one workbook or folder. It cannot be taken back except by adding the trigger again.
- A trigger that checks at intervals counts as a request each time.
- A flow that keeps failing for 14 days is turned off, and one without a run for 90 days can be.

## 8. A person decides

A scheduled flow that waits for days must not ask again on the next run: mark the item when it is taken and release the
mark when the run fails, or keep the state in a list. A mark in the user's file is asked about first. Limiting the flow to
one run at a time would block all new items while one approval is open. During tests, approval and Teams receivers go to
the test address too, like mail.

| Way | Use |
|---|---|
| **Start and wait for an approval** (`StartAndWaitForAnApproval`) | The flow waits, 30 days at most. The answer is in the output |
| **Create an approval** and **Wait for an approval** | Something has to happen between asking and waiting |
| **Send email with options** (`SendMailWithOptions`) | A choice of a few words, no approval record |
| Adaptive card in Teams (`PostCardAndWaitForResponse`) | The answer has several fields |
| **Display message** or a list to select from, in a desktop flow | A person sits at the PC during the run; the PC waits too |
| Answer in a workbook or list that a later run reads | The source works this way and it is to stay so |

- Set a timeout, and say what happens after it. V does not hold it: ask.
- A wait longer than 30 days: store the state in a list, end the run, and let a second flow go on.
- A bot that writes requests and later reads answers from a sheet is **not** an approval. Changing it is a change of the
  process: offer it, build it only when it is `agreed`.
- In an environment other than the default, the first approval flow has to be run by an administrator.

## 9. Queues

| Source has | Take |
|---|---|
| Queue with statuses, retries, several robots | Work queue (Dataverse, premium) |
| Queue as a list only, no Premium licence | SharePoint list with a status column, one reader |
| Queue of a queue system that stays after the migration | Keep it there and connect to it: connector, HTTP or custom connector. Ask |
| Queue of the source tool that another bot of that tool fills | A work queue; the report names the filler, which has to write to it |

- A desktop flow reads with **Process work queue items**, which loops until the queue is empty. A cloud flow takes one
  item with **Perform a bound action**, `Dequeue`, on the queue's row
  ([Microsoft](https://learn.microsoft.com/en-us/power-automate/desktop-flows/work-queues-process)).
- Automatic retry applies to the status for an IT exception only. A business exception is final.
- An item stays in *Processing* when the flow dies. Say in the report how such items are put back.
- About five readers at the same time is the recommended maximum.
- The Dataverse actions on work queue items (`Dequeue`, the status values, the result fields, the answer of an empty queue)
  are not run: copy them once from the designer, or mark them "check the name" in the report.

## 10. Licences to name in the report

| Used | Needs |
|---|---|
| Standard connectors only; desktop flow by hand | No extra licence. PAD in another than the default environment needs Premium, although the run link worked without one (`verified`) |
| Premium or custom connector, HTTP action or trigger, Dataverse actions, a desktop flow started from the cloud | Premium per user, or a Process licence for the flow |
| Unattended run | Process licence for the machine |
| Work queue, credential, premium connector in a desktop flow | Premium |
| AI Builder | Credits. Without them the call is refused |
| Developer plan | Premium connectors, but no rights for desktop flows from the cloud and none for AI Builder |

Check the current conditions at Microsoft before giving a price or a promise:
[licence types](https://learn.microsoft.com/en-us/power-platform/admin/power-automate-licensing/types).
