# Worked example: export the invoice list from SAP

Created: 2026-12-14 | Last updated: 2026-12-16

Status: verified. `tracto/demo/sap/sap-invoice-list-export_0.1.0.json` (57 steps, each screen
checked with `window.wait`) ran to `SUCCEEDED` on the Desktop Runtime; the exported
`sap_invoice_list_20261214-112226.xlsx` held 23 rows, all billing type `F2`. The per-invoice
download is not yet described.

## The process

Taken from a recorded walkthrough on an SAP S/4HANA sandbox holding 46 billing documents across 11
sales organisations.

1. **Find the eligible invoices.** Table `VBRK` (billing document header) in transaction `SE16N`.
   Only billing type `F2` are real invoices (23 of the 46); the others, such as `S1` and `TVF2`, are
   cancellations or duplicates.
2. **Export the list** to a spreadsheet.
3. **For each invoice, collect its documents** into a folder per invoice (`Invoice_Packages`).
   Not covered by the recording yet.

Billing document is the invoice number (for example `90000001`); sales organisation (`SOrg.`, for
example `TVS1`, `MD01`, `HON1`) stands for the company.

## Screens and keys, in order

| # | Window title | What is done | Keys |
|---|---|---|---|
| 1 | SAP Logon, then the logon screen | Log on with the group variables | as in the `tracto-sap-rpa` skill, 4.1 |
| 2 | SAP Easy Access | Command field, `/nSE16N` | `^/`, type, Enter |
| 3 | General Table Display | Table `VBRK`, execute | wait 7 s, type, F8 |
| 4 | VBRK: Display of Entries Found | 46 rows; Number of Hits 46 | |
| 5 | VBRK: Display of Entries Found | Into the grid, Billing Type cell of the first row | Tab five times, Right |
| 6 | (cell menu) | Set Filter... | Shift+F10, `s`, Enter |
| 7 | Determine Values for Filter Criteria | Billing Type `F2` | Home, Shift+End, type, Enter |
| 8 | VBRK: Display of Entries Found | 23 rows; **Number of Hits still reads 46** | |
| 9 | (cell menu) | Spreadsheet... | Shift+F10, `s`, `s`, Enter |
| 10 | Export as | File name `EXPORT_<yyyymmdd>_<hhmmss>`, Microsoft Excel (*.xlsx), Local; Export to... | Enter |
| 11 | Save As (Windows) | Full path typed over the selected name | type, Enter |
| 12 | SAP GUI Security | "attempting to create the file ... grant the permission to modify the parent directory?" | Alt+A (Allow) |
| 13 | SAP GUI Security | "attempting to execute the following program or display the file" (open in Excel) | Alt+D (Deny) |
| 14 | Information | "Application cannot be started automatically." | Enter |
| 15 | VBRK: Display of Entries Found | Log off | `^/`, `/nex`, Enter |

The recording filters with the grid's Filter button and the mouse. The keyboard route above uses
the cell menu instead: it opens the filter dialog for the selected column only, already holding the
cell's value.

## Parameters

| Param | Default | Meaning |
|---|---|---|
| `saplogonPath` | `H:\Program Files\SAP\FrontEnd\SAPGUI\saplogon.exe` | `saplogon.exe` on the robot PC |
| `tcode` | `SE16N` | Transaction |
| `table` | `VBRK` | Table |
| `billingType` | `F2` | Value kept by the filter |
| `exportFolder` | `C:\Users\TNT\Documents` | The file is `<exportFolder>\sap_invoice_list_<yyyyMMdd-HHmmss>.xlsx`, a new name every run |

## The exported file

Microsoft Excel `.xlsx`, one sheet. Row 1 holds the column names in full (`Billing Document`,
`Billing Type`, `Billing Category`, ...); then one row per filtered billing document. Only the rows
left by the filter are exported.

## Things that break it

- **The two SAP GUI Security prompts.** They appear on every run until a rule allows the folder
  (SAP GUI options, Security, Security Settings) or **Remember My Decision** is ticked once. After
  that, steps 12 to 14 must be removed from the script, or Alt+A and Alt+D go to the SAP window.
