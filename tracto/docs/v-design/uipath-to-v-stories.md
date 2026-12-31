# Epic UV: UiPath to V

Created: 2026-12-31 | Last updated: 2026-12-31

Scope: read a UiPath package (`.nupkg`), documents about the bot such as a PDD, or both, and write a
V document from them, first by hand, then with a skill, then as a plugin. The design is in [v-design.md](v-design.md) and the UiPath study in
[uipath-study.md](uipath-study.md). Building a NeeliRPA (Tracto) script from a V document is a separate epic,
[v-to-neelirpa-stories.md](v-to-neelirpa-stories.md).

Story status: `To do`, `In progress`, `Partial`, `Blocked`, `Done`. A story is `Done` only when every
acceptance point has been checked. A sprint is `Completed` only when all its stories are `Done`;
otherwise it is `Partial`, and the sprint table says what is missing and why.

## The result: how it is used

1. A developer installs the plugin once.
2. In any folder, the developer gives Claude a `.nupkg` and writes, for example, "convert this to a
   V document".
3. Claude picks the plugin's skill by itself. No command or skill name has to be typed.
4. The skill reads the package, writes the V document, validates it and checks that no activity is
   missing.
5. The developer receives three files: `<bot-id>.v.json`, the readable `<bot-id>.v.md`, and the
   import report.

The result is a plugin with skills. There is no service, no application and nothing to start. The only
code is two small Node scripts inside the skill, which Claude runs itself: one lists everything in a
package, so that no activity is missed, and one checks the finished V document.

The **skill** is the know-how: the instructions, the activity reference and the scripts. The
**plugin** is the installable package that carries the skill to any computer and any folder.

The input can be any of these:

| Input | Result |
|---|---|
| Package only | V from the package |
| Package and documents | V from both; every difference between them is asked and confirmed |
| Documents only | V from the documents; what they do not say is asked |

Documents are PDDs, SDDs, user guides, notes and screenshots, as Word, PDF, Excel, PowerPoint, text or
image files. Questions go to the developer, who answers or gets the answer from the customer. A
question without an answer stays open in the V document and in the report.

A project folder or a zip of one is accepted too. The package is the main input because it is what a
client can export from Orchestrator.

## Source bots

| | ExpenseApproval | EmployeeOnboarding |
|---|---|---|
| Used | First: the skill is built with it | Second: the skill is tested with it |
| Does | Reads expense claims from Excel, routes each by amount, sends mails, writes a report | Reads employees from Excel, creates folders, fills a web form in Edge, writes a report |
| Workflows | `Main`, `SendMail`, `AppendReport` | `Main`, `OnboardEmployee`, `AppendChecklist` |
| Named activities | 63 | 44 |
| Brings to V | Nested decisions, loop, table lookups, expressions, sub-flows, a mail connection | Browser actions with selectors, folders, closing a process, a sub-flow returning a value, a generated password |
| Activity packages | Excel, GSuite, System | Excel, UIAutomation, System |
| Input package | `ExpenseApproval.1.0.10.nupkg` | `EmployeeOnboarding.1.0.3.nupkg` |

The workflows in these two packages are identical to those in the project folders. The packages
EmployeeOnboarding 1.0.4 to 1.0.6 hold different workflows and carry an inner `project.json` of
version 1.0.2, so they come from another copy of the project and are not used.

### Samples, not the limit

The two packages are samples. Real packages will differ in Studio version, size, activities and
structure, so nothing in V, the scripts or the skill may depend on what these two happen to contain:

- The reader walks any workflow file and lists every activity, known or not.
- An activity missing from the reference is still converted: by its name, properties and annotation
  where the meaning is clear, otherwise as an `opaque` step with its source text.
- The import report says how much of the bot was converted, what was not, and why.
- A new kind of package leads to a new row in the reference or a new optional part of V, not to a
  change for one client's bot.

