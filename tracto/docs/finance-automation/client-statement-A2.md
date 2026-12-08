# Process A2: One bank payment file covers every bill selected for the run

Created: 2026-11-25 | Last updated: 2026-12-08

## Feasibility

**This process is fully possible with NeeliRPA**, using the routes agreed for each source:

| Information | Where NeeliRPA reads it |
|---|---|
| The bills to pay | The batch payment Finance creates in Xero, read through the Xero API |
| The payees' bank details | The payee reference file kept by Finance in the SharePoint library |
| The payment file | Written in the DBS IDEAL bulk payment upload format, saved to a folder in the same SharePoint library |

NeeliRPA never signs in to DBS IDEAL. The finance officer keeps full control of what is paid, of the upload to DBS IDEAL and of the authorisation.

Reading the batch payment through the Xero API will be confirmed on a test batch in your Xero organisation before the build.

## What changes for the finance team

| Stage | Today | After automation |
|---|---|---|
| 1 Select bills | The finance officer selects the bills to pay this cycle and sets the payment date | **Unchanged.** The finance officer groups the bills into a batch payment in Xero, then starts the run |
| 2 Read selection | | **Automated.** NeeliRPA reads the batch payment and its bills, whatever their source: bills that came from staff claims and bills entered by finance |
| 3 Get payee details | Each payee's bank details are looked up | **Automated.** Each payee's bank details are read from the payee reference file |
| 4 Build file | Each payment is keyed into DBS IDEAL, line by line | **Automated.** One file is produced in the DBS IDEAL format, with one line per payee and the totals checked |
| 5 Save and notify | | **Automated.** The file is saved to the SharePoint library and finance is notified |
| 6 Check and upload | | **Unchanged.** The finance officer checks the file, uploads it to DBS IDEAL and authorises the payments |

## What the finance team gets

- No line-by-line keying of payments into DBS IDEAL.
- One file per payment run, in the DBS IDEAL format, with bills for the same payee combined into one payment.
- The line count and the total are checked before the file is saved, and stated in the notification, so the officer can compare them with DBS IDEAL before authorising.
- Any payee whose bank details are missing, invalid or not found in the payee reference file is listed with the reason, instead of being sent to the bank.
- No bill is ever included in two payment files.
- Bank account numbers do not appear in notifications.

## Example

The finance officer creates a batch payment of five bills for payment on 28 November and starts the run. The result:

> Payment file PAY_20261128_1 saved to the SharePoint library: 2 payments, total 734.90, from 4 bills. 1 bill not included: INV-2207 City Catering, 600.00, no account number in the payee reference file.

Priya Nair's two claim bills (193.40 and 41.00) are paid as one line of 234.40, and Office Hub's two supplier bills (320.00 and 180.50) as one line of 500.50. The officer checks the totals, uploads the file to DBS IDEAL and authorises it. City Catering's bill is paid in a later run once its bank details are added.

## Still to confirm

**The payment file**

1. The DBS IDEAL bulk payment file specification, and a file DBS IDEAL has accepted, so that the layout matches exactly.
2. Which DBS payment type the payments use (for example FAST or GIRO).
3. Should bills for the same payee always be combined into one payment, or only when they share the same payment date?
4. If one payee in a run has missing or invalid bank details: should that payee be left out and the rest of the file produced, or should the whole file be stopped?

**The payee reference file**

5. Its columns, and how each row is linked to the Xero contact (for example the contact's name or account number in Xero).

**Running the process**

6. How often are payment runs made, and how many bills and payees are typical per run?
7. Who should be notified of each run, and by email or Teams?
