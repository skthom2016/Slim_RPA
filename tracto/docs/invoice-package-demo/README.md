# Invoice package automation demo

Created: 2026-11-30 | Last updated: 2026-11-30

A demo project that shows Tracto doing a complete business process on screen: a browser signs in to a billing application, runs a report, downloads documents for every invoice, merges them, reconciles the result, asks a reviewer to approve, mails each client its invoice package, archives everything and reports a summary. A demo web application stands in for SAP, so the demo needs no client system.

## The business process

Finance teams that bill clients from an ERP assemble, for each invoice, a package of supporting documents and send it to the client. Today a person runs a report, opens each invoice in the ERP, downloads four documents, merges them, checks that nothing is missing, gets the package approved and mails it. The automation does the same steps for every invoice in the report, records what failed and why, and gives the team a summary.

Each invoice package holds four documents, merged in this order: Timesheet, Annexure, Draft Invoice, Final Invoice.

## The process in five phases

| Phase | Steps | What happens |
|---|---|---|
| 1. Start and retrieve | 1 to 5 | A schedule or a manual run starts the process and records the run id, date and time. A browser signs in to the billing application, opens the invoice report, enters the company code, billing date range and customer code, runs it and downloads the invoice list. The list is validated: the file exists, it holds invoice numbers, none is blank or duplicated, and the number of invoices is recorded. |
| 2. Retrieve documents | 6 to 9 | For each invoice number the browser opens the documents screen and downloads the four documents. Availability is checked (all four present, none empty or corrupt) and a status is recorded per invoice. The files are saved in one folder per invoice with a standard naming convention. |
| 3. Process and validate | 10 to 12 | The four documents of each invoice are merged into one PDF in the fixed order and named after the invoice number. The merged file is checked (all documents present, page count, file size, opens correctly). The invoice numbers in the report are compared with the packages built, and a reconciliation summary lists missing and unmatched invoices. |
| 4. Exceptions and approval | 13 to 15 | An invoice that is not found is recorded as an exception. A missing document is retried once; if the retry fails, the invoice goes to an exception folder with the invoice number, the failed activity, the error and the time. An Excel exception report lists successes and failures with reasons. A reviewer receives the packages and the summary and approves or rejects them. Only approved packages go on. |
| 5. Client communication and closure | 16 to 20 | The client's address is found in a customer mapping file by company code or customer. One mail per invoice goes out with the invoice number in the subject and the merged PDF attached, and the delivery status is recorded. Merged PDFs, originals and reports are archived by client, invoice number and date. An execution summary (invoices found, processed, mailed, with exceptions, total time, links to the archive and the exception report) goes to the internal team. |

## The demo web application

A small web application replaces SAP. It runs on this machine and is built for the demo.

| Screen | Replaces | Does |
|---|---|---|
| Sign-in | SAP logon | Username and password. The robot reads them from the Orchestrator secret store. |
| Invoice report | The report transaction | Form with company code, billing date range and customer code. The result is a table of invoice numbers with an export button that downloads the list as CSV or Excel. |
| Invoice documents | The document transaction | An invoice number field and four download links: Timesheet, Annexure, Draft Invoice, Final Invoice. |
| Approval | Power Automate or Teams approval | Lists the packages awaiting review with Approve and Reject buttons. |

The data is invented and planted with the cases the exception steps need: an invoice number that does not exist, an invoice with a missing document, an invoice whose document is an empty file, and a duplicate invoice number in the report. A customer mapping workbook links company codes and customers to client mailboxes (two real test mailboxes, as in the SIS demo).

## How it is built with Tracto

### Runtimes

| Runtime | Used for |
|---|---|
| Browser runtime (headed Chromium) | The visible part: sign in, enter report parameters, export the report, and per invoice download the four documents. Uses the `download` step, which saves each file with the date and time in its name. |
| Desktop runtime | Runs the one-step main jobs (one `http.post` that starts a process) and can show results on screen with `app.launch`, for example opening the merged PDF or the exception report in their own applications. |
| Terminal runtime | Not needed. |

A script runs straight through and has no loop or branch. The loop over invoices and every decision therefore live in a Go service; the scripts stay short.

### Services

