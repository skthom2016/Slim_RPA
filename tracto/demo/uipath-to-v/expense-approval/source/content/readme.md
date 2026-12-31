# 💰 ExpenseApproval — Conditional Routing + M365 Mail (UiPath Demo)

Reads expense claims from `Data\Expenses.xlsx`, routes each through approval rules
(**conditional branches**: If/Else If amount thresholds + nested decision checks), sends
approval requests/decisions via **Microsoft 365 mail**, and logs everything to
`Reports\ExpenseReport.xlsx`.

## Approval rules

| Amount | Route |
|---|---|
| ≤ 1000 | ✅ Auto-approved (policy) |
| 1000 – 5000 | 👤 Manager approval — request email sent, decision read from `Data\Decisions.xlsx` |
| > 5000 | ⚠️ Director review — request email sent, decision read from `Data\Decisions.xlsx` |

Final decision (Approved / Rejected / Pending) is emailed to the employee and written to the report.
Cost center is auto-assigned by category (Travel→CC-100, Meals→CC-200, Equipment→CC-300).

## ✅ Mail connection (already configured)

Mail is sent through the **Gmail connection** (Integration Service) using
`robot@example.com` → recipient `approver@example.com`. Connection ID `00000000-0000-0000-0000-000000000001`
is embedded in both Send Mail activities in `Main.xaml`.

Note: M365/Outlook was evaluated first but requires tenant admin consent for the
Microsoft 365 connection — Gmail via Integration Service was used instead.

## Run

1. Review `Data\Expenses.xlsx` (3 sample claims: 850 / 3500 / 7500) and
   `Data\Decisions.xlsx` (manager decisions per Claim ID: APPROVED / REJECTED).
3. Open `Main.xaml` in Studio → **Run (F5)** → check Output + your Outlook inbox
   (`approver@example.com`) for the approval-request and decision emails.
4. Results: `Reports\ExpenseReport.xlsx`.

## Troubleshooting

| Symptom | Fix |
|---|---|
| "You must provide a value for Connection" (publish/run) | Connection ID not set — see setup above |
| Mail send fails: "connection not found" | Placeholder ConnectionId still in place, or the M365 connection was deleted in Integration Service |
| No approval-request email received | Check the manager mailbox (`Manager Email` column) is your real inbox |
