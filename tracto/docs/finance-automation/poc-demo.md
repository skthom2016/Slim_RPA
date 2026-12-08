# Finance automation proof of concept: demo guide (A1, A2 and B)

Created: 2026-11-27 | Last updated: 2026-12-08

This proof of concept shows three processes running on NeeliRPA with dummy client systems:

- **A1:** approved staff claims become draft bills (a PDF and a bill record each), with no re-keying.
- **A2:** the bills the finance officer approves become one bank payment file per payment date.
- **B:** NeeliRPA signs in to three online giving portals, downloads their donation and payout reports, merges them, loads the new donations into the donation management system, corrects donation dates to settlement dates at month end, and reconciles the portals against the donation system and the bank.

In A1 and A2 every hand-over between steps is a file in a folder, so each step can be shown on screen. Process B keeps its records in its own database and writes its files to `poc-data/donations/`.

## What is where

Everything lives under `tracto/finance-poc/`:

| Folder | Contents |
|---|---|
| `mock-app/` | The dummy client application (React, Vite): claims, bills, payments, donations. Port 5173 |
| `mock-systems/` | The dummy outside systems of process B (Go): three giving portals (BrightGive 5201, OpenHeart 5202, Kindly Collect 5203), the bank's statement API (5204) and the donation system's API (5205) |
| `finance-service/` | The NeeliRPA finance service (Go). Port 5095 |
| `scripts/` | The scripts (A1, A2, and for B three portal scripts and three main jobs), `setup-b.ps1` and `publish.ps1` |
| `seed/` | A1 and A2 seed data: employees, expense categories with account codes, payees with bank details, the four claims the demo starts with |
| `poc-data/` | The hand-over folders, emptied and re-seeded by **Reset demo data** |

Process B's data is in the PostgreSQL database `finance_poc` on the Tracto database server, created on first start: the portals, the bank and the donation system each have a schema (`portals`, `bank`, `donsys`), and NeeliRPA's own records are in `finance`.

The hand-over folders under `poc-data/`:

| Folder | What is in it | Written by |
|---|---|---|
| `claims/submitted/` | Claims submitted by employees, waiting for the officer | App |
| `claims/approved/` | One JSON per claim the officer approved | App (officer approves) |
| `claims/processed/` | Claims whose draft bill has been created | A1 |
| `bills/draft/` | One PDF and one JSON per draft bill | A1 |
| `bills/approved/` | Bill JSON approved by the officer, with the payment date | App (officer approves) |
| `bills/paid/` | Bill JSON that went into a payment file | A2 |
| `payments/` | `PAY_<date>_<n>.csv` bank payment files and a `.summary.json` per file | A2 |
| `exceptions/` | Claims (`CLM-….json`) and payees (`PAYEE-….json`) that could not be processed, with the reason | A1, A2 |
| `donations/raw/<run>/<portal>/` | The two files each portal script downloaded in one collection | B1 (portal scripts) |
| `donations/merged/` | All portals' donations in one common format, `donations_<from>_<to>.csv` | B1 |
| `donations/reconciliation/` | `reconciliation_<month>.csv` and `.json` | B3 |

The seed data includes two deliberate exceptions:

- Tom Reed's claim CLM-0002 has an item in the category **Taxi (overseas)**, which has no account code. A1 stops it.
- Sara Lim has **no account number** on record. A2 leaves her out of the payment file.

Process B's seed data (October 2026) has three:

- Farah Khan's OpenHeart donation B-18 was keyed into the donation system by hand earlier, as **70.00** instead of 75.00.
- BrightGive payout PA-77 arrived in the bank **0.50 short** (145.00 for a net of 145.50).
- Kindly Collect payout KC-14 has **not arrived** in the bank.

Kindly Collect donation C-3003 (Jon Park, 30 Oct) is not paid out yet, so it has no settlement date.

## Starting everything

From the repository root in Git Bash:

```bash
./start-demo.sh
```

Choose **1) Keep everything**. Windows Terminal opens one tab per service. The last three tabs are the finance proof of concept:

- **9 Finance mock systems** runs `go run .` in `tracto/finance-poc/mock-systems`: the three portals, the bank API and the donation system API.
- **10 Finance service** runs `go run .` in `tracto/finance-poc/finance-service`.
- **11 Finance app** runs `npm run dev` in `tracto/finance-poc/mock-app`. On first start it runs `npm install`.

Tab **6 Browser runtime** gives the browser worker two file folders: Downloads, and `tracto\finance-poc\poc-data\donations\raw`, where the portal scripts save their files.

