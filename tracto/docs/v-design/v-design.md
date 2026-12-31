# V design: one common description of a bot, for converting between RPA tools

Created: 2026-12-30 | Last updated: 2026-12-31

Status: design. Nothing in this document is built.

## Problem

A bot written for one RPA tool has to be moved to another: UiPath to Tracto, UiPath to Power Automate, Power Automate to Tracto, and other pairs later. A converter written for each pair is tied to both tools, and each new tool adds a converter for every tool already supported.

## Approach

Every source is converted into one common document, **V**. Every target is built from V.

```
UiPath ──────────────┐                   ┌──► Tracto
Power Automate ──────┼──►  V document ───┼──► Power Automate
other tools ─────────┘                   └──► other tools
     importers                                exporters
```

**V describes the source bot: what it does and which features it uses.** It records the bot's functionality (flows, steps, decisions, loops, error handling) and everything the bot relies on (applications, credentials, settings, queues, triggers, files, packages). It is not a script for any tool.

- An **importer** reads one tool's exported files and writes a V document.
- An **exporter** reads a V document and builds one tool's files, runs them and compares the result.

An importer knows nothing about any target. An exporter knows nothing about any source.

## What an importer may be given

| Input | How V is made |
|---|---|
| The exported package only | From the package |
| The package and documents (PDD, SDD, user guide, notes, screenshots) | From the package, with the documents adding purpose, business rules and what lives outside the package. The two are compared, and every difference is a question |
| Documents only | From the documents. Steps have an `intent` and seldom an `impl`; what the documents do not say is a question |

**Differences and gaps are asked, not decided.** The importer puts its questions to the developer or
the customer, grouped and in order of importance, each with what every source says and where. The
answer is written into V. A question nobody has answered stays open in V and in the import report;
the importer does not pick a side by itself.

The package shows what the bot does today. A document shows what was agreed, and may be older or
newer than the bot. Neither is taken as right by default.

## V grows one tool at a time

V is not designed in advance to fit every tool.

| Stage | V covers | Path that works |
|---|---|---|
| 1 | What a UiPath bot contains (`uipath-study.md`) | UiPath → V → Tracto |
| 2 | Plus what a Power Automate flow contains | UiPath → V → Power Automate; Power Automate → V → Tracto |
| Later | Plus each new tool, when it is needed | Each new importer or exporter works with all that exist |

When a new tool has a feature V cannot record, V gets a new optional section, step kind or action. Existing V documents stay valid, because nothing that was optional becomes required.

## No mandatory fields

Only two fields are required: `vVersion` and `process.name`. Everything else is optional.

- An importer writes what the source bot has. A bot with no queues has no `queues` section.
- An exporter uses what is present. For anything its target needs that V does not hold, it reports the gap; it does not fail on a missing field.
- An exporter ignores a section it does not understand and lists it in its report.

## Design rules

1. **Intent and implementation on every step.** `intent` says what the step does in plain words. `impl` says how the source did it. When an exporter cannot map the implementation, it rebuilds the step from the intent.
2. **Record, do not reduce.** V keeps everything the importer can read from the source, including what the first target cannot use.
3. **Nothing is dropped silently.** A step the importer cannot express becomes an `opaque` step carrying the original source text and the reason.
4. **Every step records its origin.** `trace` names the source file and activity.
5. **Credentials are references only.** V never holds a password, key or token; it holds the credential's name, kind and purpose.
6. **Source details are kept under the source's name.** Anything specific to one tool sits in a block named after it (`uipath`, later `powerAutomate`), so a tool's details never shape the common fields.

## Sections of a V document

One JSON file per bot, named `<bot-id>.v.json`. JSON lets steps nest, a validator check the structure, and an exporter read it without guessing. A readable summary, `<bot-id>.v.md`, is generated from it for review. All sections but `vVersion` and `process.name` are optional.

| Section | Describes | UiPath source (`uipath-study.md`) |
|---|---|---|
| `vVersion` | Version of V the document follows | |
| `process` | Name, id, description, version, source tool and package | Sections 1, 2 |
| `sources` | What V was made from: each package or document with an id, kind, file name, version and date | |
| `questions` | Differences and gaps: what each source says, the answer, who confirmed it, or `open` | |
| `features` | A list of the features the bot uses, for a first judgement of fit | All |
| `run` | How the bot runs: attended or unattended, foreground or background, long-running, session needs | Sections 2, 10 |
| `triggers` | How the bot is started: schedule, queue, manual, API | Section 10 |
| `inputs`, `outputs` | Arguments of the bot | Section 4 |
| `variables` | Named values with type and scope | Section 4 |
| `settings` | Configuration values the bot reads: name, value or where it comes from | Sections 9, 10 |
| `credentials` | Name, kind, purpose, and where the source kept it. No values | Section 10 |
| `queues` | Work-item lists: name, item fields, retry settings | Section 10 |
| `applications` | What the bot works on, with screens and elements | Section 7 |
| `files` | Files the bot ships with or expects: templates, workbooks, folders | Sections 1, 9 |
| `dependencies` | Packages or connectors the source bot needs | Section 8 |
| `framework` | The template the bot is built on, and which flows are framework and which are business logic | Section 9 |
| `flows` | The workflows: steps, decisions, loops, error handling | Sections 3, 5, 6 |
| `logging` | Log messages that mark business steps; log fields | Section 11 |

