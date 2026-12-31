# V document to solution: sections, step ids, questions

Created: 2026-12-31 | Last updated: 2026-12-31

The V format is described in the skill `v-format`. How the files are written is in [cloud-flow.md](cloud-flow.md) and
[desktop-flow.md](desktop-flow.md).

**Marks** in every table: `verified` means that it ran in Power Platform and the result was checked. `not run` means it
did not. Where only one side ran, the mark says which.

## Link between the solution and V

| Flow | Where the ids stand | Example |
|---|---|---|
| Cloud | At the start of the `description` of an action or trigger | `"description": "main-4, main-5: read the input"` |
| Desktop | In a comment line directly above the action or actions; it holds until the next such comment | `# main-4, main-5: read the input` |

Work that V does not have starts with `added:`, for example `added: escape the text for the mail`.

| Case | Rule |
|---|---|
| One action does the work of several V steps | List all ids, one by one, with commas. No ranges |
| Several actions build one V step | Each carries the id. In a desktop flow one comment covers them |
| A V step needs no action of its own | Put its id on the action that does its work, or on the next one it concerns |
| A V step that holds others (`sequence`, `if`, `forEach`, `call` ...) | Its id is named, and each step inside it too |
| `elseIf`, case, branch, catch without an id | The id of the step that holds it |
| Structure only (`Scope`, an extra condition, a flag) | `added:` |
| Block ends in a desktop flow (`END`, `ELSE`) | No comment needed |
| One V step in both a cloud and a desktop flow | Name the id in both |
| A V step that cannot be built | No action. In the report as `needs redesign`, and to the check with `--needs-redesign` |
| A V step removed by `agreed` | No action. In the report under "Left out" |

A description holds 256 characters in a cloud flow. Shorten the text, never the ids: with too many ids for one
description, put the rest on the next action that belongs to the same work.

## Sections

| Section | In the solution | Mark |
|---|---|---|
| `vVersion` | `0.1` is covered here. Another value: stop and say so | not run |
| `process` | `name`: display name of the solution and of its flows. `id`: file names, and the unique name in letters and digits. `version` of the source is only named in the report. `source.language` chooses the column of [formulas.md](formulas.md) | not run |
| `sources` | Nothing is built. A source with `notRead` or `status` `draft` goes into the report | not run |
| `questions` | See "Questions and changes" | not run |
| `observations` | Read before designing: they name traps such as number formats, blank rows and missing checks. The behaviour is built as V holds it; a weakness is reported, not repaired | not run |
| `features` | A first view of fit. Nothing is built from it | not run |
| `rules` | Used to check the built conditions with their boundaries. A rule that no step carries is asked about | not run |
| `exceptions` | `business`: a condition that marks the item and goes on, or a work queue status for a business exception. `system`: the action fails; retry policy, scope with error path, or block with error handling. See [steps.md](steps.md) | not run |
| `scope` | `out` is not built. `manual` before or after the run goes into the report; a manual step in the middle: see `manual` in steps.md | not run |
| `run` | `volume`, `deadline`: compare with the limits in [components.md](components.md). `needsDesktop`: a desktop flow is needed when `true`; when `false`, check files and scripts. `attended`: run mode of the desktop flow. `background`: the browser may be minimised; PAD has no browser without a window (check). `longRunning`: 30 days for a cloud run | not run |
| `run`, items and errors | `maxItems`: compare with the limits in [components.md](components.md). `onItemError`: `stop` lets the error leave the loop, `continue` catches it per item. `overlap` `false`: degree of parallelism 1 on the trigger. `culture`, `timeZone`: use them in formulas and in the recurrence and do not ask again | not run |
| `requirements` | A line under "Before it is used" in the report: program, browser extension, regional setting, closed file. A program to be closed first can be a step | not run |
| `triggers` | See "Triggers" below | not run |
| `inputs` | Cloud: inputs of the manual or HTTP trigger. Desktop: `inputs` of the flow in `solution.json`; text, number and boolean. A list or table: as JSON text, or read inside the flow. Default values are kept, except for sensitive ones | not run |
| `outputs` | Desktop: `outputs` in `solution.json`, set on every path that ends normally (`verified` for one text). Cloud: a response to the caller, or a mail or file; a flow without a caller gives nothing back | desktop verified |
| `settings` | Environment variable (cloud), or input of the desktop flow. `values` with an `environment`: only the value for the environment pushed to; the others in the report. A `sensitive` setting: see "Sensitive values" | not run |
| `defaults` | Applied to each step that `for` names, unless the step has its own value. Timeouts, retries and delays: "Step fields" in steps.md | not run |
| `credentials` | A connection when a connector is used; else a credential, a secret environment variable or a sensitive input. Ask which; never ask for the value | not run |
| `connections` | An entry in `connectionReferences` of `solution.json`; `connector` in V is a free word: translate it with "Connectors" below. The developer signs in | not run |
| `queues` | Work queue, or a list with a status column; made by the developer. `itemFields` become the JSON value of an item; `maxRetries` is a setting of the queue | not run |
| `applications` | A web application: address as a setting, browser actions, or its API or connector. A Windows program: path as a setting, UI elements. `environment` test or production: a setting | not run |
| `files` | See "Files" below | not run |
| `dependencies` | Nothing is built. A package that gives the source an ability is a hint to a connector or action to look for | not run |
| `framework` | `businessFlows` are built. `frameworkFlows` (start, retry, end) are not copied; their behaviour is rebuilt with triggers, queue, scopes and error handling. State it in the report | not run |
| `flows` | The `entry` flow is the main flow. A called flow: steps in place, a child flow or a subflow; see `call` in steps.md. A flow that no call reaches is reported | not run |
| `logging` | `fields` are added to each log line. Names matching `excluded` are never written, and their actions get secure inputs and outputs | not run |

