# ACME invoices in one loop

Created: 2026-12-15 | Last updated: 2026-12-15

An inline flow: one browser segment signs in to ACME once, then loops over the rows of an Excel
sheet, looks each invoice up and writes the details back into its row. No child jobs.

| File | What it is |
|---|---|
| `acme-loop-invoices.xlsx` | The invoice numbers (column `Id`). The run fills `InvoiceItem`, `Total`, `Date`, `Status` and `Message`. Row `000000` is not a real invoice, so it shows a failed row. |
| `acme-loop_1.0.0.json` | The script. |

## How it runs

```
sign in with ${env:GP100_ACME_USERNAME} / ${env:GP100_ACME_PASSWORD}
/row/reset                         rows a stopped run left Working are handed out again
while (onError continue)
  /row/next  -> next               the next row not Done or Failed, marked Working
  break when ${next.done} = true
  search ${next.Id}, read Item, Total, Date
  /update row ${next.row}: details, Status Done
finally
  if ${loop.failed}: /update row ${next.row}: Status Failed, Message ${loop.error}
endwhile
```

## Before a run

1. Orchestrator (5080), sheet-service (5090) and a browser worker are running.
2. Group 100 holds `ACME_USERNAME` and `ACME_PASSWORD` and lists `acme-loop` in its allowed scripts.
3. Publish the script; keep the workbook closed in Excel while it runs.

## Reading the result

- Each row is `Done` with its details, or `Failed` with the reason in `Message`.
- A failed row does not stop the others. Run again to retry: rows that are `Done` or `Failed` are
  skipped, so clear the `Status` of a row to try it again.
- The worker log has one `while: pass N` line per row and ends with the number of passes and failed passes.
