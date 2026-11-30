# Invoice package demo: design

Created: 2026-11-30 | Last updated: 2026-11-30

The process, the five phases and the twenty steps are in `End-to-end Automation Scenario.docx` and `README.md` in this folder. This document is the design to build from.

## Intent

A client demo that shows Tracto carrying out a complete finance process on screen, end to end, with nothing done by hand except the approval. A demo web application stands in for SAP, so no client system is needed. The demo must show that the automation checks completeness (validations, reconciliation, exceptions) and does not just download files.

## Goals

- All twenty steps of the docx run, in order, in one unattended run started by a schedule or Run now.
- One run handles several company and customer combinations; each produces its own report, and all their invoices go through the same run.
- Each invoice has four documents (Timesheet, Annexure, Draft Invoice, Final Invoice), downloaded, checked, merged in that order into one PDF and mailed to the invoice's client.
- Planted bad data drives every exception path: invoice not found, document missing, document empty, duplicate invoice number in a report.
- The audience sees: the browser signing in and working the portal, the Orchestrator showing the main run and one child run per item, files appearing in per-invoice folders, the reviewer approving on a web page, mails arriving in real mailboxes, and the exception report and summary.

## Non-goals

- No real SAP, Power Automate or Teams.
- No SharePoint; the archive is a folder tree on disk.
- No parallel children; rows run one at a time.
- No change to the Orchestrator, runtimes or sheet service.

## Anti-goals

- A step that drives a window or page with fixed coordinates.
- A credential in a script, document, log, workbook or commit.
- A slow system: merging and checks must take milliseconds per invoice; nothing waits on a window being closed.
- Anything opened on screen during the run.

## Approaches

| | Approach | Trade-off |
|---|---|---|
| **A (chosen)** | A Go invoice service makes every decision; the sheet service runs each browser child once per row of a batch workbook (`/process/start`), as in `tracto/demo/batchemail`. | Reuses a proven pattern and gives a visible status workbook. Rows run one at a time, and the workbook must not be open in Excel while a batch writes to it. |
| B | The invoice service queues each child on the Orchestrator itself and polls it. | Full control over retries and order, but rebuilds what the sheet service already does and loses the workbook trail. |
| C | Mail through the integration service (`sis-mock` branch). | Rejected: mail is sent through Outlook on the web in the browser, on screen. |

A is chosen because it is the existing Tracto pattern and needs the least new code.

## Components

| Component | Status | Location | Role |
|---|---|---|---|
| Orchestrator, Orchestrator UI | Exist | `tracto/orchestrator-go`, `tracto/orchestrator-ui` | Schedule, Run now, runs and step logs, secrets and group variables |
| Sheet service | Exists | `tracto/sheet-service` | Runs a child per pending row and writes its status and outputs back |
| Browser runtime | Exists | `tracto/browser-runtime` | Headed Chromium; every portal and Outlook step |
| Desktop runtime | Exists | `tracto/desktop-runtime` | One-step main jobs and the open-folder job |
| Billing portal | New (Go) | `tracto/billing-portal` | The SAP stand-in: sign-in, invoice report, invoice documents |
| Invoice service | New (Go) | `tracto/invoice-service` | All validation, merge, reconciliation, reports, approval page, run state |
| PostgreSQL | Exists | | Schema `invoicing` for the invoice service |

Both new services are added to `start-demo.sh` and `tracto/scripts/demo-tab.ps1` like the other services. Ports: billing portal `5180`, invoice service `5185` (clear of 5080, 5090, 4000 and the test-rig ports 5099, 5191, 4090).

## Configuration workbook: `invoice-config.xlsx`

Everything a person sets before a run. The invoice service reads it through the sheet service (`/batch`). Its path is the only parameter of `invoice-main`.

| Sheet | Columns | Used in step |
|---|---|---|
| `Report_Runs` | Company code, Customer code, Billing from, Billing to, Active | 3: one report per active row. A blank customer code means every customer of the company. Blank dates mean the previous calendar month. |
| `Customer_Mapping` | Company code, Customer code, Client name, Client email | 16 |
| `Settings` | Reviewer email, Internal team email, Work folder, Mail subject template, Mail body template | 9, 15, 17, 19, 20 |

The mail templates hold `{invoice}`, `{client}` and `{period}` placeholders. For the demo, client emails are the two real test mailboxes.

## Folders

All folders sit under the work folder, which must be inside the browser worker's `BROWSER_FILE_ROOTS` so that `download` can write there and `upload` can attach from there.

