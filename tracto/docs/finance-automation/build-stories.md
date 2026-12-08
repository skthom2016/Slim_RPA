# Finance automation: build stories and tasks

Created: 2026-12-08 | Last updated: 2026-12-08

The work still to do for processes A1, A2 and B, set against the client's answers to the open questions (`NeeliRPA-Finance-Automation-open-Questions_with_reponses.docx`). How each answer changes the design is in `feasibility.md`, section 13. The proof of concept is described in `poc-demo.md`. The shared Tracto features these stories need are in `general-dev-work.md` (G-1 to G-11).

Status key:

| Status | Meaning |
|---|---|
| **Done (PoC)** | Built and tested in the proof of concept against dummy systems; the logic carries over |
| **To do** | Needed for the real build; nothing blocks it |
| **New** | Added because of the client's answers |
| **Waiting** | Cannot be finished until the named question is answered or the named item is received |
| **Shared** | A Tracto feature every client needs: built on `general-dev`, merged into `general`, then into this branch. The G number points to `general-dev-work.md` |

Sizes: S up to 3 days, M 1 to 2 weeks, L more than 2 weeks.

## What the answers settled

| Topic | Answer |
|---|---|
| Location | Singapore: DBS bank, GST, SGD, time zone Asia/Singapore |
| Claims platform | Whyze. Finance exports approved claims as Excel or CSV into a SharePoint library; NeeliRPA reads the file |
| Accounting system | Xero, through its API: contacts, draft bills, batch payments. Finance keeps approving bills in Xero |
| Shared location | One SharePoint document library, reached with a dedicated service account or application access |
| Bills to pay | Finance groups them into a batch payment in Xero; NeeliRPA reads the batch through the Xero API |
| Payee bank details | Not in Xero. A payee reference file in SharePoint, kept by Finance |
| Payment file | DBS IDEAL bulk payment upload format, saved to SharePoint; the officer uploads and authorises in DBS IDEAL |
| Giving portals | Four: Giving.sg, GiveAsia, Deeda, Benevity. UK Online Giving Foundation pays out Benevity's donations and is not a separate portal |
| Portal sign-in | Deeda and GiveAsia: user name and password. Giving.sg: password and a passcode by email, plus a second code to open the exported report. Benevity: password and a passcode by SMS |
| CAPTCHA | None on any of the four portals |
| Settlement date | The date the money arrives, from the bank statement. Portal payout reports help where they exist, but the design must not need them |
| Donation management system | Reached through its screens: its own import for new donations, its edit screen for dates, its search or report export to read back. No API, no database. A dedicated automation account |
| Date changes | Allowed after a receipt is issued; after a month is closed still to be validated. Only the date is changed, never the receipt type |

## Common

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| FC-1 | As the finance team, we want every date and time handled in Singapore time, so that donations near midnight fall in the right day and month. The proof of concept uses India time (`parse.go`, `portals.go`) | **New** | S | |
| FC-2 | As NeeliRPA, I sign in to SharePoint as the dedicated service account, so that no person's account is used. The sheet service already signs in once with the device-code flow and keeps the connection; the service account is signed in the same way | To do | S | Service account from the client |
| FC-3 | As NeeliRPA, I read any file from a SharePoint folder (CSV, Excel, a portal export) and write any file to one (payment file, merged donations, reconciliation report), so that every input and output stays in the shared library. Today the sheet service reads and writes cells of a workbook only; whole-file download, upload and listing a folder are new | **New**, **Shared** (G-6) | S | FC-2 |
| FC-4 | As IT, we may refuse a user-type service account; NeeliRPA then signs in as an application limited to the one site (Microsoft Graph application access, `Sites.Selected`) | **New**, **Shared** (G-7), only if needed | S | Client's IT decision |
| FC-5 | As the finance officer, I am told the result of each run (counts, totals, items needing attention) by email or Teams | To do, **Shared** (G-8) | S | Which channel and recipients |
| FC-6 | As the operator, the finance service runs on the client's machine or server that reaches Xero, SharePoint, the donation system and the four portals | To do | S | Which machine |

