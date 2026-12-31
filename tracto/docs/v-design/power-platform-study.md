# Power Platform study

Created: 2026-12-31 | Last updated: 2026-12-31

How automation is built in Power Platform, which component does each kind of work, and how flows are
pushed, run and read from outside. Facts come from the Microsoft pages named under each section.

| Mark | Meaning |
|---|---|
| (none) | Stated on the Microsoft page named in the section |
| *Inference* | Drawn from the pages |
| **export** | Seen in a public solution export, not described by Microsoft |
| **community, unsupported** | From a community source |
| **tried** | Done in a test environment, see section 19 |
| **not confirmed** | No source settles it |

Lines that start with **V:** say what a V document gives for that part and what it cannot express yet.

Short forms in the source lines:

- `PA` = `https://learn.microsoft.com/en-us/power-automate`
- `DF` = `https://learn.microsoft.com/en-us/power-automate/desktop-flows`
- `AR` = `https://learn.microsoft.com/en-us/power-automate/desktop-flows/actions-reference`
- `CN` = `https://learn.microsoft.com/en-us/connectors`
- `LIC` = `https://learn.microsoft.com/en-us/power-platform/admin/power-automate-licensing`

PAD = Power Automate for desktop, the program in which desktop flows are written and run.

---

## 1. First guess: confirmed or corrected

| Part of a bot | First guess | Result |
|---|---|---|
| Starts by time, mail or new file | Cloud flow | Confirmed. For time only, a desktop flow can have its own schedule (preview) |
| Mail, OneDrive/SharePoint workbooks, approvals, APIs | Cloud flow with connectors | Corrected. Desktop flows can also use many cloud connectors, and have their own mail, Excel and HTTP actions. This work alone does not force a cloud flow. Approvals do |
| Conditions, loops, variables, formulas | The flow that holds the steps around them | Confirmed, but the two are not equal: desktop flows have no function library, cloud flows have no regular expressions |
| Web page without an API | Desktop flow, browser actions | Confirmed |
| Windows application, SAP GUI | Desktop flow, UI actions | Corrected for SAP: it has its own action group, and an SAP ERP connector exists for function modules |
| Files and folders on a PC, closing programs | Desktop flow | Mostly confirmed. The File System connector with a gateway also reaches PC and share files from a cloud flow |
| PowerShell, cmd, script | Desktop flow, scripting actions | Confirmed. Python is limited to 2.7 and 3.4 |
| Reading documents | AI Builder | Corrected. Use PDF and OCR actions first; AI Builder is for understanding a document and now needs credits |
| Queues | Work queues | Confirmed. Premium |
| Settings and logins | Environment variables, connection references, credentials | Confirmed with a condition: a secret variable or a credential needs Azure Key Vault or CyberArk |

---

## 2. Components

| Component | What it is for | Status and conditions |
|---|---|---|
| Automated cloud flow | Starts on an event: mail arrives, file or row is added | Current |
| Instant cloud flow | Started by a person, an app or a parent flow (**Manually trigger a flow**) | Current |
| Scheduled cloud flow | Starts by time (**Recurrence**: interval, frequency, time zone, start time, days, hours) | Current |
| Desktop flow | Drives Windows programs, browsers, files and scripts on a PC | Current. Starting it from the cloud is premium |
| Desktop flow schedule | Starts a desktop flow by time without a cloud flow | **Preview**. Missed runs are not made up |
| Connectors | Ready actions and triggers for a service | Standard or premium class |
| Custom connectors | A wrapper around a REST API, from OpenAPI, a Postman collection or blank. Sign-in: OAuth 2, basic, API key | Premium. Not usable in desktop flows |
| Approvals | A person decides: **Start and wait for an approval**, or **Create an approval** and **Wait for an approval** | Standard connector, needs Dataverse. Waiting is bounded by the 30-day run. In a non-default environment an administrator must run the first approval flow |
| AI Builder | Text recognition, invoices, receipts, IDs, own document models, sentiment, translation | Current; some models preview. The whole AI Builder group in PAD is **preview**. Needs credits, see section 7 |
| Work queues | Items with status, priority, expiry and JSON value, kept in Dataverse | Current, premium |
| Dataverse | Tables of the environment; also holds flows, queues and approvals | Premium |
| Office Scripts | Script inside an Excel workbook, called from a cloud flow | Both actions, **Run script** and **Run script from SharePoint library**, are marked **deprecated**. Do not choose for new work |
| Generative actions in cloud flows | A step described by intent only | **Preview**, few connectors. Do not choose |
| Computer use | A Copilot Studio agent that drives a screen | Generally available in Copilot Studio since May 2026; hosted browser and Cloud PC pool are preview. Belongs to an agent, not to a flow |
| Self-healing selectors | Repairs a UI or browser element that is not found | **Preview** |
| Copilot in the cloud designer | Building flows by chat | Retired 30 November 2026. **Record with Copilot** in PAD is deprecated |

Work queue facts that matter for a design:

- PAD actions: **Process work queue items**, **Update work queue item**, **Add work queue item**, **Add multiple work queue items**, **Requeue item with delay**, **Get work queue items by filter**, **Update work queue item processing notes**.
- Statuses: Queued, Processing, Processed, On hold, and Error (generic, IT or business exception, dead letter, processing timeout).
- Automatic retry applies to the IT exception only, with a maximum count.
- A cloud flow takes an item with the Dataverse action **Perform a bound action** (Dequeue), then **Parse JSON** and **Update a row**.
- An item stays in Processing if the flow dies. About 5 parallel readers is the recommended maximum.

Sources: PA/triggers-introduction · PA/run-scheduled-tasks · PA/schedule-desktop-flows · PA/get-started-approvals · PA/generative-actions-overview · CN/custom-connectors/ · CN/excelonlinebusiness/ · https://learn.microsoft.com/en-us/ai-builder/overview · https://learn.microsoft.com/en-us/ai-builder/model-types · AR/aibuilder · DF/work-queues · DF/work-queues-process · DF/work-queues-known-limitations · AR/workqueues · DF/self-healing · https://learn.microsoft.com/en-us/microsoft-copilot-studio/whats-new · https://learn.microsoft.com/en-us/microsoft-copilot-studio/configure-where-computer-use-runs

**V:** `triggers` choose the kind of cloud flow; `queues` become work queues; a step with no exact action stays `opaque`. V cannot yet express: waiting for a person's decision (who, how long, which answers), the class of a connector, and that a chosen component is a preview.

---

## 3. Kinds of work

### 3.1 Which component and which actions

"Desktop" names the PAD action group in **bold**, then the actions most used.

