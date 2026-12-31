# Epic VP: V to Power Platform

Created: 2026-12-31 | Last updated: 2026-12-31

Scope: read a V document, build a Power Platform solution from it, push it to an environment, run it
there and correct it until it gives the same result as the source bot. First by hand, then with a
skill, then as a plugin. The design of V is in [v-design.md](v-design.md). Making the V document is
the epic [uipath-to-v-stories.md](uipath-to-v-stories.md); the exporter to NeeliRPA is
[v-to-neelirpa-stories.md](v-to-neelirpa-stories.md).

Story status: `To do`, `In progress`, `Partial`, `Blocked`, `Done`. A story is `Done` only when every
acceptance point has been checked. A sprint is `Completed` only when all its stories are `Done`;
otherwise it is `Partial`, and the sprint table says what is missing and why.

## The goal

A plugin, `rpa-export-power-platform`, that turns **any** V document into a working Power Platform
solution. The two sample bots test it; nothing in it is made for them.

## The result: how it is used

1. A developer installs the plugin once.
2. In a folder with a V document, the developer writes, for example, "make a Power Automate flow from
   this V document". No skill or plugin name has to be typed.
3. The skill asks the blocking questions still open in V, and what only Power Platform needs, such as
   the environment and where the files are kept.
4. It decides which component does each part (cloud flow, desktop flow, browser steps or a script
   inside a desktop flow, and others), shows the choice with its reason, and lets the developer change it.
5. It builds the solution on disk and checks it.
6. When a push is needed, it opens the default browser for sign-in. The developer signs in; the skill
   waits, and then shows the account and the environment.
7. Where a flow cannot be created from outside, it lists the empty flows the developer has to create:
   the exact name, the type (cloud or desktop), the solution and, for a cloud flow, the trigger. The
   developer creates them and writes "continue"; the skill checks that they are there and fills them.
8. It pushes the solution. It starts the run itself where that is possible; otherwise it says which flow
   to run and the developer runs it and writes "continue".
9. It reads the result and compares it with what V says. When a run fails or the result differs, it finds
   the cause, corrects the files, pushes, and the flow is run again.
10. It writes the export report.

| File | Content |
|---|---|
| `<bot-id>-solution/` | The solution as readable files, for review and source control |
| `<bot-id>_<version>.zip` | The solution as it was imported |
| `<bot-id>.export-report.md` | Every V step with the component that does it, or `needs redesign`; what to set up; each test run and correction |

With `rpa-import-uipath` installed as well, "convert this UiPath project to Power Automate" does both
halves: UiPath → V → Power Platform.

## Rules for every story

- **Independent of NeeliRPA.** No Orchestrator, runtime, script format or Go service of NeeliRPA is
  used. The only shared part is V: `rpa-v-core`.
- **The V document is the only source.** The skill does not open the UiPath package. What V does not
  say is a gap in V, and is corrected in the importer.
- **`agreed` wins over today's behaviour.** Where V holds an agreed change, the flow is built from it.
- **Nothing is dropped silently.** A step that cannot be built is reported as `needs redesign`.
- **The component follows from the work, not from the source tool.** A UiPath step that drives Excel
  may become a connector action; only what needs a screen becomes a desktop flow.
- **What has no ready action** is offered to the developer as a choice of ways that exist in Power
  Platform, such as another connector, a script in a desktop flow or a custom connector.
- **The developer signs in.** The skill opens the sign-in page and waits. It never asks for, types or
  stores a password or a one-time code. Connections to mail or files are also approved by the developer.
- **Only the environment the developer named.** Its name and id are shown and confirmed before the first
  push, and checked again before every push and run. No other environment is opened, read or changed. A
  production environment is refused for testing.
- **Existing flows are never touched.** The skill changes, runs, turns off or deletes only what is on its
  own list: the solution it made, and the empty flows the developer created for it in this conversion.
  A flow with the same name that is not on the list is left alone, and another name is used. The same
  holds for existing solutions, connections, tables and machines.
- **Nothing is deleted without a yes** from the developer, who sees the list first.
- **No password in a flow or a file.** Logins are connections, credentials or secret environment variables.
- **Tests touch nothing real:** copies of the workbooks, made-up rows, mail only to a test mailbox.
- **A mapping is `verified` only after a run in Power Platform** whose result was checked.
- **The two samples are samples.** Nothing in the skill depends on their names or content.

## What is known before the start