## Triggers

| `kind` | Cloud flow | Without a cloud flow | Mark |
|---|---|---|---|
| `schedule` | `Recurrence` with `timeZone`, `schedule` from `days` and `time`. Ask the time zone | Started by hand; name it in the report | trigger verified |
| `queue` | `Recurrence` that starts the flow emptying the queue | Started by hand | not run |
| `manual` | `Request` of kind `Button` | PAD, or the run link | desktop verified |
| `api` | `Request` of kind `Http`; premium | None: `needs redesign` | not run |
| `mail` | `OnNewEmailV3` (Outlook), `OnNewEmail` (Gmail) | None: started by hand, reads the mailbox | not run |
| `file` | SharePoint `GetOnNewFileItems`, OneDrive `OnNewFileV2`, File System `OnNewFiles` | Started by hand, lists the folder | not run |

No trigger in V: build the manual one, say so, and ask who starts it. Several triggers: one cloud flow per trigger
that calls the shared child flow.

## Files

| Field | Effect | Mark |
|---|---|---|
| `path`, `base` | `location` (`pc`, `share`, `library`) says where a file lives today, not where it lives after the move: ask once for all whether PC, share, OneDrive or SharePoint. `table` names the Excel table; without it a cloud flow needs one to be made. `workingDirectory` and `project` have no equal: a root folder is a setting, the rest of the path is kept. `absolute` paths become settings too when they name a person's folder or drive | not run |
| `path` with a pattern such as `{id}_{name}` | A joined text. Characters a file name cannot hold (`\ / : * ? " < > \|`) have to be treated as the source does; SharePoint refuses the same ones | not run |
| `role` `input` | Must be there before the run; the report says so | not run |
| `role` `output` | The flow makes it, or needs a prepared workbook with its header and table | not run |
| `role` `state` | How finished work is known. Keep the same test. Reading it once before the loop is safer in a cloud flow, where a written row appears late | not run |
| `role` `shipped` | A file of the package: put into the root folder by the developer; it is not part of the solution | not run |
| `sheet`, `headers`, `columns` | Cloud: a table is needed; its name is written in the flow, as a setting only when it differs between environments. Without headers or a table: desktop Excel actions. Column names are used exactly, spaces and letter case included | not run |

Ask before a workbook is changed into a table: people who add rows have to add them inside the table. A CSV file is
not a workbook for the connector: read its content and split it, or use the desktop action for CSV.

## Connectors

The words in V differ by source. These are the names in `solution.json`.

| Word in V, for example | `connector` |
|---|---|
| Outlook, Office 365, Exchange Online mail | `shared_office365` |
| Outlook.com, personal Microsoft account | `shared_outlook` |
| Gmail, Google Workspace mail | `shared_gmail` |
| Excel in Microsoft 365 | `shared_excelonlinebusiness` |
| SharePoint | `shared_sharepointonline` |
| OneDrive for Business | `shared_onedriveforbusiness` |
| Teams | `shared_teams` |
| SQL Server, Azure SQL | `shared_sql` |
| Files on a server | `shared_filesystem` |
| SFTP | `shared_sftpwithssh` |
| SAP function modules | `shared_saperp` |
| Dataverse, work queues | `shared_commondataserviceforapps` |
| Approval | `shared_approvals` |
| Desktop flow | `shared_uiflow` |

