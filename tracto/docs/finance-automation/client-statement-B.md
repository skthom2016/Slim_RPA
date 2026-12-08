# Process B: Online donations reach the donation system without manual collection

Created: 2026-11-25 | Last updated: 2026-12-08

## Feasibility

**This process is possible with NeeliRPA for all four giving portals.** Three can be collected without anyone present; Benevity needs the finance officer to type the SMS passcode at each run, which takes seconds.

| Portal | Sign-in | How NeeliRPA collects it | Person needed at each run |
|---|---|---|---|
| Deeda | User name and password | Signs in with the password kept in NeeliRPA's secure store, then downloads the reports | No |
| GiveAsia | User name and password | The same | No |
| Giving.sg | Password and a passcode sent by email; a second code before the exported report opens | Opens a new session at every run and reads both codes from the agreed mailbox | No, once NeeliRPA may read that mailbox |
| Benevity | Password and a passcode sent by SMS | The run waits and asks the finance officer for the passcode in the NeeliRPA console; the other portals carry on meanwhile | Yes, for a few seconds |

No portal shows a CAPTCHA. If Benevity allows an authenticator app instead of SMS, NeeliRPA can generate the code itself from the authenticator key, kept in its secure store, and Benevity also runs without anyone present. Holding that key is the organisation's decision.

Passwords are never written into the automation. They are kept encrypted in NeeliRPA, available only to the automation for that portal, and hidden in every log.

The other systems are reached as agreed:

| System | How NeeliRPA reaches it |
|---|---|
| Donation management system | Through its own screens, with a dedicated automation account: its file import for new donations, its edit screen for date corrections, its search or report export to read back what it holds |
| Bank statement | An extract in the SharePoint library. NeeliRPA never signs in to DBS IDEAL |
| SharePoint | The service account or application access agreed for processes A1 and A2 |

## What changes for the finance team

| Stage | Today | After automation |
|---|---|---|
| 1 Collect from portals | Donation reports are downloaded from each portal by hand | **Automated.** NeeliRPA opens each portal and downloads the donation reports, and the payout reports where a portal has them. The finance officer types the Benevity passcode when asked |
| 2 Consolidate | Reports in different layouts are combined by hand | **Automated.** The data from all four portals is merged into one common format and saved to SharePoint |
| 3 Load donations | Donations are re-entered in the donation management system | **Automated.** An import file is prepared in the system's own layout and imported through its import screen. Donations already in the system are never loaded again |
| 4 Month-end correction | Each donation's date is changed to its settlement date, one at a time | **Automated.** At month end, each donation's date is changed to the date its money arrived in the bank. Only the date changes; receipt types are not touched |
| 5 Reconcile | Totals are checked by hand | **Automated.** The portals' totals are compared with the donation system and with the bank receipts, and every mismatch is reported. **The finance officer** reviews the report and resolves the exceptions |

## Settlement dates

The settlement date is the date the money arrives, as shown on the bank statement.

A bank receipt is one amount for many donations, so NeeliRPA first works out which donations it pays:

- where a portal provides a payout report, from that report;
- otherwise, from the portal that sent the money (a receipt from UK Online Giving Foundation belongs to Benevity), the period, and the donations' total net of fees.

A receipt that cannot be linked to its donations with certainty is listed for Finance, never guessed.

**Example.** Two GiveAsia donations of 50.00 and 100.00, given on 28 and 29 November, arrive in the bank together on 3 December as 145.50 after fees. At month end both donations are dated 3 December.

## What the finance team gets

- No manual downloads, re-entry or one-by-one date edits.
- All four portals' donations in one consolidated file, loaded into the donation system once, never twice.
- Donation dates matching the dates the money arrived.
- A reconciliation report showing what matches and every mismatch, for the officer to resolve.

## Still to confirm

**Portals**

1. A test account for each portal, and a sample of each report used today (donations, and payouts where available).
2. Giving.sg: which mailbox receives the passcodes, and access to it for NeeliRPA's service account. Is the exported report downloaded in the same session after the second code, or sent by email?
3. Benevity: can the SMS passcode be replaced by an authenticator app?
4. Do the portals' terms of use allow automated sign-in and download?
5. How often does each portal pay out (weekly, monthly), and under what name does each payment appear on the bank statement?

**Bank statement**

6. How does the DBS statement reach Finance today, and can an extract be saved to the SharePoint library (by Finance, or automatically by DBS)? In what format?

**Donation management system**

7. Which product is it? A test account, and the layout of its import file.
8. Which field can hold each donation's portal transaction id, so that a donation is never loaded twice?
9. Which report or search shows what the system holds for a period?
10. The result of the test of changing a donation's date after a month is closed.

**Reconciliation and running the process**

11. What difference is acceptable (for example rounding), and how are portal fees recorded?
12. How often should the portals be collected, and on which day is month end processed?
13. How many donations per month are typical?
14. Who should be notified of each run, and by email or Teams?