| Work | Desktop flow | Cloud flow |
|---|---|---|
| Windows application | **UI automation**: Click UI element in window, Populate text field in window, Press button in window, Set drop-down list value in window, Select menu option in window, Extract data from window, If window, Wait for window, Wait for window content. **Mouse and keyboard**: Send keys, Send mouse click. **System**: Run application, Terminate process, If process, Wait for process | None |
| Browser | **Browser automation**: Launch new Microsoft Edge / Chrome / Firefox, Go to web page, Create new tab, Click link on web page, Press button on web page, Populate text field on web page, Set drop-down list value on web page, Extract data from web page, Get details of element on web page, If web page contains, Wait for web page content, Run JavaScript function on web page, Close web browser | None; use an API or connector if the site has one |
| Scripts | **Scripting**: Run PowerShell script, Run DOS command, Run Python script, Run .NET script, Run VBScript, Run JavaScript. **CMD session**: Open CMD session, Read from CMD session, Write to CMD session, Wait for text on CMD session, Close CMD session | None on a PC |
| Mail | **Outlook** (classic Outlook only): Retrieve email messages from Outlook, Send email through Outlook, Process email messages in Outlook, Save Outlook email messages, Respond to Outlook mail message. **Email** (IMAP/SMTP): Retrieve email messages, Process email messages, Send email. **Exchange Server**: on-premises only | Office 365 Outlook: When a new email arrives (V3), Get emails (V3), Get Attachment (V2), Send an email (V2), Reply to email (V3). Gmail: When a new email arrives, Search emails, Send email (V2), Reply to email (V2) |
| Files and folders | **File**: Copy file(s), Move file(s), Rename file(s), Delete file(s), If file exists, Wait for file, Read text from file, Write text to file, Read from CSV file, Write to CSV file. **Folder**: Get files in folder, Create folder, Copy folder, Move folder, Delete folder, If folder exists. **Compression**: ZIP files, Unzip files | OneDrive and SharePoint connectors; File System connector through an on-premises data gateway |
| Excel | **Excel**: Launch Excel, Attach to running Excel, Read from Excel worksheet, Write to Excel worksheet, Get first free row on column from Excel worksheet, Find and replace cells in Excel worksheet, Run Excel macro, Save Excel, Close Excel | Excel Online (Business): List rows present in a table, Get a row, Add a row into a table, Update a row, Delete a row, Create table, Get worksheets |
| HTTP and API | **HTTP**: Invoke web service, Invoke SOAP web service, Download from web | A connector, a custom connector, or the HTTP action |
| Documents | **PDF**: Extract text from PDF, Extract tables from PDF, Merge PDF files. **Word** (Word installed). **OCR**: Extract text with OCR | AI Builder |
| Pictures on screen | **UI automation**: If image, Wait for image. **Mouse and keyboard**: Move mouse to image, Move mouse to text on screen (OCR). **OCR**: If text on screen, Wait for text on screen | None |
| SAP | **SAP automation**: Launch SAP, Start SAP transaction, Click SAP UI element, Populate SAP text field in element, Get details of SAP UI element, End SAP transaction, Close SAP connection | SAP ERP connector: Call SAP function (V2), Read SAP table with parsing |
| Citrix and Remote Desktop | UI and browser actions through the Power Automate agent for virtual desktops; without it, images, OCR and keys | None |
| Database | **Database**: Open SQL connection, Execute SQL statement, Close SQL connection | SQL Server connector (premium) and others |
| Terminal (mainframe) | **Terminal emulation**: Open terminal session, Set text on terminal session, Get text from terminal session, Send key to terminal session, Wait for text on terminal session, Close terminal session | None |
| Text, dates, lists | **Text**, **Date time**, **Variables** groups | Expression functions and data operations |

### 3.2 Limits that decide a design

| Work | Limit or condition |
|---|---|
| Browser | Needs the browser extension, or WebDriver, which sees only browsers the flow itself opened. Page load waits 60 s by default. **Click download link on web page** works in Internet Explorer only: use **Download from web**, or handle the browser's own download. There is no upload action, so the file window is driven with UI actions (*inference*) |
| Windows program | A program running as administrator needs PAD running as administrator |
| Python | **Run Python script** has only the built-in 2.7 and 3.4. Start a newer installed Python with **Run DOS command** (*inference*) |
| Scripts | Results come back as text. Variables are written into the script text with `%name%` before it runs, so quotes in a value can break it. The optional timeout is 10 s when switched on. Windows is retiring VBScript |
| Outlook actions | Do not work with the new Outlook |
| Gmail connector | With a consumer `@gmail.com` account, only an approved list of other services may be in the same flow. The Desktop flows connector and Approvals are not on it; such a flow is saved switched off. Ways out: a Workspace account, an own Google OAuth application, or a separate child flow (*inference*) |
| Excel in PAD | Needs Excel installed. Files in folders synced by OneDrive or SharePoint can fail to open: work on a local copy |
| Excel Online (Business) | Row actions need an Excel **table**, not a range. 256 rows by default until paging is switched on. 25 MB file. One filter function per column, sort by one column. Update and delete change the first match only. A file can stay locked for up to 6 minutes, and writes can take 30 s to show. No editing by others at the same time. 100 calls per 60 s |
| Files from the cloud | File System connector: 30 MB, 20 MB for a new file. Its triggers do not look in subfolders |
| HTTP in PAD | Own headers and basic sign-in. No helper for OAuth. 30 s timeout |
| PDF actions | **Extract tables from PDF** does not read scanned pages |
| OCR in PAD | Runs on the PC, with the Windows engine or Tesseract |
| SAP GUI | Scripting must be allowed on the server and in the client; at most 6 sessions; Web Dynpro forms are not covered |
| SAP ERP connector | Premium, needs an on-premises gateway with SAP NCo 3.1 |
| Virtual desktops | The agent is installed on the remote side in the same version. Windows Home is not supported on either side. The window must not be minimised |
| Database | PAD: 64-bit drivers, 30 s default. SQL Server connector: 110 s per query |
| Cloud connectors in desktop flows | Include Office 365 Outlook, SharePoint, OneDrive, Excel Online (Business), Teams, Forms, Dataverse. No custom connectors. Premium ones need the attended licence |

Microsoft's order of preference inside a desktop flow: cloud connector actions first; then actions made for the application or file type; then UI and browser automation; then images, OCR, mouse and keyboard. Do not loop over thousands of Excel rows; read them into a data table at once.

Sources: AR/uiautomation · AR/mouseandkeyboard · AR/system · AR/compression · AR/datetime · AR/display · AR/webautomation · AR/scripting · AR/cmd · AR/outlook · AR/email · AR/exchange · AR/file · AR/folder · AR/excel · AR/web · AR/pdf · AR/word · AR/ocr · AR/sap · AR/terminalemulation · AR/database · AR/cloudconnectors · DF/virtual-desktops · DF/how-to/sap-gui-scripting-configuration · CN/office365/ · CN/gmail/ · CN/excelonlinebusiness/ · CN/filesystem/ · CN/saperp/ · CN/sql/ · PA/guidance/desktop-flow-coding-guidelines/optimize-flow-performance

**V:** the `action` name of a step (`excel.*`, `email.*`, `db.*`, `image.*`, `ocr.*` and so on) chooses the row; `target` data of screen steps feeds the UI element. V cannot yet express: where a file lives (PC, share, OneDrive, SharePoint), whether Excel data is a table or a range, and which kind of mail account is used. Each decides the component, so the skill must ask when V is silent.

---

## 4. Constructs side by side

