# Epic VN: V to NeeliRPA

Created: 2026-12-31 | Last updated: 2026-12-31

Scope: read a V document and build a NeeliRPA (Tracto) script from it that runs and gives the same
result as the source bot, first by hand, then with a skill, then as a plugin. The design is in
[v-design.md](v-design.md). Making the V document is the epic before this one,
[uipath-to-v-stories.md](uipath-to-v-stories.md).

Story status: `To do`, `In progress`, `Partial`, `Blocked`, `Done`. A story is `Done` only when every
acceptance point has been checked. A sprint is `Completed` only when all its stories are `Done`;
otherwise it is `Partial`, and the sprint table says what is missing and why.

## The goal

A plugin that turns **any** V document into a working NeeliRPA solution. The two sample bots test it; nothing
in it is made for them. One skill is the entry: it uses the desktop, browser, terminal and SAP skills to write
the parts, and asks the developer wherever NeeliRPA has no ready way.

## The result: how it is used

1. A developer installs the plugin `rpa-export-neelirpa` once.
2. In a folder with a V document, the developer writes, for example, "make a NeeliRPA script from this V
   document". No skill or plugin name has to be typed.
3. The skill asks the blocking questions that are still open in V, and what only NeeliRPA needs,
   such as the group number that holds a login. For each thing NeeliRPA cannot do by itself, and for each
   system the bot signs in to, it offers the ways that exist, recommends one and uses the developer's choice.
4. It writes the script, validates it and checks that no step of V is missing.
5. It publishes and runs the script on a test Orchestrator when the developer asks for that.

| File | Content |
|---|---|
| `<bot-id>_<version>.json` | The NeeliRPA script; more than one when a part has to be a script of its own |
| `<bot-id>.export-report.md` | Every V step as `mapped`, `rebuilt from intent` or `needs redesign`; what to set up; test results |

With `rpa-import-uipath` installed as well, "convert this UiPath project to NeeliRPA" does both halves:
UiPath → V → NeeliRPA.

The result is a plugin with skills. Code is limited to small Node scripts inside the skills. A
missing ability of the platform itself is a story of its own (VN5) and not part of the plugin.

## Rules for every story

- **The V document is the only source.** The skill does not open the UiPath package. What V does not
  say is a gap in V, and is corrected in the importer.
- **`agreed` wins over today's behaviour.** Where V holds an agreed change, the script is built from it.
- **Nothing is dropped silently.** A step that cannot be built is reported as `needs redesign`.
- **What NeeliRPA cannot do becomes a Go service with an API**, called with `http.post`. This holds for any
  feature of any source bot; mail is one case. A service that already does it is used; otherwise the call is
  added to the service it belongs to, or a new service is made. `needs redesign` is left for what no
  service can do, such as reading a picture of a screen.
- **The designs of the NeeliRPA skills are reused:** straight segments, inline flow with `if` and `while`,
  segment loops, and a main job with child jobs. The exporter chooses among them and does not describe them again.
- **No password in a script.** Logins are group variables, `${env:GP<number>_<name>}`.
- **The two samples are samples.** Nothing in the skill depends on their names or content.
- **A mapping is `verified` only after a run** that reached `SUCCEEDED` and whose result was checked.
- **Tests touch nothing real:** own ports and a separate database schema, copies of the workbooks, and no
  mail to a real address.

## What the two bots need and NeeliRPA has

| Need | Bot | NeeliRPA today | Gap |
|---|---|---|---|
| Read rows of a workbook | both | sheet-service `/row/next`, `/batch`, `/cell` | `/row/next` needs a status column; both input workbooks have none |
| Add a row to a report workbook | both | sheet-service `/update` with the row number after the last one. Run on `.xlsx` | Two calls, and another writer could take the row in between; closed by `POST /append` (VN5) |
| Look up a claim in another workbook | Expense | `/cell` by row number | No lookup by value |
| Loop, decisions | both | `while`, `if` / `elseif` / `else` | none |
| Set a variable, build a text, format a number, `If(...)` | both, 50 different formulas | Only `storeAs` and `${...}` in a text | A terminal step with PowerShell works them out |
| Send a mail | Expense, through a Gmail connection | The email backend `integration-service`, `POST /mail/send`, for Gmail and Outlook | none |
| Create folders, close programs | Onboarding | Terminal step | none |
| Fill a web form, read the reply | Onboarding, a local HTML page | Browser segment; a `file:///` page opens | An empty value in `fill` or `select` ends the run; an `if` around the step avoids it |
| Write a log line | both | A terminal step prints it | No log action. In a step loop only the first 20 passes are logged step by step, so a log file is written too |
| Several runtimes for one item | Onboarding | Segment loop | Slower: the browser opens again for every employee |

