# Terminal mix: topic reports

Created: 2026-12-07 | Last updated: 2026-12-07

For each topic in an Excel file, a child job builds a small report: a terminal segment starts the file, a browser segment searches the topic on Bing, and a second terminal segment adds the results, hashes the file and archives it. The main job is a desktop step that starts the batch, so one run uses all three runtimes.

| File | What it is |
|---|---|
| `terminal-mix-topics.xlsx` | The topics (column `Topic`, sheet `Topics`). The batch fills `FirstResult`, `Results`, `ReportFile`, `Lines`, `Sha256`, `Status` and `Message`. |
| `terminal-mix-main_1.0.0.json` | The **main** job (desktop). Asks sheet-service to run the child once per row that is not `Done`, then ends. |
| `terminal-mix-child_1.0.0.json` | The **child** job (terminal, browser, terminal). Takes one `topic`. |
| `out/` | Created by the first run: one report per topic, and a copy of each in `out/archive/`. |

## The child, segment by segment

| Segment | Runtime | Steps |
|---|---|---|
| Start the report file | terminal | 1. PowerShell creates `out/` and `<topic-slug>.txt` with the topic, machine name and start time; prints the file name (`report`). 2. cmd `ver` (`winver`). 3. PowerShell checks the file exists, using `${report.value}` from step 1. |
| Search the topic on Bing | browser (headed) | Opens Bing, searches the topic, reads the first result title (`first`) and up to five titles (`titles`). |
| Finish the report | terminal | 1. PowerShell appends the Windows version, the result count, the first title and the titles from the browser segment; prints the line count (`lines`). 2. SHA-256 of the file (`hash`). 3. cmd `robocopy` copies the report to `out/archive/`; exit code 1 (a file copied) is listed in `okExitCodes`. |

Values cross segments as `${param.report.value}`, `${param.winver.value}`, `${param.first.value}`, `${param.titles.value}` and `${param.titles.count}`. Bing titles are passed to PowerShell inside here-strings, so quotes, `&`, `|`, `%` and `$` in a title are written to the report as they are.

## Before the first run

1. Orchestrator (5080), Orchestrator UI (4000) and sheet-service (5090) running.
2. Three workers running: desktop (for the main job), browser and terminal. `./start-demo.sh` opens all three; to add only the terminal worker to a running demo, `./start-demo.sh terminal-runtime`. Without a terminal worker the child stays in Running and its first segment in Queued.
3. Import both JSON files into the Designer. Publish the **child first** with **Set as latest** ticked, then publish the main job.
4. Keep `terminal-mix-topics.xlsx` closed in Excel while the batch runs.

## Running and checking

Run `terminal-mix-main` from the Orchestrator UI. The main job succeeds within seconds (the batch has started); the three child runs follow one after another, each opening a Bing window.

- In the sheet, each row is `Done`, with the first Bing title, the result count, the report file name, its line count (12 when five titles were read) and its SHA-256.
- `out/<topic-slug>.txt` holds the report; `out/archive/` has a copy with the same hash (`Get-FileHash out\archive\<file>`).
- In the Orchestrator UI, each child run shows three segments, `terminal`, `browser`, `terminal`, all succeeded, with the terminal logs showing each command's output.
- Run the main job again: rows already `Done` are skipped. Clear a row's `Status` to run it again; its report is rewritten.

A failure test: close the Bing window while a child is searching. That child fails, its row is marked `Failed` with the reason in `Message`, and the other rows still run. With the terminal worker stopped, a child waits in the queue and is cancelled after 300 seconds (`timeoutSeconds` in the main job), and its row is marked `Failed`.