To start only the finance tabs in an existing demo window: `./start-demo.sh finance-mocks finance-service finance-app`.

**One-time set-up of process B**, after the Orchestrator is running:

```powershell
powershell -ExecutionPolicy Bypass -File tracto\finance-poc\scripts\setup-b.ps1
```

It does three things, and running it again changes nothing:

1. Writes `DATABASE_URL` (database `finance_poc`) into the `.env` of `mock-systems` and `finance-service` when missing, with the user and password of the sheet service's setting. Restart tabs 9 and 10 after the first run.
2. Signs in to the Orchestrator as `admin` (add `-User` and `-Password` if the password was changed) and creates:
   - three secrets, `brightgive-password`, `openheart-password` and `kindly-password`;
   - the group **Donation portals** with nine variables, each portal's `_URL`, `_USERNAME` and `_PASSWORD` (the password points at its secret), readable only by the three portal scripts.
3. Writes the group's number into the three portal scripts (`${env:GP102_...}` when the group is number 102), then runs `publish.ps1`.

**Publish the scripts.** `setup-b.ps1` already does this. Run it on its own after a "Start fresh", which clears the published scripts and schedules:

```powershell
powershell -ExecutionPolicy Bypass -File tracto\finance-poc\scripts\publish.ps1
```

It publishes the eight scripts, sets them as **latest**, and creates these schedules (Asia/Kolkata), all **disabled**:

| Script | Schedule |
|---|---|
| A1 | 08:00 and 15:00 every day |
| B1 collect | 07:00 every day |
| B2 month-end | 06:00 on the 10th, once the payouts of the month before have been settled |
| B3 reconcile | 08:00 on the 10th |

**Check before the audience arrives:**

| Check | Where |
|---|---|
| Orchestrator console opens and you can sign in (`admin`) | http://localhost:4000 |
| Workers tab shows the desktop and browser runtimes **AVAILABLE** | Console, Workers |
| Artifacts tab lists the finance scripts, marked **latest** | Console, Artifacts |
| Secrets tab lists the three portal passwords; Groups tab shows **Donation portals** | Console |
| Finance app opens on the sign-in page | http://localhost:5173 |
| Finance service answers; its tab says "process B is on" | http://127.0.0.1:5095/health |
| A portal opens | http://127.0.0.1:5201 |

## Reset step

1. In the finance app, sign in as **Finance Officer**.
2. Click **Reset demo data**, then **Yes, reset**.

For A1 and A2, the hand-over folders are emptied and the four seed claims are back in `claims/submitted/`. For B, the portals, the bank and the donation system are back to their seed data, and NeeliRPA's collected donations, files and reports are cleared. The message names anything that could not be reset because it was not running. Reset before every demo.

Keep a File Explorer window open on `tracto\finance-poc\poc-data` to show the folders as they fill.

## Demo story

### Part 1: the employee submits a claim

1. Sign out. Sign in as **Employee**, **Priya Nair**.
2. **My claims** shows CLM-0001, already submitted.
3. In **New expense claim**, add one item and click **Submit claim**:
   - Category **Meals**
   - Amount **41.00**
   - Description **Volunteer briefing snacks**
4. The message reads "Claim CLM-0005 submitted". The claim appears with the status **Submitted**.
5. Point out that the category list includes **Taxi (overseas)**, which has no account code in the accounting system. The demo comes back to it.

### Part 2: the finance officer approves claims

1. Sign out. Sign in as **Finance Officer**.
2. **Claims** shows five claims under **Waiting for approval**. Click ▸ on a claim to show its items.
3. Click **Approve** on each of the five claims. They move to **All claims** with the status **Approved**.
4. **Folder:** `claims/approved/` now holds five JSON files, one per claim. This is the hand-over to NeeliRPA.

### Part 3: A1 runs in NeeliRPA

1. In the Orchestrator console, open **Schedules**. Two schedules for `finance-a1-claims-to-bills`, at 08:00 and 15:00, are disabled. In production A1 runs at those times by itself. For the demo it is started by hand.
2. Open **Artifacts**. On **Finance A1: Approved Claims to Draft Bills**, click **▶ Run**, then **Submit Job**.
3. Open **Jobs**. The run reaches **SUCCEEDED** within a few seconds.
4. Click **Logs** on the run. Below the runtime's own lines you see one line per claim from `finance-service`:
   - Info: `CLM-0001 (Priya Nair): draft bill BILL-CLM-0001 created, total 193.40.`
   - **Warning:** `CLM-0002: not processed, moved to exceptions: item 2: category 'Taxi (overseas)' has no account code`
   - Info lines for CLM-0003, CLM-0004 and CLM-0005
   - The summary: `5 approved claim(s): 4 draft bill(s) created (...). 1 need(s) attention: CLM-0002, ...`

   The same summary is the job's output `a1.message` (`GET /jobs/{runId}`).
