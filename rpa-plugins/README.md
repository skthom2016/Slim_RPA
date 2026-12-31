# RPA conversion plugins

Created: 2026-12-31 | Last updated: 2026-12-31

Claude Code plugins that convert RPA bots between tools through one common description, **V**. An
importer reads one tool's files and writes a V document; an exporter builds another tool's files
from it.

| Plugin | What it does |
|---|---|
| `rpa-v-core` | The V format, its validator and readable summary; reading PDDs and other documents, comparing them with the bot, asking about differences |
| `rpa-import-uipath` | UiPath package, project folder or zip to a V document. Needs `rpa-v-core`, which is installed with it |
| `rpa-export-neelirpa` | V document to a NeeliRPA (Tracto) script, with the skills that write NeeliRPA scripts. Needs `rpa-v-core`, which is installed with it |
| `rpa-export-power-platform` | V document to Power Platform: cloud flows and desktop flows, pushed to an environment, run and corrected. Needs `rpa-v-core`, which is installed with it. Needs nothing of NeeliRPA |

## Install

Claude Code and Node, version 18 or newer, have to be on the computer. `node --version` shows whether Node
is there. If not, install it and open Claude Code again:

```bash
winget install OpenJS.NodeJS.LTS
```

From the folder that holds `rpa-plugins`:

```bash
claude plugin marketplace add ./rpa-plugins
claude plugin install rpa-import-uipath@neelitech-rpa
claude plugin install rpa-export-neelirpa@neelitech-rpa
claude plugin install rpa-export-power-platform@neelitech-rpa
claude plugin list
```

Each of the three can be installed alone: take the importer and the exporter you need. This makes the plugins available in
every folder. With `--scope project` behind the commands, run in the folder of a project, they are available
in that folder only.

To remove them:

```bash
claude plugin uninstall rpa-import-uipath@neelitech-rpa
claude plugin uninstall rpa-export-neelirpa@neelitech-rpa
claude plugin uninstall rpa-export-power-platform@neelitech-rpa
claude plugin uninstall rpa-v-core@neelitech-rpa
claude plugin marketplace remove neelitech-rpa
```

## Use: UiPath and documents to V

Open Claude Code in a folder with the package, and the documents if there are any, and ask in your own
words:

- "Convert this UiPath package to a V document."
- "Here are our bot and its PDD. Do they agree?"
- "We have only the PDD, no export. Make the V document."
- "Here are the customer's answers." (with the V document in the folder)

If a workbook, CSV or template the bot uses is not in the package, put a sample beside it: the headings
and 2 or 3 made-up rows are enough. Claude asks for what is missing, goes on without it, and can take
it in later.

The results are written into that folder:

| File | Content |
|---|---|
| `<bot-id>.v.json` | The V document |
| `<bot-id>.v.md` | Readable summary, generated |
| `<bot-id>.import-report.md` | What was converted, what was not, what is still needed |
| `<bot-id>.questions.md` | Open questions to send to the customer, when there are any |

With documents only there is no import report. While it works, Claude Code asks for permission to run
the scripts of the plugins with Node and to delete its temporary folder, which holds a copy of the
package. If deleting is refused, Claude names the folder so that you can delete it.

Claude asks at most four questions at a time. "Don't know" is always possible; such a question stays
open in the V document and in the list, and can be answered later.

## Use: V to NeeliRPA

Open Claude Code in the folder with the V document and ask, for example:

- "Make a NeeliRPA script from this V document."
- "Convert this UiPath project to NeeliRPA." (needs `rpa-import-uipath` as well)

Claude asks the blocking questions that are still open in V, the group number of each login, and how to
do what NeeliRPA has no action for. The script is then written, validated and checked for missing steps.
It is published or run only when you ask.

| File | Content |
|---|---|
| `<bot-id>_<version>.json` | The NeeliRPA script; more than one when a part has to be a script of its own |
| `<bot-id>.export-report.md` | What was built, what was not, what was run and what to set up |

The plugin also holds the skills `tracto-desktop-rpa`, `tracto-browser-rpa`, `tracto-terminal-rpa`,
`tracto-sap-rpa` and `tracto-solution-design`, which write or design NeeliRPA scripts without a V document.

### What NeeliRPA itself needs

The plugin writes scripts. It does not hold the programs that run them:

| Needed | For |
|---|---|
| Orchestrator | Publishing and running any script |
| Desktop, browser or terminal runtime (worker) | The segments of that kind |
| `sheet-service` | Sheet reads and writes, child jobs per row |
| `integration-service` | Mail |
| Unlock service | SAP keyboard driving on a locked robot PC |