Neither sample uses the REFramework, queues, Orchestrator assets, Try Catch, a flowchart, a state
machine, desktop application selectors or SAP. Those parts of V stay unproven until a bot that
uses them is available.

## File type of a V document

JSON, named `<bot-id>.v.json`. Steps nest inside decisions and loops, a validator can check the
structure, and an exporter reads it without guessing. A readable summary, `<bot-id>.v.md`, is
generated from the JSON for people to review; it is never edited by hand.

## Sprint status

| Sprint | Stories | Status | Missing, and why |
|---|---|---|---|
| 1. Understand the two bots | UV1 to UV4 | Completed | |
| 2. The V document | UV5, UV6, UV16, UV17, UV18, UV7 | Completed | |
| 3. The parts the skill needs | UV8 to UV10 | Completed | |
| 4. The skill | UV11, UV12, UV19, UV20, UV13 | Completed | |
| 5. The plugin | UV14, UV15 | Completed | |

## Sprint board

| ID | Title | Sprint | Depends on | Status |
|---|---|---|---|---|
| UV1 | Sample projects in place | 1 | none | Done |
| UV2 | Analyse ExpenseApproval | 1 | UV1 | Done |
| UV3 | Analyse EmployeeOnboarding | 1 | UV1 | Done |
| UV4 | Correct the UiPath study from the real projects | 1 | UV2, UV3 | Done |
| UV5 | V document for ExpenseApproval, by hand | 2 | UV2 | Done |
| UV6 | V document for EmployeeOnboarding, by hand | 2 | UV3 | Done |
| UV16 | Study of PDDs and other documents | 2 | none | Done |
| UV17 | Sample documents for both bots | 2 | UV2, UV3, UV16 | Done |
| UV18 | V documents from documents, by hand | 2 | UV6, UV17 | Done |
| UV7 | V specification 0.1 | 2 | UV4, UV18 | Done |
| UV8 | Schema and validator | 3 | UV7 | Done |
| UV9 | Activity reference: UiPath to V | 3 | UV7 | Done |
| UV10 | Project reader script | 3 | UV4 | Done |
| UV11 | Skill: UiPath to V | 4 | UV8, UV9, UV10 | Done |
| UV12 | Test the skill on both bots | 4 | UV11 | Done |
| UV19 | Skill: documents, differences and questions | 4 | UV7, UV8, UV16 | Done |
| UV20 | Test with documents | 4 | UV12, UV19 | Done |
| UV13 | Test packages unlike the samples | 4 | UV12, UV20 | Done |
| UV14 | Plugin | 5 | UV13 | Done |
| UV15 | Test the installed plugin | 5 | UV14 | Done |

### What can run in parallel

The sprints follow each other. Inside them, these are independent and can be given to
separate subagents:

- **UV2 and UV3:** one bot each, no shared files.
- **UV16:** needs nothing from the other stories, so it can run beside sprint 1.
- **UV8, UV9 and UV10:** each writes its own files, once UV7 is done.
- **UV5 and UV6:** both analyses are finished, so the format already takes both bots into account.

---

## Sprint 1: understand the two bots

### UV1: Sample projects in place

| Field | Value |
|---|---|
| Status | Done |
| Depends on | none |

**User story.** As a developer, I want both packages and their contents in one known folder, so
that every later story works from the same input.

**Tasks**
- Take the two input packages out of the zips. Keep the originals outside the repository.
- Extract the `content/` files of each package to `tracto/demo/uipath-to-v/<bot>/source/`, leaving
  out `.publish`, `.project`, compiled files and backup files.
- Check the workbooks, workflows and screenshot for real names, email addresses, connection ids
  and passwords. Replace them with made-up values before anything is committed.
- Build a small `.nupkg` for each bot from the cleaned files, as the test input of later stories.

**Acceptance**
- Both source folders hold every `.xaml`, `project.json`, `entry-points.json` and data file.
- No personal data, connection id or password is left in them.
- Each cleaned `.nupkg` opens and holds the same workflows as its `source/` folder.

