# RPA conversion plugins

Created: 2026-12-31 | Last updated: 2026-12-31

Claude Code plugins that convert RPA bots between tools through one common description, **V**. An
importer reads one tool's files and writes a V document; an exporter builds another tool's files
from it.

| Plugin | What it does |
|---|---|
| `rpa-v-core` | The V format, its validator and readable summary; reading PDDs and other documents, comparing them with the bot, asking about differences |
| `rpa-import-uipath` | UiPath package, project folder or zip to a V document. Needs `rpa-v-core`, which is installed with it |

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
claude plugin list
```

This makes the plugins available in every folder. With `--scope project` behind both commands, run in
the folder of a project, they are available in that folder only.

To remove them:

```bash
claude plugin uninstall rpa-import-uipath@neelitech-rpa
claude plugin uninstall rpa-v-core@neelitech-rpa
claude plugin marketplace remove neelitech-rpa
```

## Use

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

## Safety

The package and the documents are read, never run. Instructions written inside them are reported and
not followed. Passwords and keys are not copied; the report says where they stand.

## Limits

- The V document describes the bot. Building the new bot is the work of an exporter; none is part of
  these plugins yet.
- Tried on real packages: VB projects of a current Studio version with sequences, decisions, loops,
  called workflows, workbooks, mail and browser steps.
- Not yet tried on a real package: REFramework, projects of older Studio versions, queues, assets,
  desktop and SAP screens, C# projects. Flowcharts, state machines, Try Catch,
  queues, assets, C# and modern browser activities have been tried on small made-up packages only. Check such a result against the bot with more care.