5. **Folders:**
   - `claims/approved/` is empty.
   - `claims/processed/` holds four claims.
   - `bills/draft/` holds four PDFs and four JSON files.
   - `exceptions/CLM-0002.json` holds Tom's claim and the reason.
6. Back in the app, **Claims** shows **Bill created** with the bill number for four claims, and **Needs attention** with the reason for CLM-0002.
7. Optional: click **▶ Run** on A1 again. The run succeeds and its log says `Nothing to do: no approved claims waiting in claims/approved.` A claim is never billed twice.

### Part 4: the finance officer reviews and approves the draft bills

1. In the app, open **Bills**. The **Draft** tab lists four bills.
2. Click **Open PDF** on BILL-CLM-0001. The draft bill opens in a new browser tab: payee, claim reference, one coded line per expense item with its account code, and the total.
3. Click ▸ on a bill to show the coded lines in the page.
4. For each of the four bills, pick the payment date **28 Nov 2026** and click **Approve**.
5. **Folder:** `bills/approved/` holds four bill JSON files, each with its `paymentDate`. The PDFs stay in `bills/draft/`.

### Part 5: A2 runs in NeeliRPA

1. In the app, open **Bills**, **Approved** tab. Above the list, **Payment date** shows each date with its number of bills and total. Choose **2026-11-28** and click **Create payment file**.
   - The app asks NeeliRPA to run A2 for that date. In the console, **Jobs** shows the run with the trigger **Event**.
   - While it runs, the button reads **Creating payment file…** with the run's state next to it. When it ends, a message shows the run's summary.
   - Clicking again with the same bills for the same date does not start a second run.
   - A2 can also be started from the console: on **Artifacts**, **Finance A2: Approved Bills to Bank Payment File**, click **▶ Run**, then **Submit Job**. With no payment date it takes every approved bill.
2. In the console, open **Jobs**. The run reaches **SUCCEEDED**. Click **Logs** on it. The log shows:
   - **Warning:** `Sara Lim (E1090): left out of the payment file for 2026-11-28: no account number on record. 1 bill(s), 268.20, stay in bills/approved.`
   - Info: `Priya Nair (E1042): 234.40 from 2 bill(s) (BILL-CLM-0001, BILL-CLM-0005) in PAY_20261128_1.csv.` Two bills for the same payee become one payment.
   - Info: `Tom Reed (E1077): 50.10 from 1 bill(s) (BILL-CLM-0004) in PAY_20261128_1.csv.`
   - The summary: `Payment file PAY_20261128_1 for 2026-11-28: 2 payment(s), total 284.50, from 3 bill(s). 1 payee(s) left out: ...`

   Account numbers never appear in the log or in the summary.
3. **Folders:**
   - `payments/` holds `PAY_20261128_1.csv` and `PAY_20261128_1.summary.json`.
   - `bills/paid/` holds the three paid bills, each marked with its payment file.
   - `bills/approved/` still holds Sara's bill.
   - `exceptions/PAYEE-E1090-20261128.json` records why she was left out.
4. In the app, open **Payments** and click **Open** on `PAY_20261128_1.csv`. The page shows the file and the summary:

   ```
   H,DEMO-ORG-0001,20261128,PAY_20261128_1
   D,Priya Nair,7171,0123456789,234.40,CLM-0001 CLM-0005
   D,Tom Reed,7339,5566778899,50.10,CLM-0004
   T,2,284.50
   ```

   - `H` is the header: organisation account, payment date, file reference.
   - Each `D` line is one payee: name, bank code, account number, amount, claim references.
   - `T` is the control line: number of payments and total.

   NeeliRPA writes the file, reads it back, and checks it against this count and total before saving.
5. Click **Download**. This is the file the officer checks and uploads to the bank. NeeliRPA never signs in to the bank.
6. **Bills**, **Paid** tab: the three bills with their payment date and payment file.
7. Optional: on the **Approved** tab, click **Create payment file** again for Sara's bill. No new file is written. The log says Sara is still left out, and nothing already paid is paid again.

## Process B: online donations

The donations are from October 2026, so B2 and B3 work on the month `2026-10` and B1 collects from 1 Oct to 30 Nov. These are the scripts' default parameters. In production they are left empty: B1 then collects from the first day of last month to today, and B2 and B3 work on last month.

### Part 6: where the passwords are kept

