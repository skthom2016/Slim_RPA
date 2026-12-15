# ACME invoices: a loop across browser, terminal and desktop segments

Created: 2026-12-15 | Last updated: 2026-12-15

One script repeats four segments once per invoice row of an Excel sheet. Each pass uses three
runtimes: the browser looks the invoice up in ACME, a terminal creates a folder and a file for it,
and the desktop runtime writes the result back into the sheet. The Orchestrator runs the loop; the
sheet is read and written through sheet-service.

| File | What it is |
|---|---|
| `acme-segment-loop_1.0.1.json` | The script: six segments and one segment loop |
| `acme-segment-loop-invoices.xlsx` | The invoices (`Id`), and the columns the loop fills: `InvoiceItem`, `Total`, `Date`, `Status`, `Message` |
| `out\<Id>\invoice.txt` | Written by the loop, one folder per invoice found (not kept in git) |

## The segments

| # | Runtime | What it does | In the loop |
|---|---|---|---|
| 1 | terminal | `/row/reset`: rows a stopped run left `Working` are handed out again | no |
| 2 | terminal | `/row/next`: takes the next row that is not `Done` or `Failed` and marks it `Working` | yes, first |
| 3 | browser | Signs in to ACME with group 100's `ACME_USERNAME` and `ACME_PASSWORD`, searches the invoice, reads Item, Total and Date | yes |
| 4 | terminal | Creates `out\<Id>` and writes `invoice.txt` with the details | yes |
| 5 | desktop | Writes `Done` and the details into the row, or `Failed` and the reason when a segment of the pass failed | yes, `finallyFrom` |
| 6 | terminal | Says the loop finished | no |

The loop:

```json
"loops": [ { "name": "invoices",
             "from": "Take the next invoice row", "to": "Write the result back to Excel",
             "checkAfter": "Take the next invoice row", "finallyFrom": "Write the result back to Excel",
             "item": "invoice ${param.next.Id}", "onError": "continue", "maxIterations": "1000",
             "breakWhen": { "left": "${param.next.done}", "op": "equals", "right": "true" } } ]
```

- `from`, `to`, `checkAfter` and `finallyFrom` name segments, by name as here or by number counted
  from 1 (`"from": 2`). A name must belong to one segment only.
- `item` is the text the run view shows for each pass, here `invoice 494559`.

- After segment 2 the Orchestrator checks `breakWhen`. When `/row/next` answers `done: true` the loop
  ends and segment 6 runs.
- A failed segment ends only its pass: the segments after it are skipped, segment 5 still runs, and
  `${param.loop.failed}` is `true` with the reason in `${param.loop.error}`.
- Values stored in a pass are cleared when the next pass starts, so a skipped segment never reuses
  the last invoice's details.

## Before a run

- Orchestrator (5080), sheet-service (5090), and a browser, a terminal and a desktop worker running.
- Group 100 lists `acme-segment-loop` among its scripts and holds `ACME_USERNAME` and
  `ACME_PASSWORD`.
- The workbook is closed in Excel, and its `Status` column is empty for the rows to process.

## What to check after a run

- The run is `SUCCEEDED`, and `GET /jobs/<runId>` shows the loop `ENDED` with 5 passes, 1 failed.
- Rows `494559`, `815068` and `845135` are `Done` with their details; `000000` is `Failed` with the
  browser's reason.
- `out\494559\invoice.txt` and the other two exist; there is no folder for `000000`.
