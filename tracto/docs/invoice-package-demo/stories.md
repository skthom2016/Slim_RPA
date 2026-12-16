# Invoice package demo: stories and tasks

Created: 2026-11-30 | Last updated: 2026-12-16

The work to build the invoice package demo, story by story. The process is in `End-to-end Automation Scenario.docx`, the design in `design.md`; both are in this folder. Each story names its docx steps, what is built, how it is called, its acceptance criteria and its tasks. Paths are relative to `tracto/` unless they start with a drive letter.

## Conventions used in every story

| Item | Value |
|---|---|
| Work folder | The project folder `tracto/demo/invoice-package` itself, by its full path (set in the `Settings` sheet). Must be listed in the browser worker's `BROWSER_FILE_ROOTS`. The run folders and the workbook with real addresses are git-ignored. |
| Billing portal | `http://localhost:5180`, Go, `tracto/billing-portal` |
| Invoice service | `http://localhost:5185`, Go, `tracto/invoice-service`, PostgreSQL schema `invoicing` |
| Sheet service | `http://localhost:5090` (exists) |
| Orchestrator | `http://localhost:5080` (exists) |
| Group variables | Group `inovice-package` (GP103): `GP103_BILLING_USERNAME`, `GP103_BILLING_PASSWORD` (portal sign-in); `GP103_MS_TENANT_ID`, `GP103_MS_CLIENT_ID`, `GP103_MS_CLIENT_SECRET`, `GP103_MAIL_FROM` (mail) |
| Mail | Every mail is sent from the Outlook mailbox `GP103_MAIL_FROM` by the invoice service through Microsoft Graph (`POST /users/{mailbox}/sendMail`, application permission `Mail.Send`). Reviewer and summary mails go to the same Outlook mailbox; client mails go to the personal Gmail address. |
| Mail credentials | Only scripts can read group variables. `invoice-main` and `invoice-release-main` read the four mail variables and pass them in their `http.post` body; the invoice service keeps them in memory for the run and never writes them to the database, a file or a log. |
| Run id | `RUN-yyyyMMdd-HHmmss`, made by the invoice service |
| Script files | `tracto/demo/invoice-package/<id>_<version>.json`, validated with the skill validators, published and tagged `latest` |
| Paths inside JSON | Forward slashes (`tracto/demo/invoice-package/...`), which Windows accepts and JSON needs no escaping for |

## All stories

| ID | Story | Docx steps | Depends on |
|---|---|---|---|
| P1 | Project skeleton and start-up | — | none |
| P2 | Configuration workbook | 3, 16, 20 | none |
| P3 | Credentials, app registration and file roots | 2, 15, 17, 20 | P1 |
| B1 | Billing portal: server, sign-in and session | 2 | P1 |
| B2 | Billing portal: seed data and planted cases | 3, 7, 13 | B1 |
| B3 | Billing portal: invoice report and CSV export | 3, 4 | B2 |
| B4 | Billing portal: invoice documents and PDF generation | 7 | B2 |
| S1 | Script `invoice-report-child` | 2, 3, 4 | B3, P3 |
| S2 | Script `invoice-docs-child` | 7 | B4, P3 |
| V1 | Invoice service: skeleton, database, clients and Graph mail | 15, 17, 20 (mail sending) | P1 |
| V2 | Invoice service: run start and phase engine | 1 | V1, P2 |
| V3 | Invoice service: report batch and list validation | 2–5 | V2, S1 |
| V4 | Invoice service: document batch, checks, retry and folders | 6–9, 13 | V3, S2 |
| V5 | Invoice service: merge and merged-file checks | 10, 11 | V4 |
| V6 | Invoice service: reconciliation, exception report, open folder | 12, 13, 14 | V5, S4 |
| V7 | Invoice service: approval page and reviewer mail | 15 | V6 |
| S4 | Scripts `invoice-main`, `invoice-release-main`, `invoice-open-folder` | 1, 15 | V1 |
| V8 | Invoice service: release, client mail and delivery status | 16, 17, 18 | V7 |
| V9 | Invoice service: archive and execution summary | 19, 20 | V8 |
| D1 | Schedule, rehearsal and demo runbook | 1–20 | all |

## Order of work

```
1  Ground         P1 skeleton, P2 configuration workbook, P3 credentials and app registration
2  Billing portal B1 sign-in, B2 seed data, B3 report, B4 documents
3  Portal scripts S1 report child, S2 documents child   (each run by hand through the sheet service)
4  Service core   V1 skeleton and Graph mail, S4 main jobs, V2 phase engine, V3 reports, V4 documents, V5 merge, V6 reconciliation
5  Approval/mail  V7 approval, V8 release
6  Close          V9 archive and summary, D1 rehearsal
```

V1 includes a test mail through Graph, so the app registration is proven before any phase relies on it.

---

## P1 — Project skeleton and start-up

| Field | Value |
|---|---|
| Docx steps | — |
| Depends on | none |
| Builds | `tracto/billing-portal`, `tracto/invoice-service`, entries in `start-demo.sh` and `tracto/scripts/demo-tab.ps1` |

**Story.** As the demo operator, I want the two new services to start with the rest of the stack from `start-demo.sh`, so that one command brings up everything the demo needs.

**What is built.**
- Two Go modules, each with `main.go`, `go.mod`, `.env.example`, `.gitignore` (ignores `.env`), `README.md`.
- Each service loads `.env` from its folder at start; real environment variables override it (same rule as `sheet-service`).
- `start-demo.sh`: add `billing-portal` and `invoice-service` to `SERVICES` and `TITLES`, after `sheet-service` and before `orchestrator-ui`. Each tab runs `go run .` in its folder.
- `demo-tab.ps1`: the start command for each, and the invoice service waits for the database and the orchestrator like the other services.

| Service | `.env.example` |
|---|---|
| billing-portal | `BILLING_PORT=5180`, `BILLING_USERNAME=`, `BILLING_PASSWORD=` |
| invoice-service | `INVOICE_PORT=5185`, `DATABASE_URL=`, `INVOICE_SCHEMA=invoicing`, `SHEET_SERVICE_URL=http://127.0.0.1:5090`, `ORCHESTRATOR_URL=http://127.0.0.1:5080`, `INVOICE_PUBLIC_URL=http://localhost:5185` |

**Acceptance criteria.**
1. `./start-demo.sh` opens a tab for each new service; each logs its port and answers `GET /health` with `{"status":"ok"}`.
2. `./start-demo.sh billing-portal` opens only that tab.
3. `./start-demo.sh --help` lists the two new services.
4. No credential value is in any committed file; `.env` is ignored by git.

**Tasks.**
| ID | Task |
|---|---|
| P1.1 | Create `billing-portal` module: `main.go` with `GET /health`, env loading, port from `BILLING_PORT` |
| P1.2 | Create `invoice-service` module: `main.go` with `GET /health`, env loading, port from `INVOICE_PORT` |
| P1.3 | `.env.example`, `.gitignore`, `README.md` for both |
| P1.4 | Add both to `start-demo.sh` (`SERVICES`, `TITLES`, help text) and to `demo-tab.ps1` |
| P1.5 | Start the stack and check both health endpoints |

---

## P2 — Configuration workbook

| Field | Value |
|---|---|
| Docx steps | 3 (report parameters), 16 (customer mapping), 20 (summary recipients) |
| Depends on | none |
| Builds | `tracto/demo/invoice-package/make-config.py`, which writes `invoice-config.example.xlsx` beside it (placeholder addresses, committed) and, with `--real`, `--sender` and `--client`, `invoice-config.xlsx` (git-ignored), the workbook runs use |

**Story.** As a finance user, I want every input of a run in one workbook I can edit, so that I change companies, dates, clients or recipients without touching a script.

**What is built.** One workbook, three sheets, header in row 1.