| Point | State |
|---|---|
| Power Platform CLI (`pac`) | Installed, 2.9.3. Has sign-in, environments, and solution pack, unpack, import, export and check |
| Power Automate Desktop | Installed, 11.2612.152.0 |
| Windows edition of the test PC | Windows 11 Home. A cloud flow cannot start a desktop flow on it; a desktop flow is run by hand or by its run link |
| Life of the environment | Type Developer. Microsoft deletes unmanaged developer environments from 15 January 2027; whether this one is managed is not known. All files stay in the repository, so the solutions can be imported elsewhere |
| Creating a desktop flow without its designer | No documented way, but an import of files works, for a changed flow and for a new one (VP2). Fallback: the developer creates the flow with one simple action, saves and publishes it, or pastes the script into the designer |
| Starting a flow from outside | Desktop flow: by a run link on the PC, which the developer confirms. Cloud flow: by its trigger. Otherwise the developer runs it |
| Reading the result of a run from outside | Cloud: table `flowrun`. Desktop: the run's log folder on the PC, because local runs of this account are not sent to `flowsession` |
| A Power Platform environment for tests | Tibin's environment, not production (D1) |

## First guess: which component does what

Confirmed or corrected in [power-platform-study.md](power-platform-study.md), section 1.

| Work in V | Likely component |
|---|---|
| Trigger by time, mail or a new file | Cloud flow |
| Mail, workbooks in OneDrive or SharePoint, approvals, calls to an API | Cloud flow with connectors |
| Conditions, loops, variables, formulas | The flow that holds the steps around them |
| A web page without an API | Desktop flow, browser actions |
| A Windows application, SAP GUI | Desktop flow, UI actions |
| Files and folders on a PC, closing programs | Desktop flow |
| PowerShell, cmd or another script | Desktop flow, script actions |
| Reading documents | AI Builder |
| Queues | Work queues |
| Settings and logins | Environment variables, connection references, credentials |

## Decisions

| No. | Question | Decision or suggestion | Needed for |
|---|---|---|---|
| D1 | Which environment is used for tests? | Decided: Tibin's environment. No other environment is touched, and no existing flow in it | VP2 |
| D2 | Which licence runs the desktop flows? | Decided: attended runs. The account can create desktop flows in the cloud; an unattended licence is probably missing, so unattended runs are not tested | VP2 |
| D3 | Where are the workbooks kept? | Decided: SharePoint. The site and folder are still to be named | VP5 |
| D4 | Which mailbox sends the test mails? | Decided: Outlook. The mailbox is still to be named; the developer connects it | VP5 |

## Sprint status

| Sprint | Stories | Status | Missing, and why |
|---|---|---|---|
| 1. Know Power Platform | VP1, VP2, VP3, VP4 | Completed | |
| 2. Flows by hand | VP5, VP6, VP7 | Partially completed | VP5 and VP6 are built but not run: SharePoint site, Outlook mailbox, Excel tables, Edge extension |
| 3. The parts the skill needs | VP8, VP9, VP10, VP11 | Completed |  |
| 4. The skill | VP12, VP13, VP14, VP15 | Partially completed | VP13 and VP14 are built but not run |
| 5. The plugin | VP16, VP17 | Partially completed | VP17: no run from zip yet |

The skill and the plugin (sprints 3 to 5) are built before the two bots are run with real connections
(VP5, VP6, VP13, VP14 and the runs of VP17). Until then the skill is tested with files, with pushes that
need no connection and with small desktop flows.

## Sprint board

| ID | Title | Sprint | Depends on | Status |
|---|---|---|---|---|
| VP1 | Study of Power Platform for RPA | 1 | none | Done |
| VP2 | Prove sign-in, push, run and correct | 1 | D1, D2 | Done |
| VP3 | Map both V documents onto Power Platform | 1 | VP1 | Done |
| VP4 | Test data and expected results | 1 | VP3 | Done |
| VP5 | ExpenseApproval, by hand | 2 | VP2, VP3, VP4, D3, D4 | Partial |
| VP6 | EmployeeOnboarding, by hand | 2 | VP2, VP3, VP4 | Partial |
| VP7 | Extend V where Power Platform needs it | 2 | VP5, VP6 | Done |
| VP8 | Reference: choosing the component, and V to Power Platform | 3 | VP7 | Done |
| VP9 | Scripts: sign in, push, run, read the result | 3 | VP2, VP5, VP6 | Done |
| VP10 | Checks before a push | 3 | VP5, VP6 | Done |
| VP11 | Guide: from an error to its correction | 3 | VP5, VP6 | Done |
| VP12 | Skill: V to Power Platform | 4 | VP8 to VP11 | Done |
| VP13 | Test on ExpenseApproval | 4 | VP12 | Partial |
| VP14 | Test on EmployeeOnboarding | 4 | VP13 | Partial |
| VP15 | Test bots unlike the samples | 4 | VP13 | Done |
| VP16 | Plugin | 5 | VP14, VP15 | Done |
| VP17 | Test the installed plugins from zip to run | 5 | VP16 | Partial |

