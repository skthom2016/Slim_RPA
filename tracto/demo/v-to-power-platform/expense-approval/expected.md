# ExpenseApproval in Power Platform: test data and expected results

Created: 2026-12-31 | Last updated: 2026-12-31

What a correct run gives, worked out from today's behaviour in version 1.0.10 of the V document. Step ids are
those of V; how each step is built is in [mapping.md](mapping.md).

## 1. Files

| File | Content |
|---|---|
| `data/sample`, `data/edges` | First state of the workbooks: `Data/Expenses.xlsx`, `Data/Decisions.xlsx`, `Reports/ExpenseReport.xlsx` |
| `expected.sample.json`, `expected.edges.json` | Expected report rows and mails, first and second run |
| `check.js` | Compares a result with the expected one. Sends and changes nothing |

The values in the workbooks are those of the sets in `tracto/demo/v-to-neelirpa/expense-approval/data`. Added are the
Excel tables `tblClaims`, `tblDecisions` and `tblReport`, each on Sheet1 around all rows, and the text format on
all columns of the report. All addresses are at example.com.

## 2. Running a test

1. **Reset.** Wait until the last run is at least 6 minutes old, because Excel Online can keep a file locked that long.
   Replace the three workbooks in the test folder with those of one set, and empty the test folder of the mailbox.
2. **Check `MailRedirect`.** It holds the test mailbox, never `off`. The addresses of the data are not real, and mail
   to them would leave the tenant.
3. **First run.** Wait a minute after it ends, as a written row can take 30 seconds to show. Save
   `ExpenseReport.xlsx` in a folder `<result>/Reports`, and the mails in another folder.
4. **Second run**, without a reset. Save the report again, and all mails since the reset.
5. **Compare** after each run:

```
node check.js edges <result> <mails> --redirect bot.test@<tenant>
node check.js edges <result> <mails> second --redirect bot.test@<tenant>
```

Each mail is one `.eml` file, or one `.json` file: `{ "to": ["..."], "subject": "...", "body": "..." }`. The body may be HTML.
Exit code 0 means the same as expected, 1 means differences, 2 means that the check could not be made.

| `check.js` finds | How it is shown |
|---|---|
| A wrong value in a row | The expected row is missing and another one is not expected |
| A missing row, an extra row | `report row missing`, `report row not expected` |
| A missing mail, an extra mail, a wrong receiver | `mail missing`, `mail not expected` |
| An amount stored as number instead of text | `(number cell)` behind the value |
| A row changed that was there before | `report row that existed was changed` |

The comparison itself is `compare.js` of `tracto/demo/v-to-neelirpa/bench`, unchanged. `check.js` adds what this target
needs: it reads the workbook without a service, turns `bot.test+manager.a@<tenant>` back into
`manager.a@example.com`, takes the text out of HTML, and counts several spaces in a mail body as one. It does not
look at the order of rows and mails, or at the run history.

## 3. Rules behind the values

| Value | Comes from |
|---|---|
| Which claims are skipped | main-6, main-11, main-12: the id, without spaces around it, is in the report as it was at the start. Letter case counts. main-55 logs it |
| Who decides | main-24: up to 1000 policy, up to 5000 the manager (main-28), above that the director (main-31). Limits included |
| Amount in mails and report | main-17, main-51: two decimals, comma between thousands, as text |
| Cost centre | main-19: Travel CC-100, Meals CC-200, Equipment CC-300, anything else CC-000. Letter case counts |
| Reason | main-23 for policy; main-41 or main-45 after a decision |
| Decision | main-36, main-37: the first row of the claim, without spaces around it, in capitals. No row gives `NO_DECISION` |
| Status | main-25, main-40, main-44; anything but APPROVED and REJECTED gives main-47, pending |
| Approval request | main-35: to the Manager Email, on the director route as well, before the decision is read |
| Mail to the employee, report row | main-48, main-50, main-52: only when approved or rejected |

No value depends on the date or on chance. Two spaces after `Category:` or `EXP3015 -` come from an empty cell. In the
report they are compared exactly.

## 4. Data set `sample`

Seven claims: 5 skipped, 2 pending.

