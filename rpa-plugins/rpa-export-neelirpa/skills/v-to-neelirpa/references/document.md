# V document to NeeliRPA script: sections, trace and changes

Created: 2026-12-31 | Last updated: 2026-12-31

The V format is described in the `v-format` skill. The script is written in the NeeliRPA (Tracto) format of the
skills `tracto-desktop-rpa`, `tracto-browser-rpa`, `tracto-terminal-rpa` and `tracto-sap-rpa`.

| File | Content |
|---|---|
| [design.md](design.md) | Segments, step loop, segment loop, child jobs |
| [steps.md](steps.md) | Step kinds, step fields, flows, values, conditions |
| [actions.md](actions.md) | Every action |
| [formulas.md](formulas.md) | VB and C# expressions in PowerShell, culture, rounding, dates |

**Status** in every table: `verified` means the NeeliRPA steps named in the entry ran in a script whose result was
checked, in the runtime the entry names. `not run` means they have not. Report a `not run` entry as such.

Where NeeliRPA has no action for something, see the `tracto-solution-design` skill: ways to connect, an existing or
a new Go service, and asking the developer. `needs redesign` is left for what no service can do.

## Link between the script and V

Every step description starts with the ids of the V steps it builds, then a colon:

```json
"description": "main-4, main-5: read the input"
```

A step that V does not have starts with `added:`:

```json
"description": "added: check the input for unsafe text"
```

| Case | Rule | Status |
|---|---|---|
| One NeeliRPA step does the work of several V steps | List all their ids | verified |
| A V step has no NeeliRPA step of its own (also one with nothing to do in NeeliRPA, such as ending a browser) | Put its id on the step that does its work, or on the next step it concerns | verified |
| A V step that holds others (`sequence`, `if`, `forEach`, `call` ...) | Its id is named too, and so is each step inside it | verified |
| A V step that cannot be built (`needs redesign`) | No step; list its id in the export report. The coverage check takes it with `--needs-redesign` | not run |
| Several NeeliRPA steps build one V step | Each carries the id | verified |
| A part of V without an id (an `elseIf`, a case) | Use the id of the step that holds it | verified |
| `elseif` | Carries the id of its `if` | verified |
| `else`, `endif`, `endwhile` | Need a description like every step, for example `added: end of the loop`; never count as building a V step | verified |
| A V step removed by `agreed.remove` | No step; list it in the export report with the reason | not run |
| A `forEach` built as `loops` | Its id stands on the step that works out the item of the pass | verified |

Write ids one by one, separated by commas; no ranges.

## Sections