| Construct | Cloud flow | Desktop flow |
|---|---|---|
| Trigger | Event, person or schedule | None of its own: started from PAD, a cloud flow or a schedule (preview). The **Triggers** group only reacts inside a running flow |
| Condition | **Condition** | **If**, **Else if**, **Else**, plus If file exists, If process, If image, If web page contains |
| Switch | **Switch**, up to 25 cases | **Switch**, **Case**, **Default case** (not in Power Fx flows) |
| Loop over items | **Apply to each** | **For each** |
| Loop until or while | **Do until** (60 passes by default) | **Loop condition** (while) |
| Counted loop | Apply to each over a range | **Loop** |
| Leave or skip in a loop | No break or continue action seen (**not confirmed**) | **Exit loop**, **Next loop** |
| Jump | None | **Label**, **Go to** |
| Variable types | Integer, float, boolean, string, array, object | Text, number, boolean, date, list, data table, data row, custom object, credential, instances (browser, window, Excel), connections |
| Making a variable | **Initialize variable**, only at the top level of the flow; type is fixed | **Set variable**; type follows the value |
| Expressions | Large function library: string, collection, logic, conversion, math, date. No regular expression function seen | `%…%` with arithmetic, comparison, AND/OR/NOT, StartsWith, Contains, IsEmpty. The rest is done with actions. Lists start at 0 |
| Power Fx | No | Chosen when the flow is created; lists start at 1; no Switch |
| Table work | **Select**, **Filter array**, **Join**, **Parse JSON**, **Create CSV table** | Data table actions in **Variables** |
| Grouping | **Scope** | **Region** (display only), subflows |
| Reusable part, same flow | None | Subflow, **Run subflow** |
| Reusable part, other flow | **Run a Child Flow**; the child returns with **Respond to a Power App or flow** | **Run desktop flow**, with inputs and outputs |
| Catch an error | **Run after** on the next action or scope: succeeded, failed, skipped, timed out | **On error** of an action, or **On block error** around several |
| Finally | A scope that runs after every outcome (*inference*) | None; call a clean-up subflow from both the normal and the error path (*inference*) |
| Retry | Retry policy per action: fixed or exponential, up to 90 | Per action (count and wait) or per block (none, fixed, exponential) |
| Raise or stop | **Terminate** with status and message | **Throw custom error**, **Stop flow** |
| Read the error | `result()` of the scope, with **Filter array** | **Get last error**: name, location, action number, subflow, details, message |
| Wait | Delay actions (names **not confirmed**) | **Wait**, but prefer Wait for window content, web page content, image, file, process or text on screen |
| Log | Run history, 30 days; Application Insights | **Log message** (Info, Warning, Error; 128 characters; premium; shown in the portal only) and the run's action log |
| Several at once | Trigger limit 1–100; Apply to each 1–50 | One run per Windows session; **Run desktop flow** can start up to 6 in parallel, whose outputs are then ignored |

### Limits that decide a design

| Cloud flow | Limit |
|---|---|
| Actions in one flow / nesting | 500 / 8 levels |
| Variables | 250 |
| One expression | 8,192 characters |
| Length of a run | 30 days |
| Synchronous call | 120 s |
| Apply to each, and items by paging | 5,000 on the low profile, 100,000 on others |
| Do until | 5,000 passes at most |
| Default retry | 2 on the low profile, 12 on others |
| Requests in 24 hours (transition figures) | 10,000 low, 200,000 medium, 500,000 high. Every action counts, failed ones, retries and pages too |
| Name of an action / description | 80 / 256 characters |

The low profile covers the free and Microsoft 365 plans, all trials and the developer plan. Changing a variable inside a parallel loop is unsafe, so such loops run one at a time. The trigger's concurrency limit cannot be removed once set, except by adding the trigger again. A flow that keeps failing for 14 days is switched off.

| Desktop flow | Limit |
|---|---|
| Actions written to the log | 10,000 per run; later ones still run |
| Different flows called by one flow | 150; no recursion; same environment |
| Loop passes | No limit stated |
| Length of a run from the cloud | Pages disagree, see section 5 |

Sources: PA/limits-and-config · PA/create-variable-store-values · PA/data-operations · PA/apply-to-each · PA/create-child-flows · PA/guidance/coding-guidelines/error-handling · https://learn.microsoft.com/en-us/azure/logic-apps/expression-functions-reference · AR/conditionals · AR/loops · AR/flowcontrol · AR/runflow · AR/logging · AR/variables · DF/errors · DF/variable-data-types · DF/variable-manipulation · DF/power-fx · DF/requirements

**V:** `if`, `switch`, `while`, `forEach` map one to one in both. `try` becomes scopes with run after, or On block error; its finally part needs the patterns above. `retry` becomes a policy, or a loop when several steps are repeated in a cloud flow. `call` becomes a child flow, a subflow or Run desktop flow. V `intent` is cut to the 256-character description. V cannot yet express: how many runs or items at once, paging, and expected item counts.

---

## 5. A cloud flow starts a desktop flow

The cloud flow uses the **Desktop flows** connector (premium), action **Run a flow built with Power Automate for desktop**.

| Setting | Values |
|---|---|
| Desktop flow | One in the same environment |
| Run mode | Attended or unattended |
| Attended mode | Desktop, or picture-in-picture |
| Priority | Normal or high |
| Inputs | Text, number, boolean, custom object, list, data table. At most 2 MB. Mandatory unless marked optional |
| Outputs | The same types; later steps of the cloud flow read them |

A browser, window or Excel instance cannot be passed. An open program is therefore not handed from the cloud flow to the next desktop flow as a variable.

| Part | Facts |
|---|---|
| Machine | Registered with the machine-runtime app, which only the MSI installer contains, not the Store version. One environment at a time. **Windows Home cannot be connected**, so no cloud flow can start a desktop flow on it |
| Machine group | Shares runs over several machines and queues them |
| Connection | User name and password, a stored credential, or connect with sign-in. Sign-in is for attended runs only, needs an Entra- or domain-joined machine, and queues for 1 hour at most |
| Queue | 12 hours. The group page adds 500 runs |
| Group size and run length | The machine page says 50 machines and unlimited; the group page says 300 machines and 24 hours. Plan for the lower figure of each |
| Call limits | 70 starts per minute per connection |
| Cancel | Cancelling the cloud flow does not stop the desktop flow if the asynchronous pattern is switched off |

| | Attended | Unattended |
|---|---|---|
| Windows session | The user of the connection is signed in, and the session is not locked | All users signed out on Windows 10 and 11; a locked session also blocks the run |
| Who opens the session | The person | Power Automate, over Remote Desktop |
| Watch for | Someone using the PC meanwhile; picture-in-picture separates the two (Pro or Enterprise only) | Screen size must be set; no administrator rights; the user must be allowed to use Remote Desktop |
| Several at once | No | One per unattended bot on the machine |

Do not mix both on one machine. The attended conditions were seen in a search result for the troubleshooting page, not on the page itself (**not confirmed**).

Sources: DF/trigger-desktop-flows · CN/uiflow/ · DF/desktop-flow-connections · DF/manage-machines · DF/manage-machine-groups · DF/monitor-desktop-flow-queues · DF/manage-variables · DF/run-unattended-desktop-flows · DF/run-desktop-flows-pip · https://learn.microsoft.com/en-us/troubleshoot/power-platform/power-automate/desktop-flows/troubleshoot-errors-running-attended-or-unattended-desktop-flows

