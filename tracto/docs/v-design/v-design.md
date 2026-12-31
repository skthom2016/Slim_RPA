# V design: one common description of a bot, for converting between RPA tools

Created: 2026-12-30 | Last updated: 2026-12-31

Status: version 0.1 of the format, used by the sample documents in `tracto/demo/uipath-to-v/`. "Proven and not proven" says which parts a real bot has used.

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

| Section | Describes | Main fields |
|---|---|---|
| `vVersion` | Version of V the document follows | `"0.1"` |
| `process` | The bot | `name`, `id`, `description`, `version`, `source` (`tool`, `toolVersion`, `package`, `language`) |
| `sources` | What V was made from | `id`, `kind`, `file`, `version`, `date`, `status` (`draft`, `approved`), `notRead` (parts that could not be read) |
| `questions` | Differences and gaps, with their answers | see below |
| `observations` | How the source bot behaves where it may surprise: a weakness, a missing check, a document that disagrees and was settled by reading | `about`, `text`, `inferred` |
| `features` | The features the bot uses, for a first judgement of fit | list of names |
| `rules` | Business rules in plain words | `id`, `text`, `steps`, `trace` |
| `exceptions` | What can go wrong with an item or the run, and what is done then | `case`, `kind` (`business`, `system`), `action`, `steps`, `trace` |
| `scope` | What belongs to the bot, what does not, and what a person does before or after it | `in`, `out`, `manual` |
| `run` | How the bot runs | `volume`, `deadline`, `attended`, `background` (as declared), `needsDesktop` (as the steps show), `longRunning` |
| `requirements` | What the machine needs: programs, extensions, settings, closed programs | `text`, `kind` |
| `triggers` | How the bot is started | `kind` (`schedule`, `queue`, `manual`, `api`), `days`, `time`, `queue`, `note` |
| `inputs`, `outputs` | Arguments of the bot | name, `type`, `default`, `note`, `sensitive` |
| `settings` | Configuration the bot reads | `name`, `usedFor`, `value` or `from`; `values` with an `environment` each when they differ |
| `defaults` | Project-wide values that apply where a step has none | `for` (an action group, an action or a step kind), `values` |
| `credentials` | Name, `kind`, `usedFor`, `from`. Never a value | |
| `connections` | Signed-in accounts for a connector | `id`, `connector`, `usedFor`, `from` |
| `queues` | Work-item lists | `name`, `itemFields`, `maxRetries` |
| `applications` | What the bot works on | `id`, `kind`, `title`, `url`, `path`, `version`, `language`, `environment` |
| `files` | Files and folders | `id`, `role`, `path`, `base`, `sheet`, `columns`, `headers` |
| `dependencies` | Packages of the source bot | `name`, `version` |
| `framework` | The template the bot is built on | `name`, `businessFlows`, `frameworkFlows` |
| `flows` | The workflows | see below |
| `logging` | What is written to the log | `fields` (custom log fields), `excluded` (name patterns kept out) |

- **Origin:** any entry of any section may carry a `trace`, not only steps. An entry whose only trace is a document is not in the bot yet. `process.source` is left out when there was no package.
- **Types:** `text`, `number`, `boolean`, `date`, `list`, `table`, `row`, `dictionary`, `object`. `sourceType` keeps the source's own type where it matters.
- **`base` of a path:** `workingDirectory`, `project` (the folder of the package) or `absolute`.
- **Columns and keys:** a file or a table variable may list its `columns`, a dictionary its `keys`; each is a name, or an object with `name` and any of `type`, `format`, `note`, `sensitive`.
- **`features`** are free words for a reader; an exporter does not depend on them.
- **File roles:** `input`, `output`, `state` (memory of past runs), `shipped`; a file may have several. `path` may hold a pattern such as `Data/Onboarded/{id}_{name}`.
- **`sensitive: true`** marks an argument, a variable, a file column, a dictionary key, a rule or a step argument whose value must not be shown or logged, including a value the bot makes itself, such as a temporary password.

### Example

