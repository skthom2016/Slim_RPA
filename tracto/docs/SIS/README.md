# SIS on Tracto

Created: 2026-11-13 | Last updated: 2026-11-30

Analysis of the SIS payment-advice automation and how each part of it is rebuilt on Tracto. One document per flow: what the process does today, what shape it takes in Tracto, what has to be built, and what still has to be answered before it can be.

No code here. Each document ends with an **Open questions** section — those are the points where building would mean guessing.

| Document | The flow | Shape in Tracto |
|---|---|---|
| [stories/](stories/README.md) | **Stories and tasks** — 43 stories with acceptance criteria and tasks for building the flows on Tracto, the order of work and the open gaps | The backlog |
| [mock-demo-stories.md](mock-demo-stories.md) | **Mock demo** — stories and tasks for a client showcase of the flows with real mailboxes, the real extraction service and a mock Oracle Fusion | The demo backlog (`sis-mock` branch) |
| [diagrams/](diagrams/README.md) | **Flow diagrams** — the draw.io file with the overview, the components and calls, how a flow runs and one page per flow, with a guide per page explaining every box | To read with the diagram |
| [open-questions.md](open-questions.md) | **Open questions** — every question still open, written so each can be answered on its own, grouped by process and by who answers | To send for answers |
| [build-defaults.md](build-defaults.md) | **Working defaults** — the default the code follows for each open question until it is answered | For the build |
| [SIS-01](SIS-01-bank-avail-check.md) | **BankAvailCheck** and **InternationalBankAvailCheck** — check each entity's bank statements have arrived, start a fetch bot for the ones missing, mail the result; the International copy retries every five minutes | Go process, no script |
| [SIS-02](SIS-02-email-pa-dispatcher.md) | **EmailPADispatcher** — read the entity mailboxes, file every advice by customer and type, raise a work item per file, chase the sender when a file is unusable | Go process, no script |
| [SIS-03](SIS-03-india-excel-extraction.md) | **India.Excel.Extraction** — validate the spreadsheet advices against the agreed layout, clean them, map them onto the standard table | Go process, no script |
| [SIS-04](SIS-04-payment-advice-extraction.md) | **Payment.Advice.Extraction** — read the PDF advices, correct them per customer, produce the same standard table | Go process over the extraction service, no script |
| [SIS-05](SIS-05-international-bot1.md) | **International_Bot1_SXP** — start the collection accounting run for an International entity through its batch file, read two result counters, mail the outcome with the bank statement and outstanding reports | Go process, no script |
| [configuration-workbooks.md](configuration-workbooks.md) | **Configuration workbooks** — which sheets are used (`Settings` of `MasterConfig.xlsx`, every sheet of `BankMaster.xlsx`), and how the entity lists differ | Reference for the stories |
| [payment-advice-samples.md](payment-advice-samples.md) | **Payment advice samples** — what the DTSS and Southern Cross Protection documents and outputs show: layouts, extracted fields, the faults in today's output, what the loader does with them, and what Tracto must do | Reference for the stories |
| [output-workbook-reference.md](output-workbook-reference.md) | **Output workbooks, column by column** — source field, cleaning rule, fill rate and storage type of every column, for both entity layouts | Reference for the stories |
| [known-faults-in-current-output.md](known-faults-in-current-output.md) | **Known faults in the current output** — each fault in the files and in the loader, with evidence, effect and how Tracto avoids it | Reference for the stories |
| [folders-and-files.md](folders-and-files.md) | **Folders and files** — every folder and subfolder the four flows create, and where each sub-workbook and merged workbook is saved | Reference for the stories |
| [collection-accounting-handoff.md](collection-accounting-handoff.md) | **The hand-off** — how extracted advices reach the existing Python collection accounting service | Reference: the workbook layout flows 3 and 4 write |
| [extraction-api-exists-and-additions.md](extraction-api-exists-and-additions.md) | **Extraction API: what exists and what to add** — current features, what is missing, and what each attachment type in the UiPath flow needs | Handed to the module team |
| [extraction-module-updates.md](extraction-module-updates.md) | **Extraction module updates** — what the existing module still needs: PDF password management and image extraction | Handed to the module team |
| [extraction-service.md](extraction-service.md) | **The extraction service** — the existing Go + Python service flow 4 calls instead of UiPath Document Understanding | Already exists; reference only |

