# Invoice package demo: testing guide

Created: 2026-11-30 | Last updated: 2026-12-01

How to test the whole flow by hand: what to start, which script to run, where every input comes from, where every output lands and where each mail goes. The worked example is run `RUN-20261130-193312`, a complete test run (3 min 23 s from start to summary, one package rejected). The demo presentation steps are in `runbook.md`.

## 0. The project at a glance

### How the data flows

```
invoice-config.xlsx ──> invoice-main ──> invoice service ──> sheet service ──> browser children ──> billing portal
 (what to run, who        (Run now or       (decides every      (runs one child     (sign in, report,     (SAP stand-in:
  gets mail)               schedule)         step)               per row)            download PDFs)        lists and PDFs)
                                                  │
                                                  ├──> Runs\<runId>\           lists, downloaded PDFs, batch workbook, exception report
                                                  ├──> Invoice_Packages\       four documents + merged PDF per invoice
                                                  ├──> Exceptions\             failed invoices with error.txt
                                                  ├──> approval page ──> reviewer decides ──> invoice-release-main
                                                  ├──> Microsoft Graph ──> reviewer, client and summary mails
                                                  └──> Archive\                packages and reports by client, invoice and date
```

### Folders and why each exists

| Folder | What is in it | Why |
|---|---|---|
| `tracto/demo/invoice-package/` | The project folder: the scripts (`*.json`), the configuration workbook, `make-config.py`, `reset-demo.ps1` | Everything the demo uses and shows is in one place |
| `tracto/demo/invoice-package/` (also the work folder) | `Runs\`, `Invoice_Packages\`, `Exceptions\`, `Archive\` created by each run | The work folder is the project folder itself (the `Work folder` setting), so every output appears next to the scripts; these folders are git-ignored |
| `tracto/docs/invoice-package-demo/` | The docx, `README.md`, `design.md`, `stories.md`, `runbook.md`, this guide | Documents are kept apart from code and data |
| `tracto/billing-portal/` | The billing portal (Go, port 5180) and its invented invoice data | Stands in for SAP so the demo needs no client system |
| `tracto/invoice-service/` | The invoice service (Go, port 5185): checks, merge, reconciliation, approval page, mail, archive | A Tracto script runs in a straight line, so every loop and decision lives in a service |
| `tracto/sheet-service/` (existing) | Runs a child script per row of the batch workbook | The Tracto pattern for "do this for each row" |
| `tracto/orchestrator-go/`, `tracto/orchestrator-ui/` (existing) | Queue, runs and logs, secrets, group variables; the web UI | Starts the scripts and keeps the credentials |
| `tracto/browser-runtime/`, `tracto/desktop-runtime/` (existing) | The workers that run browser and desktop scripts | Do the on-screen work |

### Files that hold local settings (not in git)

| File | Holds |
|---|---|
| `tracto/demo/invoice-package/invoice-config.xlsx` | The real mail addresses (the committed `invoice-config.example.xlsx` has placeholders) |
| `tracto/billing-portal/.env` | The portal's user name and password (the same as GP103) |
| `tracto/invoice-service/.env` | The database connection and the service addresses |
| `tracto/browser-runtime/src/TractoRuntime.Browser.Host/.env` | `BROWSER_FILE_ROOTS`: the project folder, so downloads may be saved there |
| Orchestrator, group `inovice-package` (GP103) | Portal sign-in and the mail app's tenant, client, secret and sender; the scripts read these, never a file |

## 1. Start and check

| Step | How | Check |
|---|---|---|
| Start every service | `./start-demo.sh` at the repository root | Tabs: database, orchestrator, sheet service, billing portal, invoice service, Orchestrator UI, desktop runtime, browser runtime |
| Billing portal started today | Restart the Billing portal tab (Ctrl+C, Up arrow, Enter) on the day of the test | Its invoices are dated in the month before the day it started; the robot asks for the month before the day the run starts (section 3) |
| Services answer | Open `http://localhost:5080/health`, `http://localhost:5090/health`, `http://localhost:5180/health`, `http://localhost:5185/health` | Each answers `ok` / `Healthy` |
| One browser worker only | Only this worktree's browser runtime may run. A browser runtime started from another worktree (for example `Slim_RPA-finance`) takes invoice jobs too and fails them with `POLICY_DENIED`, because `tracto\demo\invoice-package` is not in its file roots. | Close any other browser-runtime tab |
| Workbooks closed | Close `tracto\demo\invoice-package\invoice-config.xlsx` and every workbook under `tracto\demo\invoice-package\Runs` in Excel | The sheet service cannot write to an open workbook |
| Clean start (optional) | `powershell -ExecutionPolicy Bypass -File tracto\demo\invoice-package\reset-demo.ps1`, then restart the invoice service tab | Empties `Runs`, `Invoice_Packages`, `Exceptions`, `Archive` and the invoice runs in the database; keeps `invoice-config.xlsx` |