| Claim | Steps | Result |
|---|---|---|
| EXP2001 to EXP2005 | main-11, main-12, main-55 | Skipped: the id is in the report. EXP2004 and EXP2005 stand there as pending and are skipped as well |
| EXP2006, both rows | main-31, main-35, main-37, main-47 | 12000, so the director. No decision row: `Pending Director approval` |

**First run:** no report row, 2 mails.

| No. | Step | Receiver | Subject | Body |
|---|---|---|---|---|
| 1 | main-35 | `approver@example.com` | Approval request: Director - Claim EXP2006 (12,000.00) | Approval needed for claim EXP2006 - Divya S - Amount: 12,000.00 - Category: Equipment. |
| 2 | main-35 | `approver@example.com` | Approval request: Director - Claim EXP2006 (12,000.00) | Approval needed for claim EXP2006 - Divya S - Amount: 12,000.00 - Category: Travel. |

**Second run:** no report row, the same 2 mails again (main-48: a pending claim is not recorded). Since the reset: 4 mails.

## 5. Data set `edges`

Twenty claims: 2 skipped, 3 pending, 13 approved, 2 rejected.

| Row | Claim | Case | Steps | Result |
|---|---|---|---|---|
| 2 | EXP3001 | In the report; the id has spaces around it | main-10, main-11 | Skipped |
| 3 | EXP3002 | In the report as pending; an approval exists now | main-11 | Skipped |
| 4 | EXP3003 | Exactly 1000 | main-24, main-25 | Approved by policy |
| 5 | EXP3004 | 1000.01 | main-24, main-28 | Manager, approved |
| 6 | EXP3005 | Exactly 5000; id and decision with spaces, decision in small letters | main-28, main-37 | Manager, approved |
| 7 | EXP3006 | 5000.01; decision `Rejected` | main-31, main-37, main-44 | Director, rejected |
| 8 | EXP3007 | Amount as text `1250.5`; decision `Approve` | main-17, main-47 | Pending Manager approval |
| 9 | EXP3008 | Amount as text `7500`; decision cell empty | main-37, main-47 | Pending Director approval |
| 10 | EXP3009 | No decision row | main-37, main-47 | Pending Manager approval |
| 11 | EXP3010 | 249.126; spaces around name, address and category | main-14 to main-18, main-51 | Approved by policy, `249.13` |
| 12, 13 | EXP3011 | The same claim twice; category `travel` | main-11, main-19 | Both approved, CC-000 |
| 14 | EXP3012 | Amount as text `4,999.99`; two decision rows | main-17, main-37 | Manager, rejected: the first row counts |
| 15, 16 | EXP3013 | The same id with two categories | main-11, main-31 | Both approved by the director |
| 17 | exp3001 | Differs from EXP3001 in letter case only | main-11 | Another claim: approved by policy |
| 18 | EXP3014 | Category empty | main-19, main-23 | Approved by policy, CC-000 |
| 19 | EXP3015 | Employee name empty | main-14, main-35, main-51 | Manager, approved |
| 20 | EXP3016 | -45.5; category `Office` | main-19, main-24 | Approved by policy, CC-000 |
| 21 | EXP3017 | 99999.99 | main-31, main-51 | Director, approved |

**First run, report rows added** by appendreport-5 below the two that are there: 15

