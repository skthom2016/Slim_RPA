# V design: one common description of a bot, for converting between RPA tools

Created: 2026-12-30 | Last updated: 2026-12-31

Status: version 0.1 of the format, used by the sample documents in `tracto/demo/uipath-to-v/`. "Proven and not proven" in the specification says which parts a real bot has used.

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

## The format

The format is defined in one place, inside the core plugin:

| What | Where |
|---|---|
| The specification: rules, sections, questions, trace, steps, values, conditions, actions, versioning | `rpa-plugins/rpa-v-core/skills/v-format/references/v-format.md` |
| The same structure for machines | `rpa-plugins/rpa-v-core/skills/v-format/schema/v.schema.json` |
| Validator and readable summary | `rpa-plugins/rpa-v-core/skills/v-format/scripts/` |
| Which UiPath activity becomes what | `rpa-plugins/rpa-import-uipath/skills/uipath-to-v/references/activities.md` |

Only `vVersion` and `process.name` are required. Every step has an `intent` and a `trace`, nothing is
dropped silently, and credentials are references only.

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
| `rpa-export-neelirpa` | Skill to write a Tracto script from V; relies on the Tracto skills | 1 |
| `rpa-export-power-automate` | Skill to write a Power Automate flow from V | 2 |
| `rpa-import-power-automate` | Skill to read a Power Automate flow and write V | 2 |

V is defined only in `rpa-v-core`.

- Every other plugin names `rpa-v-core` in the `dependencies` of its `plugin.json`, so Claude Code installs it as well.
- A plugin cannot reach into the folder of another plugin. An importer or exporter therefore loads the `v-format` skill, which gives the path of the format, the validator and the summary script; it holds no copy of them.
- `${CLAUDE_PLUGIN_ROOT}` is documented as replaced in `SKILL.md` only, so commands with a path stand there and not in reference files.

## Build order

1. **Study UiPath** (`uipath-study.md`), then confirm it on two or three real exported packages.
2. **Write the V documents for those bots by hand.** Adjust V until they fit.
3. **`rpa-v-core`**: schema, validator, the hand-written examples.
4. **`rpa-import-uipath`**, checked against the hand-written examples.
5. **`rpa-export-neelirpa`**, run end to end on those bots.
6. **Study Power Automate**, extend V, then build its exporter and importer.

## Open points

- How results are compared when a bot's effect is inside an application (a posted SAP document) and not a file.
- Whether one V document may hold several processes of one package, or always one.
- How the Orchestrator items that are not in the package (assets, queues, triggers) are collected from the bot's owner.
