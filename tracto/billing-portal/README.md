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

| Route | Does |
|---|---|
| `GET /health` | `{"status":"ok"}` |