| No. | Claim ID | Employee Name | Amount | Category | Status | Decision By | Reason |
|---|---|---|---|---|---|---|---|
| 1 | EXP3003 | Nina Sample | 1,000.00 | Meals | Approved | Policy | Category: Meals \| Cost center: CC-200 |
| 2 | EXP3004 | Omar Example | 1,000.01 | Travel | Approved | Manager | Manager approved the claim |
| 3 | EXP3005 | Grace Specimen | 5,000.00 | Equipment | Approved | Manager | Manager approved the claim |
| 4 | EXP3006 | Grace Specimen | 5,000.01 | Equipment | Rejected | Director | Director rejected the claim |
| 5 | EXP3010 | Nina Sample | 249.13 | Meals | Approved | Policy | Category: Meals \| Cost center: CC-200 |
| 6 | EXP3011 | Omar Example | 850.00 | travel | Approved | Policy | Category: travel \| Cost center: CC-000 |
| 7 | EXP3011 | Omar Example | 850.00 | travel | Approved | Policy | Category: travel \| Cost center: CC-000 |
| 8 | EXP3012 | Grace Specimen | 4,999.99 | Meals | Rejected | Manager | Manager rejected the claim |
| 9 | EXP3013 | Nina Sample | 12,500.00 | Equipment | Approved | Director | Director approved the claim |
| 10 | EXP3013 | Nina Sample | 12,500.00 | Travel | Approved | Director | Director approved the claim |
| 11 | exp3001 | Omar Example | 120.00 | Meals | Approved | Policy | Category: Meals \| Cost center: CC-200 |
| 12 | EXP3014 | Grace Specimen | 75.50 | (empty) | Approved | Policy | `Category:  \| Cost center: CC-000` |
| 13 | EXP3015 | (empty) | 1,500.00 | Travel | Approved | Manager | Manager approved the claim |
| 14 | EXP3016 | Omar Example | -45.50 | Office | Approved | Policy | Category: Office \| Cost center: CC-000 |
| 15 | EXP3017 | Grace Specimen | 99,999.99 | Travel | Approved | Director | Director approved the claim |

**First run, mails:** 26, of them 11 approval requests

| No. | Step | Receiver | Subject | Body |
|---|---|---|---|---|
| 1 | main-50 | `employee.a@example.com` | Claim EXP3003 - Approved | Your expense claim EXP3003 (1,000.00) status: Approved. Reason: Category: Meals \| Cost center: CC-200 |
| 2 | main-35 | `manager.a@example.com` | Approval request: Manager - Claim EXP3004 (1,000.01) | Approval needed for claim EXP3004 - Omar Example - Amount: 1,000.01 - Category: Travel. |
| 3 | main-50 | `employee.b@example.com` | Claim EXP3004 - Approved | Your expense claim EXP3004 (1,000.01) status: Approved. Reason: Manager approved the claim |
| 4 | main-35 | `manager.b@example.com` | Approval request: Manager - Claim EXP3005 (5,000.00) | Approval needed for claim EXP3005 - Grace Specimen - Amount: 5,000.00 - Category: Equipment. |
| 5 | main-50 | `employee.c@example.com` | Claim EXP3005 - Approved | Your expense claim EXP3005 (5,000.00) status: Approved. Reason: Manager approved the claim |
| 6 | main-35 | `manager.b@example.com` | Approval request: Director - Claim EXP3006 (5,000.01) | Approval needed for claim EXP3006 - Grace Specimen - Amount: 5,000.01 - Category: Equipment. |
| 7 | main-50 | `employee.c@example.com` | Claim EXP3006 - Rejected | Your expense claim EXP3006 (5,000.01) status: Rejected. Reason: Director rejected the claim |
| 8 | main-35 | `manager.a@example.com` | Approval request: Manager - Claim EXP3007 (1,250.50) | Approval needed for claim EXP3007 - Nina Sample - Amount: 1,250.50 - Category: Travel. |
| 9 | main-35 | `manager.b@example.com` | Approval request: Director - Claim EXP3008 (7,500.00) | Approval needed for claim EXP3008 - Omar Example - Amount: 7,500.00 - Category: Equipment. |
| 10 | main-35 | `manager.a@example.com` | Approval request: Manager - Claim EXP3009 (2,000.00) | Approval needed for claim EXP3009 - Grace Specimen - Amount: 2,000.00 - Category: Meals. |
| 11 | main-50 | `employee.a@example.com` | Claim EXP3010 - Approved | Your expense claim EXP3010 (249.13) status: Approved. Reason: Category: Meals \| Cost center: CC-200 |
| 12 | main-50 | `employee.b@example.com` | Claim EXP3011 - Approved | Your expense claim EXP3011 (850.00) status: Approved. Reason: Category: travel \| Cost center: CC-000 |
| 13 | main-50 | `employee.b@example.com` | Claim EXP3011 - Approved | Your expense claim EXP3011 (850.00) status: Approved. Reason: Category: travel \| Cost center: CC-000 |
| 14 | main-35 | `manager.b@example.com` | Approval request: Manager - Claim EXP3012 (4,999.99) | Approval needed for claim EXP3012 - Grace Specimen - Amount: 4,999.99 - Category: Meals. |
| 15 | main-50 | `employee.c@example.com` | Claim EXP3012 - Rejected | Your expense claim EXP3012 (4,999.99) status: Rejected. Reason: Manager rejected the claim |
| 16 | main-35 | `manager.a@example.com` | Approval request: Director - Claim EXP3013 (12,500.00) | Approval needed for claim EXP3013 - Nina Sample - Amount: 12,500.00 - Category: Equipment. |
| 17 | main-50 | `employee.a@example.com` | Claim EXP3013 - Approved | Your expense claim EXP3013 (12,500.00) status: Approved. Reason: Director approved the claim |
| 18 | main-35 | `manager.a@example.com` | Approval request: Director - Claim EXP3013 (12,500.00) | Approval needed for claim EXP3013 - Nina Sample - Amount: 12,500.00 - Category: Travel. |
| 19 | main-50 | `employee.a@example.com` | Claim EXP3013 - Approved | Your expense claim EXP3013 (12,500.00) status: Approved. Reason: Director approved the claim |
| 20 | main-50 | `employee.b@example.com` | Claim exp3001 - Approved | Your expense claim exp3001 (120.00) status: Approved. Reason: Category: Meals \| Cost center: CC-200 |
| 21 | main-50 | `employee.c@example.com` | Claim EXP3014 - Approved | `Your expense claim EXP3014 (75.50) status: Approved. Reason: Category:  \| Cost center: CC-000` |
| 22 | main-35 | `manager.a@example.com` | Approval request: Manager - Claim EXP3015 (1,500.00) | `Approval needed for claim EXP3015 -  - Amount: 1,500.00 - Category: Travel.` |
| 23 | main-50 | `employee.a@example.com` | Claim EXP3015 - Approved | Your expense claim EXP3015 (1,500.00) status: Approved. Reason: Manager approved the claim |
| 24 | main-50 | `employee.b@example.com` | Claim EXP3016 - Approved | Your expense claim EXP3016 (-45.50) status: Approved. Reason: Category: Office \| Cost center: CC-000 |
| 25 | main-35 | `manager.b@example.com` | Approval request: Director - Claim EXP3017 (99,999.99) | Approval needed for claim EXP3017 - Grace Specimen - Amount: 99,999.99 - Category: Travel. |
| 26 | main-50 | `employee.c@example.com` | Claim EXP3017 - Approved | Your expense claim EXP3017 (99,999.99) status: Approved. Reason: Director approved the claim |