## Conversion at a glance

| Flow | Main job | Child jobs | Go service | Browser runtime | What it creates |
|---|---|---|---|---|---|
| 1 BankAvailCheck | `bankcheck-main`: one `http.post` to `/bankcheck/start`, then ends | None. Go runs the fetch bot as a program | `/bankcheck/start`; uses file checks, mail send, the program runner and the sheet engine | Not needed | Nothing except cell `A2` of `BankMaster.xlsx` and two mails |
| 2 EmailPADispatcher | `maildispatch-main` to `/maildispatch/start` | None | `/maildispatch/start`; uses mail read and send, file operations, the appending write and work items | Not needed | The dated folder tree with `PDF_JPEG`, `XLS` and `MailBody`, the `PA_` pre-download, the trackers |
| 3 India.Excel.Extraction | `excelextract-main` to `/excelextract/start` | None | `/excelextract/start`; uses file operations, sheet reads, the appending write and mail send | Not needed | One consolidated `Extracted Payment Advices.xlsx` per entity per day, its timestamped copy and the `Extracted Standard Excel Advices` archive folder |
| 4 Payment.Advice.Extraction | `padvice-main` to `/padvice/start` | None. Each document is one step in the Go loop | `/padvice/start`; calls the document extraction process (LLM), file operations, the appending write and mail send | Not needed | Per-document workbooks, the consolidated workbook, the hand-off workbook, the `Exception` and `ExtractedPDF` folders and the daily log |
| 5 International_Bot1_SXP | `carun-main` to `/carun/start` | None. Go runs the collection accounting batch as a program | `/carun/start`; uses file operations, the program runner, a cell write and mail send | Not needed | Nothing except cells `B2` and `B3` of `Response_Report.xlsx` and one mail |

- **No child flow is created for any of them.** Each flow is a main job and a Go service that loops over entities, files or documents, with its own status per item.
- **The desktop runtime is used only to run the one-step main job**, which is a single HTTP call. No step drives a window or an application.
- **The browser runtime is not needed anywhere.** No UiPath flow automates a web page; the fetch bot is a console script.

The full folder map, with the subfolders each flow creates and where the sub-workbooks and merged workbooks are saved, is in [folders-and-files.md](folders-and-files.md).

## How the flows fit together

```
mailboxes ──▶ 02 dispatcher ──┬──▶ 03 spreadsheet advices ──┐
                              │                             ├──▶ standard table ──▶ collection accounting
                              └──▶ 04 PDF advices ──────────┘                        (Python + MySQL, posts
                                        │                                             receipts and TDS to the ERP)
                                        └── extraction service

01 bank availability runs alongside, ahead of the bank-statement processing
collection accounting run (bot_run.py): Indian entities started from the web page (Start Process),
                                         International Bot 1 started by flow 5,
                                         International Bot 3 started from the web page (run-bot-sxp.php)
```

## The daily chain: what starts each step

The steps of one working day, in order. Bot 1 and Bot 3 are not UiPath processes: they are two International copies of the Python collection accounting program (`bot_run.py`), on the same server as the web page. The web page starts a copy by running it with `shell_exec` from a PHP file; UiPath starts one by running a batch file. Neither is an API call.