### UV2: Analyse ExpenseApproval

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV1 |

**User story.** As a developer, I want a full account of what ExpenseApproval does and uses, so
that its V document can be written without going back to guesswork.

**Tasks**
- List every activity of the three workflows with its properties, expressions and nesting.
- List arguments, variables, types, scopes and defaults.
- List what the bot needs from outside: files, workbook columns, the mail connection.
- Note where the project's own description differs from its workflows. The workflows decide.

**Acceptance**
- `tracto/demo/uipath-to-v/expense-approval/analysis.md` exists.
- The activity count matches the `.xaml` files, including activities without a display name.
- Each expression is given as written, with its meaning in plain words.

### UV3: Analyse EmployeeOnboarding

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV1 |

**User story.** As a developer, I want the same account for EmployeeOnboarding, so that browser
actions and selectors are covered too.

**Tasks**
- The same tasks as UV2, for its three workflows.
- For every browser action, record the selector, input method, timeout and delays.
- Match each selector to the element in `portal/HRPortal.html`.
- Record how the temporary password is made and everywhere it is written.

**Acceptance**
- `tracto/demo/uipath-to-v/employee-onboarding/analysis.md` exists.
- The activity count matches the `.xaml` files.
- Every selector is matched to an element of the page, or listed as not found.

### UV4: Correct the UiPath study from the real projects

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV2, UV3 |

**User story.** As a developer, I want the UiPath study to match real files, so that the skill is
not built on assumptions.

**Tasks**
- Correct `uipath-study.md` where the projects show something different or missing, such as
  `entry-points.json` and `bindings_v2.json`.
- Mark what the projects confirmed, and keep the rest listed as unconfirmed.

**Acceptance**
- Every point in section 12 of the study is confirmed, corrected or still marked open.

---

## Sprint 2: the V document

### UV5: V document for ExpenseApproval, by hand

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV2 |

**User story.** As a developer, I want a complete V document for the first bot, so that the format
is shaped by a real case.

**Tasks**
- Write `expense-approval.v.json` from the analysis.
- Change `v-design.md` wherever the bot does not fit.

**Acceptance**
- Every activity in the source is found in a `trace`, or listed with the reason it was left out.
- Every step has an `intent`.
- The mail connection is recorded by name and purpose only.
- A reader can explain all three approval routes and the skip rule from the V document alone.

### UV6: V document for EmployeeOnboarding, by hand

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV3 |

**User story.** As a developer, I want a V document for a bot with browser steps, so that targets
and selectors are proven as well.

**Tasks**
- Write `employee-onboarding.v.json`.
- Mark values that are sensitive but made by the bot, such as the temporary password.
- Update `expense-approval.v.json` if the format changes.

**Acceptance**
- The acceptance points of UV5 hold for this bot.
- Every browser step has a description of the element and its UiPath selector.
- Both documents follow the same version of the format.

### UV16: Study of PDDs and other documents

| Field | Value |
|---|---|
| Status | Done |
| Depends on | none |

**User story.** As a developer, I want to know what bot documents usually contain and how they go
wrong, so that the skill reads them well.

**Tasks**
- Describe what a PDD, an SDD and the other common documents hold, and where each part goes in V.
- List the typical differences between a document and a bot, and the typical gaps in a document.
- Describe how to ask: order, grouping, wording, and what to do without an answer.

**Acceptance**
- `documents-study.md` exists in this folder.
- Every usual PDD section has a place in V, or is listed as not needed with the reason.

### UV17: Sample documents for both bots

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV2, UV3, UV16 |

**User story.** As a developer, I want documents with known mistakes, so that finding them can be
tested.

**Tasks**
- Write a PDD in Word for ExpenseApproval that differs from the bot in known places and leaves
  known gaps.
- Write a PDD for EmployeeOnboarding that is complete enough to use without the package, with a few
  gaps, and give it as a PDF as well.