## A1: approved claims to draft bills in Xero

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| A1-1 | As NeeliRPA, I check each claim (required fields, known category, positive amount, receipt), flag a failed claim with its reason and never bill a claim twice | Done (PoC) | | |
| A1-2 | As NeeliRPA, I read the Whyze export (Excel or CSV) from the agreed SharePoint folder, treat each file once (recorded with its checksum) and keep a claim-id record, since Whyze cannot be told a claim was transferred | **New** | S | FC-3; a sample Whyze export |
| A1-3 | As NeeliRPA, I connect to Xero through its API with a one-time consent, keeping the refresh token encrypted, or through a Xero custom connection where the organisation's plan offers it | **New** | M | Xero app registration by the client |
| A1-4 | As NeeliRPA, I find the claimant's Xero contact by the agreed key, create it when missing, and stop the claim when two contacts match | **New** | S | A1-3; the matching key (employee number, email or name) |
| A1-5 | As NeeliRPA, I create one draft bill (Xero bill, status Draft) per claim with one line per expense item: account code, GST tax rate and tracking from the coding table, the claim id as reference, checked by reference before creating so a rerun never duplicates it | **New** | S | A1-3; the coding table |
| A1-6 | As the finance officer, I review and approve the draft bills in Xero as today. The proof-of-concept bill PDF is no longer needed | Done (unchanged) | | |
| A1-7 | Still to answer: the matching key, the coding table (category to account code, tax rate, tracking), one bill per claim or per claimant, reference and due date, run times, volumes | **Waiting** | | Client |

## A2: Xero batch payment to one DBS IDEAL file

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| A2-1 | As NeeliRPA, I group the bills by payee, leave out a payee with missing or unmatched bank details with the reason, check the count and total, and never put a bill in two files | Done (PoC) | | |
| A2-2 | As the finance officer, I start the file for one batch with a button or from the console | Done (PoC) | | |
| A2-3 | As NeeliRPA, I list the Xero batch payments not yet turned into a file and read the chosen batch with its bills through the Xero API. To validate on the client's Xero: what the batch payment endpoint returns, and that creating a batch in Xero already marks its bills as paid (so the file must follow the batch exactly) | **New** | S | A1-3; a test batch in the client's Xero |
| A2-4 | As NeeliRPA, I read the payees' bank details from the payee reference file in SharePoint and match each Xero contact to a row by the agreed key | **New** | S | FC-3; the file's columns and the matching key |
| A2-5 | As NeeliRPA, I write the file in the DBS IDEAL bulk payment upload format (payment type, bank codes, header and trailer as DBS specifies), replacing the proof of concept's illustrative CSV, and re-read it to check count and total | **New** | M | The DBS IDEAL file specification and a file DBS has accepted |
| A2-6 | As NeeliRPA, I save the file to the agreed SharePoint folder and notify finance without account numbers | To do | S | FC-3, FC-5 |
| A2-7 | Still to answer: the payee file's columns and its key to the Xero contact, DBS payment type (FAST or GIRO), what happens when a payee is invalid (leave out or stop the file) | **Waiting** | | Client |

## B: donations from four portals

### Collecting from the portals

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| B-1 | As NeeliRPA, I sign in to a portal with a user name and a password kept as an Orchestrator secret, download the reports, sign out, and report a refused sign-in clearly while the other portals carry on | Done (PoC, three dummy portals) | | |
| B-2 | As NeeliRPA, I collect from **Deeda** unattended: browser child written against the real screens, reading `GP<n>_DEEDA_*` | To do | S | A test account; the screens and a sample report |
| B-3 | As NeeliRPA, I collect from **GiveAsia** unattended, the same way | To do | S | As B-2 |
| B-4 | As a script, I can stop at a step and wait for an answer (a passcode), shown in the console as **waiting for input**, answered by a person or by a program through the Orchestrator, never logged, with a time limit. Nothing in Tracto pauses a run for an answer today | **New**, **Shared** (G-1 to G-4) | M | |
| B-5 | As NeeliRPA, I read the passcode Giving.sg mails to the agreed mailbox (Microsoft Graph mail reading as the service account) and answer the waiting step myself, so **Giving.sg** is collected unattended. The second code, asked before the exported report opens, is answered the same way. A new session is opened on every run | **New**, **Shared** (G-5) | M | B-4; a mailbox NeeliRPA may read; how the export is delivered (in the session or by an emailed link) |
| B-6 | As the finance officer, I type the **Benevity** SMS passcode in the console when the run asks for it (seconds per run); the other portals do not wait for me | **New** | S | B-4 |
| B-7 | As the finance team, we may let Benevity use an authenticator app instead of SMS. NeeliRPA then holds the authenticator key as an Orchestrator secret of kind `totp` (already built) and Benevity runs unattended | **New**, optional | S | Whether Benevity offers it; the client's decision to let NeeliRPA hold the key |
| B-8 | As NeeliRPA, I read each portal's export format (columns, dates, amounts, fees) into the common format, for four portals instead of three | Done (PoC, three formats) / To do (real formats) | S per portal | A sample report per portal |
| B-9 | Still to answer: terms of use of each portal for automated sign-in and download; collection days and times | **Waiting** | | Client |

