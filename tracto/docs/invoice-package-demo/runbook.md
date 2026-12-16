# Invoice package demo: runbook

Created: 2026-11-30 | Last updated: 2026-12-16

How to prepare, run and show the invoice package demo. Everything the demo reads and writes is in the project folder `tracto/demo/invoice-package`: the scripts, the configuration workbook, and each run's `Runs`, `Invoice_Packages`, `Exceptions` and `Archive` folders (git-ignored). Testing step by step, with every input, output and mail, is in `testing-guide.md`; the design is in `design.md`, the stories in `stories.md`.

## Once per machine

| Item | Where |
|---|---|
| Billing portal sign-in | `tracto/billing-portal/.env`: `BILLING_USERNAME`, `BILLING_PASSWORD` |
| Invoice service settings | `tracto/invoice-service/.env`: `DATABASE_URL` and the defaults of `.env.example` |
| Browser worker file roots | `tracto/browser-runtime/src/TractoRuntime.Browser.Host/.env`: `BROWSER_FILE_ROOTS` includes the full path of `tracto\demo\invoice-package` (here `H:\Neelitech\Slim_RPA-invoice\tracto\demo\invoice-package`) |
| Group `inovice-package` (GP103) | `BILLING_USERNAME`, `BILLING_PASSWORD` (secret `billing-password`), `MS_TENANT_ID`, `MS_CLIENT_ID`, `MS_CLIENT_SECRET` (secret `ms-client-secret`), `MAIL_FROM`; scripts `invoice-report-child`, `invoice-docs-child`, `invoice-main`, `invoice-release-main`, `invoice-mail-test` |
| Entra app registration | Microsoft Graph `Mail.Send` (application) with admin consent; its client secret in the secret `ms-client-secret` |
| Configuration workbook | `tracto\demo\invoice-package\invoice-config.xlsx` (git-ignored: it holds the real addresses), written by `python tracto/demo/invoice-package/make-config.py --real --sender <Outlook address> --client <Gmail address>`. Its `Work folder` is the project folder itself. `invoice-config.example.xlsx` beside it is the committed copy with placeholder addresses. |
| Scripts | `tracto/demo/invoice-package/*.json`, the newest version of each published and tagged `latest`. Version 1.0.2 of `invoice-docs-child` and `invoice-report-child` has a pause of 1 to 2 seconds between steps so people watching a demo can follow each screen; 1.0.1 is the same flow without the pauses, for quick test runs (move `latest` to it). The invoice service reads the step numbers from whichever version ran. |
| Schedule | `invoice-main`, 09:00 on the 1st of each month (Asia/Kolkata), disabled; enable it on the Orchestrator's Schedules tab to run monthly |

The billing portal's password in `.env` and in the secret `billing-password` must be the same.

## Before each demo

1. Start everything: `./start-demo.sh` at the repository root (choose 1, keep the data). Tabs: database, orchestrator, sheet service, billing portal, invoice service, Orchestrator UI, desktop runtime, browser runtime.
2. Reset the demo data: `powershell -ExecutionPolicy Bypass -File tracto\demo\invoice-package\reset-demo.ps1`, then restart the invoice service tab (Ctrl+C, Up arrow, Enter).
3. Prove the mail: on the Orchestrator UI, Run now `invoice-mail-test`. A test mail with a PDF arrives in the Outlook mailbox. If the run's reply shows `MAIL_AUTH_FAILED`, check the tenant ID, client ID, the client secret and the `Mail.Send` consent.
4. Open, side by side: the Orchestrator UI (`http://localhost:4000`), the Outlook inbox, the Gmail inbox, and File Explorer on `tracto\demo\invoice-package`.
5. Close `tracto\demo\invoice-package\invoice-config.xlsx` and every workbook under `tracto\demo\invoice-package\Runs` in Excel: the sheet service cannot write to an open workbook.
6. Only this worktree's browser runtime may run: a browser runtime from another worktree takes invoice jobs and fails them with `POLICY_DENIED`.
7. Turn notifications off; leave the machine alone while the robot works.

## The run

| Step | What happens on screen | What to point out |
|---|---|---|
| Start | Run now `invoice-main` (or the schedule). The job ends at once. | The run id `RUN-<date>-<time>` and the run folder under `tracto\demo\invoice-package\Runs` |
| Reports (docx 2 to 5) | The browser signs in to the billing portal and runs the report for companies 1000 and 2000, exporting each list | One child run per company in the Orchestrator; the lists in `Runs\<runId>\reports`; credentials read from the secret store |
| Documents (6 to 9) | The browser opens each invoice and downloads its four documents | One child run per invoice; INV10099 fails at "The invoice exists" (not found); INV10005 fails at the Annexure; both retried rows run again |
| Packaging (10 to 14) | Explorer opens on `Invoice_Packages\<runId>` | One folder per invoice with the four documents under standard names and the merged `<invoice>.pdf`; `Exceptions\<runId>` with `error.txt`; `Exception_Report.xlsx` in the run folder |
| Review (15) | The reviewer mail arrives in the Outlook inbox | The link to the approval page and the attached exception report |
| Approval | The approval page: counts, packages with View PDF, Approve or Reject per package, exceptions | Open a PDF; reject one package; Submit decisions |
| Release (16 to 18) | `invoice-release-main` runs; one mail per approved invoice arrives in the Gmail inbox | The invoice number in the subject, the merged PDF attached; INV10008 is not mailed (no client email for customer C006) |
| Archive and summary (19, 20) | The summary mail arrives in the Outlook inbox | `Archive\<client>\<invoice>\<date>`, `Archive\_reports\<date>\<runId>`, the counts and the total time |

Expected result with the seed data and one package rejected:

| Item | Count |
|---|---|
| Invoices identified | 9 (the duplicate INV10007 line is set aside) |
| Processed successfully (merged) | 6 |
| Approved / rejected | 5 / 1 |
| Emails sent | 4 (INV10008 has no client email) |
| Invoices with exceptions | 4: INV10099 not found, INV10005 Annexure missing, INV10006 Draft Invoice empty, INV10008 no client email |

The run's state at any time: `http://localhost:5185/runs/<runId>`.

## When something stops

| Sign | What to do |
|---|---|
| `invoice-main` fails with `RUN_ACTIVE` | A run is still running. Finish it, or reset the demo. |
| `CONFIG_INVALID` | The message names the sheet or setting; fix the workbook (and close it in Excel). |
| A child run fails at step 2 or 3 | The portal sign-in: compare `tracto/billing-portal/.env` with the secret `billing-password` and `BILLING_USERNAME` in GP103. |
| A download fails with `POLICY_DENIED` | `BROWSER_FILE_ROOTS` of the browser worker does not include `tracto\demo\invoice-package`. |
| The run message says "Mail credentials needed" or "Reviewer mail not sent" | Fix the mail settings, then Run now `invoice-main` with the parameter `resumeRunId` = the run id. |
| The run message says "Summary mail not sent" | The run is complete; the summary is in `GET /runs/<runId>` and the exception report in the archive. |
| The invoice service was restarted mid-run | It picks the run up by itself; a mail phase waits for `invoice-main` with `resumeRunId`. |
| A batch is stuck | `GET http://localhost:5090/process/<batchId>` on the sheet service; the invoice service restarts an interrupted batch twice before failing the run. |