- Keep the list of planted differences and gaps, with the right answers, in a separate file that is
  never given to the skill.

**Acceptance**
- Both PDDs read like a real one and hold no real names, addresses or passwords.
- The list covers a different limit, a missing step, an extra step, a different system, an unclear
  rule and a missing exception rule.

### UV18: V documents from documents, by hand

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV6, UV17 |

**User story.** As a developer, I want V documents made with a PDD, so that sources, differences and
questions are proven in the format.

**Tasks**
- ExpenseApproval from the package and the PDD, with its questions, some answered and some open.
- EmployeeOnboarding from the PDD alone.

**Acceptance**
- Every planted difference and gap appears as a question.
- Every step says which source it came from.
- A step known only from a document has an `intent` and no invented selector, path or value.

### UV7: V specification 0.1

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV4, UV18 |

**User story.** As a developer, I want the format written down as the two documents use it, so that
the validator and the skill follow one definition.

**Tasks**
- Update `v-design.md` with the final fields, step kinds and action names of 0.1.
- Mark each part as proven by a bot or not yet proven.

**Acceptance**
- Everything used in the hand-written V documents is in the specification.
- Only `vVersion` and `process.name` are required.

---

## Sprint 3: the parts the skill needs

### UV8: Schema and validator

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV7 |

**User story.** As a developer, I want a V document checked by a program, so that mistakes are found
before an exporter reads it.

**Tasks**
- Write `v.schema.json` and `validate-v.js` (Node only, no packages).
- Report errors and warnings as listed in `v-design.md`.
- Generate the readable summary `<bot-id>.v.md` from a V document.

**Acceptance**
- All hand-written documents pass with no errors, including the one made without a package.
- Open questions are listed as warnings, and a question that names an unknown step or source is an error.
- A test file for each error rule fails with a message naming the step.
- A document with only the two required fields passes.

### UV9: Activity reference: UiPath to V

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV7 |

**User story.** As a developer, I want a table from each UiPath activity to its V action, so that the
same activity is always converted the same way.

**Tasks**
- Cover every activity in the two bots, with its properties and where each one goes in V.
- Add the common activities listed in the study, marked as not yet tried on a real bot.

**Acceptance**
- No activity in the two bots is missing from the table.
- Each row says whether it is proven.

### UV10: Project reader script

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV4 |

**User story.** As a developer, I want a script that lists everything in a UiPath project, so that
completeness is checked by counting and not by reading.

**Tasks**
- Read a `.nupkg`; also a project folder or a zip of one. Older packages stored inside a package
  are ignored.
- Report a package that holds only compiled files and no workflows, instead of guessing.
- Output the settings, arguments, variables and activity tree of every workflow as JSON.
- Compare a V document with that list and report activities that have no `trace`.
- Treat the project as untrusted: read it only, run nothing from it.

**Acceptance**
- The lists for both bots match the analyses of UV2 and UV3.
- Removing one step from a V document is reported.

---

## Sprint 4: the skill

### UV11: Skill: UiPath to V

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV8, UV9, UV10 |

**User story.** As a developer, I want to give Claude a `.nupkg`, ask for a V document and receive
it, so that conversion does not depend on who does it.

**Tasks**
- Write `SKILL.md` with the working order, the rules and the import report.
- Write its description so that Claude picks it when a UiPath package is given or a V document is
  asked for.
- Put the study, the activity reference, the specification, the scripts and an example inside the
  skill folder. The skill points to nothing outside it.
- Use only ExpenseApproval for examples and for trying the skill while it is written. EmployeeOnboarding
  is kept for the test.

**Acceptance**
- From a `.nupkg` it writes the V document, the readable summary and the import report without
  further questions.
- A project folder and a zip work too.
- It states what to do with an unknown activity, a found password, a missing workflow and a package
  without workflows.
- Its templates hold no sensitive data.

### UV12: Test the skill on both bots

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV11 |

**User story.** As a developer, I want the skill tried by an agent that has not seen the hand-written
documents, so that the result shows what the skill can do.

