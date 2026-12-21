# Process B: Online donations reach the donation system without manual collection

Created: 2026-11-25 | Last updated: 2026-12-18

## In one paragraph

Donors give to the organisation through online giving portals such as Giving.sg. Each portal keeps its own record of the donations and pays the money to the organisation's bank account later, usually as one combined amount. Today Finance downloads each portal's report by hand, types the donations into the donation management system, and at month end changes each donation's date, one at a time, to the date the money actually arrived in the bank. Process B automates this. NeeliRPA, the automation platform, collects the reports from every portal, merges them, loads the donations into the donation system, corrects the dates at month end and produces a reconciliation report showing anything that does not match. The finance officer reviews that report.

## Background

| Term | Meaning |
|---|---|
| Giving portal | A website through which donors give to the organisation. Each portal offers a report of the donations it received |
| Donation management system | The system where every donation is recorded against its donor, and where donation receipts are issued |
| Payout | The money a portal pays to the organisation's bank account. One payout usually covers many donations, often net of the portal's fees |
| Settlement date | The date a donation's money actually arrived in the organisation's bank account. The donation system must show this date, not the day the donor gave |
| Bank statement | The DBS record of money received. It shows each payout as one amount on the day it arrived |
| Reconciliation | Checking that the portals, the donation system and the bank agree, and listing every difference |
| One-time passcode | A short code a portal sends by email or SMS at sign-in, to prove the person signing in |
| SharePoint library | A shared document folder in the organisation's Microsoft 365, used to pass files between Finance and NeeliRPA |

## Scope

Four giving portals are in scope: **Giving.sg, GiveAsia, Deeda and Benevity**. Payments from UK Online Giving Foundation are Benevity settlements and are handled with Benevity. AXS and DBS Bill Payment are not in the current scope, nor are donation websites already integrated with the donation management system.

## Who is involved

| Who | Role in this process |
|---|---|
| Finance officer | Types the Benevity passcode when NeeliRPA asks for it, and reviews the reconciliation report and resolves the differences |
| Finance team | Saves the bank statement extract to SharePoint, unless DBS can deliver it there automatically |
| NeeliRPA | Does everything in between: collects, merges, loads, corrects dates and reconciles |

## The flow, step by step

The process starts with the collection from the portals and ends when the reconciliation report has been reviewed.

| Step | Who | Where | What happens |
|---|---|---|---|
| 1 Collect from portals | NeeliRPA (finance officer for the Benevity passcode) | Each portal | Signs in to each portal and downloads its donation report, and its payout report where the portal has one. One portal that fails does not stop the others |
| 2 Consolidate | NeeliRPA | SharePoint | Converts the four reports, each in its own layout, into one common format and saves the merged file to SharePoint |
| 3 Load donations | NeeliRPA | Donation management system | Prepares an import file in the donation system's own layout, saves it to SharePoint and imports it through the system's import screen. Each donation carries its portal transaction number, so a donation already loaded is never loaded again |
| 4 Month-end correction | NeeliRPA | Donation management system | At month end, changes each donation's date to its settlement date, through the system's screens. Only the date changes; receipt types are never touched |
| 5 Reconcile | NeeliRPA | SharePoint | Compares what the portals reported with what the donation system holds and with what arrived in the bank. Writes a report of what matches and every difference, and tells Finance |
| 6 Review | Finance officer | | Reviews the reconciliation report and resolves each difference |

## How each portal is signed in to

| Portal | How it signs in | How NeeliRPA handles it | Person needed at each run |
|---|---|---|---|
| Deeda | User name and password | Signs in with the password kept in NeeliRPA's secure store | No |
| GiveAsia | User name and password | The same | No |
| Giving.sg | Password, then a passcode sent by email; a second code before the exported report opens. The session ends when idle | Opens a new session at every run and reads both codes from the agreed mailbox | No, once NeeliRPA may read that mailbox |
| Benevity | Password, then a passcode sent by SMS to a phone | Pauses and asks the finance officer for the passcode in the NeeliRPA console; the other portals carry on meanwhile | Yes, for a few seconds |