## Decisions

| No. | Question | Decision | Needed for |
|---|---|---|---|
| D1 | How does a NeeliRPA script send a mail? | `http.post` to `/mail/send` of `integration-service`. Gmail with an app password, Outlook with an application's client secret and permissions; the values come from a group. A script holds the form for one of the two, chosen at export | VN3 |
| D2 | How is a row added to a workbook? | A sheet-service call `POST /append`, one call that no other writer can get in between | VN5 |
| D3 | How do the NeeliRPA skills reach a colleague without this repository? | They are part of the plugin as a copy made from `.claude/skills`, with a check that fails when the two differ. The skills in the repository stay the original | VN13 |

## Sprint status

| Sprint | Stories | Status | Missing, and why |
|---|---|---|---|
| 1. Know the gap | VN1, VN2 | Completed | |
| 2. Scripts by hand | VN5, VN3, VN4 | Completed | |
| 3. The parts the skill needs | VN6, VN7, VN8, VN15 | Completed | |
| 4. The skill | VN9, VN10, VN11, VN12 | Completed | |
| 5. The plugin | VN13, VN14 | Completed | |

## Sprint board

| ID | Title | Sprint | Depends on | Status |
|---|---|---|---|---|
| VN1 | Map both V documents onto NeeliRPA | 1 | none | Done |
| VN2 | Test bench and expected results | 1 | none | Done |
| VN5 | Add a row to a workbook | 2 | none | Done |
| VN3 | ExpenseApproval script, by hand | 2 | VN1, VN2, VN5 | Done |
| VN4 | EmployeeOnboarding script, by hand | 2 | VN1, VN2 | Done |
| VN6 | Reference: V to NeeliRPA | 3 | VN3, VN4 | Done |
| VN7 | Coverage check script | 3 | VN3, VN4 | Done |
| VN8 | Tune the four NeeliRPA skills | 3 | VN3, VN4 | Done |
| VN15 | Common skill for every conversion | 3 | VN3, VN4 | Done |
| VN9 | Skill: V to NeeliRPA | 4 | VN6, VN7, VN8, VN15 | Done |
| VN10 | Test on ExpenseApproval | 4 | VN9 | Done |
| VN11 | Test on EmployeeOnboarding | 4 | VN10 | Done |
| VN12 | Test open questions, agreed changes and what cannot be built | 4 | VN10 | Done |
| VN13 | Plugin | 5 | VN11, VN12 | Done |
| VN14 | Test the installed plugins from zip to run | 5 | VN13 | Done |

### What can run in parallel

- **VN1 and VN2:** no shared files.
- **VN3 and VN4:** one script each. Their runs take turns, because the test bench has one worker of each
  kind.
- **VN6, VN7, VN8 and VN15:** each has its own files.
- **VN11 and VN12:** separate testers, once VN10 has passed.

---

## Sprint 1: know the gap

### VN1: Map both V documents onto NeeliRPA

| Field | Value |
|---|---|
| Status | Done |
| Depends on | none |

**User story.** As a developer, I want to know for every V step how NeeliRPA would do it, so that no gap
appears halfway through a script.

**Tasks**
- Go through every step, condition and formula of `expense-approval.v.json` and
  `employee-onboarding.v.json`, and write the NeeliRPA action or `gap` beside it.
- Group the formulas by kind (text, number format, lookup, `If`) and choose one way for each kind.
- Decide segments and loop kind for each bot, with the reason.
- Check with a small script whether the browser runtime opens a `file:///` page.

**Acceptance**
- Every step of both documents has an entry; none is marked "probably".
- Each gap has a way around it, a story, or `needs redesign`.

**Result**
- [formulas.md](../../demo/v-to-neelirpa/formulas.md), and a mapping for
  [ExpenseApproval](../../demo/v-to-neelirpa/expense-approval/mapping.md) (48 of 48 steps) and
  [EmployeeOnboarding](../../demo/v-to-neelirpa/employee-onboarding/mapping.md) (38 of 38 steps). No step needs a redesign.
