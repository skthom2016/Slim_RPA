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
| Invoice report | The report transaction | Form with company code, billing date range and customer code. The result is a table of invoice numbers with an export link that downloads the list as CSV. |
| Invoice documents | The document transaction | An invoice number field and four download links: Timesheet, Annexure, Draft Invoice, Final Invoice. |

The data is invented and planted with the cases the exception steps need: an invoice number that does not exist, an invoice with a missing document, an invoice whose document is an empty file, and a duplicate invoice number in the report. A customer mapping workbook links company codes and customers to client addresses.

The approval step (in place of a Power Automate or Teams approval) is a page served by the invoice service, listing the packages awaiting review with Approve and Reject per package.

## How it is built with Tracto

| Piece | Role |
|---|---|
| Billing portal (new, Go, `tracto/billing-portal`) | The SAP stand-in above, with the four PDFs generated on download |
| Invoice service (new, Go, `tracto/invoice-service`) | Every decision: report validation, document checks and retry, folders, merge, reconciliation, exception report, approval page, mail through Microsoft Graph, archive, summary |
| Sheet service (exists) | Runs a browser child once per row of the run's batch workbook: one report per company, one document download per invoice |
| Browser runtime (exists) | `invoice-report-child` and `invoice-docs-child`, headed, signing in with group variables |
| Desktop runtime (exists) | One-step main jobs `invoice-main` and `invoice-release-main`, and `invoice-open-folder` |
| Orchestrator (exists) | Schedule, Run now, runs and step logs, secrets and group variables (group `inovice-package`, GP103) |

Mail goes out from an Outlook mailbox through Microsoft Graph: the reviewer and summary mails to that Outlook mailbox, each client's invoice package to the personal Gmail address.

The design is in `design.md`; the stories, with the scripts, endpoints and tasks, are in `stories.md`.

## What the audience sees

- The browser opens, signs in and runs the report on screen, then downloads every invoice's documents.
- Files appear in per-invoice folders; the packages folder opens when the merge is done.
- The Orchestrator shows the main run with its children and each step as it starts and finishes.
- A reviewer approves on a web page, and the invoice mails arrive in the Gmail inbox.
- The exception report and the execution summary list what failed and why.