`Report_Runs` (one report per active row):
| Company code | Customer code | Billing from | Billing to | Active |
|---|---|---|---|---|
| 1000 | | | | Yes |
| 2000 | | | | Yes |
| 3000 | | | | No |

- Blank customer code: every customer of the company.
- Blank dates: the previous calendar month. Dates are `yyyy-mm-dd`.
- Only rows with `Active` = `Yes` run.

`Customer_Mapping`:
| Company code | Customer code | Client name | Client email |
|---|---|---|---|
| 1000 | C001 | Astqeria Logixtics | (personal Gmail address) |
| ... | ... | ... | ... |

`Settings` (column `Name`, column `Value`):
| Name | Value |
|---|---|
| Reviewer email | (the Outlook address) |
| Internal team email | (the Outlook address) |
| Work folder | `tracto/demo/invoice-package` |
| Mail subject template | `Invoice {invoice} - {client} - {period}` |
| Mail body template | `Dear {client},` ... `Please find attached the invoice package for invoice {invoice} for {period}.` ... |

Every `Client email` is the personal Gmail address; the reviewer and internal team are the Outlook address, which is also the sender. The real addresses are entered in the copy under `tracto/demo/invoice-package`, not in the committed template.

**Acceptance criteria.**
1. `POST /batch` on the sheet service reads each of the three sheets with the headers above.
2. The committed template has placeholder addresses only.
3. The mapping covers every customer of the seed data (B2) except C006, which is left out on purpose so that the "no mapping" exception (V8) shows for INV10008.

**Tasks.**
| ID | Task |
|---|---|
| P2.1 | Create the workbook with the three sheets and headers |
| P2.2 | Fill `Report_Runs` and `Customer_Mapping` to match the seed data of B2 |
| P2.3 | Read each sheet through `POST /batch` to confirm |

---

## P3 — Credentials, app registration and file roots

| Field | Value |
|---|---|
| Docx steps | 2 (log in with configured credentials), 15, 17, 20 (mail) |
| Depends on | P1 |
| Builds | Entra app registration, Orchestrator secrets and group variables, browser worker settings |

**Story.** As the demo operator, I want the portal password and the mail app's secret in the Orchestrator secret store, so that no script, service setting or document holds a credential.

**What is set up.**
- Entra app registration in the Outlook mailbox's tenant: application permission Microsoft Graph `Mail.Send`, admin consent granted, one client secret. Optionally an application access policy that limits the app to the sending mailbox.
- Secrets page: `billing-password` (the portal password, the same value as `BILLING_PASSWORD` in the portal's `.env`) and `ms-client-secret` (the app's client secret).
- Group `inovice-package` (GP103):

| Variable | Kind | Read by |
|---|---|---|
| `BILLING_USERNAME` | Plain | `invoice-report-child`, `invoice-docs-child` |
| `BILLING_PASSWORD` | Pointer to `billing-password` | `invoice-report-child`, `invoice-docs-child` |
| `MS_TENANT_ID` | Plain | `invoice-main`, `invoice-release-main` |
| `MS_CLIENT_ID` | Plain | `invoice-main`, `invoice-release-main` |
| `MS_CLIENT_SECRET` | Pointer to `ms-client-secret` | `invoice-main`, `invoice-release-main` |
| `MAIL_FROM` | Plain: the Outlook address | `invoice-main`, `invoice-release-main` |

  The group lists the four scripts.
- Browser worker: `BROWSER_FILE_ROOTS` includes `tracto\demo\invoice-package` (and keeps Downloads).

**Acceptance criteria.**
1. A test script reading `${env:GP103_BILLING_USERNAME}` runs; a script not listed in the group is refused naming the variable.
2. No secret value appears in a run log.
3. A `download` into `tracto/demo/invoice-package/test` succeeds; into `C:/Elsewhere` fails with `POLICY_DENIED`.
4. A client-credentials token request for the app succeeds (checked in V1.6 with the test mail).

**Tasks.**
| ID | Task |
|---|---|
| P3.1 | App registration with `Mail.Send` (application) and admin consent; client secret |
| P3.2 | Secrets and group variables as above |
| P3.3 | Set `BROWSER_FILE_ROOTS` for the browser worker (its `.env` or the tab command) |
| P3.4 | Check criteria 1 to 3 with throwaway scripts |

---

## B1 — Billing portal: server, sign-in and session

| Field | Value |
|---|---|
| Docx steps | 2 (launch SAP and log in) |
| Depends on | P1 |
| Builds | `billing-portal`: routing, layout, sign-in, session |

**Story.** As the robot, I want a sign-in page that behaves like a business application's, so that the audience sees the robot sign in with stored credentials.

**What is built.**
- Go `net/http` server with `html/template`, CSS embedded (`embed`), one shared layout with the header "Billing Portal" and a Sign out link.
- Pages are plain server-rendered HTML forms: every field has a `<label for>`, every button is a `<button>` with visible text, so scripts name them by label and role.

| Route | Does |
|---|---|
| `GET /login` | Form: `User name`, `Password`, button `Sign in` |
| `POST /login` | Checks against `BILLING_USERNAME`/`BILLING_PASSWORD`; on success sets an `HttpOnly` session cookie and redirects to `/report`; on failure shows "User name or password is wrong" |
| `POST /logout` | Clears the session, redirects to `/login` |
| Any other page without a session | Redirects to `/login` |

- Sessions live in memory (a map of random ids), 8 hours. A portal restart signs everyone out, which is fine: every script signs in.

**Acceptance criteria.**
1. Wrong password: the message shows and no cookie is set.
2. Right password: redirect to `/report`.
3. `/report` and `/documents` without a session redirect to `/login`.
4. The password is not logged.

**Tasks.**
| ID | Task |
|---|---|
| B1.1 | Router, layout template, embedded CSS |
| B1.2 | Sign-in form and handler, session store, middleware |
| B1.3 | Sign-out |
| B1.4 | Handler tests for the four criteria (`httptest`) |

---

## B2 — Billing portal: seed data and planted cases

| Field | Value |
|---|---|
| Docx steps | 3, 7, 13 (data behind the report, the documents and the exceptions) |
| Depends on | B1 |
| Builds | `billing-portal/internal/data` |

**Story.** As the presenter, I want invented invoices that include every exception case, so that one run shows success, retry and failure paths.

**What is built.** A fixed seed in Go code, no database. Invoice dates are computed at start-up to fall in the previous calendar month, so the default date range always finds them.

| Company | Customers |
|---|---|
| 1000 Neeli Services India | C001 Astqeria Logixtics, C002 Blueqfin Retzail |
| 2000 Neeli Services UAE | C003 Cedqar Healxth, C004 Dunqmore Enerxgy, C006 Fairqway Marixne |
| 3000 Neeli Services UK | C005 Elmqwood Foxods |

| Invoice | Company | Customer | Case |
|---|---|---|---|
| INV10001 | 1000 | C001 | Normal |
| INV10002 | 1000 | C001 | Normal |
| INV10003 | 1000 | C002 | Normal |
| INV10004 | 2000 | C003 | Normal |
| INV10005 | 1000 | C002 | No Annexure: the documents page shows no Annexure link |
| INV10006 | 2000 | C004 | Draft Invoice is a 0-byte file |
| INV10007 | 2000 | C004 | Listed twice in company 2000's report |
| INV10008 | 2000 | C006 | Customer has no mapping row in P2 (exception at mail time) |
| INV10099 | 1000 | C001 | In the report, unknown to the documents page (invoice not found) |
| INV10010 | 3000 | C005 | Normal; company 3000 is inactive in P2, so it is not reported |

Each invoice holds: number, company, customer, client name, invoice date, period, consultant name, a timesheet (8 to 12 working days with hours), two to four line items (description, quantity, rate, amount), tax rate, total.

**Acceptance criteria.**
1. The seed is one Go file a person can read and change.
2. Totals are computed from the line items, so all documents agree.
3. Unit test: every planted case above is present.