### What can run in parallel

- **VP1 and VP2:** the study needs no environment, the proof does.
- **VP5 and VP6:** one solution each. Runs of desktop flows take turns, because they use one screen.
- **VP8 to VP11:** each has its own files.
- **VP14 and VP15:** separate testers, once VP13 has passed.

---

## Sprint 1: know Power Platform

### VP1: Study of Power Platform for RPA

| Field | Value |
|---|---|
| Status | Done |
| Depends on | none |

**User story.** As a developer, I want one document that explains how automation is built in Power
Platform, so that the skill chooses the right component for each part of a bot.

**Tasks**
- Study the current Microsoft documentation on the internet and note the page behind every statement.
- Write `power-platform-study.md` in this folder, in the style of [uipath-study.md](uipath-study.md), with:
  - the components: cloud flow, desktop flow, connector and custom connector, approvals, AI Builder,
    work queues, Dataverse, environment variables, connection references, solutions;
  - the kinds of work: desktop application, browser, script or terminal, mail, files, workbooks, API,
    documents, SAP;
  - the constructs: triggers, actions, conditions, loops, variables, expressions, scopes, error
    handling, retries, subflows and child flows;
  - how flows pass values to each other, and how a cloud flow starts a desktop flow on a machine;
  - attended and unattended runs, machines and machine groups;
  - how a cloud flow and a desktop flow are stored in a solution, and which of these files can be written by hand;
  - sign-in, connections, and where secrets are kept;
  - licences and limits that decide a design;
  - every documented way to import, start, stop and read a run from outside.
- End each section with the part of V it belongs to, and what V cannot express yet.

**Acceptance**
- Every section names its source page, and what could not be confirmed is marked as such.
- Each kind of work has at least one component, or is stated as not possible.
- The first guess in this file is confirmed or corrected.

### VP2: Prove sign-in, push, run and correct

| Field | Value |
|---|---|
| Status | Done |
| Depends on | D1, D2 |

**User story.** As a developer, I want proof that a Claude session can push to Power Platform, run
there and correct a flow, before a skill is built on it.

**Tasks**
- Open the sign-in in the default browser; the developer signs in and names the environment.
- With one small cloud flow and one small desktop flow, each written as files: push, run, read the
  result, change one thing, push again and run again.
- Before the first push, list the flows and solutions already in the environment, so that afterwards it can
  be shown that none of them changed.
- Try the documented ways to create a desktop flow without the designer. If none works, try the next
  best: the developer creates an empty flow with the given name and type, and the session fills it. The
  last way is that the developer pastes prepared actions into the designer.
- Do the same for running: from outside if possible, otherwise run by the developer.
- Break each flow on purpose and check that the error text can be read from outside.
- Remove everything the proof created, after the developer agrees.

**Acceptance**
- For cloud and desktop flows it is written down which steps the session does alone and which need the developer.
- Both flows ran, were corrected and ran again.
- No password or token is in a file or in the output.
- Every flow and solution that was there before is unchanged, shown by the list from before and after.
- If desktop flows cannot be pushed, the fallback is described and the later stories are adjusted.

**Result.** The files are in `demo/v-to-power-platform/proof/`; details are in the study, section 19. The proof
solution stays in the environment until the developer agrees to its removal.

| Step | Cloud flow | Desktop flow |
|---|---|---|
| Sign in | Developer, in the browser | The same sign-in; also signed in to Power Automate Desktop |
| Create | Session, from files | Session, from the files of an exported flow with new ids. Fallback: the developer creates it with one action, **saves and publishes** it |
| Push a change | Session | Session |
| Run | Session, by a schedule trigger that starts at once. A flow with a button is started by the developer | Session starts it by the run URL; the developer confirms the dialog |
| Read result and error | Session, from `flowrun`, after 4 to 5 minutes. The flow has to report its own error | Session, from the run's log folder on the PC, at once |
| Correct and run again | Session | Session, with the same dialog |

### VP3: Map both V documents onto Power Platform

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP1 |

**User story.** As a developer, I want to know for every V step which component does it, so that no gap
appears halfway through a flow.

**Tasks**
- For ExpenseApproval and EmployeeOnboarding, list every step with its component, action and reason.
- Decide the design of each bot: one cloud flow, a cloud flow with desktop flows, or a desktop flow alone.
- List what has no ready action, with the ways to do it.

