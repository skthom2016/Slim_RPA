"""Writes the invoice demo's configuration workbook.

    python make-config.py                                        invoice-config.example.xlsx (placeholder addresses, committed)
    python make-config.py --real --sender <outlook> --client <client address>
                                                                 invoice-config.xlsx (the one runs use; git-ignored)

Both go into this folder, which is also the demo's work folder: every run writes its Runs,
Invoice_Packages, Exceptions and Archive folders here. The sender address is the reviewer and the
internal team; the client address receives every invoice package.
Needs openpyxl (pip install openpyxl).
"""
import argparse
import os

from openpyxl import Workbook
from openpyxl.styles import Font, PatternFill

HEADER_FILL = PatternFill("solid", fgColor="E9EEF4")


def sheet(wb, title, header, rows, widths):
    ws = wb.create_sheet(title)
    ws.append(header)
    for cell in ws[1]:
        cell.font = Font(bold=True)
        cell.fill = HEADER_FILL
    for r in rows:
        ws.append(r)
    for i, w in enumerate(widths):
        ws.column_dimensions[chr(ord("A") + i)].width = w
    # Text format everywhere, so codes such as 1000 and dates stay as typed.
    for row in ws.iter_rows(min_row=2):
        for cell in row:
            cell.number_format = "@"
    return ws


def build(sender, client, work_folder):
    wb = Workbook()
    wb.remove(wb.active)
    sheet(wb, "Report_Runs",
          ["Company code", "Customer code", "Billing from", "Billing to", "Active"],
          [["1000", "", "", "", "Yes"],
           ["2000", "", "", "", "Yes"],
           ["3000", "", "", "", "No"]],
          [14, 15, 14, 14, 9])
    # C006 (Fairqway Marixne) is left out on purpose: invoice INV10008 shows the "no client email" exception.
    sheet(wb, "Customer_Mapping",
          ["Company code", "Customer code", "Client name", "Client email"],
          [["1000", "C001", "Astqeria Logixtics", client],
           ["1000", "C002", "Blueqfin Retzail", client],
           ["2000", "C003", "Cedqar Healxth", client],
           ["2000", "C004", "Dunqmore Enerxgy", client],
           ["3000", "C005", "Elmqwood Foxods", client]],
          [14, 15, 22, 32])
    sheet(wb, "Settings",
          ["Name", "Value"],
          [["Reviewer email", sender],
           ["Internal team email", sender],
           ["Work folder", work_folder],
           ["Mail subject template", "Invoice {invoice} - {client} - {period}"],
           ["Mail body template",
            "Dear {client},\n\nPlease find attached the invoice package for invoice {invoice} for {period}: "
            "the timesheet, the annexure, the draft invoice and the final invoice in one PDF.\n\n"
            "Kind regards,\nAccounts Receivable"]],
          [24, 90])
    readme(wb)
    return wb


# What the billing portal's invented data holds (tracto/billing-portal/internal/data), for the Read_me sheet.
PORTAL = [
    ["1000", "Neeli Services India", "C001", "Astqeria Logixtics", "INV10001, INV10002, INV10099 (INV10099 is in the report but not on the documents page)"],
    ["1000", "Neeli Services India", "C002", "Blueqfin Retzail", "INV10003, INV10005 (INV10005 has no Annexure)"],
    ["2000", "Neeli Services Middle East", "C003", "Cedqar Healxth", "INV10004"],
    ["2000", "Neeli Services Middle East", "C004", "Dunqmore Enerxgy", "INV10006 (empty Draft Invoice), INV10007 (listed twice in the report)"],
    ["2000", "Neeli Services Middle East", "C006", "Fairqway Marixne", "INV10008 (C006 is left out of Customer_Mapping on purpose: no client email)"],
    ["3000", "Neeli Services UK", "C005", "Elmqwood Foxods", "INV10010 (company 3000 is inactive in Report_Runs)"],
]


def readme(wb):
    """A Read_me sheet: what each sheet and column means, and the codes the billing portal knows.
    The invoice service reads only Report_Runs, Customer_Mapping and Settings."""
    ws = wb.create_sheet("Read_me", 0)
    bold = Font(bold=True)
    rows = [
        ("What this workbook is", ""),
        ("", "The input of the invoice package demo. invoice-main reads it at the start of every run. "
             "The robot never writes into it, so there is nothing to clear between runs."),
        ("", ""),
        ("Sheet Report_Runs", "One invoice report per row; one run handles every row with Active = Yes."),
        ("  Company code", "Required. A company of the billing portal: 1000, 2000 or 3000 (see below)."),
        ("  Customer code", "Optional. Blank (or *) = every customer of the company; or one code such as C001."),
        ("  Billing from / Billing to", "Optional, yyyy-mm-dd. Blank = the previous calendar month, which is when the "
             "portal's invoices are dated, so the demo keeps working every month."),
        ("  Active", "Yes = run this report; No = skip the row."),
        ("", ""),
        ("Sheet Customer_Mapping", "Where each client's invoice package is mailed."),
        ("  Company code, Customer code", "The pair the invoice belongs to (from the invoice list the portal exports)."),
        ("  Client name", "Used in the mail subject and body, and as the archive folder name."),
        ("  Client email", "Recipient of the client mail. A pair with no row here is not mailed: exception Find recipient."),
        ("", ""),
        ("Sheet Settings", "One setting per row (Name, Value)."),
        ("  Reviewer email", "Receives the mail with the approval link and the exception report."),
        ("  Internal team email", "Receives the execution summary at the end of the run."),
        ("  Work folder", "Where every run writes Runs, Invoice_Packages, Exceptions and Archive. "
             "Default: this project folder. The browser worker's BROWSER_FILE_ROOTS must include it."),
        ("  Mail subject template / Mail body template", "Text of the client mail. {invoice}, {client} and {period} are filled in per invoice."),
        ("", ""),
        ("All mail is sent from", "The Outlook mailbox in the Orchestrator variable GP103_MAIL_FROM (group inovice-package), not from this workbook."),
        ("", ""),
        ("Codes in the billing portal", ""),
    ]
    for r in rows:
        ws.append(list(r))
        if r[0] and not r[0].startswith("  "):
            ws.cell(ws.max_row, 1).font = bold
    ws.append(["Company code", "Company", "Customer code", "Client", "Invoices (previous month)"])
    for c in ws[ws.max_row]:
        c.font = bold
        c.fill = HEADER_FILL
    for p in PORTAL:
        ws.append(p)
    ws.column_dimensions["A"].width = 40
    ws.column_dimensions["B"].width = 100
    ws.column_dimensions["C"].width = 14
    ws.column_dimensions["D"].width = 20
    ws.column_dimensions["E"].width = 80


def main():
    here = os.path.dirname(os.path.abspath(__file__))
    ap = argparse.ArgumentParser()
    ap.add_argument("--real", action="store_true", help="write invoice-config.xlsx, the workbook runs use")
    ap.add_argument("--sender", default="reviewer@example.com")
    ap.add_argument("--client", default="client@example.com")
    ap.add_argument("--work-folder", default=here.replace("\\", "/"), help="default: this folder")
    a = ap.parse_args()
    out = os.path.join(here, "invoice-config.xlsx" if a.real else "invoice-config.example.xlsx")
    build(a.sender, a.client, a.work_folder).save(out)
    print("written", out, "(work folder", a.work_folder + ")")


if __name__ == "__main__":
    main()
