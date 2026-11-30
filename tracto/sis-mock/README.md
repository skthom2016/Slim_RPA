# SIS mock demo: mock Oracle Fusion and demo data

Created: 2026-11-30 | Last updated: 2026-11-30

One Go module (`tracto/sis-mock`, Go 1.26) with the mock Oracle Fusion application and the generators of the demo data. The contracts are in `tracto/docs/SIS/mock-demo-design.md`.

| Part | Folder | Port |
|---|---|---|
| Mock Oracle Fusion | `mock-fusion/` | 5130 (`MOCK_FUSION_PORT`) |
| Scenario, generators, sender, validator | `demo-data/` | none |
| Configuration workbooks (committed, synthetic) | `config/` | none |

Ports 5080, 5090, 4000, 3000 and 8080 are not used. Tests and smoke runs use 5131.

## Settings

Read from environment variables and a `.env` file in the working directory or up to three folders above it (a real variable wins). `.env.example` lists every variable; `.env` is git-ignored.

| Variable | Used by | Meaning |
|---|---|---|
| `DATABASE_URL` | mock-fusion | PostgreSQL connection string |
| `MOCK_FUSION_SCHEMA` | mock-fusion | schema (default `mockfusion`), created by an embedded migration |
| `MOCK_FUSION_PORT` | mock-fusion | default 5130 |
| `FUSION_USER`, `FUSION_PASSWORD` | mock-fusion | basic sign-in of the API and the page |
| `MOCK_FUSION_CONFIG_DIR` | mock-fusion | folder with `bankmaster.xlsx` (default `config`) |
| `MOCK_FUSION_SCENARIO_DIR` | mock-fusion | generated Fusion files (default `demo-data/out/fusion`) |
| `GMAIL_USER`, `GMAIL_APP_PASSWORD`, `OUTLOOK_TENANT_ID`, `OUTLOOK_CLIENT_ID`, `OUTLOOK_CLIENT_SECRET`, `OUTLOOK_MAILBOX` | send | mailbox credentials of the sender |

## Generate the demo data

```
go run ./demo-data/cmd/validate      # checks scenario.json
go run ./demo-data/cmd/gen           # writes demo-data/out/ and the workbooks in config/
```

`demo-data/out/` (git-ignored) holds `mails/<gmail|outlook>/<n>_<name>.pdf` and `mails.txt`, `fusion/<entity>/{bankstatement,outstanding_report,unapplied}.xml`, `fusion/manifest.json` and `expected.json` (the expected outcome per mail and per deposit). Output is deterministic. `scenario.json` is the single source: change an amount there and regenerate.

## Run mock Fusion

```
go run ./mock-fusion
```

Open `http://localhost:5130/` (sign in with `FUSION_USER` and `FUSION_PASSWORD`). The page uploads reports, lists and removes uploads, loads the scenario files (**Load scenario data**) and lists receipts. API: `POST /uploads`, `GET /uploads`, `DELETE /uploads/{id}`, `POST /admin/load-scenario`, `POST /admin/reset`, `GET /reports/{bank-statement,bank-statement-check,outstanding,unapplied}`, `POST /receipts`, `GET /receipts`, `GET /entities`, `GET /healthz` (no sign-in).

Statement report: `from` and `to` select uploads whose date is in the range or whose statement period lies inside it.

## Send the demo mails

```
go run ./demo-data/cmd/send -dry-run          # prints what would be sent
go run ./demo-data/cmd/send                   # all ten mails
go run ./demo-data/cmd/send -only 1,2,3       # some mails
```

Mails for the Gmail mailbox are sent from the Outlook mailbox through Microsoft Graph (application token); mails for the Outlook mailbox are sent from the Gmail mailbox through Gmail SMTP. Credentials are read from the environment only and never printed.

## Tests

```
go vet ./...
go test ./...
```

The mock Fusion tests need PostgreSQL (`DATABASE_URL`). Each test creates a scratch schema with a unique name and drops it afterwards; they skip when the database is not reachable.