No portal shows a CAPTCHA ("I am not a robot" check). If Benevity allows an authenticator app instead of SMS, NeeliRPA can produce the code itself from the authenticator key kept in its secure store, and Benevity also runs without anyone present. Holding that key is the organisation's decision.

Passwords are never written into the automation. They are kept encrypted in NeeliRPA, available only to the automation for that portal, and hidden in every log.

## How the other systems are reached

| System | How NeeliRPA reaches it |
|---|---|
| Donation management system | Through its own screens, with a dedicated automation account: its file import for new donations, its edit screen for date corrections, its search or report export to read back what it holds. No API or database access is needed |
| Bank statement | An extract in the SharePoint library. NeeliRPA never signs in to DBS IDEAL |
| SharePoint | The same service account or application access as Processes A1 and A2 |

## How the settlement date is found

The settlement date comes from the bank statement: it is the day the money arrived. A bank receipt is one amount for many donations, so NeeliRPA first works out which donations it pays:

- where the portal provides a payout report, from that report, which lists the donations in each payout;
- otherwise, from the portal that sent the money (the payer named on the statement), the period, and the donations' total after fees.

A receipt that cannot be linked to its donations with certainty is listed for Finance, never guessed.

The donation system allows a donation's date to be corrected after it is recorded, including after its receipt has been issued. Whether it also allows this after a month is closed is still to be tested.

## Example

The names and amounts are made up to show the flow.

**Step 1.** GiveAsia's report shows two donations; its payout report shows they were paid together:

```
Donations:  GA-901  Asha   50.00  given 28 Nov
            GA-902  Ben   100.00  given 29 Nov
Payout:     PO-77   contains GA-901 and GA-902   gross 150.00   fee 4.50   net 145.50
```

**Steps 2 and 3.** Both donations are merged with those of the other portals and loaded into the donation system, dated 28 and 29 November.

**Step 4.** The bank statement shows 145.50 received from GiveAsia on 3 December. At month end both donations are re-dated to 3 December, because that is when the money arrived.

**Step 5.** The reconciliation shows payout PO-77: portal 150.00, donation system 150.00, bank 145.50 after 4.50 fees: matched. Had Ben's donation failed to load, the report would show it as missing from the donation system, and the officer would resolve it.

## What the finance team gets

- No manual downloads, re-typing or one-by-one date changes.
- All four portals' donations in one merged file, loaded into the donation system once, never twice.
- Donation dates matching the day the money arrived.
- A reconciliation report showing what matches and every difference, for the officer to resolve.

## What is not part of this process

- AXS, DBS Bill Payment, and donation websites already integrated with the donation system.
- Changing receipt types, for example from non-tax-deductible to tax-deductible.
- Signing in to DBS IDEAL: the bank statement reaches NeeliRPA as an extract in SharePoint.
- Resolving the differences in the reconciliation report: that stays with the finance officer.

## Points still to confirm

The answers to these decide details of the build:

1. For each portal: the reports used today, their fields (transaction number, donor details, campaign, gross, fee, net, payout), and how often and under what name each portal pays into the bank.
2. Giving.sg: whether the passcodes go to a shared mailbox NeeliRPA may read, and whether the report is downloaded in the browser or sent by email. Benevity: whether an authenticator app can replace SMS.
3. Which portals report tax-deductible donations to IRAS themselves, so that a donation is not submitted twice.
4. The donation management system: its name, its import layout, how a donation is matched to an existing donor, and which field can hold the portal transaction number.
5. Whether donations could be loaded only after the money has arrived, with the settlement date straight away, so that no month-end correction is needed.
6. How a donation given in one year and settled in the next is treated, and whether dates can be changed after a month is closed.
7. How the DBS statement reaches Finance today, and in what format.
8. What exactly is reconciled, what difference is acceptable, and how portal fees are recorded.