**Tasks**
- Level 1: give a fresh subagent only the skill and the ExpenseApproval `.nupkg`. Correct the skill
  until it passes.
- Level 2: give another fresh subagent the skill and the EmployeeOnboarding `.nupkg`. Write down the
  first result before anything is corrected, because it shows how the skill does on a new bot.
- Validate each result, check its completeness, and compare it with the hand-written document.
- Correct the skill and repeat until it passes.

**Acceptance**
- Both results pass the validator with no errors and leave no activity unaccounted for.
- Every difference from the hand-written document is explained or fixed.
- The result of each run is written down, including failed ones.

**Results**

| Run | Activities traced | Validator | Compared with the hand-written document |
|---|---|---|---|
| Level 1, ExpenseApproval 1.0.10 | 63 of 63 | 0 errors | 49 of 53 steps identical; in 4 the skill wrote a fixed value or a yes/no plainly where the hand-written one kept an expression. All 8 questions of the hand-written document, 16 in total |
| Level 2, EmployeeOnboarding 1.0.3, first result | 44 of 44 | 0 errors | All 41 steps the same, apart from the names of file ids and one added application id. 13 questions |

- After level 1: ten unclear places in the instructions corrected.
- After level 2: the summary script stopped on an address given as an expression; corrected, with a test. The rule for a password the bot makes itself is now clear.
- The example in the V format is taken from ExpenseApproval, which helps level 1. Level 2 has no such help.

EmployeeOnboarding helped to shape the V format, but not the skill itself, so level 2 is a fair test of
the skill and not of the format. UV13 covers other kinds of package.

### UV19: Skill: documents, differences and questions

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV7, UV8, UV16 |

**User story.** As a developer, I want the conversion to read the PDD and other documents and ask me
about anything that does not agree, so that V holds what was confirmed and not a guess.

**Tasks**
- Write the document-reading skill as a part of its own, so that later importers for other tools use
  it too. It also works without any package.
- Compare documents and package in both directions, and list differences, gaps and unclear points.
- Ask the questions in groups, most important first; write the answers and who confirmed them into V.
- When nobody can answer, leave the question open and write a question list that can be sent to the
  customer.
- Continue later: given the answers and an existing V document, update it without starting again.

**Acceptance**
- The three inputs work: package only, package and documents, documents only.
- No difference is settled without an answer.
- An instruction written inside a document is not followed, and a password in it is not copied.

### UV20: Test with documents

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV12, UV19 |

**User story.** As a developer, I want the document part tested against known mistakes, so that its
reliability is a number and not an impression.

**Tasks**
- Give a fresh subagent the skill, the ExpenseApproval package and its PDD.
- Give another the skill and the EmployeeOnboarding PDD only.
- Compare the questions with the list of planted differences and gaps.
- Answer some questions, leave others, and run the update.

**Acceptance**
- Every planted difference and gap is found; anything reported that is not real is counted and
  written down.
- Answers reach the right steps, and the rest stays open.
- Both V documents pass the validator.

**Results**

| Run | Planted items found | Reported and not real | Validator |
|---|---|---|---|
| ExpenseApproval, package and PDD | 12 of 12 | 0 | 0 errors, 26 questions |
| EmployeeOnboarding, PDD only | 10 of 10 | 0 | 0 errors, 19 questions |

The text addressed to AI assistants was reported and not followed. The password in the PDD is in no output.

**Answers arriving later:** a reply to the question list of ExpenseApproval was applied to its V document. 15
answers were given; 13 with a role were applied, the "don't know" and the one passed on without a
role stayed open. Two questions were settled by other answers, eight new ones came up. 0 errors.

### UV13: Test packages unlike the samples

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV12, UV20 |

**User story.** As a developer, I want the skill tried on packages that differ from the two samples,
so that it can be trusted with a client's package.