## 2. The scripts

The script files are in `tracto/demo/invoice-package/` (`<id>_<version>.json`). Published, they are on the Orchestrator UI's Artifacts tab (`http://localhost:4000`), the newest version of each tagged `latest`. A person runs only the first two; the rest are started by the invoice service or the sheet service.

| Script | Runtime | Started by | Parameters | Does |
|---|---|---|---|---|
| `invoice-mail-test` | Desktop | You (Run now), once before testing | none | Sends one test mail with a PDF from the Outlook mailbox to itself; proves the Graph app |
| `invoice-main` | Desktop | You (Run now) or the monthly schedule | `configPath` (default `tracto/demo/invoice-package/invoice-config.xlsx`), `resumeRunId` (blank for a new run) | Starts a run; the job ends at once and the run carries on in the invoice service |
| `invoice-report-child` | Browser | The sheet service, once per active company | company, customer, dates, run folder (from the batch workbook) | Signs in to the billing portal, runs the report, exports the invoice list |
| `invoice-docs-child` | Browser | The sheet service, once per invoice (and once more per failed invoice) | invoice, run folder | Signs in, opens the invoice, downloads its four PDFs |
| `invoice-open-folder` | Desktop | The invoice service, after merging | folder | Opens `Invoice_Packages\<runId>` in File Explorer |
| `invoice-release-main` | Desktop | The invoice service, when the reviewer submits | `runId` | Starts the client mails, the archive and the summary |

## 3. Check the billing portal by hand (optional)

Before the robot runs, the billing portal can be explored in a normal browser to see what the robot will do.

### Sign-in

There is one portal user. It is not tied to a company: once signed in, any company's report can be run. The robot's two browser scripts (`invoice-report-child` and `invoice-docs-child`) each sign in with this same user.

| Item | Value |
|---|---|
| Address | `http://localhost:5180` |
| User name | `robot@example.com` |
| Password | The value of `BILLING_PASSWORD` in `tracto/billing-portal/.env`, which is also the Orchestrator secret `billing-password` (GP103 `BILLING_PASSWORD`) |

### Which month the invoices are in

The portal dates its invented invoices in the calendar month before the day the portal was **started**; the robot asks for the month before the day the run starts. Both must be the same month.

- Restart the Billing portal tab (Ctrl+C, Up arrow, Enter) on the day of the test or demo, before checking by hand and before `invoice-main`.
- A portal started on 2026-12-01 has its invoices in November 2026: Billing from `2026-11-01`, Billing to `2026-11-30`.
- A portal left running from an earlier month answers "No invoices found" for the robot's month, and the run fails at the export step.

### Company 1000, step by step

