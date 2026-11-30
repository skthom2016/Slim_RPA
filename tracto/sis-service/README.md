# sis-service

Created: 2026-11-30 | Last updated: 2026-11-30

The SIS payment advice flows of the mock demo, and the demo reconciler. Design and contracts: `tracto/docs/SIS/mock-demo-design.md`. Stories: `tracto/docs/SIS/mock-demo-stories.md`.

Run: `go run .` (port `5120`). Test: `go test ./...`.

## Settings

Environment variables or a `.env` file next to the executable or in the working directory (`.env.example` lists them). Credentials are not settings: a main job passes them with each start call, and the service keeps them in memory for that batch only.

## Calls

| Call | Meaning |
|---|---|
| `POST /maildispatch/start` | Flow 2: read the entity mailboxes, file each PDF, raise a work item per PDF |
| `POST /padvice/start` | Flow 4: extract each pending PDF, write the per-document and consolidated workbooks |
| `POST /bankcheck/start` | Flow 1: check which statements have arrived, retry, download and convert the available ones |
| `POST /carun/start` | Flow 5: download invoices and unapplied receipts, match, post receipts, write reports |
| `POST /demochain/start` | The four flows in order; stops at the first one that ends with a failed or held item |
| `GET /batches`, `GET /batches/{id}` | Batches with an item per entity or document, each with status, reason and attempts |
| `POST /mail/test` | Check that each mailbox in the credentials can sign in |

A start call takes `{"date":"yyyy-MM-dd","entities":["DEMOIN"],"force":false,"credentials":{...}}` and answers at once with `{"accepted":true,"batchId":"..."}`, `409 BUSY` when the flow is running, or `400` with `INVALID_BODY`, `INVALID_DATE`, `INVALID_ENTITY` or `CREDENTIAL_MISSING`. An empty date means today, and no entities means all.

## Packages

| Package | Holds |
|---|---|
| `internal/flows` | The four flows |
| `internal/recon` | Matching of deposits, advices and invoices |
| `internal/extract` | The extraction service client (live) and the stub |
| `internal/mapping` | Extraction result to the 24-column or 15-column table |
| `internal/integ`, `internal/fusion` | Clients of the integration service and of the Fusion reports |
| `internal/store` | Batches, kept in memory and written to PostgreSQL |
| `internal/sheetsvc`, `internal/cfg` | The sheet service client and the configuration workbooks read through it |
| `internal/xl` | Reads and writes the service's own output workbooks (the sheet service cannot yet create a workbook, write typed cells or append) |

## Extraction mode

`EXTRACTION_MODE=live` calls the extraction service at `EXTRACTION_URL` with `EXTRACTION_PROMPT_ID`. `stub` answers from the scenario file, keyed by the content hash of each generated PDF, and states the mode in the batch result. The reply keys the service is assumed to use are in `mock-demo-design.md`; only `internal/extract` changes if they differ.