**Acceptance**
- All 48 and 38 steps are mapped or marked `needs redesign`.
- Each choice between a cloud flow and a desktop flow has a reason.

### VP4: Test data and expected results

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP3 |

**User story.** As a developer, I want the correct result written down before a flow is built, so that a
run can be judged.

**Tasks**
- Reuse the sample and edge-case data and the expected results of the NeeliRPA test bench, without its services.
- Place copies where the flows can reach them, and a way to put them back to their first state.
- Write a compare step for workbooks, folders and mails.

**Acceptance**
- A wrong value, a missing row and an extra mail are each found by the compare step.
- No real name, address or account is in the data.

---

## Sprint 2: flows by hand

### VP5: ExpenseApproval, by hand

| Field | Value |
|---|---|
| Status | Partial |
| Depends on | VP2, VP3, VP4, D3, D4 |

**Missing.** The solution is built from V and passes the checks. Not pushed or run: needs the SharePoint site, the Outlook test mailbox and Excel tables in the workbooks.

**User story.** As a developer, I want the first bot running in Power Platform, so that the skill is
written from something that works.

**Tasks**
- Build the solution from the V document, push it and run it.
- Note every error, its cause and its correction, for VP11.

**Acceptance**
- The first and the second run give the expected result with both data sets.
- Mails reach only the test mailbox.
- Every V step is traced to an action of the flow.

### VP6: EmployeeOnboarding, by hand

| Field | Value |
|---|---|
| Status | Partial |
| Depends on | VP2, VP3, VP4 |

**Missing.** The solution is built from V and passes the checks. Not pushed or run: needs the Power Automate extension in Edge and a run on screen.

**User story.** As a developer, I want a bot that needs a browser and local folders running in Power
Platform, so that desktop flows are covered as well.

**Tasks**
- Build the desktop flow for the web form and the folders, and the cloud flow around it if VP3 chose one.
- Ask before each run, because an attended desktop flow uses the mouse and keyboard.
- Note every error, its cause and its correction, for VP11.

**Acceptance**
- The first and the second run give the expected result with both data sets.
- The temporary password is not shown in the run history or the report.
- Every V step is traced to an action of a flow.

### VP7: Extend V where Power Platform needs it

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP5, VP6 |

**User story.** As a developer, I want V to hold what a Power Platform bot can do, so that V stays the one
format between all tools.

**Tasks**
- Add what VP1, VP5 and VP6 showed to be missing, as optional fields.
- Update the schema, the validator and the format pages.

**Acceptance**
- All existing V documents still pass the validator without a change.
- The export to NeeliRPA still passes its tests.
- No field is named after a Power Platform product.

---

## Sprint 3: the parts the skill needs

### VP8: Reference: choosing the component, and V to Power Platform

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP7 |

**User story.** As a skill, I need a table from every V action, operator, step kind and section to Power
Platform, and rules for choosing the component.

**Tasks**
- Write the rules for cloud flow, desktop flow, browser actions, scripts and the other components.
- Write the mapping for all actions, operators, step kinds and sections of V, not only those of the samples.
- Write the formulas: V expressions to cloud flow expressions and to desktop flow expressions.

**Acceptance**
- Every name in the V format has an entry, checked by a script.
- Each entry is marked `verified` or `not run`.

### VP9: Scripts: sign in, push, run, read the result

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP2, VP5, VP6 |

**Note.** Creating empty flows by hand (manual, adopt) is covered by unit tests only.

**User story.** As a developer, I want to sign in once and let the session do the rest, so that I do not
repeat the same clicks for every correction.

**Tasks**
- Write small Node scripts around the ways proven in VP2: check the tools, open the sign-in, show the
  account and environment, push, run, wait, read the result and the error.
- Keep the list of what this conversion created, and refuse any push, run or deletion outside it.
- List the empty flows the developer has to create, and check them after "continue".
- Say plainly when a tool is missing and how to install it, and when the sign-in has expired.

**Acceptance**
- Nothing is pushed before the environment has been confirmed.
- A push or a run is refused when the environment is not the confirmed one, or the flow is not on the list.
- A second push replaces the same solution and touches no other.
- No token or password is printed or stored by the scripts.

### VP10: Checks before a push

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP5, VP6 |

**User story.** As a developer, I want mistakes found on my PC, so that a push is not wasted on them.

**Tasks**
- Check the solution files: structure, names, references between actions, connections, missing descriptions.
- Check that every V step is built, marked `needs redesign`, or left out by an agreed change.
- Check for passwords and personal data in the files.