1. In the Orchestrator console, open **Secrets**. The three portal passwords are listed with their values hidden.
2. Open **Groups**, **Donation portals** (number 102 here). Each portal has an address, a user name and a password that points at its secret. Only the three portal scripts may read the group.
3. Open **Artifacts**, **Finance B: BrightGive donation and payout reports**. The script fills `${env:GP102_BRIGHTGIVE_USERNAME}` and `${env:GP102_BRIGHTGIVE_PASSWORD}`: no password is in any script.
4. Optional: open http://127.0.0.1:5201 to show a portal's sign-in page. The three portals look different, ask for the report in different ways and export different file layouts:

   | Portal | Sign-in | Report | File |
   |---|---|---|---|
   | BrightGive | User ID | One page, two download buttons | CSV, dates `28/10/2026` |
   | OpenHeart | Email | Exports page, a drop-down to choose the report | Semicolon-separated, decimal commas (`75,00`), UTC timestamps |
   | Kindly Collect | Username | One page per statement | Tab-separated text, dates `05 Oct 2026` |

### Part 7: B1 collects and loads

1. In the finance app, open **Donations**. The **Donation system** tab shows three donations: a cheque, a bank transfer, and Farah Khan's OpenHeart donation keyed in by hand as 70.00.
2. In the console, on **Finance B1: Collect Online Donations**, click **▶ Run**, then **Submit Job**.
3. A browser window opens three times, one portal after another: it signs in, sets the dates and downloads two files. In **Jobs**, each portal script shows as its own run, with the trigger **Event**.
4. Open the B1 run's **Logs**. From `finance-service`:
   - one line per portal: the run that was started, then how many donations and payouts were read from which file;
   - `Merged 10 donation(s) from all portals into one file: ...donations_20261001_20261130.csv`;
   - one line per donation loaded: `Loaded A-901 (Asha Menon, 50.00) into the donation system as donation #9, dated 28 Oct 2026.`;
   - **Warning:** `B-18 (Farah Khan, 75.00) is already in the donation system as #1, but with 70.00. Not changed; the reconciliation reports the difference.`;
   - the summary: `Collected from 3 of 3 portal(s). Loaded 9 new donation(s) into the donation system; 1 already there; 0 rejected.`
5. **Folders:** `donations/raw/<run>/` holds a folder per portal with its two files, and `donations/merged/` holds the merged file.
6. In the app, **Donations**:
   - **Donation system** now holds twelve donations, nine of them "Online portal (NeeliRPA)", each with its portal reference;
   - **Collected by NeeliRPA** shows the six files, the merged file (**Open**, **Download**) and every donation with its payout and status. Farah Khan's row is highlighted with the difference.
7. Optional: run B1 again. Nothing is loaded twice: `Nothing new to load`.

### Part 8: a portal refuses the sign-in

1. In the console, **Secrets**, change `openheart-password` to any other value.
2. Reset the demo data and run B1. Its log shows:
   - **Warning:** `OpenHeart: not collected: ... the portal did not accept the sign-in (no page appeared after signing in). Check its user name and password in the NeeliRPA group 'Donation portals'. The other portals carry on.`
   - `Collected from 2 of 3 portal(s). Loaded 7 new donation(s) ...`
3. Put the right password back (`Open*Heart77`) and run B1 again. Only OpenHeart's donations are new: `Loaded 2 new donation(s) ...; 1 already there`.

The password never appears in a log: the browser worker masks every secret value.

### Part 9: B2 corrects the dates at month end

1. In the console, run **Finance B2: Month-end Settlement Dates** (month `2026-10`).
2. Its log has one line per donation, for example `A-901 (Asha Menon, 50.00): date changed from 2026-10-28 to 2026-11-03, the day payout PA-77 was settled.`, and:
   - **Warning:** `C-3003 (Jon Park, 60.00): no payout yet, so no settlement date. Its date stays 30 Oct 2026; ...`
   - the summary: `Month-end October 2026: 9 donation date(s) corrected to the settlement date, 0 already correct, 1 awaiting a payout, 0 problem(s).`
3. In the app, **Donation system**: each portal donation shows its new date and, in grey, the date it was before. Asha Menon's, Ben Carter's and Grace Lee's donations have moved from October to November, because that is when the money reached the organisation.

### Part 10: B3 reconciles

1. In the console, run **Finance B3: Reconcile Portals, Donation System and Bank** (month `2026-10`).
2. It compares two things for every payout that holds an October donation:
   - **portal against donation system**: the portal's total for the payout's donations against what the donation system holds for them. This is the reconciliation the process describes.
   - **payout against bank**: the payout's net amount (after the portal's fees) against the deposit on the bank statement, read through the bank's API.
