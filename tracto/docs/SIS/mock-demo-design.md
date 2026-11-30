# SIS mock demo: services and contracts

Created: 2026-11-30 | Last updated: 2026-11-30

How the services of the mock demo fit together and the exact calls between them. The stories are in [mock-demo-stories.md](mock-demo-stories.md).

## Services

| Service | Folder | Port | Holds |
|---|---|---|---|
| Integration service | `tracto/integration-service` | 5110 | General capabilities any flow can use: mail read, send and save, file operations inside one root folder, work items, the processed-message record |
| SIS service | `tracto/sis-service` | 5120 | The flows (`/maildispatch/start`, `/padvice/start`, `/bankcheck/start`, `/carun/start`) and the demo reconciler. Calls the integration service, mock Fusion and the extraction service |
| Mock Fusion | `tracto/sis-mock/mock-fusion` | 5130 | The mock Oracle Fusion reports, upload page and receipts |
| Demo data | `tracto/sis-mock/demo-data` | none | The scenario file and the generators (PDFs, Fusion XML, configuration workbooks, mail pack) and the mail sender |
| Extraction service | outside this repository | 8080 | PDF to fields. Called by the SIS service |
| Sheet service | `tracto/sheet-service` | 5090 | Unchanged. The SIS service reads the configuration workbooks (entities, settings, customer aliases) through it; the SIS service writes its own output workbooks itself, because the sheet service cannot yet create a workbook, write typed dates and numbers or append |

Every Go service uses only its own `go.mod`, reads its settings from environment variables and a `.env` file next to the executable or in the working directory (a real environment variable wins), and has a `.env.example` listing every variable with a placeholder. `.env` is git-ignored.

## Conventions

- JSON in and out. A failure is `{"error":{"code":"...","message":"..."}}` with a matching HTTP status. A message never holds a credential or a request body.
- `GET /healthz` on every service answers `{"status":"ok"}`.
- A date folder is `dd MMM yyyy` (for example `27 Nov 2026`); a time in a file name is `dd MMM yyyy HH mm ss`.
- Credentials are never stored by a service. A main job passes them in the body of a start call; the SIS service keeps them in memory for that batch and forwards them to the integration service and mock Fusion in each call.

## Settings

| Variable | Service | Meaning |
|---|---|---|
| `INTEGRATION_PORT` | integration | default 5110 |
| `DATABASE_URL`, `INTEGRATION_SCHEMA` | integration | PostgreSQL and the schema (default `integration`) |
| `SIS_DEMO_ROOT` | integration, sis, demo-data | the run data folder; every file call stays under it |
| `SIS_PORT` | sis | default 5120 |
| `SIS_SCHEMA` | sis | schema for the batch, item and run tables (default `sis_demo`) |
| `INTEGRATION_URL`, `MOCK_FUSION_URL`, `SHEET_SERVICE_URL` | sis | the other services' addresses (the sheet service default is `http://127.0.0.1:5090`) |
| `EXTRACTION_URL`, `EXTRACTION_PROMPT_ID`, `EXTRACTION_API_KEY` | sis | the extraction service address, the prompt id for payment advices and its key if it needs one |
| `EXTRACTION_MODE` | sis | `live` or `stub` |
| `SIS_CONFIG_DIR` | sis | folder of the configuration workbooks (default `tracto/sis-mock/config`) |
| `SIS_SCENARIO` | sis | path of `scenario.json`, used by the stub extractor |
| `SIS_TIMEZONE` | integration, sis | zone of the date folders (default `Asia/Kolkata`) |
| `MOCK_FUSION_PORT`, `DATABASE_URL`, `MOCK_FUSION_SCHEMA` | mock Fusion | default 5130, schema `mockfusion` |
| `FUSION_USER`, `FUSION_PASSWORD` | mock Fusion | the mock's own sign-in |
| `MOCK_FUSION_CONFIG_DIR` | mock Fusion | the folder of the configuration workbooks, for the bank account list |
| `MOCK_FUSION_SCENARIO_DIR` | mock Fusion | the folder `Load scenario data` reads (`manifest.json` and the XML files written by the generator); default `sis-mock/demo-data/out/fusion` |
| `BANKCHECK_RETRY_SECONDS` | sis | optional; overrides the bank check retry interval of `masterconfig.xlsx` (used by the rehearsal) |

## Credential block

Each start call of the SIS service takes `credentials` in its body. Only the parts a flow needs are required.