```
<Work folder>\
  Runs\<runId>\
    invoice-batch.xlsx              batch workbook (below)
    reports\                        downloaded invoice lists
    downloads\<invoice>\            the four documents as downloaded
  Invoice_Packages\<runId>\<invoice>\
    Timesheet.pdf  Annexure.pdf  Draft_Invoice.pdf  Final_Invoice.pdf
    <invoice>.pdf                   merged package
  Exceptions\<runId>\<invoice>\     documents of failed invoices, plus error.txt
  Archive\<client>\<invoice>\<yyyy-mm-dd>\
  Archive\_reports\<yyyy-mm-dd>\<runId>\
```

## Batch workbook: `Runs\<runId>\invoice-batch.xlsx`

Created by the invoice service for each run; the sheet service reads and writes it.

| Sheet | Columns | Child |
|---|---|---|
| `Reports` | Company code, Customer code, Billing from, Billing to, Run folder, Status, Result, List path | `invoice-report-child` |
| `Invoices` | Invoice, Company code, Customer code, Client, Run folder, Status, Result, Timesheet, Annexure, Draft, Final | `invoice-docs-child` |
| `Mail_Review` | To, Subject, Body, Status, Result | `email-child-send-one` |
| `Mail_Clients` | Invoice, To, Subject, Body, Attachment, Attachment name, Status, Result | `invoice-mail-child` |
| `Mail_Summary` | To, Subject, Body, Status, Result | `email-child-send-one` |

A batch runs one child script, so each kind of mail has its own sheet.

## The billing portal

A small Go web application with server-rendered HTML pages. Elements have labels and roles so the browser scripts name them by role, label or placeholder, never by coordinates.

| Page | Contents |
|---|---|
| Sign-in | User name and Password fields, Sign in button. Credentials are checked against the portal's own environment settings. |
| Invoice report | Company code, Billing from, Billing to, Customer code fields; Run report button; result table; Export button that downloads the list as CSV (`Invoice, Company code, Customer code, Client, Invoice date, Amount`). |
| Invoice documents | Invoice number field, Open button. For a known invoice: a header with the invoice number and four download links named Timesheet, Annexure, Draft Invoice, Final Invoice. For an unknown invoice: the message "Invoice not found" and no header. |

The data is a fixed seed in code (no database): three companies, four or five clients and about ten invoices. The four PDFs are generated on download from the same invoice data, so figures agree across them: the timesheet (consultant, dates, hours), the annexure (line items), the draft invoice (with a DRAFT watermark) and the final invoice. Each PDF carries the invoice number in its metadata (Subject).

Planted cases:

| Invoice | Case | Expected outcome |
|---|---|---|
| One in the report, unknown to the documents page | Invoice not found | Exception, no retry |
| One with no Annexure link | Document missing | Retried once, then exception |
| One whose Draft Invoice is a 0-byte file | Document empty | Exception after the document check |
| One listed twice in a report | Duplicate | Kept once; the duplicate line goes to the exception report |

## Scripts

All are straight-line, validated with the skill validators, published and tagged `latest`. The billing portal credentials are group variables `GP<n>_BILLING_USERNAME` and `GP<n>_BILLING_PASSWORD`; the group number is taken from the Orchestrator at setup.

| Script | Runtime | Parameters | Does | Publishes |
|---|---|---|---|---|
| `invoice-main` | Desktop, one step | `configPath` | `http.post` to the invoice service `/runs`; ends at once | |
| `invoice-report-child` | Browser, headed, no profile | Company code, customer code, dates, run folder | Signs in, runs the report, exports the CSV into `<run folder>\reports` | `list.path` |
| `invoice-docs-child` | Browser, headed, no profile | Invoice, run folder | Signs in, opens the documents page, asserts the invoice header is visible, downloads the four documents into `<run folder>\downloads\<invoice>` with `contentType: application/pdf` | `timesheet.path`, `annexure.path`, `draft.path`, `final.path` |
| `invoice-release-main` | Desktop, one step | `runId` | `http.post` to the invoice service `/runs/{runId}/release`; ends at once | |
| `invoice-mail-child` | Browser, headed, profile `default` | To, subject, body, attachment | `email-child-send-one` with one more step: `upload` of the attachment through Outlook's attach control before Send | |
| `email-child-send-one` | Existing | To, subject, message | Reviewer and summary mails, no attachment | |
| `invoice-open-folder` | Desktop, one step | Folder | `app.launch` of `explorer.exe` with the folder; ends at once | |

The `default` profile is Outlook on the web, signed in once with `dotnet run -- --login default`.

## The run

The invoice service keeps each run's state (run id, start time, phase, per-invoice status, retry count, approval decisions, mail results, timings) in schema `invoicing`. It follows each sheet-service batch by polling `GET /process/{batchId}` and moves to the next phase when the batch ends.