### Settlement dates and the bank statement

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| B-10 | As NeeliRPA, I take a donation's settlement date from the **date the money arrived** on the bank statement, and no longer from the portal's payout date. The proof of concept takes the date from the payout report and uses the bank only to check the amount | **New** | M | B-11 |
| B-11 | As NeeliRPA, I link each bank receipt to the donations it pays: by the payout report where the portal has one, otherwise by portal (the payer name on the statement, where "UK Online Giving Foundation" means Benevity), period and the donations' net total. A receipt that matches no group, or more than one, is flagged to Finance, never guessed | **New** | M | Sample statement lines for each portal's payouts; each portal's payout cycle |
| B-12 | As NeeliRPA, I read the DBS statement extract from the agreed SharePoint folder. NeeliRPA never signs in to DBS IDEAL, so the statement must come from Finance placing the extract there, from DBS sending it automatically, or from Xero's DBS bank feed through the Xero API (to validate). The proof of concept reads a dummy bank API | **New** | S | How the statement reaches Finance; its format |

### The donation management system, through its screens

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| B-13 | As NeeliRPA, I load new donations by writing an import file in the system's own import layout and uploading it through its import screen (browser `upload`, now built), then reading the import result. The proof of concept loads through a dummy API | **New** | M | The product's name; its import layout; a test account |
| B-14 | As NeeliRPA, I never load a donation twice: before the import I read back what the system holds (search or report export, browser `download`) and match by the portal transaction id kept in an agreed field | **New** | S | Which field holds the transaction id |
| B-15 | As NeeliRPA, I correct each donation's date on its edit screen: one browser child per donation, queued by the finance service, logged one by one. Only the date changes | **New** | M | The edit screen; a test account |
| B-16 | As NeeliRPA, I read the system's totals for the reconciliation from its report export | **New** | S | Which report |
| B-17 | Still to validate: a date change after the month is closed | **Waiting** | | Client's test |

### Reconciliation

| Id | Story | Status | Size | Depends on |
|---|---|---|---|---|
| B-18 | As the finance officer, I receive a reconciliation per portal and payout: portal total against the donation system, and the payout against the bank receipt, with every mismatch listed | Done (PoC) | | |
| B-19 | As NeeliRPA, I save the consolidated file and the reconciliation to SharePoint | To do | S | FC-3 |
| B-20 | Still to answer: what difference is acceptable (fees, rounding), and how fees are recorded | **Waiting** | | Client |

## Changes to the proof of concept

So that the demonstration matches the agreed design:

| Id | Change | Status | Size |
|---|---|---|---|
| P-1 | Singapore time zone and SGD throughout (FC-1) | **New** | S |
| P-2 | A fourth dummy portal that mails a passcode, and one that sends a passcode the officer types in, once B-4 exists | **New** | S each |
| P-3 | The dummy donation system becomes screens: an import page, a donation edit page and a report export, used by browser children instead of its API (B-13 to B-16) | **New** | M |
| P-4 | The dummy bank becomes a statement file placed in a folder, and B2 takes the settlement date from it (B-10 to B-12) | **New** | S |
| P-5 | The dummy accounting screens show a batch payment, and A2 builds the file from the chosen batch (A2-3) | **New** | S |