```json
{
  "credentials": {
    "gmail":   { "user": "", "appPassword": "" },
    "outlook": { "tenantId": "", "clientId": "", "clientSecret": "", "mailbox": "" },
    "fusion":  { "user": "", "password": "" },
    "extraction": { "apiKey": "" }
  }
}
```

The SIS service turns a mailbox credential into the integration service's `account` object:

```json
{ "name": "gmail", "kind": "imap",
  "imap":  { "host": "imap.gmail.com", "port": 993, "smtpHost": "smtp.gmail.com", "smtpPort": 465, "user": "", "password": "" } }
{ "name": "outlook", "kind": "graph-app",
  "graph": { "tenantId": "", "clientId": "", "clientSecret": "", "mailbox": "" } }
```

## Integration service

| Call | Body | Reply |
|---|---|---|
| `POST /mail/test` | `{account}` | `{"ok":true}` or an error `AUTH_FAILED`, `MAIL_UNREACHABLE` |
| `POST /mail/fetch` | `{account, folder:"Inbox", max:100, subjectContains:"", sinceDays:0}` | `{messages:[{id, messageId, from, subject, date, body, attachments:[{name, size, type}]}]}` oldest first. A message already in the processed record is not returned. `subjectContains` (case-insensitive) and `sinceDays` narrow the list so other mail in the mailbox is not read |
| `POST /mail/save` | `{account, id, what:"attachments"\|"eml", folder}` | `{files:[{name, original, path, size, sha256}]}`; `folder` is under `SIS_DEMO_ROOT` |
| `POST /mail/processed` | `{account:"gmail", id}` | `{"ok":true}`; records the message as processed |
| `POST /mail/send` | `{account, to:[], cc:[], subject, body, attachments:[path], replyToId}` | `{"ok":true}` |
| `POST /files/exists` | `{path}` | `{exists, isDir, size}` |
| `POST /files/list` | `{path, pattern}` | `{entries:[{name, path, isDir, size}]}` |
| `POST /files/mkdirs` | `{paths:[]}` | `{created:[]}` |
| `POST /files/copy` | `{from, to, overwrite:false}` | `{to}`; the name used when the target exists |
| `POST /files/move` | `{from, to}` | `{to}` |
| `POST /files/delete` | `{path}` | `{"ok":true}` |
| `POST /files/hash` | `{path}` | `{sha256}` |
| `POST /workitems/add` | `{queue, key, payload}` | `{id, created}`; `created` is false when the key exists in the queue |
| `POST /workitems/claim` | `{queue, status:"Pending", limit}` | `{items:[...]}` and each moves to `Running` |
| `POST /workitems/update` | `{id, status, reason, attemptsDelta}` | `{"ok":true}` |
| `POST /workitems/list` | `{queue, status}` | `{items:[{id, queue, key, status, attempts, reason, payload}]}` |
| `POST /workitems/reset` | `{queue}` | `{"ok":true}`; clears the queue and the processed record |

The `imap` account object also takes the test-only fields `tls` and `smtpTls` (`tls`, `starttls`, `none`, `insecure`); `none` and `insecure` are refused unless the host is `127.0.0.1`, `localhost` or `::1`. An empty `imap.user` sends without sign-in. A message `id` is its Message-ID header on IMAP and the immutable Graph id on Graph. `/mail/save` writes a whole message as `message.eml` (numbered on a collision). `/files/move` and `/files/copy` never overwrite and return the name used. `/workitems/reset` also clears the processed-message record.

A path outside `SIS_DEMO_ROOT`, or with `..`, gives `PATH_NOT_ALLOWED`. Work item statuses are `Pending`, `Running`, `Done`, `Failed`, `Held`, `Duplicate`.

## Mock Fusion

Basic sign-in with `FUSION_USER` and `FUSION_PASSWORD` on every call except `/healthz`.

| Call | Meaning |
|---|---|
| `POST /uploads` (multipart: `kind`, `entity`, `date`, `file`) | `kind` is `bank-statement`, `outstanding` or `unapplied`; date is `yyyy-MM-dd`. Validates the XML and stores it |
| `GET /uploads` | the list |
| `DELETE /uploads/{id}` | remove one |
| `POST /admin/load-scenario` | uploads every generated file of the scenario from `sis-mock/demo-data/out/fusion/` |
| `POST /admin/reset` | clears uploads and receipts |
| `GET /reports/bank-statement?entity=&from=&to=` | the stored statement XML for that entity whose date, or whose statement period, lies in the range, as `application/xml` |
| `GET /reports/bank-statement-check?entity=&from=&to=` | one row per bank account of the entity with `AVAILABLE` `Y` or `N` |
| `GET /reports/outstanding?entity=&asOf=` | the latest stored outstanding XML dated on or before `asOf` (the latest overall when empty) |
| `GET /reports/unapplied?entity=&date=` | the latest stored unapplied XML dated on or before `date` (the latest overall when empty) |
| `POST /receipts` | `{number, date, entity, customer, amount, utr, bankAccount, applications:[{invoice, amount}]}` → `{stored:true}` or `{alreadyExists:true}` |
| `GET /receipts?entity=` | the list as JSON; the page `/` shows uploads and receipts. `GET /entities` lists the entities of the bank master |