**Tasks.**
| ID | Task |
|---|---|
| B2.1 | Types and the seed list |
| B2.2 | Date computation (previous calendar month) |
| B2.3 | Planted-case flags: `ghost` (report only), `missingDocs`, `emptyDocs`, `duplicateInReport` |
| B2.4 | Unit tests |

---

## B3 — Billing portal: invoice report and CSV export

| Field | Value |
|---|---|
| Docx steps | 3 (enter parameters, execute), 4 (export the list) |
| Depends on | B2 |
| Builds | `GET /report`, `POST /report`, `GET /report/export` |

**Story.** As the robot, I want a report form and an export link, so that I can run the report for a company and download the invoice list.

**What is built.**

| Route | Does |
|---|---|
| `GET /report` | Heading `Invoice report`. Fields (text inputs, `yyyy-mm-dd` for dates): `Company code`, `Customer code`, `Billing from`, `Billing to`. Button `Run report`. |
| `POST /report` | Same form, filled, plus heading `Report results`, a table (Invoice, Customer, Client, Invoice date, Amount) and a link `Export CSV` to `/report/export?...` with the same filters. A blank or `*` customer code means all customers. No match: "No invoices found" and no export link. A bad date: the message "Billing from must be yyyy-mm-dd". |
| `GET /report/export` | `text/csv`, `Content-Disposition: attachment; filename="invoice-list-<company>.csv"`. Header `Invoice,Company code,Customer code,Client,Invoice date,Amount`. Includes `ghost` invoices; writes `duplicateInReport` invoices twice. |

**Acceptance criteria.**
1. Company 1000, previous month, blank customer: INV10001, 10002, 10003, 10005, 10099 listed.
2. Company 2000, customer C004: INV10006 and INV10007 (INV10007 twice in the CSV).
3. The export opens in Excel with the header above.
4. Without a session: redirect to `/login`.

**Tasks.**
| ID | Task |
|---|---|
| B3.1 | Form template and handler |
| B3.2 | Filter logic with tests |
| B3.3 | CSV export with `encoding/csv` |
| B3.4 | Handler tests for the criteria |

---

## B4 — Billing portal: invoice documents and PDF generation

| Field | Value |
|---|---|
| Docx steps | 7 (enter invoice number, download the four documents) |
| Depends on | B2 |
| Builds | `GET /documents`, `GET /documents/{invoice}/{doc}.pdf`, PDF generation |

**Story.** As the robot, I want a documents page with four download links per invoice, so that I can collect every invoice's documents.

**What is built.**

| Route | Does |
|---|---|
| `GET /documents` | Heading `Invoice documents`, field `Invoice number`, button `Open` (a GET form). With `?invoice=X` and X known: heading `Invoice X`, client and period, and links `Timesheet`, `Annexure`, `Draft Invoice`, `Final Invoice`. With X unknown: the message `Invoice X not found` and no heading `Invoice X`. |
| `GET /documents/{invoice}/{doc}.pdf` | `doc` is `timesheet`, `annexure`, `draft` or `final`. `application/pdf`, `Content-Disposition: attachment; filename="<invoice>_<Doc>.pdf"` (`INV10001_Timesheet.pdf`). |

- PDFs are generated on request with `github.com/go-pdf/fpdf`, one A4 page each (the timesheet may run to two):
  - Timesheet: client, consultant, period, a table of days and hours, total hours.
  - Annexure: the line items with quantity, rate and amount.
  - Draft Invoice: the invoice layout with a diagonal `DRAFT` watermark.
  - Final Invoice: the same layout without the watermark, with tax and total.
- Every PDF sets metadata: `Subject` = invoice number, `Title` = document name (`Timesheet`, `Annexure`, `Draft Invoice`, `Final Invoice`).
- Planted: INV10005 shows no `Annexure` link (and its URL returns 404). INV10006 `draft` returns a 0-byte body with `application/pdf`.

**Acceptance criteria.**
1. INV10001: four links; each file opens in a PDF reader; `Subject` reads `INV10001`.
2. The totals on the Annexure, Draft and Final agree.
3. INV10099: "Invoice INV10099 not found", no `Invoice INV10099` heading.
4. INV10005: three links. INV10006: the Draft download is 0 bytes.

**Tasks.**
| ID | Task |
|---|---|
| B4.1 | Documents page template and handler |
| B4.2 | PDF builders for the four documents with metadata |
| B4.3 | Download handler with the planted cases |
| B4.4 | Tests: page states, content type, metadata, planted cases |

---

## S1 — Script `invoice-report-child`

| Field | Value |
|---|---|
| Docx steps | 2, 3, 4 |
| Depends on | B3, P3 |
| Builds | `demo/invoice-package/invoice-report-child_1.0.0.json` |
| Called by | The sheet service, once per row of the `Reports` sheet (V3) |

**Story.** As the invoice service, I want a browser child that runs one report and saves the list, so that each company's invoices are retrieved on screen.

**Script.**

```json
{
  "id": "invoice-report-child",
  "name": "Invoice Report Child: Run One Report",
  "version": "1.0.0",
  "params": {
    "portalUrl": "http://localhost:5180",
    "companyCode": "1000",
    "customerCode": "*",
    "billingFrom": "2026-10-01",
    "billingTo": "2026-10-31",
    "runFolder": "tracto/demo/invoice-package/Runs/test"
  },
  "segments": [
    {
      "name": "Run the invoice report and export the list",
      "runtime": "browser",
      "mode": "headed",
      "steps": [
        { "stepNumber": 1, "action": "navigate", "description": "Open the billing portal",
          "parameters": { "url": "${param.portalUrl}/login" } },
        { "stepNumber": 2, "action": "fill", "description": "User name",
          "parameters": { "label": "User name", "value": "${env:GP103_BILLING_USERNAME}" } },
        { "stepNumber": 3, "action": "fill", "description": "Password",
          "parameters": { "label": "Password", "value": "${env:GP103_BILLING_PASSWORD}" } },
        { "stepNumber": 4, "action": "click", "description": "Sign in",
          "parameters": { "role": "button", "name": "Sign in" } },
        { "stepNumber": 5, "action": "wait", "description": "The report page is open",
          "parameters": { "role": "heading", "name": "Invoice report" } },
        { "stepNumber": 6, "action": "fill", "description": "Company code",
          "parameters": { "label": "Company code", "value": "${param.companyCode}" } },
        { "stepNumber": 7, "action": "fill", "description": "Customer code",
          "parameters": { "label": "Customer code", "value": "${param.customerCode}" } },
        { "stepNumber": 8, "action": "fill", "description": "Billing from",
          "parameters": { "label": "Billing from", "value": "${param.billingFrom}" } },
        { "stepNumber": 9, "action": "fill", "description": "Billing to",
          "parameters": { "label": "Billing to", "value": "${param.billingTo}" } },
        { "stepNumber": 10, "action": "click", "description": "Run the report",
          "parameters": { "role": "button", "name": "Run report" } },
        { "stepNumber": 11, "action": "wait", "description": "The results are shown",
          "parameters": { "role": "heading", "name": "Report results" } },
        { "stepNumber": 12, "action": "delay", "description": "Let the audience see the results",
          "parameters": { "ms": "1500" } },
        { "stepNumber": 13, "action": "download", "description": "Export the invoice list",
          "parameters": { "role": "link", "name": "Export CSV", "folder": "${param.runFolder}/reports",
                          "contentType": "text/csv", "storeAs": "list" } }
      ]
    }
  ]
}
```

**How it is called** (by V3, through the sheet service):
```json
POST http://localhost:5090/process/start
{
  "source": { "path": "tracto/demo/invoice-package/Runs/RUN-20261130-081500/invoice-batch.xlsx", "sheet": "Reports" },
  "child": { "artifactId": "invoice-report-child", "version": "latest" },
  "params": { "companyCode": "Company code", "customerCode": "Customer code",
              "billingFrom": "Billing from", "billingTo": "Billing to", "runFolder": "Run folder" },
  "outputs": { "list.path": "List path" },
  "statusColumn": "Status", "messageColumn": "Result", "successMessage": "List downloaded",
  "timeoutSeconds": 180
}
```

