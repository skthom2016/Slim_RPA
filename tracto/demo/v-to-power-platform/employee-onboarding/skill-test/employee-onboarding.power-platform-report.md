# Power Platform report: EmployeeOnboarding

Created: 2027-01-01 | Last updated: 2027-01-01

| | |
|---|---|
| V document | `employee-onboarding.v.json`, V 0.1 |
| Solution | EmployeeOnboarding 1.0.0.1, `employee-onboarding-solution/` |
| Flows | EmployeeOnboarding, desktop flow, started by hand on the PC |
| Checks | 0 errors, 1 warning (fixed mail domain of rule r2, intended); 37 steps built, 0 not built, 1 left out, 11 parts added |
| Environment | Not pushed |
| Runs | Not run |

## Result

One desktop flow does the work of the bot. It has not been imported or run, so it cannot be used yet. Six blocking questions are open; today's behaviour is built for them.

## Components chosen

| Part of the bot | Component | Reason |
|---|---|---|
| Whole bot | One desktop flow with subflows | Started by a person, all files and the browser on one PC, no long wait |
| HR portal | Browser actions in Edge with UI elements | Local page without an API |
| Workbooks | Desktop Excel actions | Files on the PC, plain ranges without a table |
| Folders, log | Folder and file actions | Files on the PC |

## Before it is used

| What | Where | Details |
|---|---|---|
| Power Automate for desktop, Edge, Microsoft Excel | PC | Signed in, screen unlocked |
| Power Automate extension | Edge | Enabled, with "Allow access to file URLs" on, because the portal is a local file |
| `RootFolder` | Input | Folder with `Data/Employees.xlsx`, `Reports/OnboardingReport.xlsx` (with its header row) and `portal/HRPortal.html` |
| `PasswordPrefix` | Sensitive input, typed at each start | The fixed text of step main-12 in the V document |
| Report workbook | PC | Closed during the run |
| Culture | PC | en-US |
| Premium licence | Account | Needed when the environment is not the default one |

## Steps

| V step | Intent | Status | Built as | Ran |
|---|---|---|---|---|
| main-2 | Find the folder the bot runs in, which every later path starts from. | mapped | DoWork: SET FullPath from input RootFolder | not run |
| main-3 | Record in the log that the run has begun. | mapped | DoWork: WriteLog | not run |
| main-5 | Load the whole list of new employees, using the first row as column names. | mapped | DoWork: Excel launch, read all cells, close | not run |
| main-6 | Handle the employees one after another, in the order of the sheet. | mapped | DoWork: LOOP FOREACH, CALL HandleEmployee | not run |
| main-8 | Take the employee's name from the row. | mapped | HandleEmployee: Trim text | not run |
| main-9 | Take the employee's id from the row. | mapped | HandleEmployee: Trim text | not run |
| main-10 | Take the employee's department from the row. | mapped | HandleEmployee: Trim text | not run |
| main-11 | Make the employee's company email address from the name. | mapped | HandleEmployee: Replace, change case, SET | not run |
| main-12 | Make the employee's first password from the id. | mapped | HandleEmployee: SET from input PasswordPrefix and the id | not run |
| main-13 | Record in the log which employee is being looked at, before it is known whether the employee is skipped. | mapped | HandleEmployee: WriteLog | not run |
| main-14 | Onboard the employee only when no folder exists for this id and name. An existing folder means the employee was handled before. | mapped | HandleEmployee: If folder does not exist | not run |
| main-16 | Give the employee a folder of their own. From now on it also marks the employee as done. | mapped | HandleEmployee: Create folder, parent folder too when missing | not run |
| main-17 | Prepare a place for the employee's documents. | mapped | HandleEmployee: Create folder | not run |
| main-18 | Prepare a place for the employee's payroll papers. | mapped | HandleEmployee: Create folder | not run |
| main-19 | Register the employee in the HR portal and get back the portal's message. | mapped | HandleEmployee: page address, CALL OnboardEmployee | not run |
| main-20 | Put together the employee's report row, with the password in clear text and the status always Onboarded. | mapped | HandleEmployee: SET ReportStatus; the other values stay in their variables | not run |
| main-21 | Add the employee to the onboarding report. | mapped | HandleEmployee: CALL AppendChecklist | not run |
| main-22 | Record in the log that the employee is finished, with what the portal answered. | mapped | HandleEmployee: WriteLog | not run |
| main-24 | Record in the log that nothing is done for this employee. | mapped | HandleEmployee: WriteLog | not run |
| main-25 | Record in the log that the run is over and where the report is, also when every employee was skipped. | mapped | DoWork: WriteLog | not run |
| onboard-2 | Bring up an empty onboarding form in Edge. | mapped | OnboardEmployee: Launch Edge | not run |
| onboard-3 | Fill in who the new employee is. | mapped | OnboardEmployee: wait for the field, populate text field | not run |
| onboard-4 | Fill in the id the company uses for the employee. | mapped | OnboardEmployee: Populate text field | not run |
| onboard-5 | Choose the department the employee joins. | mapped | OnboardEmployee: Set drop-down list value | not run |
| onboard-6 | Fill in the email address made for the employee. | mapped | OnboardEmployee: Populate text field | not run |
| onboard-7 | Fill in the first password made for the employee. | mapped | OnboardEmployee: Populate text field | not run |
| onboard-8 | Tick Laptop, so that a laptop is requested for the employee. | mapped | OnboardEmployee: Set check box state | not run |
| onboard-9 | Tick Access Card, so that an access card is requested for the employee. | mapped | OnboardEmployee: Set check box state | not run |
| onboard-10 | Send the completed form to the portal. | mapped | OnboardEmployee: Press button | not run |
| onboard-11 | Pick up the message the portal shows after the form is sent, whether it reports success or an error. | mapped | OnboardEmployee: Get details of element | not run |
| onboard-12 | Record in the log what the portal answered. | mapped | OnboardEmployee: WriteLog | not run |
| onboard-13 | Hand the portal's message back to the calling flow, unchecked. | mapped | OnboardEmployee: same variable as onboard-11 | not run |
| onboard-14 | Close the Edge window the bot opened for this employee, so that the next employee starts with a fresh form. Other Edge windows stay open. | mapped | OnboardEmployee: Close web browser, with the instance of onboard-2 | not run |
| append-2 | Learn which columns the report has and in what order. The existing rows are read too but not used. | mapped | AppendChecklist: Excel launch, first free column and row, header cells only | not run |
| append-3 | Prepare an empty table with the same columns as the report. | mapped | AppendChecklist: no table; the loop over the columns takes its place | not run |
| append-4 | Place each of the employee's values under the report column of the same name, and leave a column empty when there is no value for it. | mapped | AppendChecklist: SWITCH on the column name | not run |
| append-5 | Save the employee's row below the rows already in the report, password included. | mapped | AppendChecklist: Write cell, close and save | not run |