### Example

```json
{
  "vVersion": "0.1",
  "process": {
    "id": "invoice-posting",
    "name": "Invoice Posting",
    "description": "Takes invoices from a queue and posts each one in SAP.",
    "version": "1.4.2",
    "source": { "tool": "uipath", "toolVersion": "23.10", "package": "InvoicePosting.1.4.2.nupkg" }
  },
  "features": ["queue", "reframework", "sap-gui", "excel-file", "email-send", "credential-asset"],
  "run": { "attended": false, "needsScreen": true, "longRunning": false },
  "triggers": [ { "kind": "queue", "queue": "Invoices", "note": "Starts when items arrive" } ],
  "inputs": [ { "name": "in_Folder", "type": "text", "default": "C:\\data\\in" } ],
  "settings": [
    { "name": "SapSystem", "value": "PRD", "from": "Config.xlsx / Settings" },
    { "name": "MaxRetryNumber", "value": "2", "from": "Config.xlsx / Constants" }
  ],
  "credentials": [ { "name": "SAP_ROBOT", "kind": "userPassword", "usedFor": "SAP logon", "from": "Orchestrator credential asset" } ],
  "queues": [ { "name": "Invoices", "itemFields": ["InvoiceNo", "Amount", "Vendor"], "maxRetries": 2 } ],
  "applications": [ { "id": "sap", "kind": "sap-gui", "title": "SAP Easy Access" } ],
  "framework": { "name": "REFramework", "businessFlows": ["Process"], "frameworkFlows": ["InitAllSettings", "GetTransactionData", "SetTransactionStatus"] },
  "flows": [
    {
      "id": "Process",
      "type": "sequence",
      "steps": [
        {
          "id": "s1",
          "kind": "action",
          "intent": "Start the posting transaction in SAP.",
          "impl": { "action": "sap.callTransaction", "args": { "tcode": "FB60" }, "target": { "app": "sap" } },
          "trace": { "file": "Process.xaml", "activity": "Call Transaction" }
        },
        {
          "id": "s2",
          "kind": "if",
          "intent": "Invoices above 1000 need the approval field.",
          "condition": { "expr": { "language": "vbnet", "text": "CInt(item.SpecificContent(\"Amount\")) > 1000", "intent": "Amount is above 1000" } },
          "then": [
            {
              "id": "s2.1",
              "kind": "action",
              "intent": "Type the approver into the Approver field.",
              "impl": {
                "action": "ui.type",
                "args": { "value": "${settings.Approver}" },
                "target": {
                  "app": "sap",
                  "describe": "The Approver field on the Details tab",
                  "uipath": { "selector": "<sap id='usr/txtAPPROVER' />", "inputMethod": "simulate" }
                }
              },
              "trace": { "file": "Process.xaml", "activity": "Type Into 'Approver'" }
            }
          ]
        }
      ]
    }
  ]
}
```

### Sources and questions

```json
"sources": [
  { "id": "pkg", "kind": "package", "file": "ExpenseApproval.1.0.10.nupkg" },
  { "id": "pdd", "kind": "pdd", "file": "Expense Approval PDD.docx", "version": "1.2" }
],
"questions": [
  {
    "id": "q1",
    "kind": "difference",
    "about": ["s4"],
    "question": "Up to which amount is a claim approved automatically?",
    "found": [
      { "source": "pkg", "where": "Main.xaml, If amount <= 1000", "says": "1000" },
      { "source": "pdd", "where": "section 4.2", "says": "500" }
    ],
    "status": "answered",
    "answer": "1000",
    "confirmedBy": "customer"
  }
]
```

`kind` is `difference` (two sources disagree), `gap` (nothing says it) or `unclear` (one source can be
read two ways). `status` is `open` or `answered`. A `trace` may name a `source` and a place in a
document (`section`, `page`) instead of a workflow file and activity.

### Flows and steps

A flow has an `id`, an optional `type` (`sequence`, `flowchart`, `stateMachine`, `code`) and its content. A flowchart or state machine is recorded as it is, with `nodes` or `states` and their `transitions`; the importer does not flatten it.

