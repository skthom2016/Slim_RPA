# ExpenseApproval: expected results

Created: 2026-12-31 | Last updated: 2026-12-31

What a correct run of version 1.0.10 produces, worked out from `expense-approval.v.json` and the data in
`data/sample` and `data/edges`. It is the behaviour of today, weaknesses included. Step ids are those of V.

`expected.sample.json` and `expected.edges.json` hold the same results for an automatic comparison.
`report` lists only the rows the run adds, in order; the rows of the workbook in `data/` stay above them
unchanged. `secondRun` lists only what a second run adds. `{"matches": "<regex>"}` stands for a value that
is compared with a pattern.

## Conditions of the comparison

- **Regional settings:** decimal point, comma between thousands. V leaves the setting to the machine; the
  shipped report shows this one (`3,500.00`). All amounts are below 100,000, where English (US, UK, India) settings
  give the same text. From 100,000 on they differ: `100,000.00` or `1,00,000.00`.
- **Rounding:** two decimals, as .NET 8 does it (the source needs .NET 8). Windows PowerShell 5.1 gives another
  result for some amounts with a 5 in the third decimal: 2.675 is `2.67` in .NET 8 and `2.68` in PowerShell 5.1.
  No such amount is in the data.
- **Report cells:** every value is written as text, the amount too. An empty value is an empty text.
- **Order:** claims in sheet order. Within a claim: approval request, mail to the employee, report row.
- **Values that vary by run:** none. No date and no random value is used.
- **Mail:** one receiver each, no copy, no attachment. V sets no sender and no body format.
- **Double spaces** in a body or a reason are part of the text; they are kept as they are.

## Data set `sample`

Seven claims: 5 skipped, 2 handled, both pending.

| Claim | Result |
|---|---|
| EXP2001 to EXP2005 | Skipped: the id is in the report. EXP2004 and EXP2005 stand there as pending and are skipped as well |
| EXP2006, both rows | Amount 12000, so the director decides. No decision row: `Pending Director approval` |

**Report rows added**

None.

**Mails**

| No. | Receiver | Subject | Body |
|---|---|---|---|
| 1 | `approver@example.com` | Approval request: Director - Claim EXP2006 (12,000.00) | Approval needed for claim EXP2006 - Divya S - Amount: 12,000.00 - Category: Equipment. |
| 2 | `approver@example.com` | Approval request: Director - Claim EXP2006 (12,000.00) | Approval needed for claim EXP2006 - Divya S - Amount: 12,000.00 - Category: Travel. |

**Folders, files, form entries:** none.

**Second run on the same data:** the same two mails again; no report row. The two pending claims are not
recorded anywhere but in the run log.

## Data set `edges`

Twenty claims: 2 skipped, 3 pending, 15 settled (13 approved, 2 rejected). 26 mails: 11 approval requests and 15 to
employees.

| Row | Claim | Case | Result |
|---|---|---|---|
| 2 | EXP3001 | In the report; the id has spaces around it | Skipped (`main-11`) |
| 3 | EXP3002 | In the report as pending; an approval exists now | Skipped, never settled |
| 4 | EXP3003 | Exactly 1000 | Approved by policy |
| 5 | EXP3004 | 1000.01 | Manager, approved |
| 6 | EXP3005 | Exactly 5000; id and decision with spaces, decision in small letters | Manager, approved |
| 7 | EXP3006 | 5000.01; decision `Rejected` in mixed case | Director, rejected |
| 8 | EXP3007 | Amount as text `1250.5`; decision `Approve` | Pending Manager approval |
| 9 | EXP3008 | Amount as text `7500`; decision cell empty | Pending Director approval |
| 10 | EXP3009 | No decision row | Pending Manager approval |
| 11 | EXP3010 | 249.126; spaces around name, address and category | Approved by policy, `249.13`, values without the spaces |
| 12, 13 | EXP3011 | The same claim twice; category `travel` | Both approved, two mails, two rows; cost centre CC-000 |
| 14 | EXP3012 | Amount as text `4,999.99`; two decision rows; spaces around the manager's address | The first decision counts: rejected by the manager |
| 15, 16 | EXP3013 | The same id with two categories | Both approved by the director: two requests, two mails, two rows |
| 17 | exp3001 | Differs from EXP3001 in letter case only | Another claim: approved by policy |
| 18 | EXP3014 | Category empty | Cost centre CC-000, two spaces after `Category:` in the reason |
| 19 | EXP3015 | Employee name empty | Manager, approved; the name is missing in the request and the report |
| 20 | EXP3016 | -45.5; category `Office` | Approved by policy, CC-000 |
| 21 | EXP3017 | 99999.99 | Director, approved |