| Service | Status | Role |
|---|---|---|
| Orchestrator and Orchestrator UI | Exist | Schedules, Run now, run records and live step logs. The main run and its child runs are visible together. |
| Secrets and group variables | Exist | Sign-in credentials of the billing application and the test mailboxes, read as `${env:GP<n>_NAME}`. |
| Sheet service | Exists | Starts one child job per invoice row of a workbook (`/process`), writes each child's result and status back to the row, and reads the customer mapping workbook. Starting the batch again runs only the rows not done, which is the retry. |
| Integration service | Exists on the `sis-mock` branch, not on this one | Folder creation, copy, move and delete inside one root folder; sending mail with attachments; work items. It is brought into this branch, or rebuilt, when the build starts. |
| Billing application | New | The demo web application above, with its own small database schema. |
| Invoice service | New (Go) | Validates the report, builds the invoice workbook for the batch, starts and watches the per-invoice children, validates documents, merges PDFs, reconciles, writes the exception report and the execution summary, records approvals and mail status. |
| PostgreSQL | Exists | Schemas for the billing application and the invoice service. |

### The scripts

| Script | Runtime | Does |
|---|---|---|
| `invoice-main` | Browser segment, then desktop segment | The browser segment signs in, runs the report with the given parameters and downloads the list. The desktop segment posts the saved file's path to the invoice service, which validates the list and starts the batch. |
| `invoice-docs-child` | Browser | Run once per invoice: signs in, opens the documents screen, enters the invoice number and downloads the four documents. Publishes the four saved paths, which the sheet service writes into the invoice's row. |
| `invoice-release-main` | Desktop | One `http.post` that starts the release: mail, archive and summary. The approval page triggers it for the approved packages. |

Credentials never appear in a script. The scripts read them as group variables, and the browser child signs in with them in front of the audience.

### The run, step by step

1. **Start.** A schedule or Run now starts `invoice-main` with the company code, dates and customer code as parameters. The Orchestrator records the run id.
2. **Report.** The browser segment runs the report and downloads the invoice list. The desktop segment hands the file to the invoice service.
3. **Validate the list.** The invoice service rejects blank and duplicate numbers, counts the invoices and writes the batch workbook with one row per invoice.
4. **Download per invoice.** The invoice service asks the sheet service to start `invoice-docs-child` for each row. The Orchestrator shows the main run and one child run per invoice, each with its own step log.
5. **Check and organise.** The invoice service checks the four files of each invoice, retries the rows that failed once, and files the documents into per-invoice folders through the integration service.
6. **Merge and reconcile.** It merges the four PDFs in order, validates each merged file, compares the invoice numbers in the report with the packages built, and writes the exception report as an Excel workbook.
7. **Approval.** It records the packages as awaiting review and mails the reviewer. The reviewer opens the approval page, checks the summary and approves or rejects.
8. **Release.** The approval starts `invoice-release-main`. The invoice service finds each client's address in the mapping workbook, mails one package per invoice through the integration service, and records the delivery status.
9. **Archive and summary.** The merged PDFs, originals and reports are archived by client, invoice number and date, and the execution summary is mailed to the internal team.

### What is new to build

| Piece | Why it is new |
|---|---|
| Billing application | Replaces SAP. |
| PDF merge | Tracto has no PDF operations. The invoice service adds merging and checking of page count and readability with a Go PDF library. |
| Approval page | Tracto has no approval feature. |
| Invoice service | The decisions, validation, reconciliation and reports. |
| Scripts | The three above, published and tagged `latest`. |

Everything else is reused from the credential store, the sheet service batch pattern, the integration service (from the `sis-mock` branch) and the demo start script.

## What the audience sees

- The browser opens, signs in and runs the report on screen.
- Files appear in per-invoice folders; the merged PDF opens.
- The Orchestrator shows the main run with its children and each step as it starts and finishes.
- A reviewer approves on a web page, and the mails arrive in the client mailboxes.
- The exception report and the execution summary list what failed and why.

## Open decisions

| Point | Default |
|---|---|
| Where the billing application and the invoice service live | `tracto/billing-portal` and `tracto/invoice-service`, started from `start-demo.sh` like the SIS demo services |
| Approval | A page in the billing application |
| Mail | Sent through the integration service; sending through the mail web page in the browser is possible but depends on that page staying the same |
| Archive | A folder tree on disk; a SharePoint upload through the browser `upload` step can be added |
| Parallel children | One at a time, as the sheet service runs rows in sheet order |