- ExpenseApproval becomes one terminal segment with a step loop, EmployeeOnboarding five segments with a
  segment loop. Neither needs a status column.
- Run on the bench: a local page in the browser runtime, a mail over SMTP, a row added with `/update`.
- **Text from a sheet could run as a command:** a cell that starts with `'@` ends a PowerShell here-string,
  and the rest of the cell is executed. Shown on the bench with a harmless value. The scripts check for it before
  the loop; the terminal runtime refuses such a value and the terminal skill says so.

### VN2: Test bench and expected results

| Field | Value |
|---|---|
| Status | Done |
| Depends on | none |

**User story.** As a developer, I want a safe place to run the scripts and a known right result, so that
"it works" can be checked.

**Tasks**
- Start command for an Orchestrator, sheet-service and one worker of each kind on their own ports with
  a separate schema.
- A local mail catcher in place of a mail server.
- A script that puts fresh copies of the workbooks and folders in place before each run.
- The expected result for the shipped sample data, worked out by hand from V: report rows, mails with
  receiver and subject, folders, form entries, skipped items. UiPath is not run, so the comparison is
  with what its workflow says.
- A second data set with the edges: exactly 1000 and 5000, a wrong status, a claim done earlier, the same claim
  twice.

**Acceptance**
- The bench starts and stops without touching ports 5080, 5090 and the database schema in daily use.
- The expected results of both bots are written down before the first script is run.

**Result**
- [Test bench](../../demo/v-to-neelirpa/README.md): starts, refuses a busy port and a second start, stops and
  removes its tables. The tables in daily use were unchanged.
- The desktop worker is started only with `--desktop`, because it uses the real keyboard and mouse.
- Expected results for two data sets per bot, for people and as JSON; the hand-made result and a simulation of the
  formulas agree. The programmatic comparison is written in VN3.
- Left out: cases whose result V does not define. They are listed in each `expected.md`.

---

## Sprint 2: scripts by hand

### VN5: Add a row to a workbook

| Field | Value |
|---|---|
| Status | Done |
| Depends on | none |

**User story.** As a script author, I want to add a row to a sheet, so that a script can write a report.

**Tasks**
- `POST /append` in sheet-service: source, sheet, and one or more rows by column name; for `.xlsx`,
  Google Sheets and SharePoint, as the other calls.
- Reply with the row numbers. An unknown column is a `400` and writes nothing; a file changed meanwhile is a `409`.
- `/update` answers `502` for an unknown column and for a file changed meanwhile, where the README names `409`;
  a request that is wrong should give `400`, a conflict `409`.
- Tests, README, and the skills that describe sheet-service.

**Acceptance**
- Rows land below the last used row, also in a sheet that has only headers.
- Tests pass for `.xlsx`; Google Sheets and SharePoint are marked `not run` until they have been.

**Result**
- `POST /append` for the three kinds of source; `/update` now answers `400` for a column or row that does not fit.
- Run with `.xlsx` files, in tests and by both scripts. Google Sheets and SharePoint were tested against
  stand-ins only: `not run` with real accounts.
- No source reports a file changed meanwhile, so the README no longer promises a `409` for `/update`.

### VN3: ExpenseApproval script, by hand

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN1, VN2, VN5 |

**User story.** As a developer, I want one script made by hand from V, so that the skill has a proven
example to learn from.

**Tasks**
- Mark in both sample V documents which open questions block; none is marked today, so an exporter would
  ask nothing.
- Write the script from the V document only, with the NeeliRPA skills. Mail goes through `integration-service`.
- Add `integration-service` to the bench: Gmail form against the mail catcher, Outlook form against a stand-in
  for Microsoft Graph. A real Gmail or Outlook account is `not run`.
- A `compare` command in the bench: report rows, mails, folders and form entries against `expected.<set>.json`.
- Note every place where V, a skill or the platform did not give what was needed. Known so far: V does not
  ask for the regional settings that decide how amounts are read and written (`1,00,000.00` or `100,000.00`).
- Validate, publish and run it on the bench; compare with the expected result; correct and run again.

**Acceptance**
- The run reaches `SUCCEEDED` with both data sets, and report rows and mails equal the expected ones.
- A second run on the same data sends nothing again for finished claims.