```json
{
  "vVersion": "0.1",
  "process": {
    "id": "expense-approval",
    "name": "Expense Approval",
    "source": { "tool": "uipath", "toolVersion": "26.0", "package": "ExpenseApproval.1.0.10.nupkg", "language": "vbnet" }
  },
  "features": ["excel-file", "email-send", "sub-flows"],
  "connections": [ { "id": "mail", "connector": "gmail", "usedFor": "Approval requests and decisions" } ],
  "files": [
    { "id": "claims", "role": ["input"], "path": "Data/Expenses.xlsx", "base": "workingDirectory", "sheet": "Sheet1", "headers": true, "columns": ["Claim ID", "Amount"] }
  ],
  "flows": [
    {
      "id": "Main",
      "entry": true,
      "type": "sequence",
      "variables": [ { "name": "amount", "type": "number" }, { "name": "expDT", "type": "table" } ],
      "trace": { "file": "Main.xaml", "no": 1 },
      "steps": [
        {
          "id": "main-4",
          "kind": "action",
          "intent": "Read all expense claims.",
          "impl": { "action": "excel.readRange", "args": { "file": "claims", "path": { "expr": { "language": "vbnet", "text": "FullPath+\"Data/Expenses.xlsx\"", "intent": "The claims workbook in the Data folder" } }, "sheet": "Sheet1", "headers": true }, "result": "expDT" },
          "trace": { "file": "Main.xaml", "no": 4, "activity": "Read Range - Expenses.xlsx", "type": "ReadRange" }
        },
        {
          "id": "main-24",
          "kind": "if",
          "intent": "Choose the approval route by amount.",
          "condition": { "left": { "ref": "amount" }, "op": "lessOrEqual", "right": 1000 },
          "then": [],
          "elseIf": [
            { "intent": "Up to 5000 goes to the manager.", "condition": { "left": { "ref": "amount" }, "op": "lessOrEqual", "right": 5000 }, "steps": [], "trace": { "file": "Main.xaml", "no": 26 } }
          ],
          "else": [],
          "trace": { "file": "Main.xaml", "no": 24 }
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
    "group": "Approval",
    "blocks": true,
    "about": ["main-24"],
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

`kind` is `difference` (two sources disagree), `gap` (nothing says it) or `unclear` (one source can be read two ways). A source that contradicts itself is a `difference` that names it twice.

| Field | Meaning |
|---|---|
| `group` | The business subject, for asking related questions together |
| `blocks` | True when the new bot cannot be built, or would do something wrong unnoticed, without the answer |
| `about` | Ids of the steps, rules, files or other entries concerned. Empty means the whole bot |
| `proposed` | For something only a document mentions: the step it would add, with all fields of a step, and its place: `after` (the step it would follow) or `around` (the steps it would enclose) |
| `dependsOn` | Ids of questions to settle first |
| `status` | `open`, `answered` or `dropped` (another source or answer settled it), then with a `reason` |
| `asked` | Roles already asked without a result |
| `confirmedBy` | The role that confirmed the answer, never a person's name |

**While a question is open**, V holds what the package does; that is not a decision that the package is right. A step only a document mentions stays in `proposed` and out of the flow. Without a package, the step is written without the missing value.

**When questions are asked.** Questions about what the bot does or should do are asked while V is made, and the answers are kept in V, so every later export uses them without asking again. Before it builds anything, an exporter asks the questions that are still `open` and marked `blocks`, and writes the answers back into V. Beyond that it asks only what its own target needs, such as the group number of a credential in Tracto; those answers do not belong in V.

**When an answer changes the bot**, the step keeps what the source bot does today and gains `agreed`: the `questions` that settled it and what the new bot does instead, written with the same fields as a step. A step to add is `{ "kind": ..., "agreed": { "questions": ["q2"], "add": true } }` in its place in the flow; a step to leave out has `"agreed": { "questions": ["q3"], "remove": true }`. An exporter builds what was agreed, and does not report an agreed change as an error when it compares the two bots.

### Trace

`trace` says where a step comes from. It is one object, or a list when several sources describe the step.

| From | Fields |
|---|---|
| A package | `file`, `no` (the activity's number in that file, counted from top to bottom, the root being 1), `activity` (display name), `type`, `ref` (the source's own id) |
| A document | `source`, and `section`, `page` or `where` (a sheet, a slide, a figure, a comment) |
| An answer | `question` |

`file` and `no` together identify an activity. Display names and the source's own ids can repeat. `source` may be left out when there is only one.

`covers`, inside `trace`, lists the numbers of further activities that a step stands for, such as a Sequence that only holds the body of a branch, or several Assigns written as one step. Every activity of the package is found in a `no` or a `covers`.

### Flows and steps

A flow has an `id` and, where it has them, `entry` (true for the flow the bot starts with), `type` (`sequence`, `flowchart`, `stateMachine`, `code`), `inputs`, `outputs`, `variables`, `trace`, `note` and its content in `steps`. A flowchart or state machine is recorded as it is, with `nodes` or `states` and their `transitions`; the importer does not flatten it. Its decision nodes, states and transitions are numbered like activities and have a `trace`.

| `kind` | Meaning | Fields |
|---|---|---|
| `action` | One action | `impl`; left out when a document says what happens but not how |
| `sequence` | A named group of steps | `steps` |
| `if` | A decision | `condition`, `then`, `elseIf` (a list with `id`, `intent`, `condition`, `steps`, `trace`), `else` |
| `switch` | Branch by a value | `on`, `cases`, `default` |
| `forEach` | Once per item of a list, table, folder or mailbox | `item`, `in`, `steps` |
| `while` | Repeat on a condition | `condition`, `steps`, `checkAfter` |
| `break`, `continue` | Leave the loop, or go on with its next item | |
| `parallel` | Branches run together | `branches` |
| `try` | Error handling | `steps`, `catch` (a list with `errorKind`, `intent`, `steps`), `finally` |
| `retry` | Repeat a block until it succeeds | `steps`, `count` (attempts in total), `waitMs`, `until` |
| `call` | Run another flow | `flow`, `args`, `results` (output name to variable) |
| `manual` | Work a person does between two steps of the bot | |
| `throw` | Raise an error | `errorKind` (`business`, `system`), `message` |
| `code` | Source-language code run as a step | `language`, `text` |
| `opaque` | A step that could not be expressed | `sourceText`, `reason` |

A step may also carry a block named after the source tool (`uipath`), `id`, `intent`, `trace`, `note` (the developer's annotation), `continueOnError`, `timeoutMs`, `delayBeforeMs` and `delayAfterMs`. A value is written on a step only when the source sets it there; project-wide values are in `defaults`.

- A Sequence that only holds a flow, a branch or a loop body is not a step of its own; its number goes into `trace` or `covers`. A Sequence with a purpose of its own is a `sequence` step.
- An If that is the only content of an Else becomes an `elseIf` with its own `trace`.

### Values

Every value (an argument, a result of an Assign, both sides of a condition, the source of a loop) has one of three forms, so that text and expressions are never confused:

| Form | Meaning |
|---|---|
| `"Sheet1"`, `1000`, `true` | A fixed value, exactly as written |
| `{ "ref": "amount" }` | A variable, an argument or a loop item. `row.Amount` reads a column or a field |
| `{ "expr": { "language": "vbnet", "text": "...", "intent": "..." } }` | An expression as the source wrote it, and what it computes. Known from a document only, it has just the `intent` |

### Conditions

```json
{ "left": { "ref": "row.Status" }, "op": "equals", "right": "Open" }
```

Operators: `equals`, `notEquals`, `contains`, `notContains`, `startsWith`, `endsWith`, `greaterThan`, `greaterOrEqual`, `lessThan`, `lessOrEqual`, `isEmpty`, `isNotEmpty`, `exists`, `notExists`, joined with `all` or `any`. `exists` and `notExists` have `what` (`file`, `folder`, `element`, `window`) and `left`.

A rule known only in words is `{ "intent": "The invoice is large" }`, with an `unclear` question about it. A condition that does not fit the neutral form is an `expr`. Where it fits, the source's own text may be kept next to it as `sourceText`.

### Actions

`impl` holds `action`, `args`, `result` (the variable it fills), `target` for actions on a screen, and a block named after the source tool for details only that tool has.

`action` is `group.verb`:

| Group | Actions of 0.1 |
|---|---|
| `app` | `app.open`, `app.close`, `app.activate`, `app.kill` |
| `ui` | `ui.click`, `ui.type`, `ui.key`, `ui.readText`, `ui.select`, `ui.check`, `ui.waitFor`, `ui.exists`, `ui.extractTable` |
| `web` | `web.open`, `web.navigate`, `web.close`, `web.download`, `web.upload` |
| `sap` | `sap.logon`, `sap.callTransaction`, `sap.readStatusbar` |
| `file`, `folder` | `file.read`, `file.write`, `file.copy`, `file.move`, `file.delete`, `file.exists`, `folder.list`, `folder.create` |
| `excel` | `excel.readRange`, `excel.writeRange`, `excel.appendRange`, `excel.readCell`, `excel.writeCell`, `excel.runMacro` |
| `table`, `text`, `var` | `table.filter`, `table.addRow`, `table.copyStructure`, `text.format`, `var.set` |
| `email` | `email.send`, `email.read`, `email.saveAttachments` |
| `http`, `db`, `command` | `http.call`, `db.query`, `command.run` |
| `queue`, `asset`, `credential` | `queue.add`, `queue.next`, `queue.setStatus`, `asset.get`, `credential.get` |
| `run` | `run.log`, `run.delay`, `run.screenshot`, `run.checkStop` |
| `image`, `ocr` | `image.click`, `image.exists`, `ocr.readText` |

Names of the arguments:

| Action | `args` |
|---|---|
| any | `file`, `app`, `connection`: the id of an entry in that section, not a value. `path`: the path as the source gives it |
| `excel.readRange`, `excel.writeRange`, `excel.appendRange` | `file`, `path`, `sheet`, `range`, `headers`; `table` when writing |
| `excel.readCell`, `excel.writeCell` | `file`, `path`, `sheet`, `cell`; `value` when writing |
| `table.addRow` | `table`, `values` |
| `table.copyStructure`, `table.filter` | `table`; `condition` for a filter |
| `var.set` | `value` |
| `run.log`, `run.delay` | `message`, `level`; `ms` |
| `email.send` | `connection`, `to`, `cc`, `bcc`, `subject`, `body`, `html`, `attachments`, `saveAsDraft` |
| `file.*`, `folder.*` | `file`, `path`; `to` for copy and move; `text` for write |
| `app.open`, `app.close`, `app.kill` | `app`, `path`, `arguments`, `process` |
| `web.open`, `web.navigate` | `app`, `browser`, `url` |
| `ui.type`, `ui.select`, `ui.key`, `ui.check` | `text`, `clear`; `item`; `keys`; `checked` |
| `http.call` | `method`, `url`, `headers`, `body` |
| `command.run` | `command`, `arguments`, `workingDirectory` |

An argument not listed here is kept under the source's own name in the block of the source tool.

The list of actions grows as bots and tools are added. An activity with no fitting name but a clear meaning is written with a new name marked `"proposed": true` and named in the import report; one whose meaning is not clear becomes an `opaque` step.

`impl.action` is what the source does. When the purpose is different (a click that ticks a checkbox), `intent` says the purpose.

### Targets

| Field | Meaning |
|---|---|
| `app` | Id from `applications` |
| `describe` | The element in plain words: label, role, place on the screen |
| `role`, `label` | The kind of element (`checkbox`, `textbox`, `button`) and its visible label, when known. Left out when the element has none |
| `uipath` | The source's own targeting, as far as the source has one: `selector`, `anchor`, `fuzzySelector`, `image`, `objectRepository`, `inputMethod`, `waitForReady` |
| `keys` | A keyboard route to the element, if the source had one or the importer can state one |

Selectors do not transfer between tools as written. The exporter builds its target's way of reaching the element from `describe`, the attributes in the source selector and the live application.

### Opaque steps

```json
{
  "id": "confirm-5",
  "kind": "opaque",
  "intent": "Find the green tick image on the screen and click it.",
  "sourceText": "<ui:ImageClick ... />",
  "reason": "Activity not known to the importer.",
  "trace": { "file": "Confirm.xaml", "no": 5, "activity": "Click Image" }
}
```

### Proven and not proven

| State | Parts |
|---|---|
| Used by a real package | Actions, `if` with `elseIf`, `forEach`, `call` with `results`, values, expressions, conditions, browser targets, files, connections, defaults, requirements, observations, rules, `covers` |
| Used with documents | Questions, `proposed`, `agreed`, `continue`, `try`, `retry`, `throw`, exceptions, scope, triggers, credentials, settings, conditions in words |
| Not used yet | `switch`, `while`, `parallel`, `break`, `code`, `manual`, `opaque`, flowcharts, state machines, queues, assets, the framework section, desktop, SAP, image and OCR targets, `web.download`, `db`, `http` and `command` actions |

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

- **Errors:** not valid JSON; `vVersion` or `process.name` missing; a field with the wrong shape; duplicate step ids; a `call` to a flow that is not in the document; a question or an `agreed` that names an unknown entry, source or question; a fixed value in a credential, or in a variable, argument or typed text marked `sensitive`.
- **Warnings:** a step without `intent` or `trace`; a `ref`, file, application or connection that nothing declares; an action name not in the list; an open question; a sensitive value that is logged or stored; an expression that builds a value marked `sensitive`.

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