| # | Step | Started today: Indian | Started today: International | In Tracto | Still open |
|---|---|---|---|---|---|
| 1 | **Mail download.** Read the customers' payment advice mails and save the attachments into dated folders | UiPath `EmailPADispatcher`, time trigger at 10:00 | UiPath International mail monitoring, time trigger at 05:45 Australian time | **Flow 2** (`maildispatch-main`): two schedules, Indian at 10:00 and International at 05:45 Australian time | Time zones and days of the week (q90, q11); the International mail monitoring package (q113); mailboxes and passwords (q2, q33) |
| 2 | **Extraction.** Read the PDFs and spreadsheets and write `Extracted payment advices.xlsx` | By hand: a SPOC selects `Payment.Advice.Extraction` or `India.Excel.Extraction` in UiPath Assistant and clicks Run, for all Indian entities | UiPath PDF extraction, time trigger at 05:49 Australian time | **Flow 4** (PDF and image advices) and **flow 3** (Indian spreadsheet advices). Indian: the SPOC presses Run now in the Tracto console. International: flow 4 on a schedule at 05:49 | Whether the Indian start stays by hand or follows flow 2 (q91); the International package (q113); extraction service additions (q96–q99) |
| 3 | **Bank check.** Check today's bank statement files have arrived; run the fetch bot for the missing ones | UiPath `BankAvailCheck`, time triggers at 11:00 and 11:30 | UiPath `InternationalBankAvailCheck`, time trigger at 07:00 Australian time, then every five minutes until available | **Flow 1** (`bankcheck-main`): Indian schedules at 11:00 and 11:30; International schedule at 07:00 Australian time, with its five-minute retry | Retry limit (q106); success queue (q107); MSS-Security (q13); the fetch bots' calendar (q115–q117); what the 11:30 run is for (q90) |
| 4 | **Bot 1.** Load the advices into MySQL; download the bank statement and outstanding invoices from Oracle Fusion | Not separate: the Indian program does steps 4 and 5 in one run, started by a person from the web page (`run-bot.php`) | UiPath `International_Bot1_SXP`, time trigger at 07:55 Australian time, through `run_SXP_bot.bat` | **Flow 5** (`carun-main`): a schedule at 07:55 runs the same `run_SXP_bot.bat` and mails the result. The Indian run stays a person's click | Time zone (q11); what sets `active_bot_run_id` (q4); calendar after 31 Dec 2026 (q3); fixed time or after the bank check (q107) |
| 5 | **Bot 3.** Match advice, bank line and invoice; create and apply receipts in Oracle Fusion; write the reconciliation reports | See step 4 | A person, from the web page (`run-bot-sxp.php`) | **No change.** Stays a person's click, outside Tracto | Which page calls it, and whether it should be scheduled (q1) |

The start times and who starts each step are confirmed by SIS. Still open: the time zone of the Indian times, the exact Australian zone, and the days of the week (q90, q11, q114). The International bank check starts at 07:00 and can keep retrying past 07:55, when Bot 1 starts on a fixed time (q107).

## Files supplied and files still needed

### Supplied