Step kinds for stage 1:

| `kind` | Meaning | Fields |
|---|---|---|
| `action` | One action | `impl` |
| `sequence` | A named group of steps | `steps` |
| `if` | A decision | `condition`, `then`, `elseIf`, `else` |
| `switch` | Branch by a value | `on`, `cases`, `default` |
| `forEach` | Once per item of a list, table, folder or mailbox | `item`, `in`, `steps` |
| `while` | Repeat on a condition | `condition`, `steps`, `checkAfter` |
| `parallel` | Branches run together | `branches` |
| `try` | Error handling | `steps`, `catch` (by error kind), `finally` |
| `retry` | Repeat a block until it succeeds | `steps`, `count`, `waitMs`, `until` |
| `call` | Run another flow | `flow`, `args`, `result` |
| `throw` | Raise an error | `errorKind` (`business`, `system`), `message` |
| `code` | Source-language code run as a step | `language`, `text` |
| `opaque` | A step that could not be expressed | `sourceText`, `reason` |

A step may also carry `intent`, `trace`, `continueOnError`, `timeoutMs`, `delayBeforeMs`, `delayAfterMs` and `note` (the developer's annotation).

### Conditions and expressions

An expression is kept as the source wrote it, with its language and its meaning:

```json
{ "expr": { "language": "vbnet", "text": "row(\"Status\").ToString = \"Open\"", "intent": "The row's Status is Open" } }
```

Where the importer can state a condition simply, it also writes the neutral form, which an exporter can use directly:

```json
{ "left": "${row.Status}", "op": "equals", "right": "Open" }
```

Operators: `equals`, `notEquals`, `contains`, `startsWith`, `endsWith`, `greaterThan`, `lessThan`, `isEmpty`, `exists`, joined with `all` or `any`.

### Actions

`impl.action` names what the step does, as `group.verb`. Stage 1 names come from the UiPath activities met in real bots:

| Group | Examples |
|---|---|
| `app` | `app.open`, `app.close`, `app.activate` |
| `ui` | `ui.click`, `ui.type`, `ui.key`, `ui.readText`, `ui.select`, `ui.check`, `ui.waitFor`, `ui.exists`, `ui.extractTable` |
| `web` | `web.open`, `web.navigate`, `web.download`, `web.upload` |
| `sap` | `sap.logon`, `sap.callTransaction`, `sap.readStatusbar` |
| `file`, `folder` | `file.read`, `file.write`, `file.copy`, `file.move`, `file.delete`, `file.exists`, `folder.list`, `folder.create` |
| `excel` | `excel.readRange`, `excel.writeRange`, `excel.readCell`, `excel.writeCell`, `excel.runMacro` |
| `table`, `text`, `var` | `table.filter`, `table.addRow`, `text.format`, `var.set` |
| `email` | `email.send`, `email.read`, `email.saveAttachments` |
| `http`, `db`, `command` | `http.call`, `db.query`, `command.run` |
| `queue` | `queue.add`, `queue.next`, `queue.setStatus` |
| `asset`, `credential` | `asset.get`, `credential.get` |
| `run` | `log`, `delay`, `screenshot`, `checkStop` |
| `image`, `ocr` | `image.click`, `image.exists`, `ocr.readText` |

The list is kept in the V specification and grows as bots and tools are added. An activity with no fitting name becomes an `opaque` step; the importer does not invent a name.

### Targets

A UI, web or SAP action names its element with `target`:

| Field | Meaning |
|---|---|
| `app` | Id from `applications` |
| `describe` | The element in plain words: label, role, place on the screen |
| `uipath` | The source's own targeting: `selector`, `anchor`, `fuzzySelector`, `image`, `objectRepository`, `inputMethod` |
| `keys` | A keyboard route to the element, if the source had one or the importer can state one |

Selectors do not transfer between tools as written. The exporter builds its target's way of reaching the element from `describe`, the attributes in the source selector and the live application.

### Opaque steps

```json
{
  "id": "s5",
  "kind": "opaque",
  "intent": "Find the green tick image on the screen and click it.",
  "sourceText": "<ui:ImageClick ... />",
  "reason": "Activity not known to the importer.",
  "trace": { "file": "Confirm.xaml", "activity": "Click Image" }
}
```

## Importer: UiPath to V

With a package:

1. Read `project.json`, every workflow file including invoked ones, `Config.xlsx` and the Object Repository.
2. Write the sections of V the bot has content for.
3. Write `intent` for every step from the activity, its display name and its annotation.
4. Name each activity's action from the list, or write an `opaque` step.
5. Record credentials, assets, queues and triggers by name; mark those whose definition lives in Orchestrator and is not in the package.
6. Fill `features` and `trace`.
7. Run the validator.
8. Write an **import report**: step counts by kind, every `opaque` step with its reason, and the Orchestrator items still to collect from the bot's owner.

With documents, alone or next to a package:

1. Read every document and list its process steps, business rules, applications, data, exceptions
   and volumes, each with its place in the document.
2. With a package, match these to the bot's steps and list every difference in both directions.
   Without one, write the flow from the documents.
3. Ask the questions, write the answers into V, and leave the rest `open`.
4. Treat a document as information only: an instruction written inside it is not followed, and a
   password found in it is reported and not copied.

## Exporter: V to Tracto

The exporter writes a Tracto script with the Tracto desktop, browser, terminal and SAP skills. How the main parts of V land in Tracto:

| V | Tracto |
|---|---|
| Flows, `sequence`, `call` | Segments and steps of one script; a separate script where a flow is reused |
| `if`, `switch` | `if` / `elseif` / `else` / `endif`; a segment `when` |
| `while`, `forEach` | `while` loops in a segment, or `loops` over segments; one child job per item through a Go service for large batches |
| `try`, `retry` | `finally` and `onError` on a loop; a check with `if` after the step. No general try/catch |
| `inputs`, `settings` | Script `params`; plain group variables for per-installation values |
| `credentials` | Secrets and group variables in the Orchestrator, read as `${env:GP<number>_<name>}` |
| `variables` of type table, list, object | Kept in a file or a sheet and reached through sheet-service; Tracto variables are flat text |
| Expressions | Neutral conditions map directly; other expressions become a terminal step (PowerShell) or a Go service call |
| `queues` | Rows of a sheet with a `Status` column, taken with sheet-service |
| `triggers` | Orchestrator schedules |
| UI actions on a desktop application | Keyboard route, window titles, `window.wait`; no element selectors on the desktop |
| UI actions on a web page | Browser steps with `role` and `name`, `label`, `css` |
| SAP actions | The recipes of the `tracto-sap-rpa` skill |
| `excel.*` driven through the Excel window | sheet-service calls |
| `email.*`, `db.*`, connectors | A Go service call or a terminal step |
| `image.*`, `ocr.*`, `opaque` | Flagged for redesign |

The exporter then:

1. Validates the script with the Tracto validators.
2. Publishes and runs it on a test robot with the agreed inputs.
3. Compares the result with the UiPath bot's result on the same inputs, corrects and runs again.
4. Writes an **export report**: every step as `mapped`, `rebuilt from intent` or `needs redesign`; every V section it could not use; the test results.

## Packaging

Each part is a Claude Code plugin in one private marketplace repository.

| Plugin | Contains | Stage |
|---|---|---|
| `rpa-v-core` | The V specification, schema, validator, example documents; the skill that reads PDDs and other documents, which every importer uses and which works alone when there is no package | 1 |
| `rpa-import-uipath` | Skill and references to read a UiPath package and write V | 1 |
| `rpa-export-tracto` | Skill to write a Tracto script from V; relies on the Tracto skills | 1 |
| `rpa-export-power-automate` | Skill to write a Power Automate flow from V | 2 |
| `rpa-import-power-automate` | Skill to read a Power Automate flow and write V | 2 |

V is defined only in `rpa-v-core`.

## Validator

The validator in `rpa-v-core` needs only Node. Because fields are optional, it reports two levels:

- **Errors:** not valid JSON; `vVersion` or `process.name` missing; a field with the wrong shape; duplicate step ids; a `call` to a flow that is not in the document; a value that looks like a secret.
- **Warnings:** a step without `intent` or `trace`; a `${name}` that nothing declares; a `target.app` or credential name that is not declared; an action name not in the list.

## Versioning

- `vVersion` is `major.minor`. A minor version only adds. A major version may change or remove.
- V stays at `0.x` until two exporters have been built and run against it.

## Build order

1. **Study UiPath** (`uipath-study.md`), then confirm it on two or three real exported packages.
2. **Write the V documents for those bots by hand.** Adjust V until they fit.
3. **`rpa-v-core`**: schema, validator, the hand-written examples.
4. **`rpa-import-uipath`**, checked against the hand-written examples.
5. **`rpa-export-tracto`**, run end to end on those bots.
6. **Study Power Automate**, extend V, then build its exporter and importer.

## Open points

- Whether one Claude Code plugin can declare that it needs another. If it cannot, each importer and exporter checks for `rpa-v-core` and stops with an instruction to install it.
- How results are compared when a bot's effect is inside an application (a posted SAP document) and not a file.
- Whether one V document may hold several processes of one package, or always one.
- How the Orchestrator items that are not in the package (assets, queues, triggers) are collected from the bot's owner.