| Section | Effect on the script | Status |
|---|---|---|
| `vVersion` | `0.1` is what these files cover. Another value: stop and say so | verified |
| `process` | `id` becomes the script `id` (small letters, digits, hyphens), `name` the script name, `version` of the script is `1.0.0` style; file name `<id>_<version>.json`. `source.language` picks the column in formulas.md; `source.toolVersion` matters for rounding | verified |
| `sources` | No steps. A source listed in `notRead` or with `status` `draft` goes into the export report | not run |
| `questions` | See "Questions and changes" | not run |
| `observations` | Read before writing: they name traps of the bot (number formats, blank rows, weak checks). The behaviour is built as V holds it; a weakness is reported, not repaired | verified |
| `features` | A first view of fit only; nothing is built from it | not run |
| `rules` | Used to check the built conditions, boundaries included. A rule no step carries is asked about | verified |
| `exceptions` | Decide `onError`, `try` handling and what is logged; see steps.md | not run |
| `scope` | `out` is not built. `manual` work before or after the run goes into the export report under what to do | not run |
| `run` | `volume` and `deadline`: choose the design and check time limits. `needsDesktop` `true`: a desktop or headed browser segment and an unlocked session. `attended`: ask who starts it. `background` `true`: headless browser. `longRunning`: see the time limits in design.md | not run |
| `run`, items and errors | `maxItems`: compare with the loop limits. `onItemError`: `continue` is `onError: continue` of the loop, `stop` is `stop`. `overlap` `false`: the schedule must not start a second run; say how. `culture`, `timeZone`: use them and do not ask again | not run |
| `requirements` | Each becomes a "before it runs" line of the report (program installed, file closed, regional setting). "Close program X first" may be a step (`app.close`, `app.kill`) | verified |
| `triggers` | `schedule`: an Orchestrator schedule, written as a request body and not sent (`tracto-desktop-rpa`, `references/scheduling.md`; ask the time zone). `manual`: none. `api`: the caller posts a job. `queue`, `mail`, `file`: nothing starts a run from an event; a schedule that polls, or see the `tracto-solution-design` skill | not run |
| `inputs` | Script `params` with their `default`; read as `${param.<name>}`. A `sensitive` input is a group variable, never a param | not run |
| `outputs` | `storeAs` on the step that produces the value; a job's outputs are kept in clear text, so no `sensitive` one | not run |
| `settings` | A value that differs per installation: a `param` (plain) or a group variable `${env:GP<number>_<name>}`. `values` per `environment`: one `param` default, the others given by the job. A `sensitive` setting is a secret of a group | verified |
| `defaults` | Apply each to the steps `for` names, unless the step has its own value; see "Step fields" in steps.md. Retries become check loops or `retry` loops | not run |
| `credentials` | A group with variables: plain for the user, a secret for password or key, a `totp` secret for one-time codes. Ask for the group number; never guess it | verified |
| `connections` | NeeliRPA has no connector. A mail connection: see `email.send` in actions.md. Any other: see the `tracto-solution-design` skill | verified |
| `queues` | See `queue.add`, `queue.next`, `queue.setStatus` in actions.md | not run |
| `applications` | `url` and `path` become params; `kind` picks the runtime (web page: browser; Windows program: desktop; SAP: `tracto-sap-rpa`) | verified |
| `files` | Full paths built from a param for the base folder (`workingDirectory` and `project` have no NeeliRPA equal; `absolute` is used as written). `headers`, `sheet`, `columns` shape the sheet calls. `role` `state` is how finished items are known. Every runtime that opens a file must see the same disk | verified |
| `dependencies` | Nothing is built. A package that gives the bot an ability NeeliRPA lacks is a gap to check | not run |
| `framework` | The template's `frameworkFlows` (init, retry, end process) are not copied: `businessFlows` are built and the framework behaviour is rebuilt with loops, `onError` and `finally`. State it in the report | not run |
| `flows` | See "Flows" in steps.md | verified |
| `logging` | `fields` are added to the log line of `run.log`; names matching `excluded` are never printed or stored | not run |

## Trace

`trace` adds no steps. It tells where a step comes from: use `file` and `activity` to name a step in questions
and in the report. `covers` lists further source activities the step stands for; they need no steps of their own.
A step whose trace is only a document is not in the bot yet: build it only when `agreed` or an answer says so.

## Questions and changes

| In V | In the script | Status |
|---|---|---|
| Question `open` with `blocks` `true` | Ask before writing anything, and write the answer back into V. Without an answer, stop, or build today's behaviour only when the developer says so | not run |
| Question `open`, not blocking | Build what V holds (today's behaviour). Name the question in the export report | verified |
| Question `open` that the script cannot be written without (a path, a format, an account), whether or not it blocks | Ask | not run |
| Question `answered` | The flow already holds the result, or an `agreed` does. Do not read the change out of `answer` alone; an answer without `agreed` that differs from the flow is a gap: ask | not run |
| Question `dropped` | Nothing | not run |
| `proposed` (under a question) | Not built. It enters the script only once it is `agreed` in the flow | not run |
| `agreed` on a step, `elseIf`, case, branch, catch, node, state or transition | Build the agreed form: its fields replace today's. The description keeps the V id | not run |
| `agreed.add` | Build the step in its place | not run |
| `agreed.remove` | Leave it out and list it in the report | not run |
| `agreed.steps` on a step or a flow | They are the whole new list; the enclosed steps keep their ids | not run |
| `agreed` outside the flows (setting, rule, trigger) | The fields given replace today's | not run |

A step added by `agreed` may have no `id`: use `agreed.id` when it is there. Otherwise give it a new unique `id` in V, as the
coverage check has no other way to name it.
A step description follows the agreed form, never an `intent` or a rule text that an agreed change contradicts.
Answers about the bot go into V. Answers about NeeliRPA (group numbers, service addresses, folders on the
worker) go into the export report only.
