# billing-portal

Created: 2026-11-30 | Last updated: 2026-11-30

The demo web application that stands in for SAP in the invoice package demo (`tracto/docs/invoice-package-demo/`): a sign-in page, an invoice report with a CSV export, and an invoice documents page whose four PDFs (Timesheet, Annexure, Draft Invoice, Final Invoice) are generated on download from invented invoice data.

Run: `go run .` (port `5180`). Test: `go test ./...`.

## Settings

Read from environment variables; at start the portal also loads `.env` from the folder of the executable and then from the working directory (`BILLING_ENV_FILE` names another file). A real environment variable overrides the same name in the file. Copy `.env.example` to `.env`; `.env` is git-ignored.

| Variable | Use |
|---|---|
| `BILLING_PORT` | listening port (default `5180`) |
| `BILLING_USERNAME`, `BILLING_PASSWORD` | the portal's sign-in; the same values as the Orchestrator group variables `GP103_BILLING_USERNAME` and `GP103_BILLING_PASSWORD` |

## Routes

Every page except sign-in needs a session; without one it redirects to `/login`. Elements are named for the browser scripts: fields by their label, buttons and links by their text.

| Route | Does |
|---|---|
| `GET /login`, `POST /login` | Sign-in form: `User name`, `Password`, button `Sign in`. Success sets an `HttpOnly` session cookie (8 hours, in memory) and redirects to `/report`. |
| `POST /logout` | Ends the session |
| `GET /report`, `POST /report` | Heading `Invoice report`; fields `Company code`, `Customer code` (blank or `*` = all), `Billing from`, `Billing to` (`yyyy-mm-dd`); button `Run report`. Results under the heading `Report results`, with a link `Export CSV`. |
| `GET /report/export` | The list as CSV (`invoice-list-<company>.csv`): `Invoice,Company code,Customer code,Client,Invoice date,Amount` |
| `GET /documents` | Heading `Invoice documents`; field `Invoice number`, button `Open`. A known invoice shows the heading `Invoice <number>` and links `Timesheet`, `Annexure`, `Draft Invoice`, `Final Invoice`; an unknown one shows `Invoice <number> not found`. |
| `GET /documents/{invoice}/{doc}.pdf` | `doc` is `timesheet`, `annexure`, `draft` or `final`; sent as `<invoice>_Timesheet.pdf`, `_Annexure.pdf`, `_Draft_Invoice.pdf`, `_Final_Invoice.pdf`. Each PDF's Subject is the invoice number and its Title the document name. |
| `GET /health` | `{"status":"ok"}` |

## Data

`internal/data` holds a fixed seed: three companies (1000 India, 2000 UAE, 3000 UK), five clients and ten invoices dated in the calendar month before the portal started. Planted faults for the demo's exception paths:

| Invoice | Fault |
|---|---|
| INV10099 | In the report, unknown to the documents page |
| INV10005 | No Annexure |
| INV10006 | Draft Invoice is a 0-byte file |
| INV10007 | Written twice in the report export |
| INV10008 | Customer C003 is left out of the demo's customer mapping |

To look at the documents of INV10001: `DOCS_SAMPLE_DIR=<folder> go test ./internal/docs -run TestWriteSamples`.