**Acceptance criteria.**
1. The validator reports no `ERROR`.
2. Run by hand (Run now with params): the CSV lands in `<runFolder>/reports` and `list.path` is in the run outputs.
3. Run through `/process/start` on a hand-made `Reports` sheet with two rows: both rows `Done`, `List path` filled.
4. A blank customer code is sent as `*` (B3 treats `*` as all customers): the runtime treats an empty `value` as missing and refuses the step.

**Tasks.**
| ID | Task |
|---|---|
| S1.1 | Write the file with the group number; validate with `node .claude/skills/tracto-browser-rpa/scripts/validate.js` |
| S1.2 | Publish `1.0.0`, tag `latest` |
| S1.3 | Run now with params; tune delays |
| S1.4 | Run through the sheet service on a test sheet |

---

## S2 — Script `invoice-docs-child`

| Field | Value |
|---|---|
| Docx steps | 7 |
| Depends on | B4, P3 |
| Builds | `demo/invoice-package/invoice-docs-child_1.0.0.json` |
| Called by | The sheet service, once per row of the `Invoices` sheet (V4) |

**Story.** As the invoice service, I want a browser child that downloads the four documents of one invoice into the invoice's folder, so that each invoice is collected on screen and a failure names the step that failed.

**Script.**
```json
{
  "id": "invoice-docs-child",
  "name": "Invoice Documents Child: Download Four Documents",
  "version": "1.0.0",
  "params": {
    "portalUrl": "http://localhost:5180",
    "invoice": "INV10001",
    "runFolder": "tracto/demo/invoice-package/Runs/test"
  },
  "segments": [
    {
      "name": "Download the documents of one invoice",
      "runtime": "browser",
      "mode": "headed",
      "steps": [
        { "stepNumber": 1, "action": "navigate", "description": "Open the billing portal",
          "parameters": { "url": "${param.portalUrl}/login" } },
        { "stepNumber": 2, "action": "fill", "description": "User name",
          "parameters": { "label": "User name", "value": "${env:GP103_BILLING_USERNAME}" } },
        { "stepNumber": 3, "action": "fill", "description": "Password",
          "parameters": { "label": "Password", "value": "${env:GP103_BILLING_PASSWORD}" } },
        { "stepNumber": 4, "action": "click", "description": "Sign in",
          "parameters": { "role": "button", "name": "Sign in" } },
        { "stepNumber": 5, "action": "navigate", "description": "Open the documents screen",
          "parameters": { "url": "${param.portalUrl}/documents" } },
        { "stepNumber": 6, "action": "fill", "description": "Invoice number",
          "parameters": { "label": "Invoice number", "value": "${param.invoice}" } },
        { "stepNumber": 7, "action": "click", "description": "Open the invoice",
          "parameters": { "role": "button", "name": "Open" } },
        { "stepNumber": 8, "action": "wait", "description": "The invoice exists",
          "parameters": { "role": "heading", "name": "Invoice ${param.invoice}", "timeoutMs": "8000" } },
        { "stepNumber": 9, "action": "download", "description": "Timesheet",
          "parameters": { "role": "link", "name": "Timesheet", "folder": "${param.runFolder}/downloads/${param.invoice}",
                          "contentType": "application/pdf", "timeoutMs": "10000", "storeAs": "timesheet" } },
        { "stepNumber": 10, "action": "download", "description": "Annexure",
          "parameters": { "role": "link", "name": "Annexure", "folder": "${param.runFolder}/downloads/${param.invoice}",
                          "contentType": "application/pdf", "timeoutMs": "10000", "storeAs": "annexure" } },
        { "stepNumber": 11, "action": "download", "description": "Draft Invoice",
          "parameters": { "role": "link", "name": "Draft Invoice", "folder": "${param.runFolder}/downloads/${param.invoice}",
                          "contentType": "application/pdf", "timeoutMs": "10000", "storeAs": "draft" } },
        { "stepNumber": 12, "action": "download", "description": "Final Invoice",
          "parameters": { "role": "link", "name": "Final Invoice", "folder": "${param.runFolder}/downloads/${param.invoice}",
                          "contentType": "application/pdf", "timeoutMs": "10000", "storeAs": "final" } }
      ]
    }
  ]
}
```

**Failing step meaning** (V4 reads the failing step number of the child run):
| Failing step | Meaning | Activity in the exception report |
|---|---|---|
| 1–7 | Portal or sign-in problem | `Sign in` |
| 8 | Invoice not found | `Find invoice` |
| 9, 10, 11, 12 | Timesheet, Annexure, Draft Invoice, Final Invoice missing | `Download <document>` |

These numbers are tied to version 1.0.x of this script. A change to the step order changes the table in V4 in the same commit.

**How it is called** (by V4):
```json
POST http://localhost:5090/process/start
{
  "source": { "path": "tracto/demo/invoice-package/Runs/RUN-20261130-081500/invoice-batch.xlsx", "sheet": "Invoices" },
  "child": { "artifactId": "invoice-docs-child", "version": "latest" },
  "params": { "invoice": "Invoice", "runFolder": "Run folder" },
  "outputs": { "timesheet.path": "Timesheet", "annexure.path": "Annexure", "draft.path": "Draft", "final.path": "Final" },
  "statusColumn": "Status", "doneValues": ["Done", "Exception"],
  "messageColumn": "Result", "successMessage": "Documents downloaded",
  "timeoutSeconds": 240
}
```

**Acceptance criteria.**
1. The validator reports no `ERROR`; a `${param...}` inside `folder` and `name` is substituted (checked in a run).
2. INV10001: four PDFs in `downloads/INV10001`, four paths in the outputs.
3. INV10099: fails at step 8 within about 8 seconds.
4. INV10005: fails at step 10; the Timesheet is in the folder.
5. INV10006: succeeds; the Draft file is 0 bytes (caught by V4, not by the script). If `download` itself refuses a 0-byte file, the failing step is 11 and V4 records "Draft Invoice empty or missing".

**Tasks.**
| ID | Task |
|---|---|
| S2.1 | Write, validate, publish `1.0.0`, tag `latest` |
| S2.2 | Run now for INV10001, INV10099, INV10005, INV10006; record results |
| S2.3 | Find where the failing step number appears: `GET /admin/telemetry/{runId}` (or `/jobs/{runId}/telemetry`) and the batch item `message`; write the field used into V4 |

---

## S4 — Scripts `invoice-main`, `invoice-release-main`, `invoice-open-folder`

| Field | Value |
|---|---|
| Docx steps | 1 (trigger), 15 (release after approval) |
| Depends on | V1 (an endpoint to post to) |
| Builds | Three one-step desktop scripts in `demo/invoice-package/` |

**Story.** As the operator, I want short desktop jobs that start the run, start the release and open the packages folder, so that the Orchestrator shows each start and none of them holds a worker.

The two main jobs read the mail credentials from group `inovice-package` (GP103) and pass them in the body. The worker masks the secret in every log; the invoice service keeps the values in memory only.

**`invoice-main_1.0.0.json`** (started by a schedule or Run now). With `resumeRunId` set, it continues that run instead of starting a new one (V2).
```json
{
  "id": "invoice-main",
  "name": "Invoice Main: Start An Invoice Run",
  "version": "1.0.0",
  "params": { "configPath": "tracto/demo/invoice-package/invoice-config.xlsx", "resumeRunId": "", "serviceUrl": "http://localhost:5185" },
  "segments": [
    { "name": "Start the run", "runtime": "desktop",
      "steps": [
        { "stepNumber": 1, "action": "http.post", "description": "Start the invoice run; this job then ends",
          "parameters": { "url": "${param.serviceUrl}/runs",
                          "body": "{\"configPath\":\"${param.configPath}\",\"resumeRunId\":\"${param.resumeRunId}\",\"mail\":{\"tenantId\":\"${env:GP103_MS_TENANT_ID}\",\"clientId\":\"${env:GP103_MS_CLIENT_ID}\",\"clientSecret\":\"${env:GP103_MS_CLIENT_SECRET}\",\"from\":\"${env:GP103_MAIL_FROM}\"}}",
                          "contentType": "application/json", "storeAs": "run" } } ] }
  ]
}
```

