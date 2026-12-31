# V 0.1: the common description of a bot

Created: 2026-12-31 | Last updated: 2026-12-31

V describes a bot of any RPA tool: what it does and which features it uses. An importer reads one
tool's exported files, or documents about a bot, and writes V. An exporter reads V and builds one
tool's files. V is not a script for any tool. `schema/v.schema.json` holds the same structure for
machines.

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
| `run` | How the bot runs | `volume`, `deadline`, `attended`, `background` (as declared), `needsDesktop` (`true` when a step works on a visible screen: a desktop application or a browser window; `false` when none does), `longRunning`; `usualItems`, `maxItems` (items of a run), `overlap` (may a run start while another is running), `onItemError` (`stop`, `continue`), `culture` of numbers and dates, `timeZone` |
| `requirements` | What the machine needs: programs, extensions, settings, closed programs | `text`, `kind` |
| `triggers` | How the bot is started | `kind` (`schedule`, `queue`, `manual`, `api`, `mail`, `file`), `days`, `time`, `every`, `timeZone`, `queue`, `note`; `connection`, `folder`, `filter` for `mail`; `file`, `filter` for `file` |
| `inputs`, `outputs` | Arguments of the bot | name, `type`, `default`, `note`, `sensitive` |
| `settings` | Configuration the bot reads | `name`, `usedFor`, `value` or `from`; `values` with an `environment` each when they differ |
| `defaults` | Project-wide values that apply where a step has none | `for` (an action group, an action or a step kind), `values` |
| `credentials` | Name, `kind`, `usedFor`, `from`. Never a value | |
| `connections` | Signed-in accounts for a connector | `id`, `connector`, `account` (its kind, such as `person`, `shared mailbox`, `service`; never a name), `usedFor`, `from` |
| `queues` | Work-item lists | `name`, `itemFields`, `maxRetries` |
| `applications` | What the bot works on | `id`, `kind`, `title`, `url`, `path`, `version`, `language`, `environment`, `signIn` (typed by the bot, already signed in, single sign-on) |
| `files` | Files and folders | `id`, `role`, `path`, `base`, `location`, `sheet`, `table`, `columns`, `headers`, `encoding` |
| `dependencies` | Packages of the source bot | `name`, `version` |
| `framework` | The template the bot is built on | `name`, `businessFlows`, `frameworkFlows` |
| `flows` | The workflows | see below |
| `logging` | What is written to the log | `fields` (custom log fields), `excluded` (name patterns kept out), `readBy`, `keepDays` |

- **Origin:** any entry of any section may carry a `trace`, not only steps. An entry whose only trace is a document is not in the bot yet. `process.source` is left out when there was no package.
- **Types:** `text`, `number`, `boolean`, `date`, `list`, `table`, `row`, `dictionary`, `object`. `sourceType` keeps the source's own type where it matters.
- **`base` of a path:** `workingDirectory`, `project` (the folder of the package) or `absolute`.
- **`location` of a file:** `pc` (the machine the bot runs on), `share` (a network folder) or `library` (a document library or cloud drive). `table` is the name of a named table in the workbook; without it the data is a plain range.
- **Columns and keys:** a file or a table variable may list its `columns`, a dictionary its `keys`; each is a name, or an object with `name` and any of `type`, `format`, `note`, `sensitive`.
- **`defaults`:** `for` is a group (`ui`), an action (`web.open`) or a step kind (`retry`). Only those that concern a step kind or action the bot uses and that change what it does: timeouts, delays, retries, input method, continue on error. The names in `values` are those of a step where V has one (`timeoutMs`, `continueOnError`), otherwise the source's own.
- **`features`** are free words for a reader; an exporter does not depend on them.
- **File roles:** `input`, `output`, `state` (memory of past runs), `shipped`; a file may have several. `path` may hold a pattern such as `Data/Onboarded/{id}_{name}`.
- **`sensitive: true`** marks an argument, a variable, a file column, a dictionary key, a rule or a step argument whose value must not be shown or logged, including a value the bot makes itself, such as a temporary password. Personal data that the bot shows or logs as a part of its work is not `sensitive`; a document that forbids it is a difference to ask about.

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
| `found` | One entry per place that says something: `source` (an id of `sources`), `where` and `says`. For a gap, where it was looked for |
| `proposed` | For something only a document mentions: the step it would add, with all fields of a step, and its place: `after` (the step it would follow) or `around` (the steps it would enclose) |
| `options` | The possible answers to offer, in plain words, without "don't know" |
| `dependsOn` | Ids of questions to settle first. When only one answer, or any one of several questions, makes it necessary, the question says so |
| `status` | `open`, `answered` or `dropped` (another source or answer settled it), then with a `reason` |
| `asked` | Roles already asked without a result |
| `confirmedBy` | The role that confirmed the answer, never a person's name |