XML shape: root `DATA_DS`, parameters first as elements (`P_LE_NAME`, `P_BANK_NAME`, `P_START_DATE`, `P_END_DATE` for the check report; `P_ORG_ID`, `P_AS_OF_DATE` for outstanding; `P_LEGAL_ENTITY` for unapplied), then one `G_1` per row with the columns as child elements. The columns of each report are in [sample-files-map.md](sample-files-map.md#3-the-oracle-fusion-downloads-bank-oracle-fusion-sample); the statement XML has the first 21 of its columns.

An empty report is a valid `DATA_DS` with no `G_1`. The check report derives `AVAILABLE` from the uploaded statements: a bank account is `Y` when an uploaded statement for the entity has at least one row for that `BANK_ACCOUNT_NAME` with `PERIOD_START_DATE` and `PERIOD_TO_DATE` inside the requested range, otherwise `N`. The bank accounts of an entity come from the sheet `BankMaster` of `bankmaster.xlsx` in `MOCK_FUSION_CONFIG_DIR` (columns `Entity`, `BankAccountName`, `BankAccountNumber`).

## Configuration workbooks (`tracto/sis-mock/config/`)

| Workbook | Sheet and columns |
|---|---|
| `bankmaster.xlsx` | `BankMaster`: `Entity`, `LegalEntity`, `BankAccountName`, `BankAccountNumber` |
| `masterconfig.xlsx` | `Settings`: `Key`, `Value`. Keys: `RunRoot` (blank, uses `SIS_DEMO_ROOT`), `ReportReceivers` (semicolon list), `BankCheckRetryMinutes`, `BankCheckRetryLimit`, `MatchTolerance` |
| `entities.xlsx` | `Entities`: `Entity`, `Mailbox` (`gmail` or `outlook`), `MailFilter` (subject text), `SenderDomain` (optional), `Layout` (`IN24` or `AU15`), `LegalEntity`, `OrgId` |
| `customer_alias_<entity>.xlsx` | `Alias`: `CustomerName`, `Alias` (one row per alias) |

## Scenario file (`tracto/sis-mock/demo-data/scenario.json`)

```json
{
  "date": "2026-11-30",
  "entities": [ { "entity": "DEMOIN", "legalEntity": "...", "orgId": "...", "mailbox": "gmail", "layout": "IN24",
                  "bankAccounts": [ { "name": "", "number": "" } ] } ],
  "customers": [ { "entity": "DEMOIN", "name": "Alpha Foods", "aliases": ["ALPHA FOODS", "ALPHA FOODS PVT"] } ],
  "invoices":  [ { "entity": "DEMOIN", "customer": "Alpha Foods", "number": "INV-1001", "date": "2026-11-10", "amount": 150.00, "balance": 150.00 } ],
  "mails": [ { "id": 1, "entity": "DEMOIN", "mailbox": "gmail", "from": "", "subject": "", "body": "", "attachment": "alpha_1.pdf",
               "layout": "A", "customer": "Alpha Foods", "adviceNumber": "", "adviceDate": "", "valueDate": "", "utr": "",
               "total": 150.00, "lines": [ { "invoice": "INV-1001", "date": "", "amount": 150.00 } ],
               "duplicateOf": 0, "expected": "matched" } ],
  "deposits": [ { "entity": "DEMOIN", "bankAccount": "", "valueDate": "", "amount": 250.00, "reference": "", "info": "", "customer": "Alpha Foods", "mails": [1, 2] } ],
  "unapplied": []
}
```

`expected` is one of `matched`, `advice-not-allocated`, `duplicate`, `no-attachment`, `matched-invoice-not-open`, `matched-alias-missing`, `unmatched`. A deposit with an empty `mails` list is a deposit without advice.

## Extraction reply

The SIS service assumes the reply described in [extraction-service.md](extraction-service.md): `extractor.summary` (the header fields), `extractor.detail` (one object per invoice line) and `extractor.meta`, or `multi_invoice` with an `invoices` array of the same. The keys it reads are the standard column names: `summary` holds `AdviceNumber`, `AdviceDate`, `ValueDate`, `BeneficiaryName`, `BeneficiaryBankAccountNumber`, `BeneficiaryBankName`, `BeneficiaryBankIFSCCode`, `CustomerName`, `CustomerBank`, `TotalCreditedAmount`, `UTR / TransactionReferenceNumber`; each `detail` object holds `InvoiceNumber`, `InvoiceDate`, `InvoiceAmount`, `Other Deduction`, `NetAmount`. If the supplied service names its fields otherwise, only the mapping in the SIS service's `extract` package changes (story ME1.4). The stub extractor returns this shape built from the scenario.

## Hand-off workbook layouts

`IN24` (24 columns, in this order): `AdviceNumber`, `AdviceDate`, `ValueDate`, `BeneficiaryName`, `BeneficiaryBankAccountNumber`, `BeneficiaryBankName`, `BeneficiaryBankIFSCCode`, `CustomerName`, `CustomerBank`, `TotalCreditedAmount`, `UTR / TransactionReferenceNumber`, `File name`, `InvoiceNumber`, `InvoiceDate`, `InvoiceAmount`, `GST Tax Amount`, `GST TDS`, `Retention`, `TDS`, `WCT_TDS`, `Other Deduction`, `NetAmount`, `BOTGeneratedID`, `Status`.

`AU15` (15 columns): `ValueDate`, `BeneficiaryName`, `BeneficiaryBankAccountNumber`, `BeneficiaryBankName`, `BeneficiaryBankBSBCode`, `CustomerName`, `CustomerBank`, `UTR / TransactionReferenceNumber`, `InvoiceNumber`, `InvoiceDate`, `InvoiceAmount`, `Other Deduction`, `NetAmount`, `TotalCreditedAmount`, `File name`.

## Folders under `SIS_DEMO_ROOT`

```
Payment Advices\<dd MMM yyyy>\<entity>\PDF_JPEG\<customer or Others>_<dd MMM yyyy HH mm ss>_<n>.pdf
Payment Advices\<dd MMM yyyy>\<entity>\MailBody\Others_<...>_<n>.eml
Payment Advices\<dd MMM yyyy>\<entity>\XLS\
Payment Advices\<dd MMM yyyy>\<entity>\Output\PDF_JPEG\Extracted Files\<pdf name>.xlsx
Payment Advices\<dd MMM yyyy>\<entity>\Output\PDF_JPEG\Extracted payment advices.xlsx
Payment Advices\<dd MMM yyyy>\<entity>\Output\Exception\<pdf name>.pdf
ExtractedPaymentAdvices\PDF_JPEG\ML_ExtractedFiles\<dd MMM yyyy>\<entity>\Extracted payment advices.xlsx
Bank Statement\<dd MMM yyyy>\<entity>\bankstatement.xml, bank_statements_downloaded.xlsx
Bank Statement\<dd MMM yyyy>\<entity>_check\bankstatementcheck.xml, bank_statements_check.xlsx
Outstanding Statement\<dd MMM yyyy>\<entity>\outstanding_report.xml, outstanding.xlsx
Unapplied Statement\<dd MMM yyyy>\<entity>\unapplied.xml, unapplied.xlsx
Reports\<dd MMM yyyy>\<entity>\BankStatement_Report.xlsx, FinalReconcilReport.xlsx
```

## SIS service start calls

All four take `{date:"yyyy-MM-dd" (default today in the zone), entities:["DEMOIN"] (default all), force:false, credentials:{...}}` and answer at once with `{accepted:true, batchId}`, or `409 BUSY`, or `400` for an invalid value. `GET /batches/{id}` returns the batch with its items (`entity` or file, `status`, `reason`, `attempts`) and a result summary; `GET /batches` lists the latest.

## Test and rehearsal

`go run ./cmd/rehearse` in `tracto/sis-service` starts the sheet service, the integration service, mock Fusion and the SIS service with `go run` (no built executable) on ports 5196 to 5199 with scratch database schemas and a scratch run folder, serves the scenario mails from a local IMAP server, captures the report mails with a local SMTP server, runs the four flows, uploads the scenario to mock Fusion while the bank check retries, and compares the outcome with `demo-data/out/expected.json`. It prints one line per check and exits non-zero when any fails. Credentials in its requests carry a `server` object (host, port, `tls: none`) that points a mailbox at the local servers; the main jobs never set it.