- **A file name that already exists** makes Windows ask to replace it, which the script does not
  answer. The name carries `${now.stamp}` (date and time to the second), so runs do not collide.
- **The Tab count and the column.** Five Tabs and one Right fit this screen layout and the default
  column order of `VBRK`. A display variant, another table or another SAP GUI theme can move them.
- **Esc.** In SAP it means Back; it leaves the result list. The script never uses it.
- **A screen that does not open.** Every screen and popup is checked with `window.wait`; when one
  does not open in time the run stops with `WINDOW_NOT_FOUND` and names it. The short delays left
  (menus, the logon screen, the grid redrawing after the filter) are fixed and may need to be
  longer on a slow system.
- **An older Desktop Runtime.** A runtime from before 2026-12-14 matched SAP's
  tooltip window `SAP Easy Access Logon Screen` and lost the keys after logon. Run this script on
  a current runtime only; `window.wait` does not exist on the older one, so it fails at once.

## Checking a run

- The run reaches `SUCCEEDED`.
- The file `sap_invoice_list_<yyyyMMdd-HHmmss>.xlsx` exists in `exportFolder` and holds only billing type
  `F2` rows (23 in the sandbox).
- Billing document numbers are intact.
- SAP is logged off and no popup is left open.

## Running it on the test Orchestrator

- Publish the script (`id` `sap-invoice-list-export`, version `0.1.0`).
- The SAP variables are in group 105 (`SAP-1`). Add `sap-invoice-list-export` to that group's
  allowed scripts, or the run is refused before its first step.
- SAP Logon must have the sandbox entry selected, and the screen must be free for the run.

## Version 0.2.1: check loops and the SAP Logon path from a group variable

`tracto/demo/sap-check-loops/sap-invoice-list-export_0.2.1.json` is the same flow with two changes.
Status: partly verified. A run of 0.2.0 passed every check loop from SAP Logon to Save As, and
read the logon screen's title as `SAP`. It stopped at Save As because its export folder,
`C:\data\sap-export`, did not exist on the PC. 0.2.1 defaults `exportFolder` to
`C:\Users\Public\Documents`, which exists on every Windows PC; it has not yet run to the end.

- **SAP Logon's path** is the group variable `SAPLOGON_PATH` (plain), read as
  `${env:GP105_SAPLOGON_PATH}`, in place of the `saplogonPath` parameter. A PC with SAP GUI in
  another folder or drive needs only the variable changed. Add it to group 105 before the run, or
  the run is refused naming it.
- **Every screen change is a check loop** in place of a fixed wait or `window.wait`: every half
  second `window.exists` looks for the screen, and `break` leaves the loop once it is there. The
  run goes on as soon as the screen opens, however busy SAP is. A screen that never opens fails
  the run with `LOOP_LIMIT`.

| Waits for | Check | Limit |
|---|---|---|
| SAP Logon | `SAP Logon` is open | 30 s |
| The logon screen | the front SAP window's title is exactly `SAP` (SAP Logon's own title, `SAP Logon 800`, also holds `SAP`) | 60 s |
| SAP Easy Access, after the password | `SAP Easy Access` is open | 60 s |
| SE16N | `General Table Display` is open | 30 s |
| The result list | `Display of Entries Found` is open | 120 s |
| The filter popup, then its closing | `Determine Values for Filter Criteria` is open, then gone | 15 s each |
| Export as, Save As, SAP GUI Security, Information, the result list again | each title is open | 15 s each |

Fixed waits that remain: the short pauses after a screen opens (its fields take typing a moment
later), after Shift+F10 (a menu has no title), and 2.5 s between the two SAP GUI Security prompts,
which share one title.

## Still to describe

- How each invoice's documents are found and downloaded (part 3 of the process): the transaction, the attachment list or archive, the file formats, and the folder layout under `Invoice_Packages`.
- The sheet-service batch that runs that download once per exported row.
- Whether the client's production allows `SE16N` for the robot user, and which sales organisations are in scope per client.