**While a question is open**, V holds what the package does; that is not a decision that the package is right. A step only a document mentions stays in `proposed` and out of the flow. Without a package, the step is written without the missing value.

**When questions are asked.** Questions about what the bot does or should do are asked while V is made, and the answers are kept in V, so every later export uses them without asking again. Before it builds anything, an exporter asks the questions that are still `open` and marked `blocks`, and writes the answers back into V. Beyond that it asks only what its own target needs, such as the group number of a credential in the target tool; those answers do not belong in V.

**When an answer changes the bot**, the step keeps what the source bot does today and gains `agreed`: the `questions` that settled it and what the new bot does instead, written with the same fields as a step. A step to add is `{ "kind": ..., "agreed": { "questions": ["q2"], "add": true } }` in its place in the flow; a step to leave out has `"agreed": { "questions": ["q3"], "remove": true }`. `agreed` also stands on an `elseIf`, a case, a branch, a catch, a node, a state or a transition. Where new steps enclose existing ones, the step that holds them, or the flow itself when they stand at its top level, gets `agreed` with its whole new `steps`; the enclosed steps keep their ids. Any entry outside the flows, such as a setting, a rule or a trigger, takes `agreed` in the same way, with the fields that change.

With documents only there is no bot to differ from: an answer goes straight into the step or entry, with `{ "question": "q5" }` in its `trace`, and there is no `agreed`.

An exporter builds what was agreed, and does not report an agreed change as an error when it compares the two bots.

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

A flow has an `id` and, where it has them, `entry` (true for the flow the bot starts with), `type` (`sequence`, `flowchart`, `stateMachine`, `code`), `inputs`, `outputs`, `variables`, `trace`, `note` and its content in `steps`. A flowchart or state machine is recorded as it is, with `nodes` or `states` and their `transitions`; the importer does not flatten it. One that stands inside another flow becomes a flow of its own, reached by a `call`. Its decision nodes, states and transitions are numbered like activities and have a `trace`.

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
| `manual` | Work a person does between two steps of the bot, such as an approval | `by` (role), `options` (the possible answers), `timeoutMs`, `onTimeout` (what happens when nobody answers) |
| `throw` | Raise an error | `errorKind` (`business`, `system`), `message` |
| `code` | Source-language code run as a step | `language`, `text` |
| `opaque` | A step that could not be expressed | `sourceText`, `reason` |