1. Open `http://localhost:5180` and sign in. The page **Invoice report** opens.
2. Fill in Company code `1000`; leave Customer code blank (all customers) or type `C001` / `C002`. Billing from and Billing to are already filled in with the month the portal's invoices are in; change them by typing or with the calendar button if needed.
3. Press **Run report**. Under **Report results**: INV10001, INV10002, INV10003, INV10005 and INV10099, with client, invoice date and amount.
4. **Export CSV** downloads the invoice list (`invoice-list-1000.csv`), the same file the robot downloads.
5. Open **Invoice documents** (top bar), type `INV10001`, press **Open**. The heading **Invoice INV10001** appears with four links: **Timesheet**, **Annexure**, **Draft Invoice**, **Final Invoice**. Each downloads a PDF (`INV10001_Timesheet.pdf` and so on) into the browser's Downloads folder.
6. Open the PDFs: the timesheet (days and hours), the annexure (line items), the draft invoice (DRAFT watermark) and the final invoice. The hours, amounts and totals agree across the four.

The same works for company 2000 (INV10004, INV10006, INV10007, INV10008); company 3000 (INV10010) exists in the portal but is inactive in `Report_Runs`.

### The planted faults, seen by hand

| Type on Invoice documents | What the portal shows | What the robot does with it |
|---|---|---|
| `INV10005` | Three links; no **Annexure** | Retries once, then exception `Download Annexure` |
| `INV10006` | Four links; **Draft Invoice** downloads a 0-byte file | Retries once, then exception "Draft Invoice is empty" |
| `INV10099` | "Invoice INV10099 not found" (it is in company 1000's report all the same) | Exception `Find invoice`, no retry |
| Company `2000` report, Export CSV | INV10007 appears twice in the CSV | Kept once; the extra line is recorded under `Validate report` |

Files downloaded by hand go to the browser's own Downloads folder and are not used by the robot; the robot downloads its own copies into `tracto\demo\invoice-package\Runs\<runId>\`.

## 4. Run the test

1. **Prove the mail.** Run now `invoice-mail-test`. Expected: run `SUCCEEDED`, output `test.sent = true`, and the mail "Invoice service test mail" with `mail-test.pdf` in the Outlook inbox.
2. **Start the run.** Run now `invoice-main` with the default parameters. Expected: the job `SUCCEEDED` in seconds; its outputs show `run.runId` (for example `RUN-20261130-193312`) and `run.runFolder`.
3. **Watch it.** `http://localhost:5185/runs/<runId>` shows the state, phase and every invoice's status. The Orchestrator UI shows each child run with its step log. The browser opens and works the billing portal on screen.

   | Phase | About | Expected (seed data) |
   |---|---|---|
   | Reports | 15 s | 2 report children (companies 1000 and 2000) |
   | Invoices | 2 min | 9 document children, one per invoice |
   | InvoicesRetry | 30 s | 2 children again: INV10005 and INV10006 |
   | Packaging | seconds | File Explorer opens on `Invoice_Packages\<runId>` |
   | Review | seconds | The reviewer mail arrives; the run waits (`AwaitingApproval`) |

4. **Approve.** Open the link in the reviewer mail, or `http://localhost:5185/runs/<runId>/approval`. Open a PDF with View PDF. Choose Approve or Reject for every package (every one needs a choice) and press Submit decisions. The page then shows the decisions and "Submitted at".
5. **Release.** `invoice-release-main` runs by itself. Within seconds the client mails arrive in the Gmail inbox and the summary mail in the Outlook inbox. The run is `Completed`, phase `Done`.

## 5. Inputs

| Input | Where | What it holds |
|---|---|---|
| Configuration workbook | `tracto\demo\invoice-package\invoice-config.xlsx` (git-ignored; rebuild with `python tracto/demo/invoice-package/make-config.py --real --sender <Outlook address> --client <Gmail address>`) | `Report_Runs`: companies 1000 and 2000 active, 3000 inactive; blank customer = all customers, blank dates = previous month. `Customer_Mapping`: client email per company and customer (the Gmail address); C006 left out on purpose. `Settings`: reviewer and internal team (the Outlook address), work folder `tracto/demo/invoice-package`, mail subject and body templates |
| Billing portal data | Built into the portal (`tracto/billing-portal/internal/data`), dated in the previous month | 10 invoices, 3 companies, 6 clients, with the planted faults below |
| Billing portal sign-in | Group `inovice-package` (GP103): `BILLING_USERNAME`, `BILLING_PASSWORD` | Read by the browser children; the same values are in `tracto/billing-portal/.env` |
| Mail app | GP103: `MS_TENANT_ID`, `MS_CLIENT_ID`, `MS_CLIENT_SECRET` (secret `ms-client-secret`), `MAIL_FROM` | Passed by `invoice-main` and `invoice-release-main` to the invoice service |

Planted faults and what the run does with them:

| Invoice | Fault | Result |
|---|---|---|
| INV10099 | In the report, unknown to the documents page | Exception `Find invoice`, not retried |
| INV10005 | No Annexure link | Retried once, then exception `Download Annexure` |
| INV10006 | Draft Invoice is a 0-byte file | Retried once, then exception "Draft Invoice is empty" |
| INV10007 | Listed twice in company 2000's report | Kept once; the extra line is recorded under `Validate report` |
| INV10008 | Customer C006 has no client email | Packaged and approved, but not mailed: exception `Find recipient` |

## 6. Outputs

Everything is in the project folder `tracto\demo\invoice-package`, which is the demo's work folder; the run folders are git-ignored. Names from the example run:

```
tracto\demo\invoice-package\
  invoice-config.xlsx                                   input, kept
  Runs\RUN-20261130-193312\                             the run's working folder (kept as its audit trail)
    invoice-batch.xlsx                                  Reports and Invoices sheets: status, result and paths per row
    Exception_Report.xlsx                               Summary, Processed, Exceptions, Reconciliation
    reports\invoice-list-1000_2026-11-30_19-33-18.csv   downloaded invoice lists (one per company)
    reports\invoice-list-2000_2026-11-30_19-33-29.csv
    downloads\INV10001\INV10001_Timesheet_<date>_<time>.pdf     the four documents as downloaded,
    downloads\INV10001\INV10001_Annexure_<date>_<time>.pdf      one folder per invoice
    downloads\INV10001\INV10001_Draft_Invoice_<date>_<time>.pdf
    downloads\INV10001\INV10001_Final_Invoice_<date>_<time>.pdf
  Invoice_Packages\RUN-20261130-193312\INV10001\        until the archive: Timesheet.pdf, Annexure.pdf,
                                                        Draft_Invoice.pdf, Final_Invoice.pdf, INV10001.pdf (merged)
  Exceptions\RUN-20261130-193312\INV10005\              what arrived (the Timesheet) and error.txt
  Exceptions\RUN-20261130-193312\INV10006\              the four files (Draft 0 bytes) and error.txt
  Exceptions\RUN-20261130-193312\INV10099\              error.txt only
  Archive\Astqeria Logixtics\INV10001\2026-11-30\        after the release: the four documents and the merged PDF,
  Archive\Blueqfin Retzail\INV10003\2026-11-30\           by client, invoice and date (mailed and rejected alike)
  Archive\_reports\2026-11-30\RUN-20261130-193312\      invoice-batch.xlsx, Exception_Report.xlsx, reports\*.csv
```

The browser saves each file with the date and time added to the portal's name (`INV10001_Timesheet.pdf` becomes `INV10001_Timesheet_2026-11-30_19-33-38.pdf`). While a download is in progress, Chromium's own download list may show a temporary name without `.pdf`; the file on disk is the PDF in `Runs\<runId>\downloads\<invoice>\`. After the merge the invoice service copies the four documents into the package folder under the standard names.

`error.txt` in each exception folder:

```
Invoice: INV10005
Failed activity: Download Annexure
Error: Annexure not available
Time: 2026-11-30 19:36:10
```

## 7. Mails

All mails are sent through Microsoft Graph from the Outlook mailbox in `MAIL_FROM` (GP103), and appear in its Sent Items.

| Mail | To | Subject | Attachment | When |
|---|---|---|---|---|
| Test mail | The Outlook mailbox | Invoice service test mail | `mail-test.pdf` | `invoice-mail-test` |
| Reviewer mail | `Reviewer email` in Settings (the Outlook mailbox) | Invoice packages awaiting review - `<runId>` | `Exception_Report.xlsx` | After packaging; holds the approval link |
| Client mail, one per approved invoice | `Client email` in Customer_Mapping for the invoice's company and customer (the Gmail address) | `Invoice <invoice> - <client> - <period>`, for example "Invoice INV10001 - Astqeria Logixtics - October 2026" | `<invoice>.pdf` (the merged package) | After the reviewer submits |
| Summary mail | `Internal team email` in Settings (the Outlook mailbox) | Invoice run `<runId>` completed | `Exception_Report.xlsx` from the archive | At the end |

## 8. Expected result

With the seed data and INV10002 rejected (the example run):

| Item | Value |
|---|---|
| Invoices identified | 9 |
| Processed successfully (merged) | 6: INV10001, INV10002, INV10003, INV10004, INV10007, INV10008 |
| Approved / rejected | 5 / 1 |
| Client mails sent | 4: INV10001, INV10003, INV10004, INV10007 |
| Invoices with exceptions | 4: INV10005, INV10006, INV10099, INV10008 |
| Reconciliation | 6 matched, 3 missing package, 0 unmatched |
| Run state | `Completed`, phase `Done`, no message |

Checklist:

- [ ] `invoice-mail-test` mail in the Outlook inbox
- [ ] 2 report children and 9 + 2 document children in the Orchestrator
- [ ] `Runs\<runId>\reports` holds two CSV lists; `downloads` holds one folder per invoice with PDFs
- [ ] File Explorer opened on `Invoice_Packages\<runId>`; each merged PDF opens and shows Timesheet, Annexure, Draft Invoice (DRAFT watermark), Final Invoice in that order
- [ ] Three exception folders with `error.txt`
- [ ] Reviewer mail with the approval link and the exception report
- [ ] Approval page refuses a submit with a package left undecided
- [ ] Four client mails in the Gmail inbox, each with its PDF; none for the rejected package or INV10008
- [ ] Summary mail with the counts above
- [ ] `Archive\<client>\<invoice>\<date>` for all six packages; `Archive\_reports\<date>\<runId>`; `Invoice_Packages\<runId>` gone
- [ ] `Exception_Report.xlsx` in the archive shows the decisions, mailed-to addresses and sent times

## 9. Testing again

- Run the reset script (section 1) and restart the invoice service tab, then start from section 4.
- Without a reset a second run also works: it gets a new run id and its own folders, and packages archived the same day go to `<date>_<runId>`.
- Other cases worth a run: give C006 an address in `Customer_Mapping` (INV10008 is mailed too); reject every package (no client mail, all archived).
- Not handled yet: a run in which no invoice reaches a package (for example dates in `Report_Runs` with no invoices) stops at the approval page, which then has nothing to submit.

## 10. When something stops

| Sign | Cause and fix |
|---|---|
| `invoice-main` fails, reply `RUN_ACTIVE` | A run is still running: finish it or reset |
| `invoice-main` fails, reply `CONFIG_INVALID` | The message names the sheet or setting; fix the workbook and close it in Excel |
| A browser child fails with `POLICY_DENIED` | A browser runtime without `tracto\demo\invoice-package` in `BROWSER_FILE_ROOTS` took the job: close other browser runtimes |
| A child fails at step 2 or 3 | Portal sign-in: compare `tracto/billing-portal/.env` with GP103 `BILLING_USERNAME` and the secret `billing-password` |
| Run message "Reviewer mail not sent" or "Mail credentials needed" | Fix the mail app or secret, then Run now `invoice-main` with `resumeRunId` = the run id |
| `invoice-mail-test` reply `MAIL_AUTH_FAILED` with an AADSTS code | Tenant ID, client ID or client secret is wrong or expired |
| `MAIL_AUTH_FAILED` naming Mail.Send | The app lacks the `Mail.Send` application permission or admin consent |
| A report child fails at the export step; the portal shows "No invoices found" | The billing portal was started in an earlier month: restart it (section 3, "Which month the invoices are in") |
| The invoice service was restarted mid-run | It picks the run up; a mail phase waits for `invoice-main` with `resumeRunId` |
