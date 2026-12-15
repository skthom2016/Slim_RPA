# Nested loop: invoices and their lines

Created: 2026-12-15 | Last updated: 2026-12-15

A loop inside a loop. The outer loop is a **segment loop** over the invoices of a sheet; inside
one of its segments a **step loop** (`while` ... `endwhile`) goes over that invoice's lines. No
website and no group variables are needed: everything is read and written through sheet-service.

| File | What it is |
|---|---|
| `nested-loop_1.0.1.json` | The script: five segments, one segment loop, one step loop |
| `nested-loop.xlsx` | Sheet `Invoices` (`Id`, `Customer`, `Status`, `Message`) and one lines sheet per invoice, `L<Id>` (`Line`, `Item`, `Amount`, `Status`, `Message`) |
| `out\<Id>\lines.txt` | Written by the loops, one file per invoice (not kept in git) |

The test data has three cases:

| Invoice | Lines sheet | Expected |
|---|---|---|
| 1001 | `L1001`, 3 good lines | invoice `Done`, 3 lines `Done` |
| 1002 | `L1002`, one good line and one with Amount `bad` | invoice `Done` (1 line written), the bad line `Failed` with the reason |
| 1003 | none | invoice `Failed`: its lines sheet cannot be read |

## The segments

| # | Runtime | What it does | Loop |
|---|---|---|---|
| 1 | terminal | `/row/reset` on `Invoices` | runs once |
| 2 | terminal | `/row/next` on `Invoices`, stored as `next` | outer, first |
| 3 | terminal | Starts `out\<Id>\lines.txt`, then a `while` over sheet `L<Id>`: take the next line, write it into the file, mark it `Done`; a `finally` marks a failed line `Failed`. Then counts the lines written | outer; holds the inner step loop |
| 4 | desktop | Writes the invoice `Done` with the line count, or `Failed` with the reason | outer, `finallyFrom` |
| 5 | terminal | Says both loops finished | runs once |

## Which loop a value belongs to

Inside segment 3 both loops are in play, and the prefix tells them apart:

| Written | Belongs to | Example in the run |
|---|---|---|
| `${param.loop.index}`, `${param.loop.failed}`, `${param.loop.error}` | the outer segment loop (invoices) | `invoice pass 2` |
| `${loop.index}`, `${loop.failed}`, `${loop.error}` | the inner step loop (lines) | `line pass 1` |
| `${param.next.Id}` | the invoice of this outer pass | `1002` |
| `${line.Item}` | the line of this inner pass | `Chairs` |

## Errors

- **A line fails** (Amount `bad`): only that inner pass ends. The inner `finally` marks the line
  `Failed`, the step loop takes the next line, and segment 3 still succeeds. The invoice is `Done`.
- **A step outside the inner loop fails** (no `L1003` sheet): segment 3 fails, so the outer pass
  fails. Segment 4 still runs and marks the invoice `Failed`; the outer loop goes on.

## Before a run

- Orchestrator (5080), sheet-service (5090), a terminal and a desktop worker running.
- The workbook is closed in Excel, and the `Status` columns are empty for the rows to process.

## What to check after a run

- The Logs tab of the run shows one row per pass, with the invoice it worked on (`item`), each
  segment's state and why a pass failed.
- The run is `SUCCEEDED`; `GET /jobs/<runId>` shows the loop `invoices` `ENDED` with 4 passes and 1 failed.
- The sheets and `out\1001\lines.txt` and `out\1002\lines.txt` match the table above.