**V:** `inputs` and outputs of a V flow become the inputs and outputs of the desktop flow; `settings` attended/unattended chooses the run mode. V cannot yet express: the machine or group, its Windows edition, the connection, and priority. These belong to the deployment, not to V, and the skill asks for them.

---

## 6. Secrets and settings

| Way | How it works | Conditions |
|---|---|---|
| Connection | A connector keeps the sign-in; the flow never sees it | First choice wherever a connector exists |
| Environment variable, plain | A setting with a value per environment. Desktop flows read it with **Retrieve environment variable** | Not for passwords |
| Environment variable, type secret | Only a pointer to a secret in Azure Key Vault. A cloud flow reads it with the Dataverse action **Perform an unbound action** (`RetrieveEnvironmentVariableSecretValue`) | Azure subscription in the same tenant, and the Key Vault Secrets User role |
| Credential | User name and password from Azure Key Vault or CyberArk (CyberArk marked preview on one page). Used in a desktop flow connection, or in the flow with **Get credential** | Premium, registered machine even for local runs |
| Sensitive variable in PAD | Hidden in the designer and not stored in the run history | A fixed value or default can still be read in the flow definition. A copy into another variable is not sensitive |
| Secure inputs and outputs | Setting of a cloud action that hides its values in the run history | Set on every action that carries the secret |

Without Key Vault or CyberArk, the safe ways to give a desktop flow a password are: a session or browser that is already signed in, or a sensitive input typed at the start of an attended run. Never write a password as a default value.

Sources: PA/how-tos-use-sensitive-input · https://learn.microsoft.com/en-us/power-apps/maker/data-platform/environmentvariables-azure-key-vault-secrets · DF/create-azurekeyvault-credential · DF/manage-variables · AR/powerautomatesecretvariables · AR/cyberark

**V:** `settings` become environment variables; `credentials` become connections, credentials or secret variables. V cannot yet express: that an ordinary variable or output is sensitive, and where the customer keeps passwords.

---

## 7. Licences

| Licence | Gives |
|---|---|
| Free, with Windows | Standard connectors; desktop flows run by hand on the PC, in the default environment only, without sharing |
| Microsoft 365 plans | Standard connectors only |
| Premium (per user) | Premium and custom connectors, attended runs started from the cloud, machine registration, work queues, credentials |
| Process (per machine or per cloud flow) | One unattended bot on a machine, or premium rights for one cloud flow. Builders still need Premium |
| Hosted Process | The same plus a machine hosted by Microsoft |
| Trial (90 days) | Attended and unattended, no AI Builder credits |
| Developer plan | Premium and custom connectors, Dataverse 2 GB, 750 flow runs a month. **No RPA rights and no AI Builder rights** |

- An automated or scheduled flow uses the owner's licence; an instant flow uses the licence of the person who starts it.
- AI Builder credits are no longer part of new licences since 1 November 2026. Existing ones run to the end of the contract; otherwise Copilot Credits are needed. With neither, the call is blocked.
- **Unmanaged developer environments are being closed**: marked suspended from 15 December 2026 and deleted from 15 January 2027, recoverable by a tenant administrator for 28 days, with dates varying by region. Managed developer environments stay, but need premium licences. Check the type of the environment before any work.

Sources: LIC/types · LIC/faqs · DF/premium-features · DF/hosted-rpa-overview · https://learn.microsoft.com/en-us/ai-builder/endofaibcredits · https://learn.microsoft.com/en-us/power-platform/developer/plan · https://learn.microsoft.com/en-us/power-platform/important-changes-coming

**V:** nothing in V holds licences. The skill asks once per environment, and the export report names the licence each chosen component needs.

---

## 8. Decision tables

### 8.1 Shape of the solution

Go down the list and stop at the first line that fits.

| Case | Choose | Why |
|---|---|---|
| The PC has Windows Home, or there is no Premium licence | One desktop flow, started by hand | The cloud cannot start it. Trigger, approval and queue parts of V go on the open list |
| No step touches a PC, a browser or a Windows program | Cloud flow only | No machine to keep running |
| Started by a person, all steps on one PC, no approval | One desktop flow with subflows | One place to test; Excel, browser and tables stay open between steps |
| Time is the only trigger, all steps on one PC | Small scheduled cloud flow that starts one desktop flow | The desktop flow's own schedule is preview |
| Started by mail or file, or needs an approval | Cloud flow plus desktop flow | Only cloud flows have these triggers and long waits |
| Many items that need retry or several machines | Work queue, a flow that fills it, a desktop flow that processes it | One failed item does not stop the others |

When both are used, keep them apart like this:

- The cloud flow holds the trigger, mail, approvals and final report. The desktop flow holds everything that needs the screen or the PC.
- Call the desktop flow once with a list, not once per item in a cloud loop. Each call signs in, waits in the queue and counts against limits (*inference*). Call per item when each needs its own retry or machine.
- Return a result and a message as outputs, so that the cloud flow decides what follows.

### 8.2 One piece of work

| Work | 1st choice | 2nd | 3rd | Why |
|---|---|---|---|---|
| Send or read mail | Office 365 Outlook or Gmail connector | The same Office 365 connector inside the desktop flow | Outlook or Email group | The connector keeps the sign-in; Outlook actions need classic Outlook |
| Excel in OneDrive or SharePoint, data in a table | Excel Online (Business) | Desktop Excel actions on a local copy | – | No PC needed; mind the 256 rows |
| Excel on a PC, a range, macros or formats | Desktop Excel actions | Run Excel macro | – | The connector needs a table and a cloud file |
| Call an API | Connector | Custom connector or HTTP in a cloud flow | **Invoke web service** in the desktop flow | Sign-in is kept outside the flow. The third fits when all other steps are on the PC |
| Web site without an API | Browser automation | Run JavaScript function on web page | Images and keys | Elements survive layout changes better than positions |
| Windows program | Application's own actions | UI automation | Images, OCR, keys | Microsoft's order of preference |
| SAP | SAP ERP connector, if a function module does the job | SAP automation group | UI automation | Data calls do not depend on screens. The connector needs a gateway |
| Files on a PC | File and Folder groups | File System connector | PowerShell | The connector fits when nothing else needs a desktop flow |
| Script | Rewrite as actions if short | Run PowerShell script | Run DOS command for other tools | Actions show errors per step; long, tested scripts are kept |
| Text or tables from a PDF with text | PDF group | AI Builder | – | Local, no credits |
| Scanned or changing documents | AI Builder | OCR group | – | OCR gives text only, not fields |
| Text calculation or lookup | Cloud functions, or Text and Variables actions | PowerShell or .NET script | – | Use the script for regular expressions in a cloud design |
| Database | Database group, when the flow is on the PC | SQL Server connector | – | The connector is premium; it suits cloud-only flows |
| Remote desktop | Agent for virtual desktops | Images, OCR, keys | – | With the agent, normal UI actions work |
| Queue | Work queue | Dataverse or SharePoint list with a status column | – | Retry and statuses are ready made |
| Person decides | Approvals | **Display message** or **Display select from list dialog** in an attended flow | – | The second blocks the PC while it waits |

Preview features are not chosen unless the developer agrees.

Sources: PA/flow-types · PA/guidance/desktop-flow-coding-guidelines/optimize-flow-performance · the pages of sections 2 to 7. The orders of preference beyond Microsoft's own list are design choices drawn from the limits above.

