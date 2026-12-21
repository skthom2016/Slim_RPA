# Process A1: Approved staff claims reach the accounting system without re-keying

Created: 2026-11-25 | Last updated: 2026-12-18

## In one paragraph

Staff members spend their own money on work expenses (a taxi to a meeting, office supplies, a meal with volunteers) and claim it back. Today, once a finance officer has approved a claim in the claims system, someone types the same claim again into the accounting system as a bill, line by line, so that the staff member can be repaid. Process A1 removes that second typing. NeeliRPA, the automation platform, takes the approved claims, prepares the bills in the accounting system as drafts, and leaves the finance officer to review and approve them.

## Background

| Term | Meaning |
|---|---|
| Claim | A staff member's request to be repaid. One claim has one or more expense items, each with a date, an amount, a category and usually a receipt |
| Whyze | The claims system. Staff submit claims there, and the finance officer checks and approves them |
| Xero | The accounting system. Every amount the organisation owes is recorded there as a bill against a contact |
| Contact | Xero's record of a person or company the organisation pays. Each staff member who is repaid needs one |
| Draft bill | A bill created in Xero but not yet approved. It is not paid until a person approves it |
| Coded line | A bill line carrying the account it is booked to and its GST rate, so the expense lands in the right place in the accounts |
| SharePoint library | A shared document folder in the organisation's Microsoft 365, used to pass files between Finance and NeeliRPA |

The organisation is in Singapore: amounts are in SGD, expenses carry GST, and times are Singapore time.

## Who is involved

| Who | Role in this process |
|---|---|
| Staff member | Submits the claim in Whyze, as today. Nothing changes for them |
| Finance officer | Approves claims in Whyze, exports them, and later reviews and approves the draft bills in Xero |
| NeeliRPA | Does the work in between: reads the claims, checks them, finds or creates the contact and creates the draft bills |

## The flow, step by step

The process starts when claims are approved in Whyze and ends when the draft bills are approved in Xero.

| Step | Who | Where | What happens |
|---|---|---|---|
| 1 Approve claims | Finance officer | Whyze | Checks and approves the staff claims, as today. Then exports the approved claims as an Excel or CSV file into the agreed SharePoint folder |
| 2 Collect and check | NeeliRPA | SharePoint | Reads the new export. Checks that each approved claim can be turned into a correct Xero bill: every item has an amount and a category, every category has an account code in the coding table, and the claim has not been billed before. This is not a second approval; whether a claim is valid stays the finance officer's decision in step 1. A claim that cannot be billed correctly is set aside with the reason, instead of being guessed; the others carry on |
| 3 Match contact | NeeliRPA | Xero | Looks for the staff member's contact in Xero. If none exists, creates one. If two could match, the claim is set aside rather than guessed |
| 4 Create draft bill | NeeliRPA | Xero | Creates one draft bill for the claim, with one coded line per expense item (account and GST rate taken from the agreed coding table). The claim number is the bill's reference, so the same claim can never be billed twice |
| 5 Report | NeeliRPA | Finance | Tells Finance how many bills were created and lists every claim set aside, with its reason |
| 6 Review and approve | Finance officer | Xero | Reviews the draft bills and approves them, as today. Approved bills then wait for payment, which is Process A2 |

Steps 1 and 6 stay with the finance officer: approval remains a person's decision at both ends.

## How each system is reached

| System | How NeeliRPA reaches it |
|---|---|
| Whyze | Not directly. Finance exports the approved claims to SharePoint, and NeeliRPA reads the file |
| Xero | Through the Xero API (Xero's official connection for software), to find and create contacts and to create draft bills |
| SharePoint | With a dedicated service account or application access, so no one has to sign in during a run |

No direct access to either system's database is needed.

## Example

The names and amounts are made up to show the flow.

On Monday the finance officer approves two claims and exports them:

```
Claim 5530  Priya Nair    3 items
  Taxi to client meeting   18 Nov   42.50   Local travel      receipt attached
  Lunch with volunteers    19 Nov   86.00   Meals             receipt attached
  Printer cartridges       20 Nov   64.90   Office supplies   receipt attached

Claim 5531  Tom Reed      2 items
  Train fare               21 Nov   23.40   Local travel      receipt attached
  Taxi (overseas)          22 Nov   55.00   Taxi (overseas)   receipt attached
```

NeeliRPA's next run:

- **Claim 5530** is complete. Priya Nair is found in Xero. A draft bill is created with reference CLAIM-5530 and three lines: 42.50 to Local travel, 86.00 to Meals, 64.90 to Office supplies, each with its GST rate. Total 193.40.
- **Claim 5531** is set aside: the category "Taxi (overseas)" has no account code in the coding table.

Finance receives:

> 2 claims processed: 1 draft bill created in Xero (CLAIM-5530, 193.40). 1 claim needs attention: claim 5531, item 2, the category "Taxi (overseas)" has no account code.

The officer approves CLAIM-5530 in Xero. Once Finance adds an account code for "Taxi (overseas)", the next run creates the bill for claim 5531.

## What the finance team gets

- No re-typing of approved claims into Xero.
- Draft bills ready for review, every expense item on its own line, coded to the right account and GST rate.
- A list of the claims that need attention, each with its reason. Nothing is skipped silently.
- No claim billed twice, even if the same export is read again.
- Approval stays with the finance officer, before (claims) and after (bills).

## What is not part of this process

- Approving claims and approving bills: these stay with the finance officer.
- Paying the bills: that is Process A2.
- Any change inside Whyze: NeeliRPA only reads its exports.

## Points still to confirm

The answers to these decide details of the build:

1. Whether all staff claims are repaid through a Xero bill, or some another way (for example payroll).
2. What the Whyze export contains (one row per expense item, which fields), whether each export holds only newly approved claims, and whether receipts should be attached to the Xero bills.
3. Which value identifies the same staff member in Whyze and in Xero, and which details a new contact must have when NeeliRPA creates it (name, email, employee number, contact group).
4. How each expense category is coded: account, GST rate, and tracking such as department, fund or grant.
5. One bill per claim or one per staff member per run, the bill date and due date, and how foreign-currency expenses are handled.
6. What should happen when Finance rejects a draft bill, or a claim is changed in Whyze after it has been exported.
7. Whether any check Finance makes today beyond the approval in Whyze (for example receipts or amount limits) should also be repeated by NeeliRPA, or whether the approval in Whyze is enough.
