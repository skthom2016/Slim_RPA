# SIS mock demo: stories and tasks

Created: 2026-11-30 | Last updated: 2026-11-30

The work for a client showcase of the SIS flows on Tracto with no connection to Oracle Fusion or to any client system. Real mailboxes (one Gmail, one Outlook) are read by the flows, real PDF advices are extracted by the extraction service, and a mock Oracle Fusion application stands in for the bank statement, outstanding invoice and unapplied receipt downloads. The work is built on the `sis-mock` branch.

This document holds the stories, the order of work and the open points of the demo only. The full migration backlog is in [stories/](stories/README.md); where a demo story narrows one of those stories it says which.

## What the demo shows

The operator sends about ten mails with PDF advices to two mailboxes, then runs the flows one after another from the Orchestrator UI.

1. **Mail dispatch (flow 2).** The flow reads the new mail in both mailboxes, saves each PDF into the dated folder of its entity, saves mails with no attachment as `.eml`, and raises one work item per PDF. A mail sent twice is filed once.
2. **PDF extraction (flow 4).** Each PDF goes to the extraction service. The flow writes a workbook per document and one consolidated `Extracted payment advices.xlsx` per entity per day, in the layout collection accounting loads.
3. **Bank check (flow 1).** The flow asks mock Oracle Fusion which bank statements have arrived. Before the operator uploads the XML files it reports them unavailable and mails the list. After the upload it reports them available, downloads the XML and converts it to `.xlsx`.
4. **Collection accounting run (flow 5).** The run downloads the outstanding invoices and unapplied receipts, loads the advices and the bank statement, and matches them: two advices of 150 and 100 against one deposit of 250, advices with no deposit, deposits with no advice, invoices that are not open. It posts the receipts to mock Oracle Fusion, writes the reconciliation workbooks and mails the outcome.
5. **The console.** Every flow shows as a schedule, a run and a batch with one status and reason per item.

## What is real and what is mocked

| Part | In the demo |
|---|---|
| Orchestrator, Orchestrator UI, sheet service, desktop runtime | Real, as they are |
| The five flows (`sis-service`) | Real code, pointed at the mock |
| Mailboxes | Real: one Gmail, one Outlook. No mail is faked |
| PDF advices | Made for the demo from one scenario file. All names, accounts and amounts are invented |
| Extraction service | Real, called through its API. The service and its API are supplied separately (story ME1) |
| Oracle Fusion | **Mock application** (`mock-fusion`) with the same four reports in the same XML shape, and a receipts endpoint |
| Bank statement and invoice data | XML files made from the scenario and uploaded by the operator to the mock |
| Collection accounting (Python, MySQL) | **Replaced** by a reconciler in `sis-service` that follows the same steps and writes the same report sheets (epic MG) |
| Database | The existing PostgreSQL container; the mock and the reconciler use their own schemas |

## The flows in one line each

| # | Flow | One line |
|---|---|---|
| 1 | BankAvailCheck | Check each entity's bank statements have arrived, fetch the missing ones, mail the result |
| 2 | EmailPADispatcher | Read the entity mailboxes and file every payment advice by customer, raising a work item per file |
| 3 | India.Excel.Extraction | Validate and map spreadsheet advices into the standard table (not in the demo: advices are PDF only) |
| 4 | Payment.Advice.Extraction | Read the PDF advices through the extraction service and write the standard table |
| 5 | International_Bot1_SXP, with the collection accounting run | Download statement data, match advices to bank lines and invoices, create receipts, mail the outcome |

## The demo scenario

Two entities, each with its own mailbox, bank accounts and customers. The names are invented.

| Entity | Mailbox | Hand-off layout |
|---|---|---|
| `DEMOIN` | Gmail | 24 columns, as the Indian entities |
| `DEMOAU` | Outlook | 15 columns, as the International entity |

| # | Mailbox | Mail | Bank statement | Expected outcome |
|---|---|---|---|---|
| 1 | Gmail | Alpha Foods, advice 150.00, invoice INV-1001 | One deposit of 250.00 | Matched with mail 2: two advices, one deposit |
| 2 | Gmail | Alpha Foods, advice 100.00, invoice INV-1002 | (same deposit) | Matched with mail 1 |
| 3 | Gmail | Bravo Textiles, advice 480.00, invoices INV-2001 (300.00) and INV-2002 (180.00) | Deposit 480.00 | Matched; both invoices applied |
| 4 | Gmail | Cedar Logistics, advice 75.50, invoice INV-3001 | No deposit | Advice not allocated |
| 5 | Gmail | Text only, no attachment | None | Saved as `.eml`; no work item |
| 6 | Outlook | Delta Pharma, advice 1,200.00, invoice INV-4001 | Deposit 1,200.00 | Matched; invoice applied |
| 7 | Outlook | Echo Steel, advice 640.00, invoice INV-5001 (not in the open invoices) | Deposit 640.00 | Receipt created; invoice not applied |
| 8 | Outlook | Foxtrot Energy, advice 300.00, invoice INV-6001 | Deposit 295.00 (bank fee) | Advice and deposit both unmatched |
| 9 | Outlook | Delta Pharma, mail 6 sent again | (same deposit) | Duplicate; filed once |
| 10 | Outlook | Zulu Hospitality, advice 220.00, invoice INV-7001, customer not in the alias sheet | Deposit 220.00 | Matched by UTR; alias reported missing |
| — | none | none | Golf Mining deposit 410.00 | Deposit without advice |

The scenario is one file. The PDFs, the Fusion XML files, the mail pack and the expected results are all generated from it, so they cannot disagree (epic MC).

## Where the code goes

| Path | Holds |
|---|---|
| `tracto/sis-service/` | The five flows and the reconciler (Go), as set in [build-defaults.md](build-defaults.md) |
| `tracto/sheet-service/` | The shared capabilities the flows use: mail read and send, file operations, work items, appending write (stories A1 to A6 of the main backlog, in the extent the demo needs) |
| `tracto/sis-mock/mock-fusion/` | The mock Oracle Fusion application |
| `tracto/sis-mock/demo-data/` | The scenario file, the PDF and XML generators, the mail pack |
| `tracto/sis-mock/config/` | The configuration workbooks of the two demo entities: entity and bank account list, settings, customer aliases |
| `start-demo.sh` (repository root) | Starts every service, mock included (story MA2) |
| `demo-tools/reset-sis-mock.ps1` | Returns the demo to its starting state (story MA4) |
| Run data folder (`SIS_DEMO_ROOT`, git-ignored) | Everything the flows write: dated mail folders, hand-off workbooks, statements, reports |