**`invoice-release-main_1.0.0.json`** (queued by the invoice service when the reviewer submits):
```json
{
  "id": "invoice-release-main",
  "name": "Invoice Release Main: Mail Approved Packages",
  "version": "1.0.0",
  "params": { "runId": "", "serviceUrl": "http://localhost:5185" },
  "segments": [
    { "name": "Start the release", "runtime": "desktop",
      "steps": [
        { "stepNumber": 1, "action": "http.post", "description": "Start mail, archive and summary; this job then ends",
          "parameters": { "url": "${param.serviceUrl}/runs/${param.runId}/release",
                          "body": "{\"mail\":{\"tenantId\":\"${env:GP103_MS_TENANT_ID}\",\"clientId\":\"${env:GP103_MS_CLIENT_ID}\",\"clientSecret\":\"${env:GP103_MS_CLIENT_SECRET}\",\"from\":\"${env:GP103_MAIL_FROM}\"}}",
                          "contentType": "application/json", "storeAs": "release" } } ] }
  ]
}
```

**`invoice-mail-test_1.0.0.json`** (used once in V1.6 to prove the app registration; same body shape, posted to `${param.serviceUrl}/mail/test` with `"to": "${env:GP103_MAIL_FROM}"`). It is listed in the group while it is used.

**`invoice-open-folder_1.0.0.json`** (queued by the invoice service after merging):
```json
{
  "id": "invoice-open-folder",
  "name": "Invoice Open Folder",
  "version": "1.0.0",
  "params": { "folder": "H:\\Neelitech\\Slim_RPA-invoice\\tracto\\demo\\invoice-package" },
  "segments": [
    { "name": "Open the packages folder", "runtime": "desktop",
      "steps": [
        { "stepNumber": 1, "action": "app.launch", "description": "Open the folder in Explorer; this job then ends",
          "parameters": { "executable": "explorer.exe", "args": "${param.folder}", "timeoutMs": "10000" } } ] }
  ]
}
```
Explorer expects backslashes in the folder path; the invoice service passes it that way. Explorer often hands the window to its running process and exits, which `app.launch` may report as a failure; if so, use `"executable": "cmd.exe", "args": "/c start \"\" \"${param.folder}\""`.

**How the service queues a job** (V6, V7):
```json
POST http://localhost:5080/jobs
{ "schemaVersion": "1", "scriptArtifactId": "invoice-release-main", "scriptVersion": "latest",
  "triggerType": "Manual", "businessJobId": "RUN-20261130-081500", "params": { "runId": "RUN-20261130-081500" } }
```

**Acceptance criteria.**
1. All scripts validate and are published with `latest`.
2. Each run ends in seconds, `SUCCEEDED`.
3. `invoice-open-folder` opens an Explorer window on the folder and the job ends while the window stays open.
4. The client secret does not appear in the run's step log or outputs.

**Tasks.**
| ID | Task |
|---|---|
| S4.1 | Write and validate the files (`node .claude/skills/tracto-desktop-rpa/scripts/validate.js`) |
| S4.2 | Publish, tag `latest` |
| S4.3 | Run `invoice-open-folder` by hand; switch to the `cmd.exe` form if needed |
| S4.4 | Check which `triggerType` values `POST /jobs` accepts and use the right one in the service |

---

## V1 — Invoice service: skeleton, database, clients and Graph mail

| Field | Value |
|---|---|
| Docx steps | 15, 17, 20 (the mail sending they share) |
| Depends on | P1, P3 (for the live mail test) |
| Builds | `invoice-service/internal/{config,db,store,sheets,orch,mail,xlsx,pdf,api}` |

**Story.** As the builder, I want the service's base (settings, tables, clients for the sheet service, the Orchestrator and Microsoft Graph), so that every later story adds only its own logic.

**What is built.**