**Second run:** no report row. 17 more rows are skipped, because their ids are in the report now (main-6). The three pending
claims are asked again. Since the reset: 15 report rows, 29 mails.

| No. | Step | Receiver | Subject | Body |
|---|---|---|---|---|
| 1 | main-35 | `manager.a@example.com` | Approval request: Manager - Claim EXP3007 (1,250.50) | Approval needed for claim EXP3007 - Nina Sample - Amount: 1,250.50 - Category: Travel. |
| 2 | main-35 | `manager.b@example.com` | Approval request: Director - Claim EXP3008 (7,500.00) | Approval needed for claim EXP3008 - Omar Example - Amount: 7,500.00 - Category: Equipment. |
| 3 | main-35 | `manager.a@example.com` | Approval request: Manager - Claim EXP3009 (2,000.00) | Approval needed for claim EXP3009 - Grace Specimen - Amount: 2,000.00 - Category: Meals. |

## 6. Not in the data

| Case | Result according to V |
|---|---|
| Report missing (main-7) | Every claim is new. The run fails at the first final decision, because no step makes the report |
| Amount empty or not a number, or a blank row among the claims | The run fails at main-17. Claims before it are finished, those after it are not handled |
| Decisions workbook missing | The run fails at the first claim above 1000, after its request was sent (main-36) |
| Report of more than 256 rows | All ids count. It shows whether paging is on (P2 in [mapping.md](mapping.md)) |
| Address empty or wrong | Not defined by V |
| Amount with a comma as decimal sign | Depends on the regional setting |
| Amount with a 5 in the third decimal, such as 2.675 | Depends on the rounding of the platform |