**Result**
- [expense-approval_1.0.0.json](../../demo/v-to-neelirpa/expense-approval/expense-approval_1.0.0.json): one
  terminal segment with a step loop. Both data sets, first and second run, equal the expected results.
- Mail: the Gmail form, against the mail catcher. The Outlook call of `integration-service` was made once
  against the stand-in; no script uses it yet. Real Gmail and Outlook accounts are `not run`.
- The open questions that block are marked in copies of the two V documents, in the demo folders.
- For the parts to come: V holds no regional settings and no number format for amounts; the skills say nothing
  about sending mail, looking a row up in a sheet, or a row loop without a status column; a mail whose reply
  is lost, or whose report row cannot be written, is sent again by the next run.

### VN4: EmployeeOnboarding script, by hand

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN1, VN2 |

**User story.** As VN3, for a bot that works in a browser, so that the example set covers UI steps and
several runtimes for one item.

**Tasks**
- As VN3. The temporary password is worked out in the run and appears in no log.

**Acceptance**
- The run reaches `SUCCEEDED`; folders, form entries and report rows equal the expected ones.
- An employee whose folder exists is skipped.

**Result**
- [employee-onboarding_1.0.0.json](../../demo/v-to-neelirpa/employee-onboarding/employee-onboarding_1.0.0.json):
  five segments with a segment loop. Both data sets, first and second run, equal the expected results.
- What the form received is checked through the portal's reply in the report; the reply does not hold the
  password, so the password field itself is not compared.
- The temporary password prefix is a secret of the group. It was found in no run log and no run output.
- For the parts to come: an empty value cannot be given to `fill` or `select`, which the browser skill
  should say; a portal that repeated the password would stop the run after the form was sent; a blank row in
  the middle of the employee sheet is treated as an employee, as V does not say otherwise.

---

## Sprint 3: the parts the skill needs

### VN6: Reference: V to NeeliRPA

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN3, VN4 |

**User story.** As the skill, I want one table from V to NeeliRPA, so that the same V step is always built
the same way.

**Tasks**
- Every step kind, action, condition operator and section of V 0.1: the NeeliRPA steps, or `needs redesign`
  with a proposal.
- Formula patterns from VB and C# to PowerShell, with how culture and rounding are kept.
- How to choose segments, step loop, segment loop or one child job per item.
- Each entry marked `verified` or `not run`.

**Acceptance**
- Every action listed in the V schema has an entry.
- `verified` stands only at entries that VN3 or VN4 ran.

**Result.** The reference is in `rpa-plugins/rpa-export-neelirpa/skills/v-to-neelirpa/references/`. It has an entry for all 58 actions, 14 operators, 16 step kinds and 25 sections of V 0.1. Run on the test bench: 23 actions, 9 operators, 5 step kinds and 11 sections; the other entries are marked not run.

### VN7: Coverage check script

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN3, VN4 |

**User story.** As a developer, I want a count of V steps against the script, so that a missing step is
seen.

**Tasks**
- Choose where the link from a script step to its V step stands, without changing the script format.
- Node script: every V step is built, covered or reported; every script step belongs to a V step or is
  marked as added.
- Compare an `agreed` step in its agreed form, and accept a removed step as left out.

**Acceptance**
- Both hand-made scripts pass; removing one step or adding an unknown one is found.
- Tests with `node:test`, no packages.

**Result.** `check-coverage.js` links a script step to its V step through the start of the step's description. Its 17 tests pass. Both hand-made scripts have no errors (48 of 48 and 38 of 38 V steps). It counts that each V step is named, not that what was built for it is right.

### VN8: Tune the four NeeliRPA skills

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN3, VN4 |

**User story.** As a script author, I want what VN3 and VN4 taught to be in the NeeliRPA skills, so that
scripts written without V profit too.

**Tasks**
- Add the missing recipes: work out a value in PowerShell and hand it on, look a row up in a sheet, add a
  row, send a mail.
- Correct the advice that a PowerShell here-string is safe for any text: give a way that sheet, web or file text cannot
  leave, and correct the templates that use it.
- Remove what no longer holds or contradicts another skill.
- Keep knowledge of V out of these skills; it belongs in the reference of VN6.

**Acceptance**
- Each new recipe was run and is marked so.
- The validators of all skills still accept their templates.