A step may also carry a block named after the source tool (`uipath`), `id`, `intent`, `trace`, `note` (the developer's annotation), `continueOnError`, `timeoutMs`, `delayBeforeMs` and `delayAfterMs`. A value is written on a step only when the source sets it there; project-wide values are in `defaults`.

Shapes of the parts with several branches:

| Part | Shape |
|---|---|
| `cases` | A list with `value`, `intent`, `steps`, `trace` |
| `branches` | A list of step lists, or of objects with `intent`, `condition`, `steps`, `trace` |
| `nodes` | A list of steps, each with an `id` and its `transitions` |
| `states` | A list with `id`, `name`, `intent`, `initial`, `final`, `entry` and `exit` (step lists), `transitions`, `trace` |
| `transitions` | A list with `to`, `trigger` (the steps that wait for the event, if any), `condition`, `intent`, `steps`, `trace`; `from` as well when the list stands on the flow |

Names are compared without regard to letter case when the source language does so, as Visual Basic does.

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

A rule known only in words is `{ "intent": "The invoice is large" }`, with an `unclear` question when it does not say exactly what counts. "A laptop was requested" is exact and needs none. A condition that does not fit the neutral form is an `expr`. Where it fits, the source's own text may be kept next to it as `sourceText`.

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
| any | `file`, `app`, `connection`, `credential`: the id of an entry in that section, not a value. `path`: the path as the source gives it |
| `excel.readRange`, `excel.writeRange`, `excel.appendRange` | `file`, `path`, `sheet`, `range`, `headers`; `table` when writing |
| `excel.readCell`, `excel.writeCell` | `file`, `path`, `sheet`, `cell`; `value` when writing |
| `table.addRow` | `table`, `values` |
| `table.copyStructure`, `table.filter` | `table`; `condition` for a filter |
| `var.set` | `value` |
| `run.log`, `run.delay` | `message`, `level`; `ms` |
| `email.send` | `connection`, `to`, `cc`, `bcc`, `subject`, `body`, `html`, `attachments`, `saveAsDraft` |
| `file.*`, `folder.*` | `file`, `path`; `to` for copy and move; `text`, `append`, `encoding` for write; `parents` for a folder whose parent folders are made too |
| `app.open`, `app.close`, `app.kill` | `app`, `path`, `arguments`, `process` |
| `web.open`, `web.navigate` | `app`, `browser`, `url` |
| `ui.type`, `ui.select`, `ui.key`, `ui.check` | `text`, `clear`; `item`; `keys`; `checked` |
| `http.call` | `method`, `url`, `headers`, `body` |
| `command.run` | `command`, `arguments`, `workingDirectory` |
| `text.format` | `value`, `format`, `culture` |
| `email.read` | `connection`, `folder`, `filter`, `unreadOnly`, `max` |
| `email.saveAttachments` | `message`, `folder`, `filter` |
| `web.download` | `url`, `folder`, `path` |
| `ui.waitFor` | `state` (`present`, `gone`, `attribute`), `attribute`, `value` |
| `db.query` | `connection`, `sql`, `values` |
| `queue.add` | `queue`, `values`, `reference`, `priority`, `dueDate`, `deferDate` |
| `queue.next` | `queue` |
| `queue.setStatus` | `item`, `status` (`successful`, `failed`), `errorKind`, `reason` |
| `asset.get`, `credential.get` | `name`; `credential` |
| `sap.logon`, `sap.callTransaction` | `system`, `path`; `transaction` |
| `run.screenshot` | `path` |

An argument not listed here is kept under the source's own name in the block of the source tool.

The list of actions grows as bots and tools are added. An activity with no fitting name but a clear meaning is written with a new name marked `"proposed": true` and named in the import report; one whose meaning is not clear becomes an `opaque` step.

An action has one `result`. When the source fills several variables, the main one is in `result` and all of them are in the block of the source tool, as `outputs`.

`impl.action` is what the source does. When the purpose is different (a click that ticks a checkbox), `intent` says the purpose.

### Targets

| Field | Meaning |
|---|---|
| `app` | Id from `applications` |
| `describe` | The element in plain words: label, role, place on the screen |
| `role`, `label` | The kind of element (`checkbox`, `textbox`, `button`) and its visible label, when known. Left out when the element has none |
| `uipath` | The source's own targeting, as far as the source has one: `selector`, `anchor`, `fuzzySelector`, `image`, `objectRepository`, `inputMethod`, `waitForReady` |
| `attributes` | Identifying attributes of the element in neutral names, such as `id`, `name`, `class`, `css`, when the source or the application shows them |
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

## Validator

`scripts/validate-v.js` needs only Node. Because fields are optional, it reports two levels:

- **Errors:** not valid JSON; `vVersion` or `process.name` missing; a field with the wrong shape; an unknown step kind, operator or `vVersion`; duplicate step ids, or an id used twice in one section; a `call` to a flow that is not in the document; a transition to a node or state that is not in the flow; a question that names an unknown entry or source; an `agreed` that names an unknown question; a fixed value in a credential, or in a variable, argument or typed text marked `sensitive`.
- **Warnings:** a step without `intent` or `trace`; a `ref`, file, application or connection that nothing declares; an action name not in the list; an open question; an answered question without `answer` or `confirmedBy`, or a dropped one without `reason`; a rule, an exception, an observation or a `dependsOn` that names an unknown id; a trace to a source that `sources` does not list; a sensitive value that is logged or stored; an expression that builds a value marked `sensitive`.

## Versioning

- `vVersion` is `major.minor`. A minor version only adds. A major version may change or remove.
- V stays at `0.x` until two exporters have been built and run against it.