**V:** the decision for the whole bot reads `triggers`, `queues`, the attended setting and the set of actions used; the decision for a step reads its `action`. The chosen component and the reason go into the step's `impl` or the export report.

---

## 9. Solution files

### Layout

An exported solution zip:

| Path | Content |
|---|---|
| `[Content_Types].xml` | File types in the zip |
| `solution.xml` | Unique name, version, managed or not, publisher and prefix, list of root components. A flow is a component of type 29 (**export**) |
| `customizations.xml` | Metadata of the components, including one `<Workflow>` element per flow |
| `Workflows/<name>-<GUID>.json` | One JSON file per flow |
| `desktopflowbinaries/<GUID>/` | Only with desktop flows: `desktopflowbinary.xml` and a `data/` file |

`pac solution unpack` splits the zip into a folder for source control: `Other/Solution.xml`, `Other/Customizations.xml`, and a `.json.data.xml` metadata file next to each flow's `.json`. `pac solution pack` makes the zip again.

**Conflict in the documentation.** The page on the newer YAML source format says cloud flows are supported in YAML only, not in the XML format. Microsoft's own CoE Starter Kit repository holds flows as `.json` with `.json.data.xml` in the XML layout. Compare a zip before and after unpack and pack. The other way is to change the files of the exported zip and zip them again without `pac`.

### Cloud flow

| Where | Content |
|---|---|
| `Workflows/*.json` | `properties.definition` (triggers and actions in the Logic Apps workflow definition language), `properties.connectionReferences`, `schemaVersion` |
| `<Workflow>` metadata | Id, name, category 5, type 1, state |
| Dataverse, table `workflow` | The same JSON as a string in the column `clientdata` |

All of it can be written by hand. The safest start is an export of a small flow as template.

### Desktop flow

Desktop flows are rows of the same table, `workflow`, with category 6. With **schema v2**, the default since October 2024, a second table, `desktopflowbinary`, holds images and metadata. Schema v1 is deprecated. Binaries are required: deleting one makes the flow impossible to edit.

Microsoft says only that the definition is in the `.json.data.xml` file of the `Workflows` folder. Two exports, written with versions 2.55 and 2.72, show the rest (**export**):

| Part | Content |
|---|---|
| `Workflows/*.json` | Nearly empty: an empty `package`, the input and output schema, `schemaversion` `ROBIN_202208_DVRS` |
| `<Definition>` in the metadata | **The whole script as readable text** (Robin), written as one JSON string and XML-escaped |
| `<Metadata>` | Version of the designer, `schemaVersion`, `isvalid`, flags such as `containsActiveConnections`, and in the newer export `flowGeneratedBy` and a `saveId` |
| `<Inputs>`, `<Outputs>` | Schema of the input and output variables |
| `<Dependencies>` | Child flows, work queues, environment variables, and `requiredBinaries`: the ids of the binaries |
| `<SchemaVersion>` | `2022.07` |
| Binary `flow.manifest` | Action modules used, with their versions; engine version; `PowerFxEnabled`; in the newer export the same `saveId` as the metadata |
| Binary `controlRepo.appmask` | UI elements with their selectors, as JSON |
| Binary `imageRepo.imgrepo` | Images, as JSON |
| Binary `flow.dependencies` | Environment variables |
| Binary, connector definition | One per connector used inside the desktop flow |

How the script text looks:

```
@INPUT FileName : { 'Description': '', 'FriendlyName': 'FileName', 'Type': 'String', 'IsOptional': False }
@OUTPUT Status : { 'Description': '', 'FriendlyName': 'Status', 'Type': 'Numeric' }
SET Status TO 200
IF (Folder.IfFolderExists.DoesNotExist Path: TargetFolder) THEN
    SET Status TO 404
END
```

Subflows are `FUNCTION <name> GLOBAL` blocks.

| Part | Written by hand? |
|---|---|
| Script text | Readable and editable. An import of changed text is accepted and runs (**tried**) |
| Inputs and outputs | They appear in the script and in the metadata, so both have to agree |
| Manifest | A `File` action ran without an entry in the manifest (**tried**, one module) |
| UI elements | Plain JSON, but selectors are better captured in the designer |
| `saveId` | Present in the metadata and the four binaries. A new, equal value in all of them works (**tried**); different values were not tried |

**Power Fx.** The developer chooses it with a switch when the flow is created. Expressions then start with `=`, lists count from 1, variable names are case-sensitive, and variables must be initialised. A script written for one mode does not fit the other, so the instruction to the developer has to name the mode.

**Size.** The definition can hold up to 16 million characters.

Sources: https://learn.microsoft.com/en-us/power-automate/export-flow-solution , https://learn.microsoft.com/en-us/power-platform/alm/solution-packager-tool , https://learn.microsoft.com/en-us/power-platform/alm/solution-source-control-yaml-format , https://learn.microsoft.com/en-us/power-automate/desktop-flows/schema , https://learn.microsoft.com/en-us/power-automate/desktop-flows/alm/alm-diff , https://learn.microsoft.com/en-us/power-automate/desktop-flows/power-fx , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/reference/entities/workflow , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/reference/entities/desktopflowbinary . Exports (community): https://github.com/AgniusBartninkas/power-automate-desktop-framework , https://github.com/psqualidade/powerautomate-rsh-orders-operations . XML layout: https://github.com/microsoft/coe-starter-kit

---

## 10. Creating and updating a cloud flow

| Way | How | State |
|---|---|---|
| Dataverse Web API, create | `POST /api/data/v9.2/workflows` with `category` 5, `type` 1, `name`, `primaryentity` `none`, `clientdata`. Always created turned off | Documented |
| Dataverse Web API, update | `PATCH /workflows(<id>)` with only the changed columns | Documented. The example changes description, owner and state; the page says to set the properties to change, so `clientdata` can be sent the same way |
| Turn on or off | `PATCH` with `statecode` 1 or 0 | Documented |
| Solution import | `pac solution import`, or the `ImportSolution` action | Documented |
| `api.flow.microsoft.com` | The address the portal has used | Microsoft: not supported, own risk |
| Power Automate Management connector | Create, update, turn on, turn off, resubmit and cancel, as actions inside a flow | Documented, but needs a helper flow |
| Microsoft's plugin | `create_flow`, `edit_flow`, `publish_flow` and others | Published by Microsoft |

**In place or new.** A flow keeps its `workflowid` across imports. The same id updates the flow; a new id makes a new one. For an existing flow, `ImportSolution` needs `OverwriteUnmanagedCustomizations` set to true, otherwise the flow is not overwritten. In `pac` this is `--force-overwrite`.

**State after an import.** A new flow gets the state it had at export, if its connections are set. An update keeps the present state. Flows in the solution are turned off and on again during the import.

**Conflict in the documentation.** One page says a solution cannot be imported where it already exists; other pages describe updating by import.

**Into the right solution.** The request header `MSCRM.SolutionUniqueName` puts a created component into a named unmanaged solution.

**Two developers at once.** Send the row's ETag in `If-Match`; the update is refused if the row changed since it was read. Microsoft's plugin reports that some environments do not enforce this for the workflow table.