## Not built

Nothing.

## Left out

- main-4, ending every running Edge: removed by the agreed change of q12.
- The requirement that no Edge window is open: removed by the same change.

## Differences in behaviour

- Edge windows that are already open stay open. The source notes say that its browser action hangs on a running Edge; whether Launch Edge works next to one is not verified.
- Whether Close web browser closes only the window or tab the flow opened is not verified. The agreed change depends on it.
- After an error the flow closes its Edge window and Excel and ends as failed. The bot leaves the page open.
- The prefix of the temporary password is typed at the start instead of standing in the flow. An empty prefix or root folder stops the flow.
- Laptop and Access Card are set to ticked, not clicked.
- Fixed delays are left out. The portal's message is read again for up to 30 tries while it is empty.
- The report's old rows are not read, only its header cells.
- Report values are written with an apostrophe in front, so that Excel keeps them as text.
- Log lines go to `EmployeeOnboarding.log` in the root folder.

## Runs and corrections

Not run.

### Expected result with the sample files

| Run | Employee | Folder | Form | Report |
|---|---|---|---|---|
| First | Rowan Sample, EMP1002, IT | `Data/Onboarded/EMP1002_Rowan_Sample` with Documents and Payroll | Name, id, IT, rowan.sample@globalcorp.com, temporary password, both boxes ticked | New row 4 with the portal's SUCCESS message and Onboarded |
| Second | The same | Exists | Not opened | Unchanged; the log says that the employee is skipped |

## Not run and not verified

- All browser, Excel, folder, text and error actions of the flow, and the element file written by hand.
- Column given as a number to the Excel actions; the apostrophe in front of a value.
- Letter case in SWITCH: the source compares column names exactly.
- An empty text in Populate text field, Replace text and the drop-down list.
- `Input text` as the element type of the password field.

## Where the temporary password can be seen

- In clear text in the column Temp Password of the report, as today. The sample report already holds one in two rows.
- The V document holds the fixed prefix in step main-12.
- The log file holds no password, but it holds the employee id. With the prefix the password can be worked out.
- In the run log of Power Automate the variables PasswordPrefix, empPassword and CellValue are marked sensitive. Whether an error text can hold the value is not verified.

## Sample files

| File | Used for | Seen | Differences from V |
|---|---|---|---|
| `Data/Employees.xlsx` | Input | yes | None |
| `Reports/OnboardingReport.xlsx` | Report | yes | Same columns. The address in its rows has another domain than rule r2 |
| `portal/HRPortal.html` | Portal page | yes | All nine elements are found once by id |

## Questions

### Open

| Question | Blocks | Built as | Who can answer |
|---|---|---|---|
| q1: What must happen when the portal answers with an error, or does not confirm the submission? | yes | The message is stored and logged unchecked, status always Onboarded | not known |
| q2: Is the local HR page the real target, or does it stand in for a real HR portal? If there is a real one, what are its address and its sign-in? | yes | The local page, without sign-in | not known |
| q3: How must an employee be handled whose onboarding stopped halfway, after the folder was created but before the form was submitted or the report row was written? | yes | The folder marks the employee as done; a half-finished employee is skipped | not known |
| q4: May the temporary password be kept in clear text in the report workbook? If not, how does it reach the people who need it? | yes | Clear text in the column Temp Password | not known |
| q5: Must the temporary password keep being built from the employee id, or may it be a random one? | no | Fixed prefix and employee id | not known |
| q6: When one employee fails, must the run stop or go on with the next employee, and who is told? | no | The first error ends the run, nobody is told | not known |
| q7: What must happen with a row that has an empty name, id or department, or a department the portal does not offer? | yes | No check of the row | not known |
| q8: What email address must the second of two employees with the same name get? | yes | Both get the same address | not known |
| q9: Does every employee get a laptop and an access card, or must the equipment come from the input? | no | Both boxes ticked for everyone | not known |
| q10: In which folder do the input, the employee folders and the report live in daily use, and must they be kept when a new version is installed? | no | Input RootFolder | not known |
| q11: How is the bot started, how often, and does a person watch it? | no | Started by hand | not known |

### Answered

| Question | Answer | Written into |
|---|---|---|
| q12 | No. The bot closes only the Edge window it opened itself, never other Edge windows, neither at the start nor later. | main-4, onboard-14, requirements |

## Gaps in the V document

- Where the log is kept.
- Whether the new row goes below the last used row or below the recorded range of the sheet. Built: below the last used row.