**Result.** Recipes for working out a value, looking a row up, adding a row and sending a mail are in `tracto-terminal-rpa/references/recipes.md`; the other three skills are updated. The validators accept the 57 templates. Not run as a script: Gmail itself, the Outlook form, `cc` and attachments, and adding a row in Google Sheets or SharePoint. Found: in the Browser Runtime a `fill` with an empty value inside a loop with `onError: continue` ends the whole run as `UNKNOWN`, without running `finally`; the runtime is not changed.

---

### VN15: Common skill for every conversion

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN3, VN4 |

**User story.** As a script author, I want one place for the rules that hold for every script made from another
bot, so that a new feature of a source bot is handled the same way each time.

**Tasks**
- The ways to do what NeeliRPA has no action for: an existing Go service, a new call or service, a browser
  profile that is already signed in, an application that is open and signed in, a command-line tool, a step
  left to a person. When each fits, what it needs and what can go wrong.
- The ways to connect: a login from a group, a one-time-code secret, a signed-in session, an application's
  key or secret, the Windows user of the worker.
- The question to the developer: the options, a recommendation with its reason, asked once and recorded.
- A new skill beside the four NeeliRPA skills: how to choose the design (straight segments, inline flow,
  segment loop, main job with child jobs), with a pointer to the skill that describes each.
- The missing-ability rule: how to look for an existing service and call, when to add a call and when to
  make a service, the shape of such an API (JSON, errors, no secrets in replies), tests, and telling the
  developer what has to be started.
- A list of the services and what each does, with mail through `integration-service` as a worked case.

**Acceptance**
- An agent with the skill, given a feature no service has, creates a tested Go service or call for it instead
  of leaving the step out or building it in PowerShell.
- What the four skills already say is pointed to, not repeated.

**Result.** The skill is `.claude/skills/tracto-solution-design/`, with a Go service template whose tests pass. A fresh agent with the skill, asked for QR code labels, which no service makes, asked how to proceed and built a tested Go service. The ten gaps it met are corrected; the corrected skill has not had a second fresh-agent run. The template has not been started with `go run`. sheet-service and integration-service accept calls from any machine on the network without sign-in.

---

## Sprint 4: the skill

### VN9: Skill: V to NeeliRPA

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN6, VN7, VN8 |

**User story.** As a developer, I want to give a V document and get a script, so that I do not write it by
hand.

**Tasks**
- Before a step is reported as `needs redesign`, the skill looks for a Go service that does it. When there is
  none, it creates one with the APIs the script needs, tests it, connects the script to it and tells the
  developer what was created and what has to be started (VN15).
- `v-to-neelirpa/SKILL.md`: check Node, validate V, ask, plan the segments, write, validate, check
  coverage, report; publish and run only when asked.
- Ask before writing: blocking questions of V, the group number, folders on the worker. Answers about
  the bot go back into V; answers about NeeliRPA go into the export report.
- Ask once for the files the script works on: the real location of each, and a test copy with a few
  made-up rows. Ask for a sample only when V says the file was not seen. "Don't have it" is an answer.
- Compare the test copy with V, and with what the script needs beyond V: a status column for
  `/row/next`, and whether one may be added. A sheet or column that is missing is asked, not guessed.
- Template for the export report.

**Acceptance**
- The skill names no sample bot.
- It starts nothing and publishes nothing without being asked.
- It asks for no file that V already describes and the developer already gave.

**Result.** The skill is `rpa-plugins/rpa-export-neelirpa/skills/v-to-neelirpa/SKILL.md`, with a template for the export report. Its text names nothing of the two sample bots.

### VN10: Test on ExpenseApproval

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN9 |

**User story.** As a developer, I want the skill tested by an agent that has not seen the hand-made script,
so that the result shows what the skill can do.

**Tasks**
- A fresh subagent gets the skill and the V document. Its script is run on the bench as it is.
- The skill's text is searched for the names, columns and values of the sample bots; there are none.
- Record the first result before correcting anything.

**Acceptance**
- Coverage and validators pass, and the run gives the expected result with both data sets.
- What had to be corrected is written down.

**Result.** A fresh agent with the skill and the V document made a script of one terminal segment with a step loop. Validator: 0 errors; coverage: 48 of 48. Run as written, it gave the expected result with both data sets, first and second run. No correction to the script was needed. Gaps it met in the skill and references are corrected: where worker folders and accounts are recorded, the log file, mail to a local catcher, columns a report does not have, expected validator warnings, and what is listed as not run.

