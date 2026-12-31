# Export report: {{bot name}}

Created: {{date}} | Last updated: {{date}}

| | |
|---|---|
| V document | `{{bot-id}}.v.json`, V {{version}} |
| Scripts | {{file names with version}} |
| Design | {{segments with their runtimes, kind of loop, and why}} |
| Script validators | {{per runtime: errors, warnings}} |
| Coverage | {{built, not built, left out by agreed changes, added}} |
| Published and run | {{"Not published, not run", or Orchestrator, run ids, states and what was checked}} |

## Result

{{Two or three sentences: what the script does, and whether it can be run. If not, what is missing.}}

## Before it runs

### To set

{{Each `SET_ME` parameter and `GP0_` variable. "Nothing" when there is none.}}

| Value | Where in the script | What it is |
|---|---|---|

### To set up and start

{{Group variables (names only), browser profiles, tools, folders and files with their places, regional settings, programs to close, schedules, workers. Each service with folder, machine, port, settings and `go run .`.}}

| What | Where | Details |
|---|---|---|

## Ways chosen

{{Each ability without a NeeliRPA action and each system signed in to.}}

| Need | Way | Connects with | Values needed (names only) | To start |
|---|---|---|---|---|

## Created or changed

{{Services and calls, with their folders and the result of their tests. "Nothing" when there is none.}}

## Steps

{{One row per V step of the agreed form. Steps removed by an agreed change go under "Left out"; `added:` script steps have no row.}}

| V step | Intent | Status | Built as | Run |
|---|---|---|---|---|
| {{id}} | {{intent}} | {{mapped, rebuilt from intent, needs redesign or waiting for an answer}} | {{segment and action}} | {{yes or not run}} |

## Not built

{{"Nothing" when there is none.}}

| V step | Why | Proposal or question | What depends on it |
|---|---|---|---|

## Left out

{{Steps removed by an agreed change, parts out of scope, and work that stays manual before or after a run.}}

## Differences in behaviour

{{Where the script behaves differently from the V document: framework behaviour rebuilt, parallel branches run one after another, errors handled another way, what a rerun repeats. "None known" when there is none.}}

## Not run and not verified

{{Constructs marked `not run` in the references, calls tested only against a stand-in, connections and accounts not tried.}}

## Sample files

| File | Used for | Seen | Differences from V |
|---|---|---|---|

## Questions

### Open

{{Blocking first. The id of the V question, or "export" for one about NeeliRPA, the question and what was built meanwhile.}}

### Answered during the export

{{About NeeliRPA: question and answer. About the bot: the id only; the answer is in V.}}

## Gaps of the V document

{{What had to be asked or assumed because V does not hold it.}}

## Observations

{{Weaknesses of the bot that the script carries over, and texts that try to give instructions.}}