Sources: https://learn.microsoft.com/en-us/power-automate/manage-flows-with-code , https://learn.microsoft.com/en-us/power-automate/import-flow-solution , https://learn.microsoft.com/en-us/connectors/flowmanagement/ , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/optional-parameters , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/webapi/perform-conditional-operations-using-web-api , https://github.com/microsoft/power-platform-skills/tree/main/plugins/power-automate

---

## 11. Creating and updating a desktop flow

Microsoft's page on desktop flows and code covers listing, reading the schema, running, cancelling and reading results. It says nothing about creating a flow or changing its steps.

| Way | State | Known limits and failures |
|---|---|---|
| Developer creates it in the solution: **New > Automation > Desktop flow** | Documented | The designer opens on the PC |
| `SaveAsDesktopFlow` action on an existing flow | Documented: makes a copy under a new name | Copies steps, does not change them. Whether the copy lands in the solution is **not confirmed** |
| Import of an unchanged exported solution | Documented | The solution needs all binaries: **Add required objects**, or the action `AddRequiredDesktopFlowComponentsToSolutions` |
| Import with a **changed** script | Not documented | **Tried, works**: a changed value and an added output variable. The output has to be in the script and in `<Outputs>` |
| Import of a **wholly hand-written** desktop flow | Not documented | **Tried, works**: files of an exported flow with new ids for the flow and its four binaries, another name and another script. It arrives published and turned on |
| `PATCH` of the column `definition` | Not documented for this use. The table reference lists the column and the update message in general | May leave manifest, version history and published version out of step. **Not confirmed** |
| Filling an empty flow by import | Not documented | **Tried, works**, once the developer has published the flow |
| Pasting text into the designer | Copying actions out as text is documented, and so is pasting between designers. Pasting text from another program is **community, unsupported**, but widely used | Different versions may not recognise an action. If one action is not accepted, the whole paste is cancelled; smaller blocks help. One line was **tried**, works |

Opinions in the community: forum answers say that desktop flows cannot be created or changed by program and that the logic is stored as a binary. The second point does not match the exports, where the script is text.

**Version control.** Newer versions separate a saved draft from a published version. Only a published flow runs from the console or the cloud, and by default the Web API lists published flows only: a saved draft is in the solution, but `pac env fetch` and the export do not show it (**tried**); the header `MSCRM.IncludeUnpublished: true` adds drafts. **Publish** is not available until the flow has at least one enabled action.

**What this means for the fallback.** An "empty" flow cannot be published. The developer should create the flow with one simple action, such as *Set variable*, choose Power Fx on or off as instructed, and publish it. If the script will use other modules, such as Excel or browser automation, one action of each kind gives a manifest that already lists them.

Sources: https://learn.microsoft.com/en-us/power-automate/developer/desktop-flow-public-apis , https://learn.microsoft.com/en-us/power-automate/desktop-flows/alm/alm-solution , https://learn.microsoft.com/en-us/power-automate/desktop-flows/alm-schema , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/webapi/reference/saveasdesktopflow , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/webapi/reference/addrequireddesktopflowcomponentstosolutions , https://learn.microsoft.com/en-us/power-automate/desktop-flows/designer-workspace , https://learn.microsoft.com/en-us/power-automate/desktop-flows/version-control . Community: https://github.com/AgniusBartninkas/power-automate-desktop-framework , https://community.powerplatform.com/forums/thread/details/?threadid=03c408c9-8d26-f111-8342-000d3a54ca93 , https://community.powerplatform.com/forums/thread/details/?threadid=7f306f63-8a5a-f011-bec1-7c1e520b3d67

---

## 12. Running

### Cloud flow

| Way | State |
|---|---|
| Schedule trigger (Recurrence) | Documented. In Logic Apps, a recurrence without a start time runs as soon as it is saved. A Power Automate flow that is turned on by an import does the same (**tried**). Needs no URL and no extra tool |
| **When an HTTP request is received** | Documented. A POST to the flow's URL starts it. Access: anyone, any user in the tenant, or named users. The last two need a token for `https://service.flow.microsoft.com/` |
| Getting that URL from outside | Documented only as an action of the Power Automate Management connector (List Callback URL). The developer can also copy it from the designer |
| Manual (button) trigger from outside | No documented Dataverse call found. Microsoft's plugin has `run_flow` |
| Resubmit or cancel a run | Documented as actions of the Power Automate Management connector; the plugin has both |
| Developer presses **Run** | Always possible |

A trigger URL set to "anyone" contains its own key, so it is treated as a secret: not printed, not stored in the solution files.

### Desktop flow, from the cloud

`POST /workflows(<id>)/Microsoft.Dynamics.CRM.RunDesktopFlow`

| Parameter | Meaning |
|---|---|
| `runMode` | `attended` or `unattended` |
| `connectionName` | Name of the desktop flow connection, or logical name of a connection reference |
| `connectionType` | 1 connection (default), 2 connection reference |
| `runPriority` | `normal` or `high` |
| `timeout` | Seconds; default 3 hours, at most 24 hours |
| `inputs` | JSON as a string, up to 2 MB |
| `callbackUrl` | Optional HTTPS address called at the end; localhost is not allowed |

The answer is a `flowsessionId`. Cancel with `POST /flowsessions(<id>)/Microsoft.Dynamics.CRM.CancelDesktopFlowRun`. Limit: 70 runs a minute for each connection.

Needed: a registered machine that is **not Windows Home**, a desktop flow connection made by the developer, and a licence for the creator of the connection. Connecting with sign-in, without a stored Windows password, works for attended runs and expects a machine joined to Entra or a domain. This PC is neither: it is only workplace-registered.

A cloud flow uses the action *Run a flow built with Power Automate for desktop* with the same needs. Cancelling the cloud flow does not stop the desktop flow if the action's asynchronous pattern is off.

### Desktop flow, on the PC

```
ms-powerautomate:/console/flow/run?environmentId=<env>&workflowId=<id>&runId=<new GUID>&inputArguments=<JSON>
```

| Point | Detail |
|---|---|
| Installed with the MSI | `"C:\Program Files (x86)\Power Automate Desktop\dotnet\PAD.Console.Host.exe" "<url>"` |
| Installed from the Store | `Start-Process "<url>"` in PowerShell |
| Needed | Application installed, developer signed in to it. `autologin=true` signs in with the Windows account if the application is closed and signed out |
| Confirmation | A dialog asks before every run. It can be turned off in the console settings; Microsoft warns against it. Leave it on: the developer's click is then the consent for the run |
| Inputs | Text, number and boolean only. A missing input opens a dialog |
| Limits | One local run at a time. If a flow is already running, the call does nothing |
| Environment | Always give `environmentId`: without it the environment selected in the console is used. A different environment in the URL switches the console |
| Result | The call returns no result. The run is found through `runId` in the local logs, or as the newest session in Dataverse |
| Cancel | No command found; the developer stops it in the console |
| Licence | The page names only the installed application and the sign-in. Environments other than the default need a premium organisation account. **Tried** without one: the console shows an advertisement instead of the list of flows, but the run URL works, and **Edit** in the portal opens the designer |

