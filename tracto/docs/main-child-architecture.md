# Main and child jobs

Created: 2026-12-08 | Last updated: 2026-12-08

Why a batch of work in Tracto is split into a main job and a child job, and how the two work together. The ACME invoice batch (`tracto/demo/acme-with-login/`) is the example throughout.

## The problem

The same task often has to be done for many items, for example looking up 200 invoices listed in an Excel sheet.

A Tracto script cannot do this by itself:

- **A script is a straight line of steps.** It has no loops and no conditions.
- **The first failed step ends the run.**

Doing 200 invoices in one script would mean copying the steps 200 times, and if invoice 3 failed, invoices 4 to 200 would never run.

## The solution

The work is split into two jobs, with the sheet service running the loop between them.

```mermaid
flowchart LR
    M[Main job<br/>one step, then ends] -->|/process/start| S[Sheet service<br/>the loop]
    S -->|row 1| C1[Child job] -->|outputs| R1[Row 1: results, Done]
    S -->|row 2| C2[Child job] -->|outputs| R2[Row 2: results, Done]
    S -->|row 3| C3[Child job] -->|error| R3[Row 3: Failed, reason]
```

### The child job does one item

- It processes exactly one row. In the ACME example it signs in, searches the one invoice number it is given (`${param.invoiceId}`), and reads the item, total and date.
- It is an ordinary script and knows nothing about Excel or batches.
- File: `acme-login-child-fetch-invoice_1.0.1.json`.

### The main job starts the batch, then ends

- It has a single step, an `http.post` to the sheet service's `/process/start`, which asks it to run the child for every row of the sheet that is not marked Done.
- The request says:
  - which sheet and tab to read;
  - which child to run (`"version": "latest"`);
  - which columns go in as parameters: `"params": {"invoiceId": "Id"}`;
  - which child outputs come back to which columns: `"outputs": {"invItem.value": "InvoiceItem", "invTotal.value": "Total", "invDate.value": "Date"}`;
  - the Status and Message columns, and the time limit per row (`timeoutSeconds`).
- It finishes at once, so it does not keep a worker busy while the rows are processed.
- File: `acme-login-main-start-batch_1.0.0.json`.

### The sheet service runs the loop

For each pending row, one row at a time, it:

1. starts a child job with that row's values as parameters;
2. waits for it to finish, cancelling it if it runs past `timeoutSeconds`;
3. writes the child's outputs into the row, with Status (Done or Failed) and a Message.

## What this gives us

| Benefit | How |
|---|---|
| One bad row does not stop the batch | A failed child marks only its own row Failed, with the reason in Message; the next row carries on. |
| Re-running skips finished work | Only rows not marked Done are processed. Fix the failed rows and run the main job again. |
| The sheet is the report | Every row holds its results, its Status and its Message. |
| Every row starts clean | Each child is a separate run, for example a new browser with its own sign-in. Nothing from one row affects the next. |
| Every row has its own record | Each child is its own run in the Orchestrator with its own logs. |
| A hung row does not hang the batch | A child past its time limit is cancelled, its row is marked Failed, and the batch moves on. |
| The child is easy to test | It can be run alone with one value, for example one invoice number, before a full batch. |
| The child is easy to change | The main job asks for the child's `latest` version, so publishing a fixed child needs no change to the main job. A batch reads `latest` once at the start and uses that version for every row. |
| The pattern fits many tasks | Signing in to 200 sites, sending 50 e-mails or checking 100 servers all take the same shape: one child for one item, one main job pointing it at a sheet. |

## Things to know

- Rows run one after another, not in parallel.
- The main job shows as succeeded almost immediately. Follow progress in the child runs and in the sheet.
- A child can have several segments mixing runtimes (browser, desktop, terminal). The outputs of all its segments are collected and written back to its row.
- A child needs a running worker for each runtime it uses. Without one, its segment waits in the queue until the row's time limit passes, and the row is marked Failed.

## Examples

| Folder | What it shows |
|---|---|
| `tracto/demo/acme-batch/` | Invoice lookup, one child per invoice |
| `tracto/demo/acme-with-login/` | The same, with sign-in from Orchestrator group variables |
| `tracto/demo/terminal-mix/` | A child mixing terminal and browser segments |
| `tracto/demo/many-sites/` | One child signing in to many sites, one row per site |
