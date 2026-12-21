# Process A2: One bank payment file covers every bill selected for the run

Created: 2026-11-25 | Last updated: 2026-12-18

## In one paragraph

The organisation pays the bills it owes (staff claims from Process A1, and supplier invoices entered by Finance) by bank transfer from its DBS account. Today each payment is typed into DBS IDEAL, the bank's online banking, one by one. Process A2 replaces that typing with a single file. The finance officer chooses which bills to pay; NeeliRPA, the automation platform, builds one payment file in the format DBS IDEAL accepts, with each payee's bank details filled in; the finance officer uploads the file to DBS IDEAL and authorises the payments there. NeeliRPA never signs in to the bank.

## Background

| Term | Meaning |
|---|---|
| Xero | The accounting system. Every bill the organisation owes is recorded there, and approved bills wait there for payment |
| Bill | An amount owed to a payee: a staff member's claim (from Process A1) or a supplier's invoice (entered by Finance) |
| Batch payment | A Xero feature that groups several bills to be paid together. Finance uses it to mark the bills chosen for a payment run |
| Payment run | One payment cycle: the bills chosen to be paid on one payment date |
| Payee | The person or company receiving a payment |
| Payee reference file | A file kept by Finance in SharePoint with each payee's bank details. Bank details are not kept in Xero |
| DBS IDEAL | DBS Bank's online banking for organisations. It accepts a bulk payment file: many payments uploaded at once, then authorised |
| Bulk payment file | A file in DBS IDEAL's own layout, one line per payment, with a total that DBS checks |
| SharePoint library | A shared document folder in the organisation's Microsoft 365, used to pass files between Finance and NeeliRPA |

## Who is involved

| Who | Role in this process |
|---|---|
| Finance officer | Chooses the bills to pay and the payment date, then checks the file, uploads it to DBS IDEAL and authorises the payments |
| Finance team | Keeps the payee reference file up to date |
| NeeliRPA | Does the work in between: reads the chosen bills and the payees' bank details, builds and checks the file, saves it and reports |

## The flow, step by step

The process starts when bills are selected for a payment cycle and ends when the file is uploaded to DBS IDEAL and sent for authorisation.

| Step | Who | Where | What happens |
|---|---|---|---|
| 1 Select bills | Finance officer | Xero | Chooses the approved bills to pay this cycle and groups them into a batch payment with the payment date. Then starts the NeeliRPA run |
| 2 Read selection | NeeliRPA | Xero | Reads the batch payment and every bill in it, whatever their source: staff claims and supplier invoices are treated the same |
| 3 Get payee details | NeeliRPA | SharePoint | Looks up each payee in the payee reference file and takes their bank details. A payee not found, or with incomplete details, is set aside with the reason |
| 4 Build file | NeeliRPA | | Combines bills for the same payee into one payment, then writes one file in the DBS IDEAL bulk payment format. Re-reads the file and checks the number of payments and the total |
| 5 Save and notify | NeeliRPA | SharePoint | Saves the file to the agreed SharePoint folder and tells Finance its name, the number of payments, the total, and any bill left out with the reason |
| 6 Check and upload | Finance officer | DBS IDEAL | Checks the file, uploads it to DBS IDEAL and authorises the payments, as with any bulk payment today |

Steps 1 and 6 stay with the finance officer: what is paid, and releasing the money, remain a person's decision.

## How each source is reached

| Information | Where NeeliRPA reads or writes it |
|---|---|
| The bills to pay | The batch payment in Xero, read through the Xero API (Xero's official connection for software) |
| The payees' bank details | The payee reference file in the SharePoint library |
| The payment file | Written in the DBS IDEAL bulk payment format and saved to a folder in the same SharePoint library |

NeeliRPA never signs in to DBS IDEAL. Reading the batch payment through the Xero API will be checked on a test batch in the organisation's Xero before the build.

## Example

The names and amounts are made up to show the flow.

On Thursday the finance officer creates a batch payment of five bills, to be paid on 28 November, and starts the run:

```
Bill         Payee           Amount   Source
CLAIM-5530   Priya Nair      193.40   staff claim (Process A1)
CLAIM-5562   Priya Nair       41.00   staff claim (Process A1)
INV-8812     Office Hub      320.00   supplier invoice
INV-8840     Office Hub      180.50   supplier invoice
INV-2207     City Catering   600.00   supplier invoice
```

NeeliRPA:

- finds Priya Nair and Office Hub in the payee reference file with complete bank details;
- finds no account number for City Catering, so leaves INV-2207 out;
- combines each payee's bills: Priya Nair 193.40 + 41.00 = 234.40, Office Hub 320.00 + 180.50 = 500.50;
- writes the file with 2 payments, total 734.90, and checks it.

Finance receives:

> Payment file PAY_20261128_1 saved to SharePoint: 2 payments, total 734.90, from 4 bills. 1 bill not included: INV-2207 City Catering, 600.00, no account number in the payee reference file.

The officer checks the totals, uploads the file to DBS IDEAL and authorises it. Once City Catering's bank details are added, its bill goes into a later run.

## What the finance team gets

- No typing of payments into DBS IDEAL one by one.
- One file per payment run, in the DBS IDEAL format, with each payee's bills combined into one payment.
- The number of payments and the total checked before the file is saved, and stated in the message, so the officer can compare them in DBS IDEAL before authorising.
- Every bill left out listed with its reason, instead of a wrong payment reaching the bank.
- No bill ever included in two payment files.
- Bank account numbers never shown in messages.

## What is not part of this process

- Signing in to DBS IDEAL, uploading the file or authorising payments: these stay with the finance officer.
- Maintaining payees' bank details: the payee reference file is kept by Finance.
- Creating the bills: staff claim bills come from Process A1, supplier bills are entered by Finance.

## Points still to confirm

The answers to these decide details of the build:

1. Creating a batch payment in Xero marks the bills as paid at once, before DBS has paid them. How a payment DBS rejects is handled, and whether the bills should be marked paid only after DBS has paid.
2. Which DBS IDEAL service and payment type are used (for example FAST or GIRO), from which DBS account, and the exact file specification.
3. Whether bills in other currencies or payees with overseas accounts are included.
4. The columns of the payee reference file, the value linking each row to the Xero contact, and how changes to bank details are checked.
5. Whether bills for the same payee are always combined into one payment, and what the payment reference should show.
6. If one payee's details are missing: leave that payee out and produce the rest, or stop the whole file.
