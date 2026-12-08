# Process A1: Approved staff claims reach the accounting system without re-keying

Created: 2026-11-25 | Last updated: 2026-12-08

## Feasibility

**This process is fully possible with NeeliRPA**, using the routes agreed for each system:

| System | How NeeliRPA reaches it |
|---|---|
| Whyze (claims) | Finance exports the approved claims as an Excel or CSV file into the agreed SharePoint library; NeeliRPA reads the file |
| Xero (accounting) | NeeliRPA finds or creates contacts and creates draft bills through the Xero API |
| SharePoint | A dedicated service account, or application access limited to the library, so that no manual sign-in is needed during a run |

No direct database access is needed for either system. Finance continues to review and approve the draft bills in Xero.

## What changes for the finance team

| Stage | Today | After automation |
|---|---|---|
| 1 Approve claims | The finance officer verifies and approves claims in Whyze | **Unchanged.** The finance officer approves claims as today, then exports them to the SharePoint library |
| 2 Collect and check | Approved claims are collected and checked by hand | **Automated.** NeeliRPA reads each new export and checks every claim for completeness |
| 3 Match contact | The claimant is looked up in Xero and added if missing | **Automated.** The claimant's contact is found in Xero, or created if it does not exist |
| 4 Create draft bill | Each claim is typed into Xero, line by line | **Automated.** A draft bill is created in Xero with one coded line per expense item |
| 5 Review and approve | The finance officer reviews and approves the bills | **Unchanged.** The finance officer reviews and approves the draft bills in Xero |

In addition, **any claim that cannot be processed is flagged with the reason**, so nothing is skipped silently.

## What the finance team gets

- No manual re-keying of approved claims into Xero.
- Draft bills ready for review, with every expense item on its own line and coded to the right account and GST rate.
- A clear list of the claims that need attention, each with the reason (for example, an expense category without an account code).
- No claim is ever billed twice, even if the same export is read again: NeeliRPA keeps a record of every claim it has billed.
- Approval stays with the finance officer at both ends: claims before, draft bills after.

## Example

After the finance officer approves two claims and exports them, the next run produces:

> 2 claims processed: 1 draft bill created in Xero (claim 5530, three coded lines, total 193.40). 1 claim needs attention: claim 5531, item 2, the category "Taxi (overseas)" has no account code.

Once the missing account code is added, the next run creates the second bill. The officer then reviews and approves the draft bills in Xero.

## Still to confirm

**Setting up**

1. The SharePoint library and folder for the Whyze exports, and the service account or application access for NeeliRPA.
2. A sample Whyze export, so that its columns can be mapped.
3. Registration of NeeliRPA as an app in the organisation's Xero, with access to contacts and bills.

**Claims**

4. What makes a claim complete: required fields, receipts, amount limits, age of expenses?

**Contacts and bills**

5. How should a claimant be matched to a Xero contact: employee number, email address or name? What should happen when two contacts match?
6. How is each expense category coded: account code, GST rate, tracking categories? Is there a mapping today, for example in a spreadsheet?
7. Should each claim become its own bill, or should a claimant's claims be combined into one bill per run? What should appear as the bill's reference and due date?

**Running the process**

8. How often should the exports be picked up (for example, twice each working day)?
9. How many claims and expense items are typical per day?
10. How should finance be told the result of each run: email or Teams, and to whom?
