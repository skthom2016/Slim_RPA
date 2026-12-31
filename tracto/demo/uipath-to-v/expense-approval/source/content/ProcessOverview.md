# 💰 ExpenseApproval — Conditional Approval Workflow + M365-style Mail

**ExpenseApproval** is a UiPath demo showcasing **conditional branching** (If / Else If / nested
decisions) combined with **real email communication**. The robot reads expense claims from Excel,
routes each claim through company approval rules based on its amount, sends approval requests and
decision notifications by email (via the connected Gmail/Integration Service account), and logs
every decision to an Excel report. Already-processed claims are detected and **never re-emailed**.

---

## 🔄 Process Overview (reference)

1. `Main.xaml` reads expense claims from `Data\Expenses.xlsx`
   (Claim ID, Employee Name, Employee Email, Manager Email, Amount, Category, Description).
2. **Conditional routing by amount:** ≤ 1000 → auto-approved by policy; 1000–5000 → Manager
   approval; > 5000 → Director review. A cost center is auto-assigned per category
   (Travel → CC-100, Meals → CC-200, Equipment → CC-300).
3. Manager/Director-level claims: an **approval-request email** is sent to the approver via the
   mail connection, and the decision is read from `Data\Decisions.xlsx`
   (Claim ID + APPROVED/REJECTED + Reason — filled by the approver).
4. A **decision-notification email** (Approved ✅ / Rejected ❌ / Pending ⏳) is sent to the
   employee, and the result is appended to `Reports\ExpenseReport.xlsx`.
5. **Idempotency:** claims already present in the report are skipped on re-runs — no duplicate
   mails, no duplicate rows.

---

## 🧭 Pipeline

```
Data\Expenses.xlsx (claims)
      │
      ▼  Main.xaml (per claim)
├─ read existing report → claim already processed? ── yes → skip (no mail)
└─ no ▼
   If amount ≤ 1000 ─────────► ✅ Approved (Policy)
   Else If ≤ 5000 ───────────► 👤 Manager route
   Else (> 5000) ─────────────► ⚠️ Director route
        │
        ▼  Send Mail (approval request → approver inbox)
        ▼  Read Data\Decisions.xlsx (APPROVED / REJECTED per claim)
        ▼  Branch: Approved / Rejected / Pending
        ▼  Send Mail (decision notification → employee)
      │
      ▼  AppendReport.xaml → Reports\ExpenseReport.xlsx (1 row / claim)
```

---

## 🧩 Components

| File / Folder | Role |
|---|---|
| `Main.xaml` | Orchestrator — reads claims, conditional routing, mails, report |
| `AppendReport.xaml` | Appends one decision row per claim to the report |
| `Data\Expenses.xlsx` | 📥 input — expense claims (add rows to submit new claims) |
| `Data\Decisions.xlsx` | ✍️ approver fills APPROVED/REJECTED per Claim ID |
| `Reports\ExpenseReport.xlsx` | 📊 output — status, decision by, reason per claim |
| Mail connection | Gmail/Integration Service connection used by Send Mail activities |

---

## 🏷️ Approval rules & mappings

| Amount | Route | Decision by |
|---|---|---|
| ≤ 1000 | Auto-approved | Policy |
| 1000 – 5000 | Manager | Manager |
| > 5000 | Director | Director |

| Category | Cost center |
|---|---|
| Travel | CC-100 |
| Meals | CC-200 |
| Equipment | CC-300 |
| Other | CC-000 |

---

## ▶️ How to run

1. (First time) connect the mail account — see `readme.md`.
2. Add/keep claims in `Data\Expenses.xlsx`; fill decisions in `Data\Decisions.xlsx`
   for manager/director claims.
3. Open `Main.xaml` in Studio → **Run (F5)**.
4. Check the approver/employee inboxes for the request and decision emails, then
   `Reports\ExpenseReport.xlsx` for the results.

---

## 💡 Notes

- **Decision source:** the approver's decision is read from `Data\Decisions.xlsx` (simple and
  deterministic). Automatic inbox reply-polling is a possible future enhancement.
- **Idempotent by report:** if a Claim ID already exists in `ExpenseReport.xlsx`, that claim is
  skipped — no duplicate emails or rows. To resend a claim, remove its row from the report.
- **No AI units consumed** — this demo uses only local Excel + mail activities.
- Setup details & troubleshooting: see `readme.md`.