They come from the NeeliRPA repository, under `tracto/`. Ask Neelitech
for the repository, or for the addresses of a running installation. A new Go service, when you choose one,
needs Go 1.25 or newer, and 1.26.0 or newer when it handles `.xlsx` files.

## Use: V to Power Platform

Open Claude Code in the folder with the V document and ask, for example:

- "Build this V document in Power Automate."
- "Convert this UiPath project to Power Platform." (needs `rpa-import-uipath` as well)

Claude chooses a cloud flow, a desktop flow, browser steps or a script for each part and says why; you can
change it. It asks the open blocking questions and how to do what has no direct counterpart. Then it builds
the solution, checks it, and pushes it when you have confirmed the environment.

| What you do | When |
|---|---|
| Sign in, in the browser that opens. Claude never sees or types the password | At the first push, and when the sign-in has expired |
| Confirm the name and id of the environment | Once per bot |
| Approve connections, such as Outlook or SharePoint | When the bot uses them |
| Confirm the run of a desktop flow on your PC | At each test run |

**Claude changes only the solution and flows of this bot.** Flows and solutions that were there before are listed
before the first push and compared after each push. Claude deletes nothing in the environment.

| File | Content |
|---|---|
| `<bot-id>-solution/` | The flows as text, and the solution made from them. `power-platform.json` and `out/` in it stay out of Git: they hold names from your environment |
| `<bot-id>.power-platform-report.md` | What was built, what was not, what was run and what to set up |

### What Power Platform needs

| Needed | For |
|---|---|
| Power Platform CLI (`pac`) | Signing in and pushing. Claude shows how to install it when it is missing |
| An environment with Dataverse where you may import solutions; use a test environment, not production | All |
| Power Automate for desktop, and its browser extension for web pages | Desktop flows |
| Power Automate Premium | Starting desktop flows from the cloud, and premium connectors |
| Process licence | Unattended runs |
| Windows Pro or Enterprise, or Windows Server | Starting desktop flows from the cloud. On Windows Home they are started on the PC |

## Safety

The package and the documents are read, never run. Instructions written inside them are reported and
not followed. Passwords and keys are not copied; the report says where they stand.

## Limits

- The V document describes the bot. Building the new bot is the work of an exporter; there is one for
  NeeliRPA and one for Power Platform.
- Import, tried on real packages: VB projects of a current Studio version with sequences, decisions, loops,
  called workflows, workbooks, mail and browser steps.
- Not yet tried on a real package: REFramework, projects of older Studio versions, queues, assets,
  desktop and SAP screens, C# projects. Flowcharts, state machines, Try Catch,
  queues, assets, C# and modern browser activities have been tried on small made-up packages only. Check such a result against the bot with more care.

## Tested: V to NeeliRPA

| What | State |
|---|---|
| ExpenseApproval and EmployeeOnboarding sample bots, skills used in the repository | Scripts ran on a test bench with the expected result, with two data sets each, first and second run. Coverage 48 of 48 and 38 of 38 steps |
| Answered questions, open blocking questions, missing or differing sample workbooks, things that cannot be built (made-up documents) | Scripts checked by the validators and the coverage check, not run |
| V reference of the export skill | Run on the bench: 23 of 58 actions, 9 of 14 operators, 5 of 16 step kinds, 11 of 25 sections; the rest is marked not run |
| Mail | Run against a local mail catcher. Real Gmail and Outlook accounts not run |
| Sheets | `.xlsx` run. Google Sheets and SharePoint with real accounts not run |
| `claude plugin validate --strict` for the marketplace and the plugin | Passed |
| Install into an empty Claude Code configuration, with `rpa-v-core` as dependency, and a validator run from the installed folder | Passed |
| Both sample bots from project zip to script and run, with the plugins loaded outside the repository; four wordings start the export skill, three unrelated requests start none | Tested: both bots gave the expected results with both data sets |

The NeeliRPA script skills each mark what they have verified by a run and what not.

## Changing the NeeliRPA skills

The five NeeliRPA skills in `rpa-export-neelirpa/skills` are copies of those in `.claude/skills`. Change
the original, then, from the repository folder:

```bash
node rpa-plugins/tools/copy-neelirpa-skills.js
node rpa-plugins/tools/copy-neelirpa-skills.js --check
node --test rpa-plugins/tools/copy-neelirpa-skills.test.js
```

`--check` writes nothing and ends with an error when the copies differ from the originals.