Packages:
| Package | Contents |
|---|---|
| `config` | Settings from the environment (P1 table) |
| `db` | `pgxpool`, embedded SQL migrations, schema from `INVOICE_SCHEMA` |
| `store` | Reads and writes of the tables below |
| `sheets` | Client for the sheet service: `Batch(source)` → rows, `Update(source, rows)`, `StartProcess(req)` → batchId, `Process(batchId)` → state and items |
| `orch` | Client for the Orchestrator: `QueueJob(artifact, params, businessJobId)` → runId, `FailedStep(runId)` → step number and error |
| `mail` | Microsoft Graph sending, ported from the SIS integration service (`git show 3a465b1:tracto/integration-service/internal/mail/graph.go`): client-credentials token from `https://login.microsoftonline.com/{tenantId}/oauth2/v2.0/token` with scope `https://graph.microsoft.com/.default`, cached per tenant and client until two minutes before expiry, a `401` clears it and retries once. `Send(creds, Message{To, Subject, HTMLBody, Attachments []{Name, Path}})` posts `POST https://graph.microsoft.com/v1.0/users/{from}/sendMail` with `saveToSentItems: true` and each attachment as a `#microsoft.graph.fileAttachment` with base64 `contentBytes` (Graph's limit for this form is 3 MB per message; an invoice package is far below it, and a larger message is refused with `MAIL_TOO_LARGE`). Graph answers `202`. Errors: `MAIL_AUTH_FAILED` (token refused, or `403` meaning `Mail.Send` consent is missing), `MAIL_SEND_FAILED` (other). The client secret and token never appear in an error or a log line. |
| `xlsx` | Workbook creation with `github.com/xuri/excelize/v2` |
| `pdf` | Wrappers over `github.com/pdfcpu/pdfcpu`: validate, page count, metadata, merge |
| `api` | Router (`net/http`), JSON errors `{ "error": { "code", "message" } }` |

Tables (schema `invoicing`):
| Table | Columns |
|---|---|
| `runs` | `id` pk, `config_path`, `work_folder`, `run_folder`, `started_at`, `finished_at`, `phase`, `state` (`Running`, `AwaitingApproval`, `Completed`, `Failed`), `message`, `current_batch_id`, `docs_retried` bool, `mail_retried` bool, `settings` jsonb (the `Settings` sheet as read), `summary` jsonb |
| `run_reports` | `run_id`, `sheet_row`, `company_code`, `customer_code`, `billing_from`, `billing_to`, `status`, `list_path`, `invoice_count`, `error` |
| `invoices` | `run_id`, `invoice`, `company_code`, `customer_code`, `client`, `sheet_row`, `status`, `failed_activity`, `error`, `error_at`, `attempts`, `timesheet_path`, `annexure_path`, `draft_path`, `final_path`, `package_folder`, `merged_path`, `page_count`, `size_bytes`, `decision` (`Approved`, `Rejected`), `decided_at`, `mail_to`, `mail_status`, `mail_sent_at`, `archive_path`; pk (`run_id`, `invoice`) |
| `exceptions` | `id`, `run_id`, `invoice` (blank for a report-level one), `activity`, `error`, `at` |

Invoice `status` values: `Listed`, `Downloaded`, `Checked`, `Packaged`, `Merged`, `Exception`, `AwaitingReview`, `Approved`, `Rejected`, `Mailed`, `MailFailed`, `Archived`.

**Acceptance criteria.**
1. On start the schema and tables are created; a second start changes nothing.
2. `sheets` and `orch` clients are tested against `httptest` servers that reply like the real ones (reply shapes copied from `sheet-service/internal/process` and the Orchestrator).
3. `pdf` wrapper tests pass on a generated sample PDF.
4. `mail` is tested against an `httptest` Graph: token caching, the `401` retry, the attachment encoding, the `403` message, and that no error text holds the secret.
5. `POST /mail/test` (body: `mail` credentials as in S4, `to`) sends a mail with a small PDF attached; run through `invoice-mail-test`, it arrives in the Outlook mailbox.

**Tasks.**
| ID | Task |
|---|---|
| V1.1 | `config`, `db` with migration `001_initial.sql`, `store` |
| V1.2 | `sheets` client with tests |
| V1.3 | `orch` client with tests (including the failing-step lookup found in S2.3) |
| V1.4 | `xlsx` and `pdf` helpers with tests |
| V1.5 | `api` router, error format, `GET /health` |
| V1.6 | `mail` package ported from the integration service, with tests; `POST /mail/test`; live test through `invoice-mail-test` |

---

## V2 — Invoice service: run start and phase engine

| Field | Value |
|---|---|
| Docx steps | 1 (trigger; capture date, time and run id) |
| Depends on | V1, P2 |
| Builds | `POST /runs`, `GET /runs/{runId}`, `POST /runs/{runId}/resume`, the engine |

**Story.** As the operator, I want a run that starts at once and moves itself through the phases, so that the main job ends immediately and the run carries on in the background.

**API.**
```
POST /runs
{ "configPath": "tracto/demo/invoice-package/invoice-config.xlsx", "resumeRunId": "",
  "mail": { "tenantId": "...", "clientId": "...", "clientSecret": "...", "from": "..." } }
→ 202 { "runId": "RUN-20261130-081500", "state": "Running", "phase": "Reports", "runFolder": "tracto/demo/invoice-package/Runs/RUN-20261130-081500" }
→ 400 { "error": { "code": "CONFIG_INVALID", "message": "Settings: Work folder is empty" } }
→ 400 { "error": { "code": "MAIL_SETTINGS_MISSING", "message": "mail.clientSecret is empty" } }
→ 409 { "error": { "code": "RUN_ACTIVE", "message": "RUN-... is still running" } }

With "resumeRunId": "RUN-..." → 202 { "runId", "phase" }: the run continues from its phase with these mail credentials.

GET /runs/{runId}
→ 200 { "runId", "state", "phase", "startedAt", "finishedAt", "message",
        "counts": { "listed", "downloaded", "merged", "exceptions", "approved", "rejected", "mailed" },
        "invoices": [ { "invoice", "client", "status", "failedActivity", "error" } ] }
```

**What it does on `POST /runs`.**
1. Checks the four `mail` fields are present (their values are never echoed).
2. Reads `Settings`, `Report_Runs` and `Customer_Mapping` through the sheet service `/batch`; rejects a missing sheet, missing header or empty `Work folder`.
3. Makes the run id and folders: `<Work folder>/Runs/<runId>/{reports,downloads}`.
4. Creates `invoice-batch.xlsx` with the sheets `Reports` and `Invoices` and their headers (design, "Batch workbook").
5. Saves the run (`phase` `Reports`) and the settings; keeps the mail credentials in memory against the run id; replies `202`; starts the engine for the run.

**The engine.** One goroutine per active run. A batch phase has a `start` function (writes rows, starts a batch, records `current_batch_id`) and a `finish` function (reads the batch result and decides the next phase); the engine polls `GET /process/{batchId}` every 3 seconds. The other phases run in the service and go straight on.

| Phase | Kind | Next |
|---|---|---|
| `Reports` | Batch (S1) | `Invoices` |
| `Invoices` | Batch (S2) | `InvoicesRetry` if retryable rows, else `Packaging` |
| `InvoicesRetry` | Batch (S2) | `Packaging` |
| `Packaging` (merge, reconcile, report, open folder) | Service | `Review` |
| `Review` (reviewer mail) | Service, mail | `AwaitingApproval` (waits for the approval) |
| `Release` (client mails, one retry) | Service, mail | `Archive` |
| `Archive` | Service | `Summary` |
| `Summary` (summary mail) | Service, mail | `Done` |

- Batch state `Interrupted` or `Stopped`: the engine starts the same batch again, up to two times; then the run is `Failed` with the batch message.
- On service start, every run in a running phase is picked up again (the sheet service skips rows already done). Mail credentials are not stored, so a run whose next phase sends mail waits with the message "Mail credentials needed: run invoice-main with resumeRunId=<runId>"; the release after approval brings its own.
- One run at a time: `POST /runs` is refused while another run is `Running` (the browser worker serves one child at a time).

**Acceptance criteria.**
1. `POST /runs` replies within a second with the run id; the run folder and workbook exist.
2. A bad config path or a missing sheet gives `400` naming it, and no run is saved.
3. Killing and restarting the service mid-phase continues the run; a run that needs mail waits with the message above and continues after `invoice-main` with `resumeRunId`.
4. `GET /runs/{id}` shows phase and counts while it runs.
5. Engine tests with fake `sheets`, `orch` and `mail` clients walk every phase transition.
6. No mail credential value appears in the database, a file or a log line.

**Tasks.**
| ID | Task |
|---|---|
| V2.1 | Config reading and validation |
| V2.2 | Run id, folders, batch workbook creation |
| V2.3 | `POST /runs` (new and resume), `GET /runs/{id}` |
| V2.4 | Engine: phase table, polling, restart of interrupted batches, resume on start, in-memory credentials |
| V2.5 | Engine tests with fakes |

---

## V3 — Invoice service: report batch and list validation

| Field | Value |
|---|---|
| Docx steps | 2, 3, 4 (through S1), 5 (validate the downloaded report) |
| Depends on | V2, S1 |
| Builds | Phase `Reports` start and finish |

**Story.** As the finance team, I want every company's list checked before any document is fetched, so that blank or duplicate invoice numbers never reach the portal.

**Start.** Writes one `Reports` row per `Active` = `Yes` row of `Report_Runs`, with blank dates filled with the previous calendar month and `Run folder` set; starts the S1 batch (request in S1).

**Finish.** For each `Reports` row:
| Check | Failure recorded as |
|---|---|
| Row `Done` and `List path` set | Exception, activity `Download report`, error from `Result` |
| File exists and is not empty | `Validate report`: "Report file missing or empty" |
| Header holds `Invoice` | `Validate report`: "Report has no Invoice column" |
| At least one invoice | `Validate report`: "Report lists no invoices" (a warning, not a failure of the run) |
| No blank invoice number | Each blank line: `Validate report`: "Blank invoice number on line N" |
| No duplicate (within and across reports) | Each extra line: `Validate report`: "Duplicate invoice INV… (also on line N of <file>)" |

- Valid invoices go into `invoices` (`Listed`) and as rows of the `Invoices` sheet (`Invoice`, `Company code`, `Customer code`, `Client`, `Run folder`).
- `run_reports.invoice_count` and the run's `listed` count are recorded.
- A failed report does not stop the others. If no invoice is listed at all, the run goes straight to `Packaging` (which reconciles nothing and reports why) and then on to the summary.

**Acceptance criteria.**
1. With P2 as delivered: two reports (companies 1000 and 2000; 3000 is inactive), nine unique invoices listed (INV10001–10008 and INV10099), and one duplicate exception for the second INV10007 line.
2. A CSV with a blank line: one exception, the other invoices go on.
3. Unit tests on CSV parsing and validation with fixture files.

**Tasks.**
| ID | Task |
|---|---|
| V3.1 | Phase start: rows, date defaulting, batch start |
| V3.2 | CSV reading and the checks above, with tests |
| V3.3 | `Invoices` sheet rows through `/update` |
| V3.4 | Run the phase end to end against the portal |

---

## V4 — Invoice service: document batch, checks, retry and folders

| Field | Value |
|---|---|
| Docx steps | 6, 7 (through S2), 8 (validate availability), 9 (folders and names), 13 (retry, exception folder) |
| Depends on | V3, S2 |
| Builds | Phases `Invoices` and `InvoicesRetry` |

**Story.** As the finance team, I want each invoice's four documents checked, missing ones retried once, and good ones filed under standard names, so that only complete invoices are packaged.

**Start.** Starts the S2 batch (request in S2).

**Finish, per `Invoices` row.**
1. Child failed: read the failing step of the row's child run (`runId` of the batch item) through `orch.FailedStep`. The step numbers are read from the child version that run executed (`orch.RunSteps`): the `wait` on the heading `Invoice ...` and the `download` of each document, found by action and link name. A version slowed with delays (1.0.2: steps 14 and 16, 18, 20, 22) maps the same as 1.0.1 (steps 8 and 9–12); when the script cannot be read or has not those five steps, the 1.0.1 numbers are used.
   - The invoice heading step: `Exception`, activity `Find invoice`, error "Invoice not found in the billing portal". The sheet row's `Status` is set to `Exception` through `/update`, so no retry runs it.
   - A download step: retryable, error "<Document> not available".
   - A step before the invoice heading: retryable, activity `Sign in`, error "Billing portal: <error>".
   - Other steps: retryable, error from the run.
2. Child succeeded: check each of the four files.
| Check | Error |
|---|---|
| Exists | "<Document> missing" |
| Size > 0 | "<Document> is empty" |
| pdfcpu validates it and its page count ≥ 1 | "<Document> is not a readable PDF" |
| Metadata `Subject` = invoice number | "<Document> belongs to <Subject>, not <invoice>" |
| Metadata `Title` = the document name | "<Document> is the wrong document (<Title>)" |
   A row with any failed check is retryable; its `Status` is set to `Retry` through `/update` so the rerun picks it up.
3. Retry (once per run, phase `InvoicesRetry`): before starting, the invoice's `downloads/<invoice>` folder is emptied; then the same S2 batch request is started again; the sheet service runs only rows not `Done` or `Exception`. After the retry, rows still failing become `Exception`, activity `Download documents`.
4. Folders (step 9):
   - Passing invoice: copies to `<Work folder>/Invoice_Packages/<runId>/<invoice>/` as `Timesheet.pdf`, `Annexure.pdf`, `Draft_Invoice.pdf`, `Final_Invoice.pdf`; status `Packaged`.
   - Exception: copies whatever arrived to `<Work folder>/Exceptions/<runId>/<invoice>/` with `error.txt` holding invoice, failed activity, error and time.
5. Every exception is a row in `exceptions` with the time.

**Acceptance criteria.**
1. INV10099: exception `Find invoice`, not retried.
2. INV10005: retried once (two child runs visible), then exception `Download documents` "Annexure not available"; its Timesheet is in its exception folder.
3. INV10006: exception "Draft Invoice is empty" after the retry.
4. INV10001–10004, 10007, 10008: four standard-named files in their package folders.
5. Unit tests for the step mapping and each file check.

**Tasks.**
| ID | Task |
|---|---|
| V4.1 | Batch start and result reading |
| V4.2 | Failing-step mapping |
| V4.3 | File checks with pdfcpu, with tests on good, empty, corrupt and wrong-metadata files |
| V4.4 | Status writes (`Exception`, `Retry`) through `/update` |
| V4.5 | Retry phase |
| V4.6 | Package and exception folders, `error.txt` |

---

## V5 — Invoice service: merge and merged-file checks

| Field | Value |
|---|---|
| Docx steps | 10 (merge in a fixed order, name by invoice), 11 (document-level checks) |
| Depends on | V4 |
| Builds | Phase `Packaging`, part 1 |

**Story.** As the client, I want one PDF per invoice with its documents in a fixed order, so that I receive a single complete package.

**What it does, per `Packaged` invoice.**
1. Merge with pdfcpu (`api.MergeCreateFile`) in the order Timesheet, Annexure, Draft Invoice, Final Invoice, into `<package folder>/<invoice>.pdf`. Merged metadata: `Subject` = invoice number, `Title` = `Invoice package <invoice>`.
2. Check: pdfcpu validates it; page count = sum of the four documents' page counts; size > 0.
3. Pass: status `Merged`, `merged_path`, `page_count`, `size_bytes` saved. Fail: `Exception`, activity `Merge`, the error; the package folder is copied to the exception folder.

Merging and checking take milliseconds per invoice and run inside the service; no job is queued for them.

**Acceptance criteria.**
1. Each merged PDF opens and shows the four documents in order.
2. Page count equals the sum.
3. A test with a corrupt input file gives a `Merge` exception, not a crash.

**Tasks.**
| ID | Task |
|---|---|
| V5.1 | Merge and check, with tests |
| V5.2 | Status, paths and exceptions |

---

## V6 — Invoice service: reconciliation, exception report, open folder

| Field | Value |
|---|---|
| Docx steps | 12 (reconciliation), 13 (exception capture), 14 (Excel exception report) |
| Depends on | V5, S4 |
| Builds | Phase `Packaging`, part 2 |

**Story.** As the finance team, I want a reconciliation of the report against the packages and an Excel report of every success and failure, so that I can see the run is complete.

**Reconciliation.** For the run: every invoice from the reports (including the duplicates' first line) against the merged packages in `Invoice_Packages/<runId>/`.
| Result | Meaning |
|---|---|
| Matched | In a report, merged package exists |
| Missing package | In a report, no merged package; reason from the invoice's exception |
| Unmatched | A merged package with no report line (found by listing the folder) |

**`<run folder>/Exception_Report.xlsx`** (excelize):
| Sheet | Columns |
|---|---|
| `Summary` | Run id, Started, Reports run, Invoices listed, Merged, Exceptions, Matched, Missing package, Unmatched |
| `Processed` | Invoice, Company code, Customer code, Client, Pages, Size (KB), Merged file |
| `Exceptions` | Invoice, Failed activity, Error, Time |
| `Reconciliation` | Invoice, Result, Reason |

**Open folder.** Queues `invoice-open-folder` with `folder` = `<Work folder>\Invoice_Packages\<runId>` (backslashes) through `orch.QueueJob`. The service does not wait for it.

**Acceptance criteria.**
1. With the planted data: Matched 6 (INV10001–10004, 10007, 10008), Missing package 3 (INV10005, 10006, 10099), Unmatched 0.
2. The workbook opens in Excel with the four sheets.
3. Explorer opens on the packages folder; the run goes on to `Review` at once.

**Tasks.**
| ID | Task |
|---|---|
| V6.1 | Reconciliation with tests |
| V6.2 | Exception report workbook |
| V6.3 | Queue the open-folder job |

---

## V7 — Invoice service: approval page and reviewer mail

| Field | Value |
|---|---|
| Docx steps | 15 (send packages and summary to a reviewer; approve or reject; only approved go on) |
| Depends on | V6 |
| Builds | Phase `Review`, the approval page, `POST /runs/{id}/approval` |

**Story.** As the reviewer, I want a page listing the run's packages with their summary, where I approve or reject each, so that only approved packages are sent to clients.

**Reviewer mail.** Sent by the service through `mail.Send` (V1) from the Outlook mailbox: `To` = Reviewer email, `Subject` = `Invoice packages awaiting review - <runId>`, HTML body with the counts from the summary and the link `<INVOICE_PUBLIC_URL>/runs/<runId>/approval`, `Exception_Report.xlsx` attached. A send failure is retried once after 30 seconds; if it fails again the run stays in `Review` with the error as its message, and `invoice-main` with `resumeRunId` sends it again. Merged invoices are set to `AwaitingReview`; the run's state becomes `AwaitingApproval`.

**Approval page.** `GET /runs/{runId}/approval`, server-rendered with `html/template`, same look as the portal.
```
Invoice packages for review                      RUN-20261130-081500
Listed 9   Merged 6   Exceptions 3   [Exception report]

| Invoice  | Client            | Pages | Size   | Package   | Decision            |
| INV10001 | Astqeria Logixtics | 5     | 48 KB  | [View PDF]| (o) Approve ( ) Reject |
| ...                                                                        |

Exceptions (not for review): INV10005 Annexure not available, ...
                                                              [Submit decisions]
```
- `View PDF` opens `GET /runs/{runId}/packages/{invoice}.pdf` (served from `merged_path`, `application/pdf`, inline).
- `Exception report` downloads `Exception_Report.xlsx`.
- Submit requires a decision for every package; otherwise the page shows "Choose Approve or Reject for every package".
- After submit the page shows the decisions read-only and "Submitted at <time>"; a second submit is refused.

**`POST /runs/{runId}/approval`** (form post from the page, or JSON):
```json
{ "decisions": { "INV10001": "Approved", "INV10002": "Rejected" } }
```
→ saves `decision`, `decided_at`, statuses `Approved`/`Rejected`; queues `invoice-release-main` with `{ "runId": "<runId>" }` (request in S4); redirects to the page (form) or `202` (JSON).

**Acceptance criteria.**
1. The Outlook mailbox receives the reviewer mail with a working link and the exception report attached.
2. The page lists the six merged packages; each PDF opens.
3. Submit with a missing decision is refused; a full submit queues `invoice-release-main`, visible in the Orchestrator.
4. A second submit gives `409`.

**Tasks.**
| ID | Task |
|---|---|
| V7.1 | Reviewer mail through `mail.Send`, with its retry |
| V7.2 | Approval page template and handler |
| V7.3 | PDF and report download handlers |
| V7.4 | Submit handler, validation, release job queueing |
| V7.5 | Handler tests |

---

## V8 — Invoice service: release, client mail and delivery status

| Field | Value |
|---|---|
| Docx steps | 16 (recipient from the mapping), 17 (one mail per invoice, PDF attached), 18 (delivery status, retry) |
| Depends on | V7 |
| Builds | `POST /runs/{runId}/release`, phase `Release` |

**Story.** As the client, I want to receive my invoice package by mail, with the invoice number in the subject, and the team wants a record of every mail sent.

**`POST /runs/{runId}/release`** (called by `invoice-release-main`, body `{ "mail": { ... } }` as in S4): `202 { "runId", "phase": "Release" }`; `409` unless the run is `AwaitingApproval` with decisions submitted; `400 MAIL_SETTINGS_MISSING` without the mail credentials.

**What it does**, for each `Approved` invoice, one at a time:
1. Look up `Customer_Mapping` by company code and customer code. No row: `Exception`, activity `Find recipient`, "No client email for <company>/<customer>".
2. Build the mail: `To` = client email (the personal Gmail address), `Subject` and body from the `Settings` templates with `{invoice}`, `{client}`, `{period}` replaced, attachment `<invoice>.pdf` from `merged_path`.
3. Send through `mail.Send` from the Outlook mailbox. Graph `202` → `Mailed`, `mail_to`, `mail_sent_at` (the time Graph accepted it). Error → `MailFailed` with the error.
4. After all invoices, every `MailFailed` invoice is sent once more after 30 seconds; still failing → exception `Send mail`.

Graph's `202` means the message was accepted for delivery; a later bounce arrives in the Outlook mailbox and is not read by the service.

**Acceptance criteria.**
1. Each approved, mapped invoice arrives in the Gmail inbox from the Outlook address with its PDF; the subject holds the invoice number.
2. INV10008 (no mapping): exception `Find recipient`, no mail.
3. Rejected invoices get no mail.
4. `invoices` holds recipient, sent time and status for each.
5. A test with a fake Graph that fails once then succeeds gives `Mailed` after the retry.

**Tasks.**
| ID | Task |
|---|---|
| V8.1 | Release endpoint, state and credential checks |
| V8.2 | Mapping lookup and template filling, with tests |
| V8.3 | Sending loop, status recording and the retry, with fake-Graph tests |

---

## V9 — Invoice service: archive and execution summary

| Field | Value |
|---|---|
| Docx steps | 19 (archive by client, invoice and date; keep logs), 20 (execution summary to the internal team) |
| Depends on | V8 |
| Builds | Phases `Archive` and `Summary` |

**Story.** As the internal team, I want every file of the run archived in a fixed tree and a summary mail at the end, so that I know what happened without opening anything.

**Archive.**
- Each invoice with a package (mailed, rejected or failed to mail): its package folder (four originals and the merged PDF) is moved to `<Work folder>/Archive/<client>/<invoice>/<yyyy-mm-dd>/`; `archive_path` saved; status `Archived` (decision and mail status kept).
- The run's `invoice-batch.xlsx`, `reports/`, `Exception_Report.xlsx` (regenerated now with mail results: `Processed` gains Decision, Mailed to, Sent at) are copied to `<Work folder>/Archive/_reports/<yyyy-mm-dd>/<runId>/`.
- The `Exceptions/<runId>/` folder stays in place and is listed in the summary.
- The run folder stays as the run's audit log; the Orchestrator keeps the run and step logs.

**Summary.** One mail through `mail.Send` from the Outlook mailbox to the Internal team email (the same Outlook mailbox), with the archived `Exception_Report.xlsx` attached:
```
Subject: Invoice run RUN-20261130-081500 completed
Invoices identified: 9
Processed successfully: 6
Approved / rejected: 5 / 1
Emails sent: 4
With exceptions: 4
Total processing time: 14 min 32 s
Archive: tracto\demo\invoice-package\Archive
Exception report: tracto\demo\invoice-package\Archive\_reports\2026-11-30\RUN-20261130-081500\Exception_Report.xlsx
```
A send failure is retried once after 30 seconds; if it fails again the run ends `Completed` with the message "Summary mail not sent: <error>". Then `finished_at` and the summary are saved.

**Acceptance criteria.**
1. The archive tree matches the layout above; nothing is left in `Invoice_Packages/<runId>/`.
2. The summary arrives in the internal team mailbox with correct counts and the total time from start to the summary.
3. `GET /runs/{id}` shows `Completed` with the summary.

**Tasks.**
| ID | Task |
|---|---|
| V9.1 | Archive moves and copies, with tests on a temp folder |
| V9.2 | Final exception report with mail results |
| V9.3 | Summary text and mail through `mail.Send` |
| V9.4 | Run completion |

---

## D1 — Schedule, rehearsal and demo runbook

| Field | Value |
|---|---|
| Docx steps | 1–20 |
| Depends on | all |
| Builds | Orchestrator schedule, `tracto/docs/invoice-package-demo/runbook.md`, a reset script |

**Story.** As the presenter, I want a schedule, a tested full run and a runbook, so that the demo runs the same way every time.

**What is built.**
- Schedule through `POST /admin/schedules`:
```json
{ "cronExpression": "0 9 1 * *", "timeZone": "Asia/Kolkata", "artifactId": "invoice-main", "version": "latest",
  "params": { "configPath": "tracto/demo/invoice-package/invoice-config.xlsx" }, "overlapPolicy": "skip", "enabled": false }
```
  Disabled by default; the demo uses Run now, and the schedule is shown as the monthly trigger.
- `demo/invoice-package/reset-demo.ps1`: empties `tracto\demo\invoice-package\Runs`, `Invoice_Packages`, `Exceptions`, `Archive` (after showing what it removes), leaves `invoice-config.xlsx`.
- `runbook.md`: before the demo (services, the Outlook and Gmail inboxes open, reset), the run with what to point out at each phase, the approval, and what to show at the end.

**Acceptance criteria.**
1. Two full runs in a row from a reset give the same counts as V6 and V9.
2. A service restart in the middle of the documents phase is recovered by the run.
3. No credential value in any file, log or mail.

**Tasks.**
| ID | Task |
|---|---|
| D1.1 | Create the schedule |
| D1.2 | Reset script |
| D1.3 | Full rehearsal; fix what it finds |
| D1.4 | Runbook |