## Stories

| ID | Story | Depends on |
|---|---|---|
| MA1 | Code layout and settings | none |
| MA2 | `start-demo.sh` starts the mock services | MA1 |
| MA3 | Credentials in Orchestrator secrets and group variables | MA1 |
| MA4 | Reset the demo | MA1 |
| MB1 | Mock Fusion service and sign-in | MA1 |
| MB2 | Upload page and API | MB1 |
| MB3 | Report download API | MB2 |
| MB4 | Statement check derived from the uploads | MB3 |
| MB5 | Receipts endpoint and page | MB1 |
| MC1 | Scenario file | none |
| MC2 | Advice PDF generator | MC1 |
| MC3 | Fusion XML generator | MC1 |
| MC4 | Mail pack and sender | MC2 |
| MC5 | Demo configuration workbooks | MC1 |
| MD1 | Mail reading | MA3 |
| MD2 | Mail sending | MA3 |
| MD3 | File operations and dated folders | MA1 |
| MD4 | Dispatcher flow | MD1, MD3, MC5 |
| MD5 | Dispatcher report | MD2, MD4 |
| ME1 | Extraction service client | none |
| ME2 | Extraction stub | ME1, MC1 |
| ME3 | Standard table mapping | MC5 |
| ME4 | Workbook output | ME3, MD3 |
| ME5 | PDF extraction flow | ME1, ME4, MD4 |
| MF1 | Fusion client | MB3 |
| MF2 | Statement check flow | MF1, MD2 |
| MF3 | Statement download and conversion | MF2 |
| MG1 | Outstanding and unapplied download | MF1 |
| MG2 | Load the run tables | ME4, MF3, MG1 |
| MG3 | Matching | MG2 |
| MG4 | Invoice application and exceptions | MG3 |
| MG5 | Post receipts to mock Fusion | MG4, MB5 |
| MG6 | Reconciliation reports and result mail | MG4, MD2 |
| MH1 | Main jobs | the flow each calls |
| MH2 | Schedules and Run now parameters | MH1 |
| MH3 | Demo chain | MH1 |
| MH4 | Demo runbook | all |
| MH5 | End-to-end rehearsal check | all |

## Order of work

```
1  Foundation        MA1, MA2, MA3, MA4
2  Demo data         MC1, MC5, MC2, MC3, MC4
3  Mock Fusion       MB1, MB2, MB3, MB4, MB5
4  Mail and files    MD1, MD2, MD3, then MD4, MD5      (flow 2)
5  Extraction        ME1, ME2, ME3, ME4, ME5            (flow 4)
6  Bank check        MF1, MF2, MF3                      (flow 1)
7  Reconciliation    MG1 to MG6                         (flow 5)
8  Run and rehearse  MH1 to MH5
```

Steps 2 and 3 can run in parallel with step 4. Each flow is shown in the Orchestrator UI as soon as its main job exists, so MH1 is done flow by flow, not at the end.

---

## Epic MA: Demo foundation

### MA1. Code layout and settings

| Field | Value |
|---|---|
| Depends on | none |
| Main backlog | H1, H3 |

**User story.** As a developer, I want the demo code in fixed folders with every path, port and address held as a setting, so that the demo runs on any machine.

**Acceptance criteria.**
1. The folders listed under "Where the code goes" exist, each with a `README.md` of how to run it.
2. Every service reads its port, run data folder, mock Fusion address and extraction service address from environment variables or a `.env` file; the `.env.example` files list them.
3. No path, address or credential is written in code. `.env` is git-ignored.
4. The ports of the new services do not collide with 5080, 5090, 4000, 3000 or 8080, and the choice is recorded in `sis-mock/README.md`.

**Tasks.**
| ID | Task |
|---|---|
| MA1.1 | Create the folders and the README of each |
| MA1.2 | Settings loader and `.env.example` for `sis-service` and `mock-fusion` |
| MA1.3 | Choose and record the ports |

### MA2. `start-demo.sh` starts the mock services

| Field | Value |
|---|---|
| Depends on | MA1 |

**User story.** As the operator, I want one command to open every service the demo needs, so that I start the demo with a double click.

**Acceptance criteria.**
1. `./start-demo.sh` opens, after the existing tabs, one tab each for the extraction service, `mock-fusion` and `sis-service`, in that order, each waiting for what it depends on.
2. `./start-demo.sh mock-fusion` (and the other two names) opens only that tab in the existing window.
3. The usage text at the top of the script and the table in `DEMO.md` list the new services and their addresses.
4. A missing extraction service folder or `.env` produces a message naming what is missing; the other tabs still open.

**Tasks.**
| ID | Task |
|---|---|
| MA2.1 | Add the three names to `SERVICES` and `TITLES` and to `tracto/scripts/demo-tab.ps1` |
| MA2.2 | Wait for the database and the orchestrator before `sis-service` and `mock-fusion` start |
| MA2.3 | Extraction service tab: path from a setting, health check on its `/healthz` |
| MA2.4 | Update `DEMO.md` |

### MA3. Credentials in Orchestrator secrets and group variables

| Field | Value |
|---|---|
| Depends on | MA1 |
| Main backlog | A1, H3 |

**User story.** As the operator, I want the mailbox and mock Fusion credentials kept as Orchestrator secrets and group variables, so that I manage them in the Orchestrator UI and no password is in a script, a file or the services' settings.

**Context.** The Orchestrator gives a group's variables only to the worker running a job whose script names them as `${env:GP<n>_NAME}`, and masks secret values in every log and output (`.claude/skills/tracto-desktop-rpa/references/credentials.md`). The flows' work runs in `sis-service`, which cannot ask the Orchestrator for a variable. Each main job therefore passes the values its flow needs in the body of its single `http.post` step, and `sis-service` holds them in memory for that run only.

**Acceptance criteria.**
1. One group (number assigned by the Orchestrator, here `GP<n>`) lists the demo's main jobs and holds:

   | Variable | Value |
   |---|---|
   | `SIS_SERVICE_URL`, `MOCK_FUSION_URL` | Plain: the service addresses |
   | `GMAIL_USER` | Plain: the Gmail address |
   | `GMAIL_APP_PASSWORD` | Secret: the Gmail app password |
   | `OUTLOOK_TENANT_ID`, `OUTLOOK_CLIENT_ID`, `OUTLOOK_MAILBOX` | Plain: the app registration and the mailbox address |
   | `OUTLOOK_CLIENT_SECRET` | Secret: the app registration's client secret |
   | `FUSION_USER` | Plain: the mock Fusion user |
   | `FUSION_PASSWORD` | Secret: the mock Fusion password |
   | `EXTRACTION_API_KEY` | Secret, if the extraction service needs one |