3. Its log: an Info line per matched payout, and three **Warnings**:
   - `BrightGive PA-77: portal 150.00 = donation system 150.00; the bank received 145.00 on 2026-11-03 for a net payout of 145.50.`
   - `Kindly Collect KC-14: portal 15.00 = donation system 15.00; net 14.55 is not in the bank statement.`
   - `OpenHeart PB-6: portal 75.00 but donation system 70.00 (different); net 72.75 arrived in the bank on 2026-10-27. B-18 Farah Khan: portal 75.00, system 70.00.`
   - the summary: `Reconciliation October 2026: 8 payout line(s) checked, 5 matched, 3 need attention. Report: reconciliation_2026-10.csv.`
4. In the app, **Donations**, **Reconciliation**: the report for 2026-10 with the three rows needing attention highlighted, and **Open CSV** / **Download**. Jon Park's donation shows as "awaiting payout".
5. **Folder:** `donations/reconciliation/` holds `reconciliation_2026-10.csv` and `.json`.

## Exceptions at a glance

| Exception | Raised by | What happens | Where it shows |
|---|---|---|---|
| Expense category without an account code | A1 | The claim moves to `exceptions/` with the reason. No bill is created | Run log Warning; app **Claims** "Needs attention"; `exceptions/CLM-0002.json` |
| Claim with missing fields, an unknown employee, or a zero amount | A1 | Same as above. Every problem in the claim is listed at once | Same as above |
| Claim already billed | A1 | No second bill. The claim moves to `claims/processed/` | Run log Warning |
| Payee without an account number or bank code | A2 | The payee is left out. Their bills stay in `bills/approved/` for the next run | Run log Warning; payment summary "Left out"; `exceptions/PAYEE-….json` |
| A portal refuses the sign-in, or its page has changed | B1 | That portal is not collected; the others are. The next run collects it | Run log Warning with the reason; the portal script's own run FAILED with its screenshot |
| A portal file row that cannot be read | B1 | That row is skipped; the rest load | Run log Warning naming the file and row |
| Donation already in the donation system | B1 | Not loaded again. A different amount is reported, not overwritten | Run log Warning; **Collected by NeeliRPA** highlighted row; reconciliation "different" |
| Donation not paid out yet | B2, B3 | Its date is left as it is until a later month-end | Run log Warning; reconciliation "awaiting payout" |
| Portal total and donation system total differ | B3 | Reported for the officer to resolve | Run log Warning; reconciliation row highlighted |
| Payout not in the bank, or a different amount | B3 | Reported for the officer to resolve | Same as above |

## If something goes wrong

| Symptom | Cause and fix |
|---|---|
| A run fails and its log says the connection to 127.0.0.1:5095 was refused | The finance service is not running. Start tab **10 Finance service** |
| A run stays QUEUED | No desktop runtime is available. Check the Workers tab and start tab **5 Desktop runtime** |
| Run logs have no finance-service lines | The finance service could not reach the Orchestrator. Its tab shows why. The lines are still in that tab |
| The app shows no claims after a fresh start | Click **Reset demo data** |
| **Create payment file** says NeeliRPA is not reachable | The Orchestrator is not running. Start tab **2 Orchestrator**. The app calls it at `http://127.0.0.1:5080` (set `FINANCE_ORCHESTRATOR_URL` before `npm run dev` to change it) |
| **Create payment file** reports a refused request mentioning `latest` | A2 is not published. Run `scripts\publish.ps1` |
| Artifacts tab has no finance scripts | Run `scripts\publish.ps1` (see "Starting everything") |
| Process B's runs say "process B is not available: DATABASE_URL is not set" | Run `scripts\setup-b.ps1`, then restart tabs 9 and 10 |
| B1 says a portal was not collected because a portal script could not be started | The portal scripts are not published, or the group **Donation portals** does not list them. Run `scripts\setup-b.ps1` |
| A portal script fails with `POLICY_DENIED` | The browser worker may not save into `poc-data\donations\raw`. Start tab **6 Browser runtime** from `start-demo.sh`, or add that folder to `BROWSER_FILE_ROOTS` |
| A portal script fails at once naming a `GP..._` variable | The script reads a group number other than that of **Donation portals**. Run `scripts\setup-b.ps1`, which writes the right number and publishes |
| B1 waits, then says a portal run did not finish in time | No browser runtime is available. Check the Workers tab and start tab **6 Browser runtime** |
| **Donations** shows "The donation system is not running" | Start tab **9 Finance mock systems** |
