# EmployeeOnboarding in Power Platform: expected results

Created: 2026-12-31 | Last updated: 2026-12-31

What a correct run of the flow in [mapping.md](mapping.md) leaves behind. It is today's behaviour of the V document,
weaknesses included. Step ids are those of V.

## Test inputs

| Flow input | Value |
|---|---|
| `RootFolder` | The path that `node check.js reset <set>` prints |
| `EmailDomain` | `example.com` |
| `PasswordPrefix` | The prefix in main-12 of V |

All people are made up. The data differs from the NeeliRPA set in two points: addresses end in `example.com`, and
the employee of the set `sample` has another name.

```powershell
node check.js reset edges              # fresh copy in <user folder>\PowerPlatformTest\employee-onboarding
node check.js compare edges            # after the first run
node check.js compare edges second     # after the second run, without a reset in between
```

`reset` replaces only an empty folder or one it made itself. Another folder can be given as the last word of each command.

## Files

`expected.<set>.json` has the shape that `v-to-neelirpa/bench/compare.js` reads: `report`, `mails`, `folders`, `form`,
`secondRun`. `log` is added. `check.js` uses `compare.js` unchanged, reads the workbooks itself without a service, and
compares the log.

| Part | Compared by | Note |
|---|---|---|
| `report` | `compare.js` | Only added rows. Rows that were there must be unchanged |
| `folders` | `compare.js` | A missing and an extra folder are both reported |
| `mails` | `compare.js` | Always empty; the bot sends none |
| `log` | `check.js` | Line by line, in order. Several spaces count as one |
| `form` | Nobody | Name, id, department, address and both boxes are seen in the portal's message. The password in the form is not: check it once by eye, by pausing the flow before onboard-10 |

## Where each value comes from

| Value | Step | Rule |
|---|---|---|
| Which employees, in which order | main-5, main-6 | All rows of `Sheet1`, top to bottom |
| Name, id, department | main-8, main-9, main-10 | The cell without spaces at both ends |
| Company Email | main-11 | Name in small letters, each space a dot, `@`, `EmailDomain`. Accents, apostrophes and hyphens stay |
| Temp Password | main-12 | The fixed prefix followed by the id; the prefix alone when the id is empty |
| Skipped or not | main-14 | Skipped when the folder `<id>_<name>` exists |
| Folders | main-16, main-17, main-18 | `<id>_<name>` with each space an underscore, and `Documents` and `Payroll` in it |
| Portal Confirmation | onboard-3 to onboard-11, onboard-13 | The text the page shows. `ERROR` when name, address or department is empty, otherwise `SUCCESS` with the form's values |
| Equipment in the message | onboard-8, onboard-9 | Always `Laptop, Access Card` |
| Status | main-20 | Always `Onboarded` |
| Place of the values | append-2, append-3, append-4 | Under the column of the same name |
| Row number | append-5 | Directly below the last used row: row 4 in `sample`, from row 3 in `edges` |

| Log line | Step |
|---|---|
| `EmployeeOnboarding started. Reading employee list...` | main-3 |
| `Onboarding: <name> (<id>) - <department>` | main-13, also for skipped employees |
| `Portal confirmation: <message>` | onboard-12 |
| `Onboarded <name> - portal says: <message>` | main-22 |
| `<name> (<id>) is already onboarded - skipping.` | main-24 |
| `EmployeeOnboarding finished. Report: <path>` | main-25. The path is `RootFolder\Reports\OnboardingReport.xlsx` (main-2) |

main-4, onboard-2, onboard-14, main-19 and main-21 leave no result of their own. After the run no window of the portal is open, and
both workbooks are closed. The password is in no log line.

## Data set `sample`

One employee. No folder `Data/Onboarded` at the start. The report holds two equal rows for the same employee, which does
not matter: only the folder counts (main-14).

| Run | Report rows added | Folders added | Log lines |
|---|---|---|---|
| First | 1: Rowan Sample, EMP1002, IT, `rowan.sample@example.com`, `SUCCESS` | 3 | 5 |
| Second | 0 | 0 | 4 more |

## Data set `edges`

Ten rows, 8 onboarded and 2 skipped. `EMP3001_Nina_Sample` exists at the start with one file in it.

| Row | Employee | Case | Result of the first run | Step that decides |
|---|---|---|---|---|
| 2 | EMP3001 Nina Sample | Folder exists | Skipped; no subfolders are added | main-14 |
| 3 | EMP3002 Omar Example | None | Onboarded | |
| 4 | EMP3002 Omar Example | Same employee again | Skipped, the folder is from row 3 | main-14, main-16 |
| 5 | EMP3003 Shea O'Sample-Test | Apostrophe, hyphen | Onboarded; both signs stay in address and folder | main-11, main-16 |
| 6 | EMP3004 Zoë Müstermann | Accents | Onboarded; accents stay | main-11, main-16 |
| 7 | EMP3005 Anna Specimen | Spaces at the ends, two inside | Onboarded; `anna..specimen@example.com`, `EMP3005_Anna__Specimen` | main-8 to main-11 |
| 8 | EMP3006 Omar Example | Same name, other id | Onboarded with the address of EMP3002 | main-11 |
| 9 | EMP3007, no name | Page refuses the form | `@example.com`, folder `EMP3007_`, `ERROR` message, status `Onboarded` | onboard-10, main-20 |
| 10 | Ravi Placeholder, no id | Page accepts it | Folder `_Ravi_Placeholder`, password is the prefix alone | main-12, onboard-10 |
| 11 | EMP3001 Grace Specimen | Id of another employee | Onboarded; the folder name differs | main-14 |

| Run | Report rows added | Folders added | Log lines |
|---|---|---|---|
| First | 8 | 24 | 30 |
| Second | 0 | 0 | 22 more: every employee is skipped (main-14, main-24) |

In row 7 the name in Portal Confirmation may have one or two spaces.

## Not in the data

| Case | Why |
|---|---|
| Department the portal does not offer | The run stops at onboard-5 after the folders were made. Test it on its own copy |
| Empty department, blank row | V does not know how the selection behaves (question q7) |
| Characters Windows does not allow in a folder name | V has no rule |
| Id that is only digits | V does not say that it stays text in the report |