2. Each main job names only the variables its flow uses: flow 2 the mailboxes, flow 4 the extraction key and the mailbox it reports from, flows 1 and 5 mock Fusion and the mailbox they report from.
3. The `http.post` step keeps the reply with `storeAs`, so the batch id is a run output. `sis-service` never echoes a received value in its reply, so the step never fails with `CREDENTIAL_IN_OUTPUT`.
4. `sis-service` keeps the values in memory for the batch they came with, uses them for that batch's retries, and drops them when the batch ends. It never writes them to its database, a file, a log line, a reply or a mail.
5. A start call without a required value is refused with `CREDENTIAL_MISSING` naming the value, not the content.
6. A test endpoint `POST /mail/test` takes the same values and reports `OK`, `AUTH_FAILED` or `MAIL_UNREACHABLE` per mailbox, naming the mailbox and never the secret.
7. Gmail works with an app password over IMAP and SMTP. Outlook works through the Entra app registration with the application permissions `Mail.Read` and `Mail.Send` (client credentials, token cached for the batch until shortly before expiry), with no interactive sign-in.
8. The calls between the worker and `sis-service`, and the worker's own calls to the Orchestrator, stay on the same machine (localhost). The Orchestrator gives a run's variables to any caller presenting that run's id and worker id, so the job port stays off untrusted networks, and running across machines needs HTTPS first.
9. The desktop worker inserts a value into the body as plain text. A secret holding `"` or `\` would break the JSON body, so the setup note says to choose or regenerate secrets without them, and `sis-service` answers `INVALID_BODY` (never echoing the body) when the JSON does not parse.

**Tasks.**
| ID | Task |
|---|---|
| MA3.1 | Create the group, its variables and secrets in the Orchestrator UI; record the group number in `sis-mock/README.md` |
| MA3.2 | Credential block in each start request of `sis-service`; in-memory holder per batch |
| MA3.3 | `POST /mail/test` |
| MA3.4 | Redaction test: no received value in logs, replies, mails, files or the database |
| MA3.5 | Setup note: Gmail app password (2-step verification, IMAP turned on); Entra app registration (application permissions `Mail.Read` and `Mail.Send`, admin consent, client secret and its expiry date, application access policy limiting it to the demo mailbox) |

### MA4. Reset the demo

| Field | Value |
|---|---|
| Depends on | MA1 |

**User story.** As the operator, I want one command that returns the demo to its starting state, so that I can rehearse and present again.

**Acceptance criteria.**
1. `demo-tools/reset-sis-mock.ps1` asks for `YES`, then empties the run data folder, the mock Fusion uploads and receipts, the processed-message records and the work items of the demo, and leaves the Orchestrator secrets and group variables and the configuration workbooks.
2. Mails already in the mailboxes are not deleted. Because the processed-message record is cleared, they are read again on the next run.
3. The script prints what it cleared, and does nothing when the answer is not `YES`.

**Tasks.**
| ID | Task |
|---|---|
| MA4.1 | The script, in the style of `demo-tools/clear-demo-database.ps1` |
| MA4.2 | Mock Fusion `POST /admin/reset` that the script calls |

---

## Epic MB: Mock Oracle Fusion

The mock is a small Go service with a web page. It returns the same four reports as Oracle Fusion, in the same XML shape (root `DATA_DS`, one `G_1` per row, the columns as child elements), from files the operator uploads. Column lists are in [sample-files-map.md](sample-files-map.md#3-the-oracle-fusion-downloads-bank-oracle-fusion-sample).

### MB1. Mock Fusion service and sign-in

| Field | Value |
|---|---|
| Depends on | MA1 |

**User story.** As a developer, I want a running mock of the Oracle Fusion report service with its own sign-in, so that the flows call it as they would call the real one.

**Acceptance criteria.**
1. `go run .` in `sis-mock/mock-fusion` starts the service on its port; `GET /healthz` answers.
2. Its state is in the schema `mockfusion` of the existing PostgreSQL database, created by a migration at start.
3. Every report and upload call needs the demo user and password; a wrong or missing credential gives `401`. The page asks for the same sign-in. The mock reads its own copy from its `.env` (it plays the role of the outside system); the flows get theirs from the group variables (MA3).
4. A request is logged with the report, entity and result and never with the credential.

**Tasks.**
| ID | Task |
|---|---|
| MB1.1 | Service skeleton, settings, health |
| MB1.2 | Migration: tables `uploads`, `receipts`, `receipt_applications` |
| MB1.3 | Basic sign-in on the API and the page |

### MB2. Upload page and API

| Field | Value |
|---|---|
| Depends on | MB1 |

**User story.** As the operator, I want to upload the XML files of an entity to the mock from a web page, so that the mock holds the data the flows will download.

**Acceptance criteria.**
1. The page has a picker for the report kind (bank statement, outstanding, unapplied), the entity and the date, and a file field; `POST /uploads` takes the same fields.
2. The service accepts a file only when its root is `DATA_DS` and its rows carry the required columns of that report. Otherwise it answers `422` naming the first missing column.
3. Uploading again for the same report, entity and date replaces the earlier file.
4. The page lists every upload with kind, entity, date, row count and time, and has a button that removes one.
5. A **Load scenario data** button uploads every file generated for the scenario (MC3) in one click.

**Tasks.**
| ID | Task |
|---|---|
| MB2.1 | Upload endpoint with validation per report |
| MB2.2 | Page: form, list, remove |
| MB2.3 | Load scenario button reading the generated folder |

### MB3. Report download API

| Field | Value |
|---|---|
| Depends on | MB2 |

**User story.** As a flow developer, I want to download each report by entity and date, so that the flows fetch their data the way they would from Oracle Fusion.

**Acceptance criteria.**
1. `GET /reports/bank-statement`, `/reports/bank-statement-check`, `/reports/outstanding` and `/reports/unapplied`, with `entity` and the dates as parameters, return the uploaded XML as `application/xml`.
2. The reply carries the parameters element of the real report (`P_START_DATE`, `P_END_DATE`, `P_LE_NAME`, `P_ORG_ID`, `P_AS_OF_DATE`, `P_LEGAL_ENTITY` as that report has them).
3. When nothing was uploaded for the entity and date, a report returns a valid `DATA_DS` with no `G_1` rows, not an error. The check report is the exception (MB4).
4. An unknown entity gives `404` with the entity named.

**Tasks.**
| ID | Task |
|---|---|
| MB3.1 | The four routes and the XML writer |
| MB3.2 | Empty-report and unknown-entity behaviour |
| MB3.3 | Tests against the sample XML shape |

### MB4. Statement check derived from the uploads

| Field | Value |
|---|---|
| Depends on | MB3 |

**User story.** As the operator, I want the availability report to change when I upload a statement, so that the bank check flow shows a real change from unavailable to available.

**Acceptance criteria.**
1. The check report has one row per bank account of the entity, taken from the entity's bank account list, with `LEGAL_ENTITY`, `BANK_ACCOUNT_NAME`, `PERIOD_FROM_DATE`, `PERIOD_TO_DATE` and `AVAILABLE`.
2. `AVAILABLE` is `N` until an uploaded bank statement has rows for that account and the period, then `Y`. Nothing else sets it.
3. Uploading a statement for one account of an entity with two accounts leaves the other `N`.
4. Removing the upload returns the account to `N`.

**Tasks.**
| ID | Task |
|---|---|
| MB4.1 | Bank account list for the demo entities (from MC5) |
| MB4.2 | Availability rule and the check XML |
| MB4.3 | Tests: before upload, after upload, partial, removed |

### MB5. Receipts endpoint and page

| Field | Value |
|---|---|
| Depends on | MB1 |

**User story.** As the operator, I want to see in the mock the receipts the run created, so that the audience sees the result land in the "Oracle Fusion" system.

**Acceptance criteria.**
1. `POST /receipts` takes a receipt (number, date, entity, customer, amount, UTR, bank account) with its invoice applications and stores it.
2. A receipt number already stored is not stored twice; the reply says `alreadyExists` and the first record stays.
3. The page lists receipts, newest first, with the invoices each one was applied to, filterable by entity.
4. An application naming an invoice that is not in the entity's uploaded outstanding report is stored as unapplied and flagged.

**Tasks.**
| ID | Task |
|---|---|
| MB5.1 | Endpoint and idempotence on the receipt number |
| MB5.2 | Receipts page |
| MB5.3 | Invoice check against the uploaded outstanding data |

---

## Epic MC: Demo data

### MC1. Scenario file

| Field | Value |
|---|---|
| Depends on | none |

**User story.** As the demo author, I want one file that defines the whole scenario, so that mails, bank data and expected results always agree.

**Acceptance criteria.**
1. `sis-mock/demo-data/scenario.json` holds the entities, their bank accounts, the customers with aliases, the open invoices, the mails (mailbox, subject, body, attachment, customer, advice amount, invoices, UTR), the bank deposits and the expected outcome of each, as in the scenario table above.
2. Every name, account number and amount is invented. No value is copied from the customer samples.
3. Changing an amount in the file changes it in the PDF, the XML and the expected result at the next generation.
4. A validation command reports a mail with no matching deposit only when the scenario marks it so.

**Tasks.**
| ID | Task |
|---|---|
| MC1.1 | Scenario schema and the scenario of ten mails and one bank-only deposit |
| MC1.2 | Validation command |

### MC2. Advice PDF generator

| Field | Value |
|---|---|
| Depends on | MC1 |

**User story.** As the demo author, I want PDF advices that look like real remittance advices and that the extraction service can read, so that extraction in the demo is real.

**Acceptance criteria.**
1. The generator writes one PDF per scenario mail with the advice number, dates, beneficiary and customer, bank, UTR, total credited amount and the invoice lines.
2. At least two different layouts are used, so the demo shows more than one format. They follow a layout the extraction service reads correctly (open point 1).
3. The PDFs are not password protected and hold text, not an image.
4. Mail 9 reuses the PDF of mail 6 byte for byte.
5. Run on the same scenario twice, the generator writes identical files.

**Tasks.**
| ID | Task |
|---|---|
| MC2.1 | PDF writer and the two layouts |
| MC2.2 | Test: extract each generated PDF through the extraction service and compare with the scenario |

### MC3. Fusion XML generator

| Field | Value |
|---|---|
| Depends on | MC1 |

**User story.** As the demo author, I want the Fusion XML files generated from the scenario, so that the bank data fits the mails.

**Acceptance criteria.**
1. For each entity the generator writes a bank statement XML, an outstanding XML and an unapplied XML in the shape of the real reports, with the columns listed in the sample map.
2. The statement holds the deposits of the scenario, including the consolidated deposit of 250.00 for mails 1 and 2, the short deposit of mail 8 and the deposit with no advice, plus a few lines that belong to no advice, so the statement is not a copy of the advices.
3. The outstanding report holds every invoice of the scenario except INV-5001, plus invoices that no advice mentions.
4. Statement lines carry the statement number, line number, dates and reference fields a real line has.

**Tasks.**
| ID | Task |
|---|---|
| MC3.1 | Statement XML |
| MC3.2 | Outstanding and unapplied XML |
| MC3.3 | Round-trip test: upload to the mock, download, compare |

### MC4. Mail pack and sender

| Field | Value |
|---|---|
| Depends on | MC2 |

**User story.** As the operator, I want the mails ready to send to the two mailboxes, so that I can send them by hand or by a command.

**Acceptance criteria.**
1. The generator writes, per mailbox, a folder with each mail's PDF and a list of its subject and body.
2. An optional `send-demo-mails` command sends every mail of the scenario to the two mailboxes through SMTP or Graph with the PDF attached, with the credentials given to it the same way the main jobs give them (MA3), and prints what it sent.
3. The sender sends only the mails named on the command line when given, so a few can be sent live during the demo.
4. The mails are sent from an address that is not one of the two mailboxes' own, or from one of them to the other, as set in open point 2.

**Tasks.**
| ID | Task |
|---|---|
| MC4.1 | Mail pack folders |
| MC4.2 | `send-demo-mails` command |

### MC5. Demo configuration workbooks

| Field | Value |
|---|---|
| Depends on | MC1 |
| Main backlog | H1 |

**User story.** As a flow developer, I want the configuration of the two demo entities in the same workbook shapes the flows read in production, so that no flow has a demo-only configuration path.

**Acceptance criteria.**
1. `sis-mock/config/` holds an entity and bank account workbook (the shape of `BankMaster.xlsx`), a settings workbook (the shape of the `Settings` sheet of `MasterConfig.xlsx`) and a customer alias workbook per entity.
2. The settings hold the run data folder, the receivers of each report mail, the mailbox name of each entity and the retry interval and limit of the bank check, and no credential.
3. The workbooks are read through the sheet service by every flow.
4. Customer Zulu Hospitality is missing from the alias workbook of `DEMOAU`, on purpose.

**Tasks.**
| ID | Task |
|---|---|
| MC5.1 | The three workbook kinds, generated from the scenario |
| MC5.2 | Settings keys listed in `sis-mock/config/README.md` |

---

## Epic MD: Mail dispatch (flow 2)

### MD1. Mail reading

| Field | Value |
|---|---|
| Depends on | MA3 |
| Main backlog | A1 |

**User story.** As a flow developer, I want to list new mail with its attachments and save attachments and mail bodies for both mailboxes, so that the dispatcher works the same on Gmail and Outlook.

**Acceptance criteria.**
1. `POST /mail/fetch` on the Gmail account (IMAP) and on the Outlook account returns the same record per message: id, sender, subject, date, text body and the attachments with name, size and type, oldest first.
2. `POST /mail/save` writes the attachments or the whole message (`.eml`) into a folder; attachment names with path characters, reserved names or more than 150 characters are saved under a safe name, and the original name is returned beside the path.
3. A processed-message record keyed by account and message id means a message is never returned twice, whether or not a person has read it.
4. A wrong password gives `AUTH_FAILED`; an unreachable server gives `MAIL_UNREACHABLE`; neither lists the password anywhere.

**Tasks.**
| ID | Task |
|---|---|
| MD1.1 | IMAP client for Gmail |
| MD1.2 | Graph client for Outlook with an application token (client credentials) |
| MD1.3 | Save attachments and `.eml`, with name sanitising |
| MD1.4 | Processed-message table, written after the work item exists |
| MD1.5 | Tests against the two real test mailboxes |

### MD2. Mail sending

| Field | Value |
|---|---|
| Depends on | MA3 |
| Main backlog | A2 |

**User story.** As a flow developer, I want to send a mail with attachments from the stored account, so that every flow can report its result.

**Acceptance criteria.**
1. `POST /mail/send` sends a mail with recipients, subject, body and attachments through the account named in the call.
2. A reply to a sender goes to the sender only.
3. A recipient list, subject and body come from the settings workbook and the flow, never from a script.
4. A failure to send is reported to the flow as `MAIL_SEND_FAILED` and the flow records it; it does not stop the batch.

**Tasks.**
| ID | Task |
|---|---|
| MD2.1 | SMTP send for Gmail |
| MD2.2 | Graph send for Outlook with the same application token |
| MD2.3 | Attachments and reply |

### MD3. File operations and dated folders

| Field | Value |
|---|---|
| Depends on | MA1 |
| Main backlog | A3 |

**User story.** As a flow developer, I want to create, copy, move, list and check files and folders only inside the run data folder, so that a flow cannot touch anything else.

**Acceptance criteria.**
1. Every file call takes a path under `SIS_DEMO_ROOT`; a path outside it, or one using `..`, is refused with `PATH_NOT_ALLOWED`.
2. A call that creates the tree `<root>\Payment Advices\<dd MMM yyyy>\<entity>\{PDF_JPEG, MailBody, XLS, Output}` creates only the folders that are missing.
3. A file name that already exists is not overwritten; the call returns the name it used.
4. The date in the folder name comes from the clock of the machine, as a setting for the time zone.

**Tasks.**
| ID | Task |
|---|---|
| MD3.1 | File endpoints: exists, list, create, copy, move, delete |
| MD3.2 | Root guard |
| MD3.3 | Dated tree helper |

### MD4. Dispatcher flow

| Field | Value |
|---|---|
| Depends on | MD1, MD3, MC5 |
| Main backlog | C1, C2, C3 |

**User story.** As the operator, I want flow 2 to read both mailboxes and file every advice, so that the next flow has its documents ready.

**Acceptance criteria.**
1. `POST /maildispatch/start` creates a batch with one item per entity, answers `accepted` with the batch id, and answers `busy` when the flow is already running.
2. For each entity it reads that entity's mailbox, saves each PDF as `<customer or Others>_<dd MMM yyyy HH mm ss>_<n>.pdf` in `PDF_JPEG`, saves a mail with no attachment as `.eml` in `MailBody`, and raises one work item per PDF with status `Pending`.
3. The customer is taken from the sender and the customer alias workbook; a sender or a customer not found files the PDF as `Others`.
4. A PDF whose content hash is already filed for the entity and day is not filed again; its item is recorded as `Duplicate` with the work item it repeats.
5. A mailbox that cannot be read marks its item `Failed` with the reason; the other entity is still processed. A rerun handles only the unfinished items.
6. A mail is recorded as processed only after its work items exist.

**Tasks.**
| ID | Task |
|---|---|
| MD4.1 | Start endpoint, batch, item per entity |
| MD4.2 | Per-mail filing and naming |
| MD4.3 | Work items table and the duplicate guard |
| MD4.4 | Rerun of unfinished items |
| MD4.5 | Test against the scenario: ten mails give the expected files and items |

### MD5. Dispatcher report

| Field | Value |
|---|---|
| Depends on | MD2, MD4 |
| Main backlog | C5 |

**User story.** As the operator, I want a mail at the end of the dispatch listing what was filed, so that the audience sees the flow report its own result.

**Acceptance criteria.**
1. At the end of the batch one mail goes to the receivers in the settings, with a table per entity: mails read, PDFs filed, mails without an attachment, duplicates, failures.
2. The same counts are stored in the batch result and show in the console.
3. When every item failed, the mail says so in its subject.

**Tasks.**
| ID | Task |
|---|---|
| MD5.1 | Result counts |
| MD5.2 | Mail body |

---

## Epic ME: PDF extraction (flow 4)

### ME1. Extraction service client

| Field | Value |
|---|---|
| Depends on | none |
| Main backlog | E1, E3, E5, E6 |

**User story.** As a flow developer, I want one place that calls the extraction service for a PDF and returns its fields, so that the flow depends on the service's API in one package only.

**Acceptance criteria.**
1. The client sends a PDF and a prompt id to the extraction service and returns the header fields and the invoice lines. The address, prompt id, timeout and key are settings.
2. It handles both reply shapes: a single result, and a multi-document result with an `invoices` array, so one PDF can give several advices.
3. A service that is down, a timeout or a non-success status is returned to the flow as an error with a code and the service's message, never as an empty result.
4. The service and its API are supplied separately. Until they arrive the client follows the contract in [extraction-service.md](extraction-service.md) (`POST /api/extract`, multipart `pdf` and `prompt_id`, `GET /healthz`). A change to the supplied API changes this package only.
5. The client rejects a file that does not start with `%PDF-` before calling the service.

**Tasks.**
| ID | Task |
|---|---|
| ME1.1 | Client package and its settings |
| ME1.2 | Both reply shapes and the error mapping |
| ME1.3 | Health check used by the start endpoint of flow 4 |
| ME1.4 | Adapt to the supplied service and API (done when they are received) |

### ME2. Extraction stub

| Field | Value |
|---|---|
| Depends on | ME1, MC1 |

**User story.** As the operator, I want the flow to continue when the extraction service is not running, so that a failure of the service does not end the demo.

**Acceptance criteria.**
1. A setting `EXTRACTION_MODE` is `live` or `stub`. In `stub` the client returns, for each generated PDF, the fields and lines the scenario holds for it, in the shape of the real reply.
2. In `live` mode the stub is never used, even when the service is down; the flow reports the failure.
3. A PDF that is not in the scenario gets an error in stub mode, not invented fields.
4. The batch result states which mode was used.

**Tasks.**
| ID | Task |
|---|---|
| ME2.1 | Stub client keyed by the file's content hash |
| ME2.2 | Mode setting and the line in the result |

### ME3. Standard table mapping

| Field | Value |
|---|---|
| Depends on | MC5 |
| Main backlog | I1, I2 |

**User story.** As a flow developer, I want an extraction result turned into the standard advice table of each entity, so that collection accounting reads it.

**Acceptance criteria.**
1. `DEMOIN` rows have the 24 columns of the Indian template, `DEMOAU` rows the 15 columns of the International sheet; header names match exactly, including the spaces in `File name`, `Other Deduction` and `UTR / TransactionReferenceNumber`.
2. One row is written per invoice line, the header fields repeated on each line.
3. Dates are written as true dates parsed day first, amounts as numbers; `NetAmount` is derived when the document gives none.
4. Every advice has its own `File name`.
5. A document with no readable amount, no invoice line or no UTR is not written to the table; it goes to the exceptions with the reason.

**Tasks.**
| ID | Task |
|---|---|
| ME3.1 | Output profile per entity |
| ME3.2 | Date, amount and net amount rules |
| ME3.3 | Exception reasons |

### ME4. Workbook output

| Field | Value |
|---|---|
| Depends on | ME3, MD3 |
| Main backlog | I3, A6 |

**User story.** As a flow developer, I want a workbook per document and one consolidated workbook per entity per day written once, so that the hand-off file is complete and never changed afterwards.

**Acceptance criteria.**
1. Each document's workbook is written to `Output\PDF_JPEG\Extracted Files\<pdf name>.xlsx`.
2. After every document of the entity is done, `Extracted payment advices.xlsx` is written to the hand-off folder `ExtractedPaymentAdvices\PDF_JPEG\ML_ExtractedFiles\<dd MMM yyyy>\<entity>\` with the advice rows on the first sheet; errors go to a later sheet.
3. The consolidated workbook is written once; a rerun that has nothing new does not write it again.
4. Each advice appears once, whatever the number of runs.
5. The workbook opens in Excel and is read back by the sheet service with every header and row count as written.

**Tasks.**
| ID | Task |
|---|---|
| ME4.1 | Write a new workbook (the sheet service does not create files today, see main backlog finding 1) |
| ME4.2 | Per-document workbooks |
| ME4.3 | Consolidated workbook and its folder |
| ME4.4 | Read-back test |

### ME5. PDF extraction flow

| Field | Value |
|---|---|
| Depends on | ME1, ME4, MD4 |
| Main backlog | F1, F2 |

**User story.** As the operator, I want flow 4 to take the pending PDFs and extract each, so that the standard table is complete when it ends.

**Acceptance criteria.**
1. `POST /padvice/start` creates a batch from the `Pending` work items, answers at once, and answers `busy` when it is already running.
2. Each item moves `Pending`, `Running`, then `Done`, `Failed` or `Held`, with a reason and an attempt count; one failure does not stop the others.
3. A failed document is copied to the entity's `Exception` folder; a rerun takes only unfinished items.
4. A PDF that holds several advices gives several rows groups, each with its own `File name`.
5. At the end a mail to the report receivers gives the counts and attaches the consolidated workbook.

**Tasks.**
| ID | Task |
|---|---|
| ME5.1 | Start endpoint and item loop |
| ME5.2 | Status, reason, attempts |
| ME5.3 | Exception copy |
| ME5.4 | Result mail |
| ME5.5 | Test against the scenario: the table equals the scenario's advices |

---

## Epic MF: Bank check and statement download (flow 1)

### MF1. Fusion client

| Field | Value |
|---|---|
| Depends on | MB3 |

**User story.** As a flow developer, I want one client for the four Fusion reports, so that the flows read the mock now and the real service later by changing a setting.

**Acceptance criteria.**
1. The client downloads each report by entity and dates, using the address and sign-in from settings, and returns the XML.
2. The user and password come from the group variables `FUSION_USER` and `FUSION_PASSWORD` through the main job (MA3), never from a script, a setting or a log.
3. `401`, `404` and a timeout come back as distinct errors.
4. The response XML is parsed into rows by header name; a missing expected column is an error naming it.

**Tasks.**
| ID | Task |
|---|---|
| MF1.1 | HTTP client and settings |
| MF1.2 | XML to rows |
| MF1.3 | Error codes |

### MF2. Statement check flow

| Field | Value |
|---|---|
| Depends on | MF1, MD2 |
| Main backlog | B1, B2, B3 |

**User story.** As the operator, I want flow 1 to report which statements have not arrived and to keep checking, so that the audience sees it react to the upload.

**Acceptance criteria.**
1. `POST /bankcheck/start` creates a batch with one item per entity and answers at once.
2. For each entity it downloads the check report, writes `<entity>_check\bank_statements_check.xlsx` with the five columns, and marks the item `Done` when every account is `Y`, otherwise `Held` with the unavailable accounts named.
3. A mail to the receivers lists the unavailable accounts per entity, and a second mail says when all are available. An entity reported available is not mailed again on a later check.
4. A held entity is checked again every N minutes (setting) up to a limit (setting); the retry stops at once when every account is available.
5. After the operator uploads the statement to the mock, the next check marks the item `Done` with no other change.

**Tasks.**
| ID | Task |
|---|---|
| MF2.1 | Start endpoint and entity loop |
| MF2.2 | Check workbook |
| MF2.3 | Unavailable and available mails |
| MF2.4 | Retry rule |

### MF3. Statement download and conversion

| Field | Value |
|---|---|
| Depends on | MF2 |
| Main backlog | B2 |

**User story.** As the operator, I want the available statements downloaded and converted to workbooks, so that the audience sees the XML become the file collection accounting reads.

**Acceptance criteria.**
1. For an entity whose accounts are all available, the flow downloads the bank statement XML for the period and saves it as `Bank Statement\<dd MMM yyyy>\<entity>\bankstatement.xml`.
2. It converts the rows to `bank_statements_downloaded.xlsx` with the statement columns plus `entity_name` and `created_on`, and the row count equals the XML's.
3. An entity that is not available is not downloaded.
4. Downloading again replaces the files of that day and does not duplicate rows.

**Tasks.**
| ID | Task |
|---|---|
| MF3.1 | Download and save XML |
| MF3.2 | XML to workbook |
| MF3.3 | Replace on rerun |

---

## Epic MG: Reconciliation run (flow 5 stand-in)

The reconciler in `sis-service` replaces the Python collection accounting run for the demo. It follows the same steps and writes the same report sheets, so the output looks like the real run's. It does not claim to match every rule of the Python program.

### MG1. Outstanding and unapplied download

| Field | Value |
|---|---|
| Depends on | MF1 |
| Main backlog | B4 |

**User story.** As the operator, I want the run to download the open invoices and the unapplied receipts of each entity, so that the matching has everything it needs.

**Acceptance criteria.**
1. At the start of the run, for each entity, the outstanding and unapplied XML are downloaded and saved beside the statement, and converted to `outstanding.xlsx` and `unapplied.xlsx` with `entity_name` added.
2. An entity whose statement is not downloaded is skipped with the reason `STATEMENT_MISSING`.
3. The row counts of the XML and the workbook are equal and are shown in the item's result.

**Tasks.**
| ID | Task |
|---|---|
| MG1.1 | Download and convert |
| MG1.2 | Skip rule and reason |

### MG2. Load the run tables

| Field | Value |
|---|---|
| Depends on | ME4, MF3, MG1 |

**User story.** As a developer, I want the advices, statement lines, invoices and receipts of one run held together, so that matching and reports read one place.

**Acceptance criteria.**
1. The run reads the day's `Extracted payment advices.xlsx` of the entity from the hand-off folder and the downloaded workbooks into tables in the schema `sis_demo`, keyed by run id.
2. A workbook that does not exist is an item failure `HANDOFF_MISSING`, not a silent skip.
3. Loading the same workbook twice into the same run adds no rows.
4. The tables are emptied for a new run; old runs' reports stay as files.

**Tasks.**
| ID | Task |
|---|---|
| MG2.1 | Migration for the run tables |
| MG2.2 | Loaders for the four inputs |
| MG2.3 | Idempotent load |

### MG3. Matching

| Field | Value |
|---|---|
| Depends on | MG2 |

**User story.** As the operator, I want each bank deposit matched to the advices that explain it, so that the run shows which money is accounted for.

**Acceptance criteria.**
1. A deposit is first matched to an advice by UTR; where no UTR matches, by customer and amount.
2. A deposit may be matched to several advices of the same customer when their `TotalCreditedAmount` adds up to the deposit within the tolerance (setting, default 0.00). Alpha Foods' 150.00 and 100.00 match the 250.00 deposit.
3. An advice is matched to at most one deposit, and a deposit is matched once.
4. A deposit with no advice is listed as without advice (Golf Mining); an advice with no deposit as not allocated (Cedar Logistics, Foxtrot Energy).
5. The result of the scenario equals the expected outcomes in the scenario table.

**Tasks.**
| ID | Task |
|---|---|
| MG3.1 | UTR match |
| MG3.2 | Customer and amount match, one deposit to many advices |
| MG3.3 | Tolerance setting |
| MG3.4 | Scenario test |

### MG4. Invoice application and exceptions

| Field | Value |
|---|---|
| Depends on | MG3 |

**User story.** As the operator, I want the invoices of a matched advice applied to the open invoices, so that the run shows what was settled and what was not.

**Acceptance criteria.**
1. Each invoice line of a matched advice is looked up in the entity's outstanding invoices by invoice number.
2. A found invoice is applied for the advice's amount; an invoice not found (INV-5001) is listed as not applied with the reason `INVOICE_NOT_OPEN`, and the receipt is still created for the deposit.
3. An advice whose lines do not add up to its total is flagged, not applied.
4. A customer not in the alias workbook is reported (Zulu Hospitality); the advice is still applied when matched by UTR.
5. Nothing is applied twice on a rerun.

**Tasks.**
| ID | Task |
|---|---|
| MG4.1 | Invoice lookup and application |
| MG4.2 | Exception reasons |
| MG4.3 | Alias report |

### MG5. Post receipts to mock Fusion

| Field | Value |
|---|---|
| Depends on | MG4, MB5 |

**User story.** As the operator, I want the receipts created by the run to appear in mock Fusion, so that the audience sees the posting.

**Acceptance criteria.**
1. For each matched deposit the run posts one receipt with its applications to `POST /receipts`, number built as `<entity> Receipt <dd-MM-yyyy> <n>`.
2. A deposit already posted is not posted again, on a rerun or when the whole run is repeated for the same day.
3. A posting failure marks the item `Failed` for that deposit with the reason, and the others are still posted.
4. The mock's receipts page shows exactly the receipts the run reports.

**Tasks.**
| ID | Task |
|---|---|
| MG5.1 | Receipt numbers |
| MG5.2 | Post and record |
| MG5.3 | Duplicate guard |

### MG6. Reconciliation reports and result mail

| Field | Value |
|---|---|
| Depends on | MG4, MD2 |
| Main backlog | B4 |

**User story.** As the operator, I want a reconciliation report and a mail with the outcome, so that the day ends with a document.

**Acceptance criteria.**
1. The run writes `BankStatement_Report.xlsx` (statement lines with `IS_MATCHED`, `RECEIPT_CREATED`, `MATCHED_INVOICE`, `UTR_NUMBER`, `CUSTOMER_NAME`) and `FinalReconcilReport.xlsx` with the sheets `KPI_Dashboard`, `Transaction_Details`, `Receipt_Applied`, `Receipt_Not_Created`, `PA_Not_Allocated` and `Invoice_Not_Applied`.
2. `KPI_Dashboard` counts bank transactions, receipts created, advices allocated and invoices applied, each with a percentage.
3. A mail to the receivers attaches both workbooks and states the counts; its subject says whether the run completed or had exceptions.
4. The scenario's report matches the expected outcomes row for row.

**Tasks.**
| ID | Task |
|---|---|
| MG6.1 | The two workbooks |
| MG6.2 | KPI sheet |
| MG6.3 | Result mail |

---

## Epic MH: Jobs, schedules and the demo run

### MH1. Main jobs

| Field | Value |
|---|---|
| Depends on | the flow each calls |
| Main backlog | G1 |

**User story.** As the operator, I want each flow started from the Orchestrator UI as a job, so that the audience sees the platform start it.

**Acceptance criteria.**
1. Four one-step scripts (`maildispatch-main`, `padvice-main`, `bankcheck-main`, `carun-main`; `excelextract-main` is not part of the demo) each make one `http.post` to the flow's start endpoint and end at once, using the address from a group variable.
2. Each is published, tagged `latest`, and starts from **Run now** with the entity and date as parameters.
3. A busy or invalid answer from the flow makes the run `FAILED` with the reason.
4. No script contains a credential or an address that is not a variable. Each names only the variables its flow needs (MA3).

**Tasks.**
| ID | Task |
|---|---|
| MH1.1 | The four scripts, validated with the Tracto validator |
| MH1.2 | Publish and set `latest` |
| MH1.3 | Group and variables for the service addresses |

### MH2. Schedules and Run now parameters

| Field | Value |
|---|---|
| Depends on | MH1 |
| Main backlog | G2 |

**User story.** As the operator, I want each flow to have a schedule, and to start it by hand for one entity or date, so that I can show both.

**Acceptance criteria.**
1. A schedule exists for each main job with the times of the daily chain from [README.md](README.md), created disabled so that nothing runs by itself during the demo.
2. **Run now** accepts the entity and the date and passes them to the flow.
3. The Schedules page shows the next run and the last runs of each.

**Tasks.**
| ID | Task |
|---|---|
| MH2.1 | Create the schedules |
| MH2.2 | Parameters for entity and date |

### MH3. Demo chain

| Field | Value |
|---|---|
| Depends on | MH1 |

**User story.** As the operator, I want one job that runs the flows in order and stops at a failure, so that I can run the whole day with one press when I do not step through it.

**Acceptance criteria.**
1. `sis-demo-chain` starts flows 2, 4, 1 and 5 in that order, each only when the one before has ended with no failed item.
2. It records, per flow, the batch id and the result, and shows them in its own output.
3. A flow that ends with failed items stops the chain and the run shows which one.
4. The flows remain startable one by one.

**Tasks.**
| ID | Task |
|---|---|
| MH3.1 | Chain endpoint or script |
| MH3.2 | Result record |

### MH4. Demo runbook

| Field | Value |
|---|---|
| Depends on | all |

**User story.** As the presenter, I want a step-by-step runbook, so that the demo runs the same each time.

**Acceptance criteria.**
1. `tracto/docs/SIS/mock-demo-runbook.md` lists, in order: what to check before (services up, mailbox sign-in, extraction mode, clean state), how to send the mails, each flow to press and what appears, the upload to mock Fusion, the results to open, and how to reset.
2. Each step names the screen, the folder or the file to show.
3. It lists what can go wrong (a mailbox not signed in, the extraction service down, an upload rejected) and the action for each.
4. The runbook holds no credential.

**Tasks.**
| ID | Task |
|---|---|
| MH4.1 | Write the runbook after a full rehearsal |
| MH4.2 | Short checklist for the minutes before |

### MH5. End-to-end rehearsal check

| Field | Value |
|---|---|
| Depends on | all |

**User story.** As a developer, I want a command that runs the whole scenario and compares the result with the expected outcomes, so that a change that breaks the demo is found before the demo.

**Acceptance criteria.**
1. The command resets the demo, loads the scenario, runs the flows in order against the stub or the live extraction service, and compares each file and report with the expected result in the scenario file.
2. It prints one line per expectation, pass or fail, and exits non-zero when any fails.
3. It does not read or write the real mailboxes when run in stub mode; the mail step reads a local test mailbox.
4. It leaves no state that stops a following run.

**Tasks.**
| ID | Task |
|---|---|
| MH5.1 | Runner and comparison |
| MH5.2 | Local test mailbox for the mail step |

---

## Decisions

| # | Point | Decision |
|---|---|---|
| 1 | Where credentials are kept | Orchestrator secrets and group variables, passed by each main job to `sis-service` per run (MA3) |
| 2 | How the Outlook mailbox signs in | Entra app registration: tenant ID, client ID and client secret, application permissions `Mail.Read` and `Mail.Send` with admin consent, limited to the demo mailbox by an application access policy. Kind `graph-app` |
| 3 | How Gmail signs in | IMAP and SMTP with an app password; 2-step verification and IMAP turned on for the account. Kind `imap` |
| 4 | What mock Fusion accepts and returns | XML, in the shape of the Oracle Fusion reports; the flows convert it to `.xlsx` |
| 5 | Who reconciles | The demo reconciler in Go (epic MG); the Python collection accounting service is not run |

## Open points

| # | Point | Default until answered |
|---|---|---|
| 1 | The extraction service and its API, to be supplied: address, the prompt id for the demo layouts, and one sample PDF it reads correctly | Contract in `extraction-service.md`; PDFs follow its sample layouts; stub mode if the service is not available |
| 2 | Whether the demo mails are sent by hand or by the `send-demo-mails` command, and from which address | Both are built; the command sends from each mailbox to the other |
| 3 | The two demo entities and their layouts | `DEMOIN` with the 24-column layout, `DEMOAU` with the 15-column layout |
| 4 | Whether the demo runs on one machine | One machine, all services started by `start-demo.sh` |