**Acceptance**
- The solutions of VP5 and VP6 pass.
- A removed step, a broken reference and a password in a file are each found.
- Whatever Power Platform refused in VP5 and VP6 is caught here where it can be.

### VP11: Guide: from an error to its correction

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP5, VP6 |

**User story.** As a skill, I need to know how to go from a failed run to a correction, so that the loop
ends with a working flow and not with guesses.

**Tasks**
- Write the errors met so far with cause and correction.
- Write the loop: read the error, find the cause, change one thing, check, push, run, compare.
- Set when to stop and ask: after five corrections, or when the same error comes twice.

**Acceptance**
- Errors that only the developer can solve (licence, connection, permission, machine offline) are listed
  and are not retried.
- A flow that runs but gives a wrong result is treated as a failure.

---

## Sprint 4: the skill

### VP12: Skill: V to Power Platform

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP8, VP9, VP10, VP11 |

**Note.** Tested by building from V; no full bot has run from it yet.

**User story.** As a developer, I want to ask in ordinary words for a Power Platform solution and be
guided to a tested one.

**Tasks**
- Write the skill `v-to-power-platform`: questions, choice of components, building, checks, sign-in, push,
  test loop, report.
- Ask for sample files only when V says they were not seen.
- Offer to stop after the files are built, for a developer without an environment.
- State the rule about other environments and existing flows at the top of the skill.
- Wait for "continue" wherever the developer creates or runs a flow, and go on from there, also in a later session.

**Acceptance**
- The skill works for bots without a desktop part and for bots without a cloud part.
- Each point where the developer has to act is announced with what to do.
- The report has every V step and every test run.

### VP13: Test on ExpenseApproval

| Field | Value |
|---|---|
| Status | Partial |
| Depends on | VP12 |

**Missing.** A fresh session built a solution that passes the checks. Not run: same needs as VP5.

**User story.** As a developer, I want proof that a fresh session with only the skill and the V document
reaches a working flow.

**Tasks**
- Give a fresh agent the skill and the V document, without the solution of VP5. The developer signs in.
- Record the first result before correcting the skill.

**Acceptance**
- The expected result with both data sets, first and second run.
- Corrections the agent needed are explained, and the skill is improved from them.

### VP14: Test on EmployeeOnboarding

| Field | Value |
|---|---|
| Status | Partial |
| Depends on | VP13 |

**Missing.** A fresh session built a solution that passes the checks. Not run: same needs as VP6.

**User story.** As a developer, I want the same proof for a bot with browser and desktop work.

**Tasks**
- As VP13, with the EmployeeOnboarding V document.

**Acceptance**
- The expected result with both data sets, first and second run.

### VP15: Test bots unlike the samples

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP13 |

**Note.** The corrections made after these tests were not tried again on the made-up bots.

**User story.** As a developer, I want to know that the skill is not made for two bots.

**Tasks**
- Use small made-up V documents: a script only, a Windows application, an API call, an approval, a queue,
  image recognition, an unknown action.
- Use V documents with open blocking questions and with agreed changes.

**Acceptance**
- The right component is chosen for each, with its reason.
- With an open blocking question nothing is built or pushed.
- In an environment that already has a flow of the same name, that flow stays unchanged.
- What cannot be built is in the report as `needs redesign`.

---

## Sprint 5: the plugin

### VP16: Plugin

| Field | Value |
|---|---|
| Status | Done |
| Depends on | VP14, VP15 |

**User story.** As a developer, I want to install the exporter once and use it in any folder.

**Tasks**
- Make the plugin `rpa-export-power-platform` in `rpa-plugins/`, with `rpa-v-core` as its dependency.
- Add it to the marketplace and to the guide, with what has to be installed and which licences are needed.

**Acceptance**
- `claude plugin validate --strict` passes.
- It installs and works without the NeeliRPA exporter.

### VP17: Test the installed plugins from zip to run

| Field | Value |
|---|---|
| Status | Partial |
| Depends on | VP16 |

**Missing.** Install and wording are tested. Zip to running solution is not: it needs the bot runs of VP13 and VP14.

**User story.** As a developer, I want to go from a UiPath project to a running Power Platform solution
with one request.

**Tasks**
- In fresh sessions outside this repository, ask in ordinary words to convert each sample zip.
- Try several wordings, and requests that must not start the skill, such as one for a NeeliRPA script.

**Acceptance**
- Both bots reach the expected result.
- With both exporters installed, the one that was asked for starts. When the request names no target, the
  developer is asked.