| Kind | Files |
|---|---|
| UiPath packages | `BankAvailCheck` 1.0.4, `EmailPADispatcher` 1.0.10, `India.Excel.Extraction` 1.0.7, `Payment.Advice.Extraction` 1.0.57, `International_Bot1_SXP` 1.0.3, `InternationalBankAvailCheck` 1.0.1 |
| Live batch files | `run_Bank_bot.bat` (Indian fetch bot), `run_Bank_bot_MSS-Security.bat`, `run_Bank_bot_Southern-Cross-Protection.bat` (International fetch bots); `run_SXP_bot.bat` as text in a message, not as the file |
| Web page launchers | `run-bot.php` (Indian program), `run-bot-sxp.php` (Bot 3) |
| Python code | Indian `collectionaccounting`; International `ca_international_SXP_1` (Bot 1) and `ca_international_SXP` (Bot 3); fetch bots `collectionaccountingBankCheck` (Indian), `collectionaccountingBankCheck_MSS` and `_SXP` |
| Web application | `ca_with_pa` (PHP) |
| Workbooks | `MasterConfig.xlsx`, `MasterConfig_International.xlsx`, `BankMaster.xlsx`, `BankMasterInternational.xlsx`, `MSS_SXP_BotRun.xlsx`, `Bot_run_Configurations.xlsx`, `Validation Station.xlsx` |
| Customer alias sheets | `Customer_Alias_<entity>.xlsx` for 15 Indian entities, uploaded by the SPOC through the web page ([configuration-workbooks.md](configuration-workbooks.md#the-customer-alias-sheets)) |
| Database | Structure of the Indian database `collection_accounting` (`.sql`) |

The `run_bot.bat` inside each Python code folder points at a developer path (`D:\Python\...`) and is not the file the live system runs.

### Still needed

| File or answer | Why | Question |
|---|---|---|
| The International mail monitoring and PDF extraction packages, if they differ from the Indian ones | Flows 2 and 4 for the International entity | q113 |
| The days of the week and time zone of each UiPath trigger | The cron of every schedule | q114 |
| `run_SXP_bot.bat` as the file | Only the text has been shared; enough to proceed | none |
| Whether row 1 of `Bot_run_Configurations.xlsx` (a note) is in the live file, and which of the two calendars is right | The window every fetch bot reads | q115, q116 |
| Structure of `ca_with_pa_sxp` and the three bank-check databases | Duplicate handling and `active_bot_run_id` | q5, q109 |
| The page or button that calls `run-bot-sxp.php` | How Bot 3 is prepared and started | q1 |

## What they have in common

Across all four, the work that has to be built is almost the same handful of pieces: filesystem operations, sending and reading mail, an appending write to a sheet, and a source of batch items that is not sheet rows. Build those once and three of the four flows are mostly plumbing after that.

**Not one step in the four flows needs a worker.** The fetch bot in flow 1 was the last candidate and it turns out to be a console script, which Go can start itself. Everything else is files, spreadsheets, mail and documents. In UiPath all of it had to run inside a robot holding a desktop session; on Tracto each flow is a schedule, a one-line main job and a Go process.

What that leaves Tracto's job system doing here is worth saying: the schedule, the run record, the per-item status and the audit trail. That is not nothing — it is what makes the work observable and rerunnable — but no script drives an application in any of the four.

**The hand-off to collection accounting is a file.** The UiPath flows never call an API or touch MySQL, and the Python service has no API: it is started as a program (`bot_run.py`, through a batch file), by a person from the web page for the Indian entities and by flow 5 for the International ones ([SIS-05](SIS-05-international-bot1.md)). Flows 3 and 4 write `Extracted payment advices.xlsx` into fixed folders, and the existing Python service loads it. Tracto keeps exactly that. See [collection-accounting-handoff.md](collection-accounting-handoff.md) for the layout the loader reads and what flows 3 and 4 must write.

**The queue is a working default, not a settled point.** Everything flow 2 produces is work for a later process, so these documents needed an answer to what a work queue is in Tracto. The working default is a queue-items table in PostgreSQL, decided in [SIS-02](SIS-02-email-pa-dispatcher.md). There is no review screen in this migration, so the reason that first favoured the table no longer applies, and at about 45 documents a working day a sheet is sufficient and simpler. Sheet or table is to be confirmed. Sheets stay for configuration a person edits and for the output workbooks.

**The entity lists differ from one flow to the next.** Seventeen entities appear across the configuration and the Python service, and no two lists match: RARE is dispatched and extracted but has no bank sheet and is not loaded by collection accounting; AEPL and RHSPL are loaded but never dispatched; ONESIS has no recipient. Tracto holds one entity table with a flag per flow. The comparison is in [configuration-workbooks.md](configuration-workbooks.md).

**Two flows are mostly copy-paste today.** Flow 3 is one routine duplicated per entity in a single 500 KB file; flow 4 has five per-customer workflows behind a 180 KB dispatcher. In both the differences are data, so a profile sheet and a rules table replace them, and adding a customer becomes adding a row.

## Before any of this is built

Every one of the four packages carries credentials in clear text or writes them to a log — an Azure AD client secret in a shared workbook, a mailbox password logged at `Info` on every run, two SMTP passwords and a live estate configuration workbook published inside a package, an OCR API key and about fifty document passwords. Each document records the detail under **Security findings**, without reproducing any value. Rotating them is independent of any Tracto work and should not wait for it.