Sources: https://learn.microsoft.com/en-us/power-automate/desktop-flows/run-desktop-flows-url-shortcuts , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/webapi/reference/rundesktopflow , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/webapi/reference/canceldesktopflowrun , https://learn.microsoft.com/en-us/power-automate/desktop-flows/trigger-desktop-flows , https://learn.microsoft.com/en-us/power-automate/desktop-flows/desktop-flow-connections , https://learn.microsoft.com/en-us/power-automate/desktop-flows/requirements , https://learn.microsoft.com/en-us/power-automate/oauth-authentication , https://learn.microsoft.com/en-us/azure/connectors/connectors-native-recurrence , https://learn.microsoft.com/en-us/connectors/flowmanagement/

---

## 13. Reading results

### Cloud flow

| Source | Gives | Limits |
|---|---|---|
| Table `flowrun` | Status, start, end, duration, trigger type, error code and message | Solution flows only. Kept 28 days by default. Can be turned off, skipped or incomplete. No result per action |
| Table `flowevent` | Signals that run records are missing | Not every loss is reported |
| Power Platform API, `flowRuns` | List of runs of one workflow id | Documented; needs an app registration |
| Microsoft's plugin | Inputs, outputs and error of each action, and of each loop pass | Part of its calls use addresses Microsoft does not support for direct use |
| Portal | Complete history | Read by the developer |

A flow can write its own result to a file, a mail or a table. That is the most reliable proof of a correct result.

### Desktop flow

Microsoft says that every run is a row of the table `flowsession`, including local attended runs. **Tried** on an account without a premium licence: a local run was not sent to the environment, and only the logs on the PC hold its result.

| Column | Meaning |
|---|---|
| `statuscode` | 2 running, 3 waiting, 4 succeeded, 7 cancelled, 8 failed, 10 timed out, 11 aborted |
| `errorcode`, `errormessage`, `errordetails` | The failure |
| `startedon`, `completedon` | Times |
| `runmode` | 0 local, 1 attended, 2 unattended |
| `triggertype` | 0 cloud flow, 2 local, 3 `RunDesktopFlow` |
| `inputs`, `outputs` | Files, read with `/flowsessions(<id>)/outputs/$value` |
| `additionalcontext` | File with the action logs, logs version 1 |

- Find a run: filter on `_regardingobjectid_value` (the workflow id) and on the start time.
- Reading a status needs owner rights on the run.
- Logs version 2 are rows of the table `flowlog`, one per action, but only for runs started from a cloud flow. For local runs, version 1 applies.
- The environment can limit logs to failures or turn them off. That setting is not changed.
- Secure inputs and outputs are shown as empty.

### Logs on the PC

| Run from | Path under `%LOCALAPPDATA%\Microsoft\Power Automate Desktop\` | Note |
|---|---|---|
| Run URL, with `runId` | `Console\Scripts\<flow id>\Runs\<run id>` | `Actions.log` may be deleted after the run unless the registry value `DisableRunFilesCleanup` is 1 |
| | `RunDefinition.json` in the same folder | Status, output values and the error with its code and message. `Actions.log` holds one line per action with inputs, outputs, status and error (**tried**, both files stay after the run). After an error the folder also holds a picture of the whole screen, unless `disableScreenshotCaptureOnError` is `true` in the metadata |
| Designer | `Designer\Scripts\<script id>\Runs\<run id>\Actions.log` | Only with the registry value `EnableDesignerExecutionLogs` set to 1 |

Both registry values are machine-wide and need administrator rights, so the developer decides. The Store version may keep its data elsewhere (**not confirmed**).

Sources: https://learn.microsoft.com/en-us/power-automate/dataverse/cloud-flow-run-metadata , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/reference/entities/flowrun , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/reference/entities/flowsession , https://learn.microsoft.com/en-us/power-automate/desktop-flows/configure-desktop-flow-logs , https://learn.microsoft.com/en-us/power-automate/desktop-flows/monitor-run-details , https://learn.microsoft.com/en-us/power-automate/desktop-flows/governance , https://learn.microsoft.com/en-us/rest/api/power-platform/powerautomate/flow-runs/list-flow-runs

---

## 14. Sign-in

### `pac`

| Command | Use |
|---|---|
| `pac auth create --name <name> --environment <url>` | Opens the Microsoft sign-in window and stores a profile bound to one environment |
| the same with `--deviceCode` | Shows a code to enter in a browser, where no window can open |
| `pac auth list`, `pac auth select --name <name>` | Show and choose profiles |
| `pac env who --environment <url>` | Shows the organisation and user; used as the check before every push |
| `pac env select --environment <url>` | Changes the default environment of the profile |

`--username` with `--password` exists and is not used. `--environment` also accepts part of a name; always give the full URL or id.

### A Dataverse token for a Node script

| Way | App registration | State |
|---|---|---|
| `az login --allow-no-subscriptions`, then `az account get-access-token --resource <environment url>` | No | Azure CLI 2.90 is installed. Microsoft documents the same pattern in PowerShell (`Get-AzAccessToken -ResourceUrl <environment url>`), and its plugin uses this `az` command. A tenant can block it by policy (**not confirmed** for this one) |
| MSAL, interactive sign-in in the browser | Yes, for own programs. Microsoft's samples carry a ready client id meant for samples | Documented |
| `pac env fetch --xml "<FetchXML>"` | No | Read only; `pac` keeps the token. Enough for lists and for reading runs |
| Service principal | Yes, with a secret | Not needed, and it would mean handling a secret |

`pac` 2.9.3 has no command that calls the Web API freely or prints a token.

A token lasts up to about an hour. The script keeps it in memory, never prints it, and asks `az` for a new one when it expires. `pac` and `az` are separate sign-ins, so the developer signs in twice; compare the two accounts before the first push.

Sources: https://learn.microsoft.com/en-us/power-platform/developer/cli/reference/auth , https://learn.microsoft.com/en-us/power-platform/developer/cli/reference/env , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/webapi/use-ps-and-vscode-web-api , https://learn.microsoft.com/en-us/power-apps/developer/data-platform/authenticate-oauth , https://learn.microsoft.com/en-us/cli/azure/account , https://learn.microsoft.com/en-us/power-platform/admin/programmability-authentication-v2 , https://learn.microsoft.com/en-us/power-automate/power-automate-plugin-external-tools

---

## 15. Connections and connection references

| Term | Meaning |
|---|---|
| Connection | A stored sign-in to a service, made in one environment |
| Connection reference | A solution component that points to a connection. Flows in a solution use it, so the files contain no login |

- **Who creates connections:** the developer, in the portal, because each asks for a sign-in and consent. `pac connection create` makes only a Dataverse connection with an application id and secret, so it is not used.
- **How the import finds them:** `pac solution create-settings --solution-zip <zip> --settings-file <file>` writes a JSON file with the connection references and environment variables. Fill in each `ConnectionId`, then import with `--settings-file`. `pac connection list` shows ids; the address of the connection's page in the portal shows them too.
- **Who may use them:** whoever turns the flow on must own the connections or have them shared. After an import, everything belongs to the person who imported. One developer for all steps avoids both problems.
- **Desktop flow connections** cannot be shared with other people, only with service principals.
- **Secrets:** an environment variable value in the settings file is plain text. No password goes into it.

Sources: https://learn.microsoft.com/en-us/power-apps/maker/data-platform/create-connection-reference , https://learn.microsoft.com/en-us/power-platform/alm/conn-ref-env-variables-build-tools , https://learn.microsoft.com/en-us/power-automate/import-flow-solution , https://learn.microsoft.com/en-us/power-automate/desktop-flows/desktop-flow-connections

---

## 16. Safety

| Rule | Reason |
|---|---|
| Give `--environment <full url>` with every `pac` command that has it | Without it, the active profile decides |
| Ask the developer for the environment URL instead of running `pac env list` | The list shows every environment of the account |
| Compare the organisation id from `pac env who`, and from the Web API function `WhoAmI`, with the confirmed one before each push and run | Two sign-ins could point to different places |
| Own publisher with its own prefix, own solution, always unmanaged | Names of new components start with the prefix, so they cannot clash with others |
| New GUIDs for every new flow | An import with the id of an existing flow would overwrite that flow |
| Before each import, compare every workflow id in the zip with the own list; any other id stops the push | Same reason |
| Never use `pac solution publish` or `--publish-changes` | The first publishes **all** customisations of the environment, including unfinished work of others. The second is not described exactly enough to rule that out |
| Never add an existing component to the own solution | All unmanaged solutions share one layer: a change there is a change everywhere |
| Never change environment settings | Log settings, version control and schema settings apply to every flow |

**An unmanaged import overwrites** existing customisations of the components it contains, and this cannot be undone. Components not in the zip are left alone.

**Deleting the unmanaged solution removes only the container.** The flows stay. Delete the own flows by id first, then the solution, each after a yes.

**Lists before and after, read only:**

```
pac solution list --environment <url>
GET /api/data/v9.2/workflows?$select=workflowid,name,category,statecode,modifiedon,versionnumber,_modifiedby_value
    &$filter=(category eq 5 or category eq 6) and type eq 1
