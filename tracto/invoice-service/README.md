# invoice-service

Created: 2026-11-30 | Last updated: 2026-11-30

Makes every decision of the invoice package demo (`tracto/docs/invoice-package-demo/`): starts the browser children through the sheet service, validates reports and documents, retries, files, merges and reconciles, writes the exception report, serves the approval page, sends mail through Microsoft Graph, archives and reports.

Run: `go run .` (port `5185`). Test: `go test ./...`.

## Settings

Read from environment variables; at start the service also loads `.env` from the folder of the executable and then from the working directory (`INVOICE_ENV_FILE` names another file). A real environment variable overrides the same name in the file. Copy `.env.example` to `.env`; `.env` is git-ignored.

| Variable | Use |
|---|---|
| `INVOICE_PORT` | listening port (default `5185`) |
| `DATABASE_URL` | PostgreSQL database holding the runs |
| `INVOICE_SCHEMA` | schema for the service's tables (default `invoicing`) |
| `SHEET_SERVICE_URL` | the sheet service (default `http://127.0.0.1:5090`) |
| `ORCHESTRATOR_URL` | the Orchestrator (default `http://127.0.0.1:5080`) |
| `INVOICE_PUBLIC_URL` | the address put in the reviewer mail for the approval page (default `http://localhost:5185`) |

Mail credentials are not settings of the service. `invoice-main` and `invoice-release-main` read them from the Orchestrator group `inovice-package` (GP103) and pass them with each request; the service keeps them in memory only.

## Packages

| Package | Contents |
|---|---|
| `config` | Settings from the environment |
| `pg`, `pg/pgtest` | PostgreSQL pool, embedded migrations (`migrations/invoicing`), throwaway schemas for tests |
| `store` | Runs, reports, invoices and exceptions |
| `sheets` | Sheet service client: rows, cell updates, `/process` batches |
| `orch` | Orchestrator client: queue a job, find the step a child run failed at (from `GET /admin/logs/{runId}`) |
| `mail` | Microsoft Graph sending (client credentials, `Mail.Send`), ported from the SIS integration service |
| `pdf` | pdfcpu: check a PDF (pages, size, Subject, Title), merge, set properties |
| `xlsx` | excelize: write and read workbooks |
| `api` | HTTP routes; errors are `{"error":{"code","message"}}` |

Tests: `go test ./...`. The `store` tests need PostgreSQL (`TEST_DATABASE_URL` or `DATABASE_URL`, from the environment or a `.env` up the folder tree) and run in throwaway schemas; without it they are skipped. Live checks start the service with `go run .`.

## Routes

| Route | Does |
|---|---|
| `GET /health` | `{"status":"ok"}` |
| `POST /mail/test` | Body `{"mail":{tenantId, clientId, clientSecret, from}, "to": "..."}` (`to` defaults to `from`). Sends one mail with a small PDF attached through Graph, to prove the app registration. Errors: `400 MAIL_SETTINGS_MISSING`, `502 MAIL_AUTH_FAILED` (wrong tenant, client or secret, or no `Mail.Send` consent), `502 MAIL_SEND_FAILED`. |