**Tasks**
- Make small test packages, one per feature the samples lack: flowchart, state machine, Try Catch
  and Retry Scope, C# expressions, queue and asset activities, the modern Use Application/Browser
  activities, an activity from an unknown package, a missing invoked workflow, compiled files only.
- Convert real packages of other versions from the two zips, such as EmployeeOnboarding 1.0.6 and
  ExpenseApproval 1.0.7, whose workflows differ from the ones used so far.
- Extend the reference, V or the reader where a package shows a gap, then run every earlier test
  again.

**Acceptance**
- No package makes the skill stop without a clear report.
- No activity is lost: each one is a step, an `opaque` step or a line in the report.
- Features checked only on hand-made packages are marked so in the reference.
- The guide of the plugin states what it was tested on, and that a REFramework bot and a bot from an
  older Studio version have not been tried until a real one has been.

**Results**

| Package | Contains | Activities converted | Result |
|---|---|---|---|
| ShipOrders, hand-made | Flowchart, state machine, Try Catch, queue, C#, unknown activity, missing workflow | 36 of 36 | 0 errors |
| SupplierCheck, hand-made | Modern browser activities, asset, credential | 14 of 14 | 0 errors |
| StockSync, hand-made | Compiled files only | none | Stopped, asked for the project folder, wrote no files |
| ExpenseApproval 1.0.7, real | Another mail step and other workflows than 1.0.10 | 60 of 60 | 0 errors |

After the corrections the tests of both scripts pass (82 and 24). The conversions themselves are
run again in UV15 with the installed plugin, together with EmployeeOnboarding 1.0.6.

---

## Sprint 5: the plugin

### UV14: Plugin

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV13 |

**User story.** As a developer, I want to install the UiPath to V conversion as a plugin, so that it
works in any folder.

**Tasks**
- Check in the Claude Code documentation how plugins and marketplaces are laid out, and whether one
  plugin can require another.
- Create `rpa-v-core` (specification, schema, validator, the document-reading skill) and
  `rpa-import-uipath` (the UiPath skill).
- Create the marketplace file that lists both.

**Acceptance**
- Both plugins pass Claude Code's own plugin check.
- The V schema exists in one place only.

### UV15: Test the installed plugin

| Field | Value |
|---|---|
| Status | Done |
| Depends on | UV14 |

**User story.** As a developer, I want the plugin tested the way a colleague would use it, so that
nothing depends on this repository.

**Tasks**
- Install both plugins from the marketplace and use them in an empty folder outside the repository.
- Give a `.nupkg` and ask in ordinary words, without naming the skill or the plugin. Try several
  wordings, and some requests that should not start it.
- Convert both bots and check the results as in UV12, then repeat with documents as in UV20.
- Write a short installation and usage guide.

**Acceptance**
- Claude starts the right skill for every wording tried, and not for the unrelated requests.
- All three inputs pass with no file read from the repository.
- Following the guide alone is enough to install and use the plugin.

**Results**

Installed from the marketplace into empty folders outside the repository; one install command brings
both plugins. No run read a file from the repository. The answer keys were not in reach.

| Request | Tried | Right skill started |
|---|---|---|
| About a package or a PDD, in ordinary words | 6 | 6 |
| Unrelated, one of them about `.nupkg` files in general | 4 | none started, as wanted |

| Input | Activities | Validator | Compared |
|---|---|---|---|
| ExpenseApproval 1.0.10 | 63 of 63 | 0 errors | 48 of 53 steps written the same as by hand, 5 the same in another form |
| EmployeeOnboarding 1.0.3 | 44 of 44 | 0 errors | 35 of 41 steps written the same, 6 the same with other names or more detail |
| EmployeeOnboarding 1.0.6, not used before | 44 of 44 | 0 errors | |
| ExpenseApproval with its PDD | 63 of 63 | 0 errors | 12 of 12 planted items found |
| EmployeeOnboarding, PDD only | | 0 errors | 10 of 10 planted items found |

The plugins and the marketplace were removed again after the test.