**Report rows added**, below the two that are there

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

**Mails**

| No. | Receiver | Subject | Body |
|---|---|---|---|
| 1 | `employee.a@example.com` | Claim EXP3003 - Approved | Your expense claim EXP3003 (1,000.00) status: Approved. Reason: Category: Meals \| Cost center: CC-200 |
| 2 | `manager.a@example.com` | Approval request: Manager - Claim EXP3004 (1,000.01) | Approval needed for claim EXP3004 - Omar Example - Amount: 1,000.01 - Category: Travel. |
| 3 | `employee.b@example.com` | Claim EXP3004 - Approved | Your expense claim EXP3004 (1,000.01) status: Approved. Reason: Manager approved the claim |
| 4 | `manager.b@example.com` | Approval request: Manager - Claim EXP3005 (5,000.00) | Approval needed for claim EXP3005 - Grace Specimen - Amount: 5,000.00 - Category: Equipment. |
| 5 | `employee.c@example.com` | Claim EXP3005 - Approved | Your expense claim EXP3005 (5,000.00) status: Approved. Reason: Manager approved the claim |
| 6 | `manager.b@example.com` | Approval request: Director - Claim EXP3006 (5,000.01) | Approval needed for claim EXP3006 - Grace Specimen - Amount: 5,000.01 - Category: Equipment. |
| 7 | `employee.c@example.com` | Claim EXP3006 - Rejected | Your expense claim EXP3006 (5,000.01) status: Rejected. Reason: Director rejected the claim |
| 8 | `manager.a@example.com` | Approval request: Manager - Claim EXP3007 (1,250.50) | Approval needed for claim EXP3007 - Nina Sample - Amount: 1,250.50 - Category: Travel. |
| 9 | `manager.b@example.com` | Approval request: Director - Claim EXP3008 (7,500.00) | Approval needed for claim EXP3008 - Omar Example - Amount: 7,500.00 - Category: Equipment. |
| 10 | `manager.a@example.com` | Approval request: Manager - Claim EXP3009 (2,000.00) | Approval needed for claim EXP3009 - Grace Specimen - Amount: 2,000.00 - Category: Meals. |
| 11 | `employee.a@example.com` | Claim EXP3010 - Approved | Your expense claim EXP3010 (249.13) status: Approved. Reason: Category: Meals \| Cost center: CC-200 |
| 12 | `employee.b@example.com` | Claim EXP3011 - Approved | Your expense claim EXP3011 (850.00) status: Approved. Reason: Category: travel \| Cost center: CC-000 |
| 13 | `employee.b@example.com` | Claim EXP3011 - Approved | Your expense claim EXP3011 (850.00) status: Approved. Reason: Category: travel \| Cost center: CC-000 |
| 14 | `manager.b@example.com` | Approval request: Manager - Claim EXP3012 (4,999.99) | Approval needed for claim EXP3012 - Grace Specimen - Amount: 4,999.99 - Category: Meals. |
| 15 | `employee.c@example.com` | Claim EXP3012 - Rejected | Your expense claim EXP3012 (4,999.99) status: Rejected. Reason: Manager rejected the claim |
| 16 | `manager.a@example.com` | Approval request: Director - Claim EXP3013 (12,500.00) | Approval needed for claim EXP3013 - Nina Sample - Amount: 12,500.00 - Category: Equipment. |
| 17 | `employee.a@example.com` | Claim EXP3013 - Approved | Your expense claim EXP3013 (12,500.00) status: Approved. Reason: Director approved the claim |
| 18 | `manager.a@example.com` | Approval request: Director - Claim EXP3013 (12,500.00) | Approval needed for claim EXP3013 - Nina Sample - Amount: 12,500.00 - Category: Travel. |
| 19 | `employee.a@example.com` | Claim EXP3013 - Approved | Your expense claim EXP3013 (12,500.00) status: Approved. Reason: Director approved the claim |
| 20 | `employee.b@example.com` | Claim exp3001 - Approved | Your expense claim exp3001 (120.00) status: Approved. Reason: Category: Meals \| Cost center: CC-200 |
| 21 | `employee.c@example.com` | Claim EXP3014 - Approved | `Your expense claim EXP3014 (75.50) status: Approved. Reason: Category:  \| Cost center: CC-000` |
| 22 | `manager.a@example.com` | Approval request: Manager - Claim EXP3015 (1,500.00) | `Approval needed for claim EXP3015 -  - Amount: 1,500.00 - Category: Travel.` |
| 23 | `employee.a@example.com` | Claim EXP3015 - Approved | Your expense claim EXP3015 (1,500.00) status: Approved. Reason: Manager approved the claim |
| 24 | `employee.b@example.com` | Claim EXP3016 - Approved | Your expense claim EXP3016 (-45.50) status: Approved. Reason: Category: Office \| Cost center: CC-000 |
| 25 | `manager.b@example.com` | Approval request: Director - Claim EXP3017 (99,999.99) | Approval needed for claim EXP3017 - Grace Specimen - Amount: 99,999.99 - Category: Travel. |
| 26 | `employee.c@example.com` | Claim EXP3017 - Approved | Your expense claim EXP3017 (99,999.99) status: Approved. Reason: Director approved the claim |