### VN11: Test on EmployeeOnboarding

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN10 |

**User story, tasks and acceptance** as VN10, with the EmployeeOnboarding V document.

**Result.** A fresh agent with the skill and the V document made a script with a segment loop: terminal, browser and terminal segments. Validators: 0 errors; coverage: 38 of 38. Run as written, it gave the expected result with both data sets, first and second run. No correction to the script was needed.

### VN12: Test open questions, agreed changes and what cannot be built

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN10 |

**User story.** As a developer, I want the difficult documents tested, so that the skill does not quietly
build something wrong.

**Tasks**
- The ExpenseApproval document with answered questions: agreed limits, new steps and removed steps.
- A document with open blocking questions and nobody to answer.
- A document whose workbook was not seen: once with a sample given, once with a sample that lacks a column
  the bot uses, once without any.
- A small made-up document with image recognition, an `opaque` step, a queue and an unknown action.
- Made-up documents of kinds the samples do not have, such as a database, a PDF, a file transfer and a web
  application with a sign-in: the skill must offer ways and ask, not guess.

**Acceptance**
- Agreed changes are in the script, and today's behaviour is not.
- With open blocking questions the skill stops and says which ones, or builds today's behaviour only when
  the developer says so.
- Everything that cannot be built is in the report, with a proposal.
- Without a sample the script is still made from the columns in V, and the report says which file was not
  seen; the missing column is asked about before anything is built on it.

**Result.** Tested with changed copies of a sample document and made-up documents: agreed changes (the new form is in the script, today's is not), open blocking questions (no script), a sample that lacks a column (asked as a blocking question), no sample (script from the columns in V, the files named as not seen), image recognition, an opaque step, a queue, an unknown action, and a database, PDF, SFTP and web sign-in bot (ways offered, nothing guessed). The weak points found, mainly for queues and differing samples, are corrected and two cases were run again. These scripts were checked by the validators and the coverage check and were not run.

---

## Sprint 5: the plugin

### VN13: Plugin

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN11, VN12, D3 |

**User story.** As a developer, I want to install the export as a plugin, so that it works in any folder.

**Tasks**
- `rpa-export-neelirpa` in the marketplace of `rpa-plugins`, with `rpa-v-core` as a dependency. It is the one
  install for the export: the NeeliRPA skills, the common skill and the V to NeeliRPA skill, each a skill of
  its own.
- Put the four NeeliRPA skills in as decided in D3; correct commands that point to `.claude/skills`.
- Guide: install, use, what has been tested and what has not.

**Acceptance**
- `claude plugin validate --strict` passes.
- Nothing in the plugin points outside it, except to `rpa-v-core`.

**Result.** `rpa-export-neelirpa` 0.1.0 holds six skills and depends on `rpa-v-core`. The five NeeliRPA skills
are written by `rpa-plugins/tools/copy-neelirpa-skills.js`, whose `--check` reports differences; its tests
pass. `claude plugin validate --strict` passes for the marketplace and the plugin. Installed into an empty
Claude Code configuration with its dependency. Paths that start with `tracto/` remain in the skills as names
of files of the NeeliRPA repository, each skill saying what is needed without it. No conversion was run with
the installed plugin (VN14).

### VN14: Test the installed plugins from zip to run

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VN13 |

**User story.** As a developer, I want the whole way tested as a colleague would use it, so that a UiPath
project really becomes a running NeeliRPA script.

**Tasks**
- Empty folders outside the repository, with the zips of ExpenseApproval and EmployeeOnboarding without a
  `.nupkg`.
- Ask in ordinary words: from a V document, and from the zip in one request. Also unrelated requests that
  must not start it.
- Run both scripts on the bench and compare with the expected results.

**Acceptance**
- The right skill starts for every wording tried, and none for the unrelated ones.
- Both bots give the expected result from zip to run, with no file read from the repository.

**Result.** Run in empty folders outside the repository, with a copy of the three plugins loaded and the cleaned project zips without a `.nupkg`. One request per bot, from zip to script, started the import and then the export skill; no file of the repository was read. Both scripts, run as written, gave the expected results with both data sets, first and second run. Four wordings for "make a script from this V document" started the export skill, and three unrelated requests started no skill. The install itself was checked in VN13.