Header: MSCRM.IncludeUnpublished: true
```

Every row that is not on the own list must have the same `modifiedon`, `versionnumber` and `statecode` afterwards. The list shows only flows the developer may read, and flows outside solutions may be missing. A colleague's change in between also shows up, so `_modifiedby_value` is kept.

Sources: https://learn.microsoft.com/en-us/power-apps/maker/data-platform/import-update-export-solutions , https://learn.microsoft.com/en-us/power-platform/alm/solution-layers-alm , https://learn.microsoft.com/en-us/power-platform/alm/solution-concepts-alm , https://learn.microsoft.com/en-us/power-apps/maker/data-platform/create-solution , https://learn.microsoft.com/en-us/power-platform/developer/cli/reference/solution

---

## 17. Checks before an import, and typical errors

| Check | Covers | Limits |
|---|---|---|
| `pac solution check --path <zip> --environment <url>` | Cloud flows through the flow checker rules; desktop flows for unsafe passwords, recursion, endless loops, empty error blocks, deep nesting | The zip is uploaded to Microsoft's checker service. A good result does not promise a successful import. `--saveResults` writes into the environment and is not used |
| Flow checker in either designer | Errors and warnings while editing | Only in the designer |
| Own script | JSON and XML can be read; ids agree in file name, `solution.xml` and metadata; every `runAfter` names an existing action; every connector used has a connection reference; inputs in script and metadata agree; every id in `requiredBinaries` has a folder; no password | To be written for VP10 |

| Error | Cause | Correction |
|---|---|---|
| Missing dependencies | The solution refers to something the environment does not have | Add it, or remove the reference. `solution.xml` lists them under `MissingDependencies` |
| Desktop flow does not open or run after an import | Binaries are missing | Add the required objects and export again |
| Flow stays off after the import | Connection missing, or not usable by the importer | Developer creates it; fill in the settings file |
| `InvalidTemplate`, parameter not declared | `$connections` or `$authentication` missing in the definition | Declare both |
| `ConnectionNotFound`, `AuthorizationFailed` | Connection expired or deleted | Developer signs in to the connection again |
| `ExpressionEvaluationFailed` | Wrong expression or empty value | Correct the expression; allow for empty values |
| 403, missing privilege | The account's role is too small | Only an administrator can solve it; do not retry |
| "Failed to deserialize Flow" | Seen in version 2.14 with pasted, disabled actions | Update the application; do not paste disabled actions |
| Paste does nothing | An action the installed version does not know | Paste in smaller blocks |
| Definition too large | Large text or image in an action or a default value | Read it from a file |

Sources: https://learn.microsoft.com/en-us/power-apps/maker/data-platform/use-powerapps-checker , https://learn.microsoft.com/en-us/power-automate/error-checker , https://learn.microsoft.com/en-us/power-automate/desktop-flows/static-analysis , https://learn.microsoft.com/en-us/troubleshoot/power-platform/dataverse/working-with-solutions/missing-dependency-on-solution-import , https://learn.microsoft.com/en-us/troubleshoot/power-platform/power-automate/desktop-flows/failed-to-deserialize-flow-error , https://github.com/microsoft/power-platform-skills/blob/main/plugins/power-automate/references/error-troubleshooting.md

---

## 18. Not confirmed: components

| Point | State |
|---|---|
| Replacement for the deprecated **Run script** | None named on the connector page |
| Attended session conditions | Seen in search results only |
| Machine group size and longest run | Two Microsoft pages give different figures |
| Names of the delay actions in cloud flows; break or continue in cloud loops | Page not found or not read |
| PowerShell version behind **Run PowerShell script** | Not stated |
| OAuth sign-in in the PAD **Email** group | Only user name and password are listed |
| HTTP action of cloud flows is premium | Licence pages treat it so; no page read labels it |
| Trigger when a work queue item is added | Not described; a Dataverse row trigger may do it |
| Whether subflows can take their own parameters | No page read says so; they use the flow's variables |
| Licence for computer use | Metered in Copilot Credits; details not read |
| AI Builder credits in Premium | One page still lists 5,000 a month, another says they ended |

---

## 19. Push and run: tried

Tried with `pac` 2.9.3 and Power Automate Desktop 11.2612 (engine 2.75) in a developer environment. The files are in
`demo/v-to-power-platform/proof/`.

| Question | Answer |
|---|---|
| Does an import accept a changed desktop flow script? | Yes: a changed value and an added output |
| Does the manifest have to list every module used? | Not for `File`. Other modules are not tried |
| Can a desktop flow be created from files alone? | Yes, from the files of an exported flow with new ids |
| Is an imported desktop flow published at once, or a draft? | Published and turned on |
| Is the application's local copy refreshed after an import? | Yes, the next run by URL used the new version |
| Is a desktop flow copied unchanged by `pac` unpack and pack? | Yes. Only the layout of `customizations.xml` and `solution.xml` differs |
| Does a recurrence run as soon as the flow is turned on? | Yes |
| How long until a run appears in `flowrun`? | About 4 to 5 minutes |
| Is the error of a cloud flow in `flowrun` useful? | Only when the flow reports it itself. A failed action gives the text "An action failed"; a scope whose failed action is read with `result()` and passed to **Terminate** gives the action's name and message |
| Does a local run reach `flowsession`? | No, on an account without a premium licence. The result is in the logs on the PC |

Not tried: a Dataverse token through `az`, starting a desktop flow from a cloud flow, UI elements and browser
actions in an imported script.