**Folders, files, form entries:** none.

**Second run on the same data:** no report row. The 17 rows whose id is now in the report are skipped, and the three
pending claims are asked again:

| No. | Receiver | Subject | Body |
|---|---|---|---|
| 1 | `manager.a@example.com` | Approval request: Manager - Claim EXP3007 (1,250.50) | Approval needed for claim EXP3007 - Nina Sample - Amount: 1,250.50 - Category: Travel. |
| 2 | `manager.b@example.com` | Approval request: Director - Claim EXP3008 (7,500.00) | Approval needed for claim EXP3008 - Omar Example - Amount: 7,500.00 - Category: Equipment. |
| 3 | `manager.a@example.com` | Approval request: Manager - Claim EXP3009 (2,000.00) | Approval needed for claim EXP3009 - Grace Specimen - Amount: 2,000.00 - Category: Meals. |

## Cases that are not in the data

**The result is defined, but the run ends with an error**

| Case | Result according to V |
|---|---|
| Amount empty or not a number, or a blank row among the claims | The run fails at `main-17`. Claims before it are finished; it and the claims after it are not handled |
| Decisions workbook missing | The run fails at the first claim above 1000, after its approval request was sent |

**The result is not defined by V**

| Case | Why |
|---|---|
| Employee or manager address empty or wrong | It goes to the mail service as it is. V does not say how the service answers |
| Amount of 100,000 or more, or an amount text with a comma as decimal sign | Depends on the regional settings |
| Report missing, or its header row missing | V says "fails, or no usable row is written" |

## Weaknesses of today's behaviour

- An approver is asked again in every run while a claim is pending, also when the decision is already there.
- A claim that stands in the report as pending is never settled (EXP3002, EXP2004, EXP2005).
- The same id twice in one workbook gives two mails and two rows; in the next run both are skipped.
- A misspelt decision is treated like none, without a message to anyone.
- Requests to the director go to the address in Manager Email.
- A zero or negative amount is approved automatically.
- Letter case matters for ids and categories, but not for decisions.
- The employee is mailed before the row is written; when writing fails, the next run mails again.