| Steps | What happens |
|---|---|
| 1 | A schedule or Run now starts `invoice-main`, which posts `configPath` to `/runs`. The invoice service records the run id (the Orchestrator run id it is given), the date and time, creates the run folder and replies at once. |
| 2–4 | It writes the active `Report_Runs` rows into the `Reports` sheet and starts a batch of `invoice-report-child`. |
| 5 | When that batch ends it reads every downloaded CSV and validates each: the file exists, has an Invoice column, holds at least one invoice, has no blank numbers. Duplicates within and across reports are kept once and the extra lines recorded as exceptions. The count is recorded. A report that failed to download is an exception for that company and does not stop the others. |
| 6–7 | It writes one `Invoices` row per invoice and starts a batch of `invoice-docs-child`. |
| 8 | For each row it checks the four files in `downloads\<invoice>`: all present, none 0 bytes, each opens as a PDF with at least one page, each PDF's Subject equals the invoice number. A row whose child failed at the invoice header step is marked `Not found`; its Status is set to `Exception` so a rerun skips it. |
| 13 (retry) | Rows still failing for a missing or unreadable document are retried once: the batch is started again, and the sheet service runs only rows not `Done` or `Exception`. Rows that fail again are exceptions. |
| 9 | Passing invoices: the four files are copied to `Invoice_Packages\<runId>\<invoice>\` under the standard names. Failing invoices: whatever arrived is copied to `Exceptions\<runId>\<invoice>\` with `error.txt` (invoice, failed activity, error, time). |
| 10–11 | Each passing invoice is merged with pdfcpu in the fixed order into `<invoice>.pdf`, then checked: it opens, its page count equals the sum of the four, its size is above 0. A failed merge is an exception. |
| 12 | Reconciliation: report invoices against merged packages. Each invoice is Matched, Missing package (with reason) or Unmatched (a package with no report line). Counts per group. |
| 14 | `Exception_Report.xlsx` in the run folder, with sheets `Processed`, `Exceptions` (invoice, failed activity, error, time) and `Reconciliation`. |
| — | The invoice service queues `invoice-open-folder` on `Invoice_Packages\<runId>`. |
| 15 | It records every package as awaiting review and writes a row to `Mail_Review` with a link to its approval page; starts a batch of `email-child-send-one`. The approval page lists the run's packages (each a link to its merged PDF, served by the invoice service) and the reconciliation summary, with Approve and Reject per package and a Submit button. Submit records the decisions and queues `invoice-release-main` for the run on the Orchestrator. |
| 16–17 | `/release`: for each approved invoice it looks up the client email in `Customer_Mapping` by company code and customer code, and writes a row to `Mail_Clients` (subject and body from the templates, attachment the merged PDF). An invoice with no mapping is an exception. It starts a batch of `invoice-mail-child`. |
| 18 | The sheet service writes each mail row's status; the invoice service records recipient, invoice, sent time and status. Failed mail rows are retried once by starting the batch again. |
| 19 | Merged PDFs and originals are moved to `Archive\<client>\<invoice>\<date>\`; the batch workbook, the downloaded lists and the exception report are copied to `Archive\_reports\<date>\<runId>\`. Rejected packages are not mailed and are archived the same way, marked Rejected in the exception report. |
| 20 | A row in `Mail_Summary` to the internal team: invoices identified, processed, mailed, rejected, with exceptions, total processing time, and the archive and exception report paths. Sent through `email-child-send-one`. The run ends. |

A run interrupted by a service restart is continued by calling `/runs/{runId}/resume`, which restarts the current phase's batch; the sheet service skips the rows already done.

## Invoice service API

| Method and path | Purpose |
|---|---|
| `POST /runs` | Start a run from `configPath`; replies with the run id at once |
| `GET /runs/{runId}` | Phase, counts and per-invoice status |
| `POST /runs/{runId}/resume` | Continue an interrupted run |
| `GET /runs/{runId}/approval` | The approval page |
| `POST /runs/{runId}/approval` | Record decisions and queue `invoice-release-main` |
| `GET /runs/{runId}/packages/{invoice}.pdf` | The merged PDF, for the approval page |
| `POST /runs/{runId}/release` | Steps 16 to 20 |
| `GET /health` | |

## Left to the builder

- Go package layout, PDF generation library for the billing portal, and the seed data values.
- Exact delays and waits in the scripts, found by running them against the portal and Outlook.
- How the Outlook attach control is named for `upload`; verify this before building `invoice-mail-child`, since the mail step depends on it.
- The text of the reviewer and summary mails.
