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
    # C006 (Fairway Marine) is left out on purpose: invoice INV10008 shows the "no client email" exception.
    sheet(wb, "Customer_Mapping",
          ["Company code", "Customer code", "Client name", "Client email"],
          [["1000", "C001", "Asteria Logistics", client],
           ["1000", "C002", "Bluefin Retail", client],
           ["2000", "C003", "Cedar Health", client],
           ["2000", "C004", "Dunmore Energy", client],
           ["3000", "C005", "Elmwood Foods", client]],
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
    return wb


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