Another system: look for its page under https://learn.microsoft.com/en-us/connectors/ ; the name is `shared_` and the last
part of the page's address (check it on an existing connection).

## Fields of `solution.json`

| Object | Fields |
|---|---|
| solution | `uniqueName`, `displayName`, `description`, `version` (four numbers), `publisher`, `flows`, `connectionReferences`, `environmentVariables` |
| `publisher` | `uniqueName`, `displayName`, `prefix` (2 to 8 small letters or digits), `optionValuePrefix` (10000 to 99999) |
| flow | `key`, `type` (`cloud`, `desktop`), `name`, `file`, `description`, `id` (written by the build); desktop also `elements`, `inputs`, `outputs`, `sensitiveVariables` |
| input, output | `name`, `type` (`text`, `number`, `boolean`), `description`, `sensitive`; input also `default`, `optional` |
| connection reference | `key`, `connector` (such as `shared_office365`), `displayName`, `description` |
| environment variable | `key`, `type` (`text`, `number`, `boolean`, `json`, `secret`), `displayName`, `description`, `default` |

## Sensitive values

| Case | Rule |
|---|---|
| Fixed secret in V or in a source file | Say where it stands, not what it is. It does not enter a flow, a report or a command |
| A fixed secret part of a formula, such as a password prefix | Offer: a sensitive input, typed at each start, or a secret kept in Key Vault. V is not edited for it; the report names the step |
| `sensitive` input or variable, desktop | Name it in `sensitive` of the input or output, or in `sensitiveVariables`. A copy in another variable is not sensitive by itself: list it too |
| `sensitive` value, cloud | `secureData` for inputs and outputs on **every** action that reads, makes or carries it. Do not keep it in a variable when an expression can stand where it is needed |
| `sensitive` file column or dictionary key | Read other columns only when the value is not needed. When it is written as in the source, the report says that it stands there in clear text |
| A value the bot makes, such as a temporary password | Sensitive from the action that makes it to the last that uses it |
| Error messages and logs | Never put a whole row or object into a log or an error text when a part of it is sensitive |
| Picture on error  | The build turns the picture of a failed desktop run off (`disableScreenshotCaptureOnError`); nothing to set |

## Questions and changes

| In V | In the solution | Mark |
|---|---|---|
| Question `open` with `blocks` `true` | Ask before writing anything, write the answer into V. Without an answer nothing is built, unless the developer says to build today's behaviour | not run |
| Question `open`, not blocking | Build what V holds. Name it in the report | not run |
| Question `answered` | The flow in V already holds the result, or an `agreed` does. An answer that differs from the flow without an `agreed` is a gap: ask | not run |
| Question `dropped` | Nothing | not run |
| `proposed` | Not built until it is `agreed` | not run |
| `agreed` on a step, `elseIf`, case, branch, catch, node, state or transition | Its fields replace those of today. The id stays | not run |
| `agreed.add` | Built in its place. Without an `id`, take `agreed.id`, or give it a new unique one in V | not run |
| `agreed.remove` | Not built; in the report | not run |
| `agreed.steps` on a step or flow | The whole new list; the enclosed steps keep their ids | not run |
| `agreed` outside the flows (setting, rule, trigger) | Its fields replace today's | not run |

A description follows the agreed form, never an `intent` that an agreed change contradicts.

`trace` builds nothing. Use its `file` and `activity` to name a step in a question. A step whose trace is only a document
is not in the source bot: it is built when `agreed` or an answer says so, or when V was made from documents only.

Answers about the bot go into V. Answers about Power Platform (environment, folders, table names, mailbox, licences) go
into the report and the environment variables.

## What V does not say and Power Platform needs

Ask only what the bot at hand needs.

| Need | Decides |
|---|---|
| Where files live | Connector or desktop flow |
| Whether a sheet may become a table | Excel Online or desktop Excel |
| Largest number of items, and of rows already in the report | Paging, limits, requests per day |
| Regional setting of numbers and dates, and the time zone | Formulas and schedule |
| Which mail account sends; plain text or HTML | Connector, escaping |
| Whether two runs may overlap | Concurrency of the trigger |
| Whether the first error ends the run or only the item | Error handling |
| How long the log is needed and who reads it | Run history (28 to 30 days), file or list |
| Who decides, how long to wait, what happens then | Approval and timeout |
| Windows edition of the PC, attended or not | Whether the cloud can start the desktop flow |
| Browser and profile that is signed in | Browser actions |
